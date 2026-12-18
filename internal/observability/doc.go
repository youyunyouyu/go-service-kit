// Package observability 提供可观测性三组件（Prometheus / Swagger / OpenTelemetry）的集成。
//
// 设计要点：
//   - 每个子包（prometheus / tracing / swagger）有明确单一职责。
//   - 通过构造函数注入，不持有全局单例（prometheus.Registry、TracerProvider 等都是函数返回值）。
//   - Disabled=false 时调用方完全不 import 本包，编译期零依赖。
//   - 只在 serve 模式注册 Gin 中间件和额外路由；Worker/Consumer 只初始化 Tracing。
//
// Worker/Consumer 不初始化 HTTP Server，因此不暴露 Prometheus endpoint 和 Swagger UI。
// 如需 Worker/Consumer 的 metrics，后续 Phase 5.1 可接 Pushgateway。
package observability
