package consumer

import (
	"context"
	"sync"
	"time"

	"go.uber.org/zap"
)

// Consumer 是消息消费框架。
// 它从 MessageSource 持续接收消息，串行分发给所有注册的 MessageHandler。
// Consumer 不持有全局单例，通过构造函数注入 Logger。
type Consumer struct {
	source   MessageSource
	handlers []MessageHandler
	wg       sync.WaitGroup
	log      *zap.Logger
}

// New 构造 Consumer，注入 zap.Logger。
func New(log *zap.Logger) *Consumer {
	return &Consumer{
		log:      log,
		handlers: make([]MessageHandler, 0),
	}
}

// SetSource 设置消息源。必须在 Run 之前调用。
func (c *Consumer) SetSource(s MessageSource) {
	c.source = s
}

// AddHandler 注册一个消息处理器。
func (c *Consumer) AddHandler(h MessageHandler) {
	c.handlers = append(c.handlers, h)
}

// Run 启动 Consumer，阻塞直到 ctx 取消或 source.Receive 返回 ctx.Err()。
// 每条消息会依次分发给所有已注册的 handler（串行分发）。
// 关闭时等待 receive loop 优雅退出（最多 5 秒）。
func (c *Consumer) Run(ctx context.Context) error {
	if c.source == nil {
		c.log.Warn("consumer started but no MessageSource set")
		<-ctx.Done()
		return nil
	}
	if len(c.handlers) == 0 {
		c.log.Warn("consumer started but no handlers registered")
	}

	c.log.Info("consumer started",
		zap.Int("handlers", len(c.handlers)),
	)

	// receiveLoop goroutine：从 source 持续取消息，串行分发给 handler
	receiveLoopDone := make(chan struct{})
	c.wg.Add(1)
	go func() {
		defer c.wg.Done()
		defer close(receiveLoopDone)

		for {
			msg, err := c.source.Receive(ctx)
			if err != nil {
				// ctx 取消或 source 错误
				if ctx.Err() != nil {
					c.log.Info("consumer receive stopped: context canceled")
					return
				}
				c.log.Error("consumer receive error", zap.Error(err))
				continue
			}

			// 串行分发给所有 handler（不中断：某个 handler 出错继续下一个）
			for i, h := range c.handlers {
				if err := h(ctx, msg); err != nil {
					c.log.Error("consumer handler error",
						zap.Int("handler_index", i),
						zap.Error(err),
					)
				}
			}
		}
	}()

	// 主 goroutine 阻塞等待 ctx.Done()
	<-ctx.Done()
	c.log.Info("consumer context canceled, waiting for receive loop...")

	// 等待 receive loop 优雅退出（最多 5 秒）
	select {
	case <-receiveLoopDone:
		c.wg.Wait() // 正常路径：receive loop 已退出，wg.Done 已调用
	case <-time.After(5 * time.Second):
		c.log.Warn("consumer receive loop did not stop within timeout, forcing exit")
		return context.DeadlineExceeded
	}

	c.log.Info("consumer stopped")
	return nil
}
