# go-service-kit Phase 5 监控和文档 - 实施计划

## 任务概览

| # | Task | 优先级 | 依赖 | 对应 AC |
|---|------|--------|------|---------|
| 1 | Config 新增 Observability section（向后兼容，全部默认 false） | high | — | AC-P5-1, AC-P5-2 |
| 2 | internal/observability/prometheus.go + 测试 | high | Task 1 | AC-P5-3, AC-P5-4, AC-P5-10 |
| 3 | internal/observability/tracing.go + 测试 | high | Task 1 | AC-P5-6, AC-P5-7, AC-P5-10 |
| 4 | internal/observability/swagger.go + system/user 注解 | medium | Task 1 | AC-P5-5, AC-P5-10 |
| 5 | serve.go 增量集成 Prometheus + Swagger + Tracing | high | Task 2-4 | AC-P5-3~8, AC-P5-11 |
| 6 | worker.go / consumer.go 增量集成 Tracing | medium | Task 3 | AC-P5-7 |
| 7 | 全量验证（build+vet+test+CLI+curl+grep） | high | Task 1-6 | AC-P5-1, AC-P5-2, AC-P5-9, AC-P5-10, AC-P5-11, AC-P5-12, AC-P5-13 |

Task 2/3/4 依赖 Task 1（Config），Task 5/6 依赖 Task 2-4，Task 7 依赖全部。

---

## Task 1: Config 新增 Observability section

### 目标
在 `internal/config/config.go` 的 Config struct 中新增 `Observability ObservabilityConfig`，包含三个子 section：Prometheus / Swagger / Tracing。全部默认 false，向后兼容。

### 实现清单
1. config.go 新增 struct：
   ```go
   type ObservabilityConfig struct {
       Prometheus PrometheusConfig `mapstructure:"prometheus"`
       Swagger    SwaggerConfig    `mapstructure:"swagger"`
       Tracing    TracingConfig    `mapstructure:"tracing"`
   }
   type PrometheusConfig struct { Enabled bool `mapstructure:"enabled"` }
   type SwaggerConfig struct { Enabled bool `mapstructure:"enabled"`; Title string `mapstructure:"title"`; Description string `mapstructure:"description"`; Version string `mapstructure:"version"` }
   type TracingConfig struct { Enabled bool `mapstructure:"enabled"`; ServiceName string `mapstructure:"service_name"`; Exporter string `mapstructure:"exporter"` }
   ```
2. Config struct 新增 `Observability ObservabilityConfig` 字段。
3. config.yaml 新增 observability section（全部 false）。
4. config_test.go 新增 Observability 默认值测试 + 加载测试。

### Test Requirements
- **TR-C1** (rule): `go test ./internal/config/...` exit=0
- **TR-C2** (rule): Observability 默认值全部 false

---

## Task 2: Prometheus 集成

### 目标
创建 `internal/observability/prometheus.go`，提供 Registry 构造 + Gin middleware + /metrics endpoint 注册。

### 实现清单
1. 创建 `internal/observability/prometheus.go`：
   - `NewPrometheusRegistry() *prometheus.Registry` — 独立 registry（不使用默认全局）
   - `MetricsMiddleware(reg *prometheus.Registry) gin.HandlerFunc` — 自动埋点 method+path+status+latency
   - `RegisterMetricsRoutes(engine *gin.Engine, reg *prometheus.Registry)` — 注册 GET /metrics
   - 自定义 metrics：http_requests_total（CounterVec）+ http_request_duration_seconds（HistogramVec）
2. `go get github.com/prometheus/client_golang/prometheus`（固定版本）
3. 创建 `internal/observability/prometheus_test.go`：
   - TestMetricsMiddleware_Collects：注册 mock handler 走 middleware，registry.Collect 验证有计数
   - TestRegisterMetricsRoutes：engine 注册 /metrics，httptest 验证返回 text/plain

### Test Requirements
- **TR-P1** (rule): `go test ./internal/observability/...` exit=0
- **TR-P2** (rule): `go vet ./internal/observability/...` exit=0
- **TR-P3** (rule): grep observability 无全局单例

---

## Task 3: OpenTelemetry Tracing 集成

### 目标
创建 `internal/observability/tracing.go`，提供 TracerProvider 构造 + Shutdown。

### 实现清单
1. 创建 `internal/observability/tracing.go`：
   - `NewTracerProvider(cfg TracingConfig) (*trace.TracerProvider, error)` — stdout exporter（本轮只实现 stdout）
   - `Tracer(provider *trace.TracerProvider, name string) trace.Tracer` — 简化获取 tracer
   - `Shutdown(ctx context.Context, provider *trace.TracerProvider) error` — 阻塞 flush
2. `go get go.opentelemetry.io/otel` + `go.opentelemetry.io/otel/sdk` + `go.opentelemetry.io/otel/exporters/stdout/stdouttrace` + `go.opentelemetry.io/contrib/instrumentation/github.com/gin-gonic/gin/otelgin`
3. 创建 `internal/observability/tracing_test.go`：
   - TestNewTracerProvider_Stdout：构造成功
   - TestNewTracerProvider_Shutdown：Shutdown 不 panic

