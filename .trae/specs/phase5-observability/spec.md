# go-service-kit Phase 5 监控和文档 - 需求规格文档

## Overview
- **Summary**: 在 serve（HTTP）模式下集成 Prometheus metrics endpoint + Swagger 文档 UI + OpenTelemetry tracing。Worker 和 Consumer 模式下仅加 OpenTelemetry tracer（不暴露 metrics endpoint，它们没有 HTTP Server）。
- **Purpose**: 让 go-service-kit 具备生产级可观测性：运维可以 scrape `/metrics`、查 `/docs` API 文档、用 OTLP 导出 traces 到 Jaeger/Tempo。
- **Target Users**: 运维团队、后端团队、接入 API 的前端/移动端团队。

## Goals

### Prometheus
- serve 模式在 `:HTTP_PORT/metrics` 暴露 Prometheus metrics endpoint。
- Gin HTTP 请求自动埋点：`http_requests_total`（计数器，method+path+status）+ `http_request_duration_seconds`（直方图）。
- 系统自定义 metrics：`go_goroutines`、`process_resident_memory_bytes`（通过 promauto 或 promhttp 自动注册）。
- Worker/Consumer 模式**不**新增 Prometheus endpoint（它们没有 HTTP Server），本轮暂不实现 Pushgateway push（这是后续监控基础设施完备后的事）。

### Swagger
- serve 模式在 `:HTTP_PORT/docs` 暴露 Swagger UI，`/docs/doc.json` 暴露 API schema。
- 使用 `swag` 从 Go 注释自动生成 Swagger JSON。
- 在 system 和 user 两个示例模块的 handler 上加 Swagger 注解（`@Summary`、`@Router`、`@Param`、`@Success` 等）。
- 启动链路中自动生成 docs（serve 子命令 RunE 里先跑 `swag init`，然后注册 gin-swagger middleware）。

### OpenTelemetry
- serve 模式用 `otelhttp.NewMiddleware("go-service-kit")` 给 Gin 自动加 tracing middleware，每个 HTTP 请求自动有 span。
- Worker/Consumer 模式手动创建 tracer：`tracer := otel.Tracer("worker")`，TaskHandler / MessageHandler 内部在需要的地方用 `tracer.Start(ctx, "task_echo")` 创建 span。
- TracerProvider 通过配置可选：`enabled: false` 时跳过初始化，完全不影响启动。
- 默认 exporter 用 stdout（开发用），后续 Phase 5.1 支持 OTLP gRPC/HTTP exporter。
- TracerProvider 和 MeterProvider 通过构造函数注入到 Server / Worker / Consumer，不持有全局变量。

### 配置新增
- Config 新增 `Observability` section，包含 `Prometheus.Enabled`、`Swagger.Enabled`、`Tracing.Enabled` 三个开关。默认全部 false，向后兼容。

### 向后兼容
- Phase 1-4 所有验收保持通过。
- 所有监控组件 **Disabled=false 时完全跳过**，不增加启动耗时。

## Non-Goals（严格限定范围）
- **不接真实 Prometheus Server / Grafana**（Prometheus server 是独立运维组件，本项目只负责暴露 `/metrics` endpoint）。
- **不接真实 OTLP Collector / Jaeger / Tempo**（本轮 tracer 默认 stdout 输出，OTLP 对接留到后续）。
- **不做 Worker/Consumer 的 metrics push 到 Pushgateway**（它们没有 HTTP Server，push 需要额外配置 Pushgateway 地址，后续完善监控基础设施时再加）。
- **不做分布式 trace context propagation 跨进程**（trace context 跨 HTTP 服务传递用 W3C TraceContext，本轮只做进程内 trace）。
- **不修改 Phase 1-4 已 pass 的核心代码逻辑**：不重构 serve.go 启动链路的已有步骤（config → logger → db → redis → HTTP → 业务路由 → 关闭），只在 HTTP Server 构造后、业务路由注册前插入监控中间件和额外路由。
- **不扫描所有 modules 自动生成 Swagger**：本轮只给 system + user 两个示例模块加 Swagger 注解。
- **不新增 Worker/Consumer 的 HTTP Server**（架构原则 #2：它们是独立应用模式，不绑定 HTTP）。
- **不引入 Grafana dashboard JSON**（后续监控部署时单独维护）。
- **不做 OpenTelemetry Metrics**（Prometheus 已有 metrics，otel metrics 和 Prometheus 重叠）。

