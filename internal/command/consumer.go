package command

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/spf13/cobra"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.uber.org/zap"

	"github.com/youyun/go-service-kit/internal/config"
	"github.com/youyun/go-service-kit/internal/consumer"
	"github.com/youyun/go-service-kit/internal/db"
	"github.com/youyun/go-service-kit/internal/logger"
	"github.com/youyun/go-service-kit/internal/observability"
	goredis "github.com/youyun/go-service-kit/internal/redis"
)

// newConsumerCmd 返回 consumer 子命令实现。
//
// 启动链路（与 serve / worker 共享基础设施初始化）：
//  1. Load Config → 2. New Logger → 3. New DB(可选) → 4. New Redis(可选)
//  → 5. New Consumer + ChannelSource → 6. 注册示例 MessageHandler
//  → 7. 预推示例消息 + 监听信号 → 8. Run
//
// 本轮不绑定具体消息队列，用 ChannelSource 作为消息源。
// 后续可替换为 RabbitSource / KafkaSource / RedisStreamSource。
//
// 优雅关闭顺序（反向，与 serve / worker 一致）：
//   Consumer → Redis → DB → Logger
func newConsumerCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "consumer",
		Short: "Run message consumers",
		Long: `Start the Consumer framework that receives messages from a MessageSource
and dispatches them to registered MessageHandlers.

This round does NOT bind any real message queue — a ChannelSource is used as the
message source so you can see the full lifecycle immediately. Replace it with
RabbitSource / KafkaSource / RedisStreamSource when ready.

Press Ctrl+C for graceful shutdown.`,
		RunE: func(_ *cobra.Command, _ []string) error {
			// 1. 加载 & 验证配置
			cfg, err := config.Load(configPath)
			if err != nil {
				return fmt.Errorf("load config: %w", err)
			}

			// 2. 初始化 Logger
			log, err := logger.New(cfg.Log)
			if err != nil {
				return fmt.Errorf("init logger: %w", err)
			}
			defer logger.Sync(log)

			log.Info("consumer starting",
				zap.String("app.name", cfg.App.Name),
				zap.String("app.env", cfg.App.Env),
				zap.Bool("database.enabled", cfg.Database.Enabled),
				zap.Bool("redis.enabled", cfg.Redis.Enabled),
			)

			// 3. 初始化 DB（可选）
			var database *db.DB
			if cfg.Database.Enabled {
				database, err = db.New(cfg.Database, log)
				if err != nil {
					log.Error("init db failed", zap.Error(err))
					return fmt.Errorf("init db: %w", err)
				}
				log.Info("database initialized",
					zap.String("driver", cfg.Database.DriverName),
					zap.Int("max_open_conns", cfg.Database.MaxOpenConns),
				)
			} else {
				log.Info("database disabled, skipping")
			}

			// 4. 初始化 Redis（可选）
			var redisClient *goredis.Client
			if cfg.Redis.Enabled {
				redisClient, err = goredis.New(cfg.Redis)
				if err != nil {
					if database != nil {
						if cerr := database.Close(); cerr != nil {
							log.Warn("close db after redis init failure", zap.Error(cerr))
						}
					}
					log.Error("init redis failed", zap.Error(err))
					return fmt.Errorf("init redis: %w", err)
				}
				log.Info("redis initialized",
					zap.String("addr", cfg.Redis.Addr),
					zap.Int("db", cfg.Redis.DB),
				)
			} else {
				log.Info("redis disabled, skipping")
			}

			// Phase 5: Tracing 集成（Worker/Consumer 不需要 Prometheus/Swagger，只有 Tracing）
			var tp *sdktrace.TracerProvider
			if cfg.Observability.Tracing.Enabled {
				var errTP error
				tp, errTP = observability.NewTracerProvider(cfg.Observability.Tracing)
				if errTP != nil {
					log.Warn("tracing init failed, skipping", zap.Error(errTP))
				} else {
					// Consumer 没有 otelgin middleware，但 handler 内部可以用 tracer.Start 创建 span
					observability.SetGlobalTracerProvider(tp)
					log.Info("opentelemetry tracing enabled", zap.String("service", cfg.Observability.Tracing.ServiceName))
				}
			}

			// 5. 初始化 Consumer 框架
			c := consumer.New(log)

			// 6. 设置消息源 + 注册示例 MessageHandler
			//    本轮用 ChannelSource，后续替换为真实消息队列实现
			src := consumer.NewChannelSource(16)
			c.SetSource(src)
			c.AddHandler(consumer.MessagePrinter(log, "demo"))
			log.Info("consumer source and handlers configured")

			// 7. 预推示例消息（demo 用，后续接入真实消息队列时可移除）
			go func() {
				demos := []string{"hello", "world", "from-channel-source"}
				for _, d := range demos {
					src.Push(consumer.Message{Body: []byte(d)})
				}
				log.Info("demo messages pushed", zap.Int("count", len(demos)))
			}()

			// 8. 创建可取消 Context + 监听 OS 信号
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			sigCh := make(chan os.Signal, 1)
			signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

			go func() {
				sig := <-sigCh
				log.Info("received shutdown signal", zap.String("signal", sig.String()))
				cancel()
			}()

			// 9. 启动 Consumer（阻塞直到 ctx 取消）
			if err := c.Run(ctx); err != nil {
				log.Error("consumer exited with error", zap.Error(err))
				// 继续关闭 Redis / DB
			}

			// 10. 优雅关闭顺序（反向）：Tracing → Redis → DB → Logger
			if tp != nil {
				if cerr := observability.Shutdown(ctx, tp); cerr != nil {
					log.Warn("shutdown tracer provider", zap.Error(cerr))
				} else {
					log.Info("tracer provider shut down")
				}
			}
			if redisClient != nil {
				if cerr := redisClient.Close(); cerr != nil {
					log.Warn("close redis", zap.Error(cerr))
				} else {
					log.Info("redis closed")
				}
			}
			if database != nil {
				if cerr := database.Close(); cerr != nil {
					log.Warn("close db", zap.Error(cerr))
				} else {
					log.Info("db closed")
				}
			}

			// 让日志有机会写出
			time.Sleep(100 * time.Millisecond)

			log.Info("consumer stopped cleanly")
			return nil
		},
	}
}
