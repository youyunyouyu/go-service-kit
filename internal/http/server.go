// Package http 封装 Gin HTTP Server 的构造、中间件链组装、启动与优雅关闭。
//
// 设计要点：
//  1. Server 结构体通过构造函数注入 HTTPOptions、*zap.Logger，以及可选的
//     *db.DB 和 *redis.Client（Phase 2 新增）。禁止内部直接访问全局变量或 viper 实例。
//  2. Serve(ctx) 阻塞直到 ctx 取消或 Listener 关闭；Shutdown(ctx) 用于优雅关闭。
//  3. 中间件链顺序：RequestID → Recovery → AccessLog → CORS → 业务 Handler。
//  4. readyHandler 会根据注入的 db / redis 做真实 Ping 检查；
//     未注入时（nil）对应组件标记为 disabled。
package http

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/youyun/go-service-kit/internal/config"
	"github.com/youyun/go-service-kit/internal/db"
	"github.com/youyun/go-service-kit/internal/redis"
	"github.com/youyun/go-service-kit/pkg/response"
)

// Server 封装 Gin Engine 和标准库 http.Server。
// 通过 New 构造并依赖注入 config / logger，以及可选的 db / redis。
type Server struct {
	cfg    config.HTTPOptions
	logger *zap.Logger
	engine *gin.Engine
	srv    *http.Server

	// infra：Phase 2 新增。nil 时表示未启用。
	db    *db.DB
	redis *redis.Client
}

// New 构造一个已初始化但尚未启动的 Server。
// db 和 redis 可以为 nil（Phase 1 向后兼容，或该组件未启用）。
func New(cfg config.HTTPOptions, logger *zap.Logger, d *db.DB, r *redis.Client) *Server {
	gin.SetMode(gin.ReleaseMode)

	engine := gin.New()
	server := &Server{
		cfg:    cfg,
		logger: logger,
		engine: engine,
		db:     d,
		redis:  r,
	}

	// 注册中间件（顺序：RequestID → Recovery → AccessLog → CORS）
	engine.Use(server.requestID())
	engine.Use(server.recovery())
	engine.Use(server.accessLog())
	engine.Use(server.cors())

	// 注册健康检查 / 就绪检查路由
	engine.GET("/health", server.healthHandler)
	engine.GET("/ready", server.readyHandler)

	return server
}

// Engine 暴露 gin.Engine 供 command 包补充注册业务路由。
// 暴露 Engine 而非内部字段，便于测试场景下 httptest.NewServer(s.Engine) 直接调用。
func (s *Server) Engine() *gin.Engine { return s.engine }

// Serve 启动 HTTP 服务并阻塞，直到 ctx 取消或 Server 内部发生错误。
// ctx 取消时自动触发 Shutdown，最多等待 ShutdownTimeout。
func (s *Server) Serve(ctx context.Context) error {
	s.srv = &http.Server{
		Addr:         s.cfg.Addr,
		Handler:      s.engine,
		ReadTimeout:  s.cfg.ReadTimeout,
		WriteTimeout: s.cfg.WriteTimeout,
		IdleTimeout:  s.cfg.IdleTimeout,
	}

	// 用 goroutine 启动，主 goroutine 等待 ctx 取消
	errCh := make(chan error, 1)
	go func() {
		s.logger.Info("http server starting", zap.String("addr", s.cfg.Addr))
		if err := s.srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- fmt.Errorf("listen %s: %w", s.cfg.Addr, err)
		} else {
			errCh <- nil
		}
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		s.logger.Info("http server shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), s.cfg.ShutdownTimeout)
		defer cancel()
		if err := s.srv.Shutdown(shutdownCtx); err != nil {
			s.logger.Error("http server shutdown error", zap.Error(err))
			return fmt.Errorf("shutdown: %w", err)
		}
		s.logger.Info("http server gracefully stopped")
		return nil
	}
}

// Shutdown 手动触发优雅关闭（ctx 取消后 Serve 内部已调用，此处保留供测试 / 外部调用）。
func (s *Server) Shutdown(ctx context.Context) error {
	if s.srv == nil {
		return nil
	}
	return s.srv.Shutdown(ctx)
}

// ============================================================================
// 中间件：RequestID
// ============================================================================

const requestIDKey = "request_id"

// requestID 从 X-Request-ID 请求头读取或生成 UUID，写入 Context 和响应头。
func (s *Server) requestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		rid := c.GetHeader("X-Request-ID")
		if rid == "" {
			rid = uuid.NewString()
		}
		c.Set(requestIDKey, rid)
		c.Header("X-Request-ID", rid)
		c.Next()
	}
}

// RequestID 从 gin.Context 中取出请求 ID，供业务代码调用（业务 Handler 内部通过 c.Value 获取）。
func RequestID(c *gin.Context) string {
	v, _ := c.Get(requestIDKey)
	if v == nil {
		return ""
	}
	return v.(string)
}