## Background & Context
- Phase 1-4 已交付，build=0, vet=0, test=0, 独立审查全部 PASS。
- HTTP Server 已通过 `Server.New()` 构造，Gin Engine 已通过 `Engine()` 暴露。中间件链已固定（RequestID → Recovery → AccessLog → CORS → 业务）。
- Config 已有 Log/Database/Redis/HTTP/App sections，新增 Observability 不破坏现有。
- 当前无任何监控/文档依赖（go.mod require 里没有 prometheus/swagger/otel 的直接依赖）。

## 约束（硬规则，绝对不能违反）
1. **手动依赖注入**，不使用 Wire/Fx/Dig。
2. **不允许全局单例**（prometheus Registry、TracerProvider 都不能是 `var Global*`）。
3. **不修改 Phase 1-4 已 pass 的核心代码逻辑**（仅增量添加监控路由和中间件）。
4. **Worker/Consumer 不初始化 HTTP Server**（架构原则 #2 特别提示）。
5. **Disabled=false 时完全跳过**，不增加启动耗时。
6. **依赖版本固定**，不使用 `latest`。
7. **保持跨平台编译**（CGO_ENABLED=0, GOOS=linux）。

## 框架设计

### 新增配置
```yaml
observability:
  prometheus:
    enabled: false
  swagger:
    enabled: false
    title: "go-service-kit API"
    description: "Modular Monolith scaffold"
    version: "v0.5.0"
  tracing:
    enabled: false
    service_name: "go-service-kit"
    exporter: "stdout"   # 或 "otlp-grpc" / "otlp-http"（本轮只实现 stdout）
```

### 新增包结构
```
internal/observability/
├── prometheus.go      NewPrometheusRegistry() + MetricsMiddleware() + RegisterRoutes(engine)
├── swagger.go          InitSwagger() + Generate() + Middleware() + RegisterRoutes(engine)
└── tracing.go          NewTracerProvider() + NewTracer() + Shutdown()
```

### Prometheus 集成方式（serve 模式）
```go
// Server.New() 里（或 serve.go 启动链路里）：
if cfg.Observability.Prometheus.Enabled {
    reg := observability.NewPrometheusRegistry()
    engine.Use(observability.MetricsMiddleware(reg))      // 自动埋点 HTTP 请求
    engine.GET("/metrics", observability.RegisterRoutes(reg))
}
```

### Swagger 集成方式（serve 模式）
```go
// serve.go 启动链路里，业务路由注册之后：
if cfg.Observability.Swagger.Enabled {
    observability.InitSwagger(cfg.Observability.Swagger)
    observability.RegisterSwaggerRoutes(engine)   // /docs, /docs/doc.json
}
```

### OpenTelemetry 集成方式
**serve 模式**（自动）：
```go
if cfg.Observability.Tracing.Enabled {
    tp, err := observability.NewTracerProvider(cfg.Observability.Tracing)
    engine.Use(otelhttp.NewMiddleware("go-service-kit"))  // 自动创建 span
    defer tp.Shutdown(ctx)
}
```

**Worker/Consumer 模式**（手动）：
```go
if cfg.Observability.Tracing.Enabled {
    tp, _ := observability.NewTracerProvider(cfg.Observability.Tracing)
    tracer := tp.Tracer("worker")
    // TaskHandler 里手动 start span：
    // spanCtx, span := tracer.Start(ctx, "task_echo")
    // defer span.End()
}
```

### 启动链路修改（serve.go 增量）
现有链路：Config → Logger → DB → Redis → HTTP Server → 业务路由 → Run
Phase 5 增量插入：
```
  → HTTP Server 构造后 → 条件性加 Prometheus middleware + /metrics
                      → 条件性加 otelhttp middleware
  → 业务路由注册后（不影响）→ 条件性加 Swagger /docs
```

