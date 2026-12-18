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
	"github.com/youyun/go-service-kit/internal/db"
	"github.com/youyun/go-service-kit/internal/logger"
	"github.com/youyun/go-service-kit/internal/observability"
	goredis "github.com/youyun/go-service-kit/internal/redis"
	"github.com/youyun/go-service-kit/internal/worker"
)

// newWorkerCmd 返回 worker 子命令实现。
//
// 启动链路（与 serve 共享基础设施初始化）：
//  1. Load Config → 2. New Logger → 3. New DB(可选) → 4. New Redis(可选)
//  → 5. New Worker → 6. 注册示例 TaskHandler → 7. 监听信号 → 8. Run
//
// 优雅关闭顺序（反向，与 serve 一致）：
//   Worker → Redis → DB → Logger
func newWorkerCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "worker",
		Short: "Run background task workers",
		Long: `Start the Worker framework that manages one or more background TaskHandlers.
Worker shares the same infrastructure (Config / Logger / DB / Redis) with the serve mode
but does NOT initialize an HTTP server or register routes.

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

			log.Info("worker starting",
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
					// Worker 没有 otelgin middleware，但 handler 内部可以用 tracer.Start 创建 span
					observability.SetGlobalTracerProvider(tp)
					log.Info("opentelemetry tracing enabled", zap.String("service", cfg.Observability.Tracing.ServiceName))
				}
			}

			// 5. 初始化 Worker 框架
			w := worker.New(log)

			// 6. 注册示例 TaskHandler（真实业务会注册自己的 handler）
			w.AddHandler(worker.TaskEcho(log, "heartbeat", 1*time.Second))
			log.Info("worker handlers registered", zap.Int("count", 1))

			// 7. 创建可取消 Context + 监听 OS 信号
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			sigCh := make(chan os.Signal, 1)
			signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

			go func() {
				sig := <-sigCh
				log.Info("received shutdown signal", zap.String("signal", sig.String()))
				cancel()
			}()

			// 8. 启动 Worker（阻塞直到 ctx 取消）
			if err := w.Run(ctx); err != nil {
				log.Error("worker exited with error", zap.Error(err))
				// 继续关闭 Redis / DB
			}

			// 9. 优雅关闭顺序（反向）：Tracing → Redis → DB → Logger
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

			log.Info("worker stopped cleanly")
			return nil
		},
	}
}
