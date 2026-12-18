// Package worker 提供后台任务框架。
//
// 设计要点（与架构原则对齐）：
//   - Worker 是具体 struct，不抽象成 interface（原则 #12 不过度抽象）。
//   - TaskHandler 是 func 类型，不定义 interface。
//   - 通过构造函数注入 Logger，不持有全局单例。
//   - 所有 handler goroutine 必须响应 ctx.Done()。
//   - Worker 不依赖 Gin，不 import *gin.Context。
package worker

import (
	"context"
	"sync"
	"time"

	"go.uber.org/zap"
)

// Worker 是后台任务框架。
// 它管理多个 TaskHandler goroutine，在 ctx 取消后优雅等待全部退出。
type Worker struct {
	handlers []TaskHandler
	wg       sync.WaitGroup
	log      *zap.Logger
}

// New 构造 Worker，注入 zap.Logger。
func New(log *zap.Logger) *Worker {
	return &Worker{
		log:      log,
		handlers: make([]TaskHandler, 0),
	}
}

// AddHandler 注册一个任务处理器。
func (w *Worker) AddHandler(h TaskHandler) {
	w.handlers = append(w.handlers, h)
}

// Run 启动所有 handler goroutine，阻塞直到 ctx 取消或所有 handler 先退出。
// ctx 取消后，Run 会等待 handler 优雅退出（最多 10 秒），超时返回 error。
// 正常退出返回 nil。
func (w *Worker) Run(ctx context.Context) error {
	if len(w.handlers) == 0 {
		w.log.Warn("worker started but no handlers registered")
		<-ctx.Done()
		return nil
	}

	// 启动所有 handler
	for i, h := range w.handlers {
		w.wg.Add(1)
		w.log.Info("starting worker handler", zap.Int("index", i))
		go func(idx int, handler TaskHandler) {
			defer w.wg.Done()
			if err := handler(ctx); err != nil {
				w.log.Error("worker handler exited with error",
					zap.Int("index", idx),
					zap.Error(err),
				)
			} else {
				w.log.Info("worker handler exited cleanly", zap.Int("index", idx))
			}
		}(i, h)
	}

	// 主 goroutine 阻塞等待 ctx.Done()
	<-ctx.Done()
	w.log.Info("worker context canceled, waiting for handlers...")

	// 等待所有 handler 退出，最多 10 秒
	done := make(chan struct{})
	go func() { w.wg.Wait(); close(done) }()

	select {
	case <-done:
		w.log.Info("all worker handlers stopped")
		return nil
	case <-time.After(10 * time.Second):
		w.log.Warn("worker handlers did not stop within timeout, forcing exit")
		return context.DeadlineExceeded
	}
}