**Worker/Consumer 启动链路**（完全独立于 HTTP）：
```
  → Config → Logger → DB(可选) → Redis(可选)
  → 条件性 NewTracerProvider（不初始化 HTTP Server）
  → 注册 handlers（可以给 handler 传 tracer 或让 handler 自己调 otel.Tracer）
  → Run → 关闭
```

### Swagger 注解示例
在 system/info handler 上加：
```go
// GetInfo godoc
// @Summary 获取系统信息
// @Description 返回版本、Go 版本、运行时间、goroutine 数量、DB 状态
// @Tags system
// @Produce json
// @Success 200 {object} response.Response{data=map[string]interface{}}
// @Router /api/v1/system/info [get]
```

Worker/Consumer 不注册 Swagger（它们没有 HTTP 路由）。

## Functional Requirements
- **FR-P5-1**: `go run ./cmd/service serve` 默认 config（全部 disabled）启动行为与 Phase 4 完全一致，不新增路由不新增中间件。
- **FR-P5-2**: Prometheus Enabled=true 时，GET /metrics 返回合法 Prometheus text 格式，包含 http_requests_total 和 http_request_duration_seconds。
- **FR-P5-3**: Prometheus Gin middleware 自动采集每个请求的 method/path/status/latency 标签。
- **FR-P5-4**: Swagger Enabled=true 时，GET /docs 返回 Swagger UI 页面（HTML），GET /docs/doc.json 返回 Swagger JSON schema。
- **FR-P5-5**: OpenTelemetry Enabled=true 时，HTTP Server 自动给每个请求创建 span（从 stdout exporter 可看到）。
- **FR-P5-6**: OpenTelemetry 在 Worker/Consumer 模式可独立初始化 TracerProvider（不依赖 HTTP）。
- **FR-P5-7**: Prometheus / Swagger / Tracing 各自独立开关，互不依赖。
- **FR-P5-8**: 禁用时完全跳过初始化，不增加启动耗时。
- **FR-P5-9**: TracerProvider / Registry 等可关闭组件在程序退出时正确 Shutdown。

## Non-Functional Requirements
- **NFR-P5-1**: 不引入全局单例（prometheus Registry、TracerProvider 通过构造函数注入）。
- **NFR-P5-2**: 不破坏 Phase 1-4 所有已有测试和架构合规性。
- **NFR-P5-3**: 所有新增 error 显式处理（errcheck 通过）。
- **NFR-P5-4**: 依赖版本固定（go.mod 中不出现 `latest`）。
- **NFR-P5-5**: Windows + Linux（CGO_ENABLED=0）交叉编译通过。
- **NFR-P5-6**: 公共类型和方法有清晰 godoc 注释。

## Acceptance Criteria

### AC-P5-1: 向后兼容 Phase 1-4
- **Type**: `rule`
- **Given**: Phase 5 所有代码已实现
- **When**: 执行 `go build ./... && go vet ./... && go test ./...`
- **Then**: 全部 exit=0，Phase 1/2/3/4 所有原有测试仍然 PASS
- **Pass Condition**: 三个命令退出码均为 0
- **Evidence**: 命令输出

### AC-P5-2: 默认 Config（全部 disabled）行为不变
- **Type**: `rule`
- **Given**: configs/config.yaml 全部 disabled（Observability defaults）
- **When**: 执行 `go run ./cmd/service serve`
- **Then**: 与 Phase 4 serve 完全相同，不新增路由，不新增日志噪音
- **Pass Condition**: 启动日志中没有 Prometheus/Swagger/Tracing 初始化日志
- **Evidence**: 控制台日志

### AC-P5-3: Prometheus /metrics endpoint
- **Type**: `rule`
- **Given**: Prometheus.Enabled=true, Swagger=false, Tracing=false
- **When**: serve 启动后 GET /metrics
- **Then**: 返回 200，text/plain，包含 http_requests_total 和 http_request_duration_seconds
- **Pass Condition**: 响应中包含 prometheus metric 格式行
- **Evidence**: curl 输出

### AC-P5-4: Prometheus 自动埋点
- **Type**: `rule`
- **Given**: Prometheus.Enabled=true
- **When**: serve 启动后先 GET /health，再 GET /metrics
- **Then**: /metrics 里 http_requests_total 对 method=GET, path=/health 有计数
- **Pass Condition**: metric 里有 method="GET", path="/health" 的计数
- **Evidence**: curl 输出

