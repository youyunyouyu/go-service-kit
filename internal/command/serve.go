package command

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"
	"go.opentelemetry.io/contrib/instrumentation/github.com/gin-gonic/gin/otelgin"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.uber.org/zap"
	"gorm.io/gorm"

	"github.com/youyun/go-service-kit/internal/config"
	"github.com/youyun/go-service-kit/internal/db"
	"github.com/youyun/go-service-kit/internal/http"
	"github.com/youyun/go-service-kit/internal/logger"
	"github.com/youyun/go-service-kit/internal/observability"
	goredis "github.com/youyun/go-service-kit/internal/redis"
	"github.com/youyun/go-service-kit/modules/system"
	"github.com/youyun/go-service-kit/modules/user"
)

// newServeCmd 填充真正的 serve 子命令实现。
//
// Phase 2 扩展后的启动链路：
//  1. Load Config → 2. New Logger → 3. New DB（可选）→ 4. New Redis（可选）
//  → 5. New HTTP Server → 6. 注册信号监听 → 7. Serve
//
// 优雅关闭顺序（反向）：
//   HTTP Server → Redis → DB → Logger
func newServeCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "serve",
		Short: "Run the HTTP service",
		Long:  "Start the Gin HTTP server with graceful shutdown support via SIGINT / SIGTERM.",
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
			// Logger.Sync 放到最后（无论如何都会执行），避免遗漏
			defer logger.Sync(log)

			log.Info("starting go-service-kit",
				zap.String("app.name", cfg.App.Name),
				zap.String("app.env", cfg.App.Env),
				zap.String("app.version", cfg.App.Version),
				zap.String("http.addr", cfg.HTTP.Addr),
				zap.Bool("database.enabled", cfg.Database.Enabled),
				zap.Bool("redis.enabled", cfg.Redis.Enabled),
			)

			// 3. Phase 2: 初始化 DB（可选，Enabled=false 时跳过）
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

			// 4. Phase 2: 初始化 Redis（可选，Enabled=false 时跳过）
			var redisClient *goredis.Client
			if cfg.Redis.Enabled {
				redisClient, err = goredis.New(cfg.Redis)
				if err != nil {
					// DB 已经初始化了，先关 DB 再退出，避免资源泄露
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

			// 5. 初始化 HTTP Server，注入 db / redis
			srv := http.New(cfg.HTTP, log, database, redisClient)

			// Phase 5: 可观测性三组件（Disabled=false 时完全跳过，纯增量不影响 Phase 1-4）
			// Prometheus + Tracing 在业务路由前加中间件（需覆盖所有路由）
			if cfg.Observability.Prometheus.Enabled {
				reg := observability.NewPrometheusRegistry()
				srv.Engine().Use(observability.MetricsMiddleware(reg))
				observability.RegisterMetricsRoutes(srv.Engine(), reg)
				log.Info("prometheus metrics endpoint enabled at /metrics")
			}
			var tp *sdktrace.TracerProvider
			if cfg.Observability.Tracing.Enabled {
				var errTP error
				tp, errTP = observability.NewTracerProvider(cfg.Observability.Tracing)
				if errTP != nil {
					log.Warn("tracing init failed, skipping", zap.Error(errTP))
				} else {
					// otelgin 依赖全局 TracerProvider，由调用方显式设置（observability 包不自动设置）
					observability.SetGlobalTracerProvider(tp)
					srv.Engine().Use(otelgin.Middleware(cfg.Observability.Tracing.ServiceName))
					log.Info("opentelemetry tracing enabled", zap.String("service", cfg.Observability.Tracing.ServiceName))
				}
			}

			// 6. Phase 3: 注册业务模块路由
			// user 模块需要 *gorm.DB；database 为 nil 时传 nil
			// system 模块需要 *db.DB；database 为 nil 时传 nil
			var gormDB *gorm.DB
			if database != nil {
				gormDB = database.DB
			}
			user.RegisterRoutes(srv.Engine(), gormDB)
			system.RegisterRoutes(srv.Engine(), database, cfg.App.Version)
			log.Info("business routes registered")

			// Phase 5: Swagger 在业务路由后注册（/docs 不在业务路由范围内）
			if cfg.Observability.Swagger.Enabled {
				observability.RegisterSwaggerRoutes(srv.Engine())
				log.Info("swagger docs enabled at /docs")
			}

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

			// 7. 启动 HTTP Server（阻塞直到 ctx 取消）
			if err := srv.Serve(ctx); err != nil {
				log.Error("http server exited with error", zap.Error(err))
				// 继续关闭 DB / Redis
			}

			// 8. 优雅关闭顺序（反向）：Tracing → Redis → DB → Logger（defer 最后执行）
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

			log.Info("go-service-kit stopped cleanly")
			return nil
		},
	}
}