// ============================================================================
// 中间件：Recovery
// ============================================================================

// recovery 捕获后续 Handler 中 panic，返回统一 500 响应并记录 error 日志。
func (s *Server) recovery() gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if r := recover(); r != nil {
				rid := RequestID(c)
				s.logger.Error("panic recovered",
					zap.Any("panic", r),
					zap.String("request_id", rid),
					zap.String("method", c.Request.Method),
					zap.String("path", c.Request.URL.Path),
				)
				c.AbortWithStatusJSON(http.StatusInternalServerError, response.Response{
					Code:    http.StatusInternalServerError,
					Message: fmt.Sprintf("internal error (request_id=%s)", rid),
				})
			}
		}()
		c.Next()
	}
}

// ============================================================================
// 中间件：AccessLog
// ============================================================================

// accessLog 使用 Zap 记录每个请求的 method、path、status、latency、request_id。
func (s *Server) accessLog() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		latency := time.Since(start)

		s.logger.Info("http access",
			zap.String("request_id", RequestID(c)),
			zap.String("method", c.Request.Method),
			zap.String("path", c.Request.URL.Path),
			zap.String("query", c.Request.URL.RawQuery),
			zap.Int("status", c.Writer.Status()),
			zap.Int("bytes", c.Writer.Size()),
			zap.Duration("latency", latency),
			zap.String("ip", c.ClientIP()),
			zap.String("ua", c.Request.UserAgent()),
		)
	}
}

// ============================================================================
// 中间件：CORS
// ============================================================================

// cors 根据配置添加 CORS 响应头。默认允许所有来源（*）。
func (s *Server) cors() gin.HandlerFunc {
	allowOrigins := s.cfg.CORSAllowOrigins
	if len(allowOrigins) == 0 {
		allowOrigins = []string{"*"}
	}
	allowMethods := s.cfg.CORSAllowMethods
	if len(allowMethods) == 0 {
		allowMethods = []string{"GET", "POST", "PUT", "DELETE", "OPTIONS", "PATCH"}
	}
	allowHeaders := s.cfg.CORSAllowHeaders
	if len(allowHeaders) == 0 {
		allowHeaders = []string{"Origin", "Content-Type", "Accept", "Authorization", "X-Request-ID"}
	}

	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		matched := "*"
		for _, o := range allowOrigins {
			if o == "*" || o == origin {
				matched = o
				break
			}
		}
		c.Writer.Header().Set("Access-Control-Allow-Origin", matched)
		c.Writer.Header().Set("Access-Control-Allow-Methods", joinStrings(allowMethods, ", "))
		c.Writer.Header().Set("Access-Control-Allow-Headers", joinStrings(allowHeaders, ", "))
		c.Writer.Header().Set("Access-Control-Allow-Credentials", "true")
		c.Writer.Header().Set("Access-Control-Max-Age", "3600")

		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

func joinStrings(items []string, sep string) string {
	if len(items) == 0 {
		return ""
	}
	out := items[0]
	for _, s := range items[1:] {
		out += sep + s
	}
	return out
}

// ============================================================================
// 内置路由
// ============================================================================

// healthHandler 返回进程存活信号，始终 200。
func (s *Server) healthHandler(c *gin.Context) {
	response.OK(c, gin.H{"status": "ok"})
}

// readyHandler 返回就绪信号。
// Phase 2：当 db / redis 启用（非 nil）时做真实 Ping 检查，任一失败整体返回非 ready。
// Phase 1 向后兼容：db 和 redis 都是 nil 时，checks 字段返回 disabled，整体 ready。
func (s *Server) readyHandler(c *gin.Context) {
	checks := make(gin.H)
	allReady := true
	checkTimeout := 3 * time.Second

	// DB 检查
	if s.db != nil {
		ctx, cancel := context.WithTimeout(c.Request.Context(), checkTimeout)
		if err := s.db.Ping(ctx); err != nil {
			checks["db"] = "fail"
			checks["db_error"] = err.Error()
			allReady = false
		} else {
			checks["db"] = "ok"
		}
		cancel()
	} else {
		checks["db"] = "disabled"
	}

	// Redis 检查
	if s.redis != nil {
		ctx, cancel := context.WithTimeout(c.Request.Context(), checkTimeout)
		if err := s.redis.Ping(ctx); err != nil {
			checks["redis"] = "fail"
			checks["redis_error"] = err.Error()
			allReady = false
		} else {
			checks["redis"] = "ok"
		}
		cancel()
	} else {
		checks["redis"] = "disabled"
	}

	status := "ready"
	httpStatus := http.StatusOK
	if !allReady {
		status = "not ready"
		httpStatus = http.StatusServiceUnavailable
	}

	c.JSON(httpStatus, response.Response{
		Code:    httpStatus,
		Message: status,
		Data:    checks,
	})
}
