// Package consumer 提供消息消费框架。
//
// 设计要点（与架构原则对齐）：
//   - Consumer 是具体 struct，不抽象成 interface（原则 #12 不过度抽象）。
//   - MessageHandler 是 func 类型。
//   - MessageSource 是唯一需要 interface 的类型（后续 RabbitMQ / Kafka / Redis Stream 多实现）。
//   - ChannelSource 是内置的纯 Go 实现（用于本地开发、单元测试、demo）。
//   - 通过构造函数注入 Logger，不持有全局单例。
//   - Consumer 不依赖 Gin，不 import *gin.Context。
package consumer