### AC-P5-5: Swagger /docs endpoint
- **Type**: `rule`
- **Given**: Swagger.Enabled=true
- **When**: serve 启动后 GET /docs 和 GET /docs/doc.json
- **Then**: /docs 返回 Swagger UI HTML（200），/docs/doc.json 返回合法 Swagger JSON
- **Pass Condition**: /docs 包含 HTML 内容，/docs/doc.json 包含 "swagger": "2.0"
- **Evidence**: curl 输出

### AC-P5-6: OpenTelemetry 自动 trace（serve 模式）
- **Type**: `rule`
- **Given**: Tracing.Enabled=true, exporter=stdout
- **When**: serve 启动后 GET /health
- **Then**: 控制台输出 trace 日志（stdout exporter 格式）
- **Pass Condition**: stdout 里有 otel trace 格式内容
- **Evidence**: 控制台日志

### AC-P5-7: OpenTelemetry Worker/Consumer 可用
- **Type**: `rule`
- **Given**: Tracing.Enabled=true, exporter=stdout
- **When**: 执行 `go run ./cmd/service worker` 或 `consumer`
- **Then**: TracerProvider 初始化成功，stdout 有 trace 相关输出
- **Pass Condition**: 启动日志里有 tracing enabled，worker/consumer 不 panic
- **Evidence**: 控制台日志

### AC-P5-8: 三组件独立开关
- **Type**: `rule`
- **Given**: Observability 三开关任意组合（如 Prometheus=true, Swagger=false, Tracing=true）
- **When**: serve 启动
- **Then**: 只初始化 enabled 的组件，disabled 的不初始化
- **Pass Condition**: 启动日志与 enabled 配置对应
- **Evidence**: 控制台日志

### AC-P5-9: 跨平台编译
- **Type**: `rule`
- **Given**: Windows 环境
- **When**: 本机 `go build ./...` 和 `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o _linux ./cmd/service`
- **Then**: 两次均 exit=0
- **Pass Condition**: 两次退出码均为 0
- **Evidence**: 命令输出

### AC-P5-10: Observability 无全局单例
- **Type**: `rule`
- **Given**: Prometheus/Swagger/Tracing 已实现
- **When**: grep `internal/observability/**/*.go`
- **Then**: 无 `var Global` / 无全局 Registry / 无全局 TracerProvider
- **Pass Condition**: grep 0 匹配
- **Evidence**: grep 输出

### AC-P5-11: 架构合规性（不修改核心逻辑）
- **Type**: `rubric`
- **Dimension**: 是否增量添加监控组件而不重构 Phase 1-4 核心代码
- **Scale**: 1-5
- **Anchors**: 1 = 重构 serve.go 大段代码 / 引入全局单例；3 = 部分修改核心初始化逻辑；5 = 纯增量：新增 internal/observability 包 + 新增配置 + serve.go 插入条件注册
- **Pass Threshold**: >= 4
- **Evidence**: 代码审查（serve.go diff、internal/http/server.go diff、新包结构）

### AC-P5-12: 单元测试覆盖
- **Type**: `rubric`
- **Dimension**: Prometheus/Swagger/Tracing 各核心路径测试
- **Scale**: 1-5
- **Anchors**: 1 = 无测试；3 = 只有 smoke test；5 = Prometheus middleware 埋点验证 + /metrics endpoint + Swagger /docs endpoint + Tracing shudown + disabled skip 全部覆盖
- **Pass Threshold**: >= 4
- **Evidence**: go test -cover 输出 + 具体测试清单

### AC-P5-13: 手动 DI + 不过度抽象
- **Type**: `rubric`
- **Dimension**: Prometheus/Swagger/Tracing 包是否符合手动 DI + 不过度抽象原则
- **Scale**: 1-5
- **Anchors**: 1 = 每层都是 interface；3 = 部分不必要的 interface；5 = 每个子包有明确单一职责、通过构造函数注入、不抽象过度
- **Pass Threshold**: >= 4
- **Evidence**: 代码审查