### Test Requirements
- **TR-T1** (rule): `go test ./internal/observability/...` exit=0
- **TR-T2** (rule): TracerProvider shutdown 不 panic
- **TR-T3** (rule): grep observability 无全局单例

---

## Task 4: Swagger 集成

### 目标
创建 `internal/observability/swagger.go`，提供 Swagger 初始化 + Gin middleware + 路由注册。

### 实现清单
1. 创建 `internal/observability/swagger.go`：
   - `InitSwagger(cfg SwaggerConfig)` — 设置 gin-swagger 配置
   - `RegisterSwaggerRoutes(engine *gin.Engine)` — 注册 /docs + /docs/doc.json
2. `go get github.com/swaggo/gin-swagger` + `github.com/swaggo/files` + `github.com/swaggo/swag`（CLI）
3. system 和 user handler 加 Swagger 注解：
   - system/handler/handler.go: GetInfo
   - user/handler/handler.go: Create/Get/List/Update/Delete
4. 在 cmd/service/main.go 同目录执行 `swag init --generalInfo main.go --output docs` 生成 docs/ 目录（包含 docs.go + swagger.json + swagger.yaml）。
   - 注意：必须从项目根执行，swag 需要能扫描到所有 handler 文件

### Test Requirements
- **TR-S1** (rule): Swagger 注解通过 `swag init` 成功生成 docs，exit=0
- **TR-S2** (rule): /docs 返回 200 + HTML
- **TR-S3** (rule): /docs/doc.json 包含 "swagger": "2.0"

---

## Task 5: serve.go 增量集成

### 目标
在 `internal/command/serve.go` 中条件性注册 Prometheus middleware + Tracing middleware + Swagger routes。**纯增量，不重构现有代码**。

### 实现清单
1. serve.go 在 HTTP Server 构造后、业务路由注册前：
   ```go
   if cfg.Observability.Prometheus.Enabled {
       reg := observability.NewPrometheusRegistry()
       s.Engine().Use(observability.MetricsMiddleware(reg))
       observability.RegisterMetricsRoutes(s.Engine(), reg)
   }
   if cfg.Observability.Tracing.Enabled {
       tp, err := observability.NewTracerProvider(cfg.Observability.Tracing)
       if err == nil {
           s.Engine().Use(otelgin.Middleware(cfg.Observability.Tracing.ServiceName))
           defer observability.Shutdown(ctx, tp)
       }
   }
   ```
2. 业务路由注册之后：
   ```go
   if cfg.Observability.Swagger.Enabled {
       observability.InitSwagger(cfg.Observability.Swagger)
       observability.RegisterSwaggerRoutes(s.Engine())
   }
   ```
3. import 新增 observability 包 + otelgin + prometheus 相关。

### Test Requirements
- **TR-Srv1** (rule): 默认 config（全部 disabled）serve 启动行为不变
- **TR-Srv2** (rule): Prometheus=true 时 /metrics 可用
- **TR-Srv3** (rule): Swagger=true 时 /docs 可用
- **TR-Srv4** (rule): Tracing=true 时 stdout 有 trace 输出

---

## Task 6: Worker/Consumer Tracing 集成

### 目标
worker.go 和 consumer.go 各自在 Tracing.Enabled=true 时初始化 TracerProvider。

### 实现清单
1. worker.go：
   ```go
   var tracer trace.Tracer // 如果 tracing enabled
   // 在 TaskHandler 里手动创建 span：
   // spanCtx, span := tracer.Start(ctx, "task_echo")
   // defer span.End()
   ```
2. consumer.go 同理。
3. 注意：Worker/Consumer 不需要 Prometheus / Swagger（它们没有 HTTP Server）。

### Test Requirements
- **TR-WCT1** (rule): Tracing=true 时 worker/consumer 启动不 panic
- **TR-WCT2** (rule): Tracing=false 时完全跳过

---

## Task 7: 全量验证

### 检查清单（执行顺序）
1. `go build ./...` → exit=0
2. `go vet ./...` → exit=0
3. `go test ./... -count=1 -v` → 全量 PASS
4. 默认 config 启动 serve → 行为不变
5. 修改 config Prometheus=true serve → curl /metrics → 有 metric
6. 修改 config Swagger=true serve → curl /docs → 200 HTML
7. 修改 config Tracing=true serve → GET /health → stdout 有 trace
8. grep observability 无全局单例
9. 修改 config Tracing=true worker → 启动不 panic
10. 交叉编译 Linux amd64 → exit=0

### Test Requirements
- **TR-All1** (rule): 以上所有检查通过
- **TR-All2** (rubric): 架构合规性（纯增量 + 手动 DI + 无全局单例）

### 完成证据
- 所有命令输出
- curl 输出
- grep 结果
