package consumer

import (
	"context"

	"go.uber.org/zap"
)

// Message 是 Consumer 框架内部传递的消息载体。
type Message struct {
	Body []byte
	Meta map[string]string
}

// MessageHandler 处理单条消息。
// 返回 error 时 Consumer 记录日志后继续下一个 handler 或下一条消息（串行分发不中断）。
type MessageHandler func(ctx context.Context, msg Message) error

// MessagePrinter 是一个示例 MessageHandler，打印消息内容。
// 真实业务 handler 可以参考这个模式访问 DB / Redis / 调用业务模块 Service。
func MessagePrinter(log *zap.Logger, prefix string) MessageHandler {
	return func(_ context.Context, msg Message) error {
		log.Info("message received",
			zap.String("prefix", prefix),
			zap.ByteString("body", msg.Body),
		)
		return nil
	}
}
