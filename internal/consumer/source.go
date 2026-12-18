package consumer

import (
	"context"
	"time"
)

// MessageSource 抽象消息来源。
// Receive 阻塞直到收到消息或 ctx 取消。
// ctx 取消时返回 ctx.Err()，不是 nil error。
//
// MessageSource 需要 interface：后续 RabbitMQ、Kafka、Redis Stream 都会实现它。
// ChannelSource 是本轮内置的唯一实现。
type MessageSource interface {
	Receive(ctx context.Context) (Message, error)
}

// ChannelSource 基于 buffered channel 的消息源。
// 用于本地开发、单元测试、以及 consumer 子命令的演示模式。
// 后续 RabbitSource / KafkaSource / RedisStreamSource 都会实现 MessageSource。
type ChannelSource struct {
	ch chan Message
}

// NewChannelSource 构造 ChannelSource，buf 为 channel 缓冲大小。
func NewChannelSource(buf int) *ChannelSource {
	return &ChannelSource{
		ch: make(chan Message, buf),
	}
}

// Push 往 channel 推送一条消息。
// 非阻塞：如果 channel 满了会等待 100ms，超时返回 false。
// Push 方法仅用于 demo 和单元测试，后续消息队列实现不会有这个方法。
func (c *ChannelSource) Push(msg Message) bool {
	select {
	case c.ch <- msg:
		return true
	case <-time.After(100 * time.Millisecond):
		return false
	}
}

// Receive 阻塞直到收到消息或 ctx 取消。
func (c *ChannelSource) Receive(ctx context.Context) (Message, error) {
	select {
	case msg, ok := <-c.ch:
		if !ok {
			return Message{}, context.Canceled
		}
		return msg, nil
	case <-ctx.Done():
		return Message{}, ctx.Err()
	}
}
