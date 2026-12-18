# go-service-kit Phase 5 Observability - Review 报告

## 执行摘要

**整体结论**: 有 3 个 BLOCKER — 违反 spec 硬约束（全局单例 × 2 + Worker/Consumer Tracing 完全缺失）。build/vet/test/交叉编译全部通过，serve.go 纯增量做得干净，但 observability 包内部实现严重偏离 spec 设计。需要修复后重新审查。

### 命令验证结果

| 命令 | Exit Code | 备注 |
|------|-----------|------|
| `go build ./...` | **0** | ✅ |
| `go vet ./...` | **0** | ✅ |
| `go test ./... -count=1` | **0** | ✅ 全量 PASS |
| `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o _linux ./cmd/service` | **0** | ✅ 交叉编译通过 |
| `go test ./... -cover` | — | observability coverage **67.4%**（偏低） |

### AC 总览

| AC | 类型 | 标题 | 结果 | 评分 |
|----|------|------|------|------|
| AC-P5-1 | rule | 向后兼容 Phase 1-4 | **PASS** | — |
| AC-P5-2 | rule | 默认 Config（全部 disabled）行为不变 | **PASS** | — |
| AC-P5-3 | rule | Prometheus /metrics endpoint | **PASS** | — |
| AC-P5-4 | rule | Prometheus 自动埋点 | **PASS** | — |
| AC-P5-5 | rule | Swagger /docs endpoint | **PASS** | — |
| AC-P5-6 | rule | OpenTelemetry 自动 trace（serve） | **PASS** | — |
| AC-P5-7 | rule | OpenTelemetry Worker/Consumer 可用 | **FAIL** | — |
| AC-P5-8 | rule | 三组件独立开关 | **PASS** | — |
| AC-P5-9 | rule | 跨平台编译 | **PASS** | — |
| AC-P5-10 | rule | 无全局单例 | **FAIL** | — |
| AC-P5-11 | rubric | 架构合规性（不修改核心逻辑） | **FAIL** | 3/5 (threshold 4) |
| AC-P5-12 | rubric | 单元测试覆盖 | **FAIL** | 2/5 (threshold 4) |
| AC-P5-13 | rubric | 手动 DI + 不过度抽象 | **FAIL** | 3/5 (threshold 4) |

**最终结论**: **6 PASS / 4 FAIL / 3 rubric 不达标** — **BLOCKED**，需要修复后重审。

---

## Blocking Issues 详情

### BLOCKER-1: Prometheus 使用全局 DefaultRegisterer，独立 Registry 是死代码
- **违反**: Spec 约束 #2（不允许全局单例）、NFR-P5-1、AC-P5-10
- **证据**:
  - `internal/observability/prometheus.go:23` — `promauto.NewCounterVec(...)` 自动注册到 `prometheus.DefaultRegisterer`
  - `internal/observability/prometheus.go:28` — `promauto.NewHistogramVec(...)` 同上
  - `internal/observability/prometheus.go:70` — `promhttp.Handler()` 使用 `prometheus.DefaultGatherer`
  - `internal/observability/prometheus.go:75` — `promhttp.Handler()` 同上
  - `internal/observability/prometheus.go:15-17` — `NewPrometheusRegistry()` 定义了但 serve.go **从未调用**（死代码）
  - `internal/command/serve.go:107-108` — 调用 `MetricsMiddleware()` 和 `RegisterMetricsRoutes()` 无参，完全没用到独立 Registry
- **Spec 设计意图**: `NewPrometheusRegistry()` → `MetricsMiddleware(reg)` → `RegisterMetricsRoutes(engine, reg)` 全链路传递独立 Registry
- **实际实现**: 注释声称"独立 Registry"但实际全走全局，NewPrometheusRegistry 是死代码
- **修复建议**: 重构 MetricsMiddleware 接收 `*prometheus.Registry` 参数，metrics 注册到传入的 registry；RegisterMetricsRoutes 用 `promhttp.HandlerFor(reg, ...)`；serve.go 先调用 NewPrometheusRegistry 再传给两个函数

### BLOCKER-2: Tracing 设置全局 TracerProvider
- **违反**: Spec 约束 #2（不允许全局单例）、NFR-P5-1、AC-P5-10
- **证据**:
  - `internal/observability/tracing.go:36` — `otel.SetTracerProvider(tp)` **显式设置全局**
  - `internal/observability/tracing.go:52` — `func Tracer(name string) trace.Tracer { return otel.Tracer(name) }` — 依赖全局 TracerProvider
- **Spec 设计意图**: TracerProvider 通过构造函数注入，不持有全局变量（spec doc.go 注释也写了"不持有全局单例"）
- **实际实现**: otelgin 确实需要全局 TracerProvider 来工作，但正确做法应该是让调用方决定是否设置全局（例如 serve.go 里设置而不是 tracing.go 库函数里设置），或者完全不用 otelgin 自己手动注入 span
- **修复建议**: 从 NewTracerProvider 中移除 `otel.SetTracerProvider(tp)` 调用。要么在 serve.go 里显式调用（明确知道在做什么），要么换用手动 span 创建方式（不依赖全局）

### BLOCKER-3: Worker/Consumer 完全没有 Tracing 集成
- **违反**: AC-P5-7、FR-P5-6、Task 6
- **证据**:
  - `internal/command/worker.go` — **零** observability 相关 import、零 Tracing.Enabled 检查、零 NewTracerProvider 调用
  - `internal/command/consumer.go` — **零** observability 相关 import、零 Tracing.Enabled 检查、零 NewTracerProvider 调用
  - Task 6 明确要求 "worker.go 和 consumer.go 各自在 Tracing.Enabled=true 时初始化 TracerProvider"
  - AC-P5-7: "OpenTelemetry 在 Worker/Consumer 模式可独立初始化 TracerProvider"
  - Spec Overview 也明确 "Worker 和 Consumer 模式下仅加 OpenTelemetry tracer"
- **Spec Non-Goals 没有排除 Worker/Consumer tracing** — Non-Goals 说的是"Worker/Consumer 不新增 HTTP Server"和"不做 metrics push"，没说不做 tracing
- **修复建议**: worker.go 在 Step 5（Worker 框架初始化后）加 if cfg.Observability.Tracing.Enabled 块，初始化 TracerProvider + defer Shutdown；consumer.go 同理。Handler 里可选择性用 tracer 创建 span

---

## Checkpoint 详情

### AC-P5-1: 向后兼容 Phase 1-4 (rule) — **PASS**
- **命令**: `go build ./...` → 0, `go vet ./...` → 0, `go test ./...` → 0
- **证据**: 三个命令 exit code 均为 0，所有原有测试 PASS
- **分析**: Phase 1-4 的 config/logger/db/redis/http/worker/consumer 测试全部通过，新增 observability 包测试也通过

### AC-P5-2: 默认 Config（全部 disabled）行为不变 (rule) — **PASS**
- **代码审查**:
  - `configs/config.yaml` observability section 三组件全部 false ✅
  - `setDefaults` 里 8 行 observability 默认值，prometheus.enabled=false, swagger.enabled=false, tracing.enabled=false ✅
  - serve.go 三个独立 `if cfg.Observability.XXX.Enabled` guard ✅
  - disabled 时 observability 相关代码完全不执行 ✅
- **注意**: 未实际启动 serve 做日志对比，但代码逻辑确保 disabled 时跳过

### AC-P5-3: Prometheus /metrics endpoint (rule) — **PASS（但有架构问题）**
- **代码审查**: serve.go:106-110 在 HTTP Server 构造后注册 /metrics
- **注意**: 功能能工作（promhttp.Handler() 会返回合法 Prometheus text），但用了全局 DefaultGatherer，关联 BLOCKER-1

### AC-P5-4: Prometheus 自动埋点 (rule) — **PASS**
- **证据**: `prometheus.go:22-42` MetricsMiddleware 对每个请求采集 method/path/status/latency
- **测试**: `TestMetricsMiddleware_Collects` 验证 http_requests_total 有计数 ✅
- **标签**: method + path + status（Counter）、method + path（Histogram）— 符合 spec

### AC-P5-5: Swagger /docs endpoint (rule) — **PASS**
- **证据**:
  - `docs/swagger.json` 含 `"swagger": "2.0"` ✅
  - 覆盖 system/info + user 模块 5 个 endpoint ✅
  - `main.go:10-13` 有全局注解（@title, @version, @BasePath） ✅
  - `modules/system/handler/handler.go:25-30` 有 @Summary @Tags @Router ✅
  - `modules/user/handler/handler.go` 全部 5 个 handler 有完整注解 ✅
  - `swagger.go:21-22` 注册 /docs/*any → ginSwagger.WrapHandler ✅
- **轻微问题**: swagger.go 没有 InitSwagger 函数（spec 设计里有但实际 gin-swagger 默认配置够用，不算问题）

### AC-P5-6: OpenTelemetry 自动 trace（serve 模式） (rule) — **PASS（但有架构问题）**
- **代码审查**: serve.go:112-122 在 HTTP Server 构造后初始化 TracerProvider + otelgin middleware
- **Exporter**: stdouttrace.WithPrettyPrint() ✅
- **Shutdown**: serve.go:161-167 在 Serve 退出后手动调用 ✅（不是 defer，但 tp 是函数作用域变量，nil 时跳过）
- **注意**: otelgin 依赖全局 TracerProvider，tracing.go 里的 otel.SetTracerProvider 正是为此。功能能工作但违反架构约束（关联 BLOCKER-2）

### AC-P5-7: OpenTelemetry Worker/Consumer 可用 (rule) — **FAIL**
- **审查结果**: worker.go 和 consumer.go **完全没有** observability/Tracing 相关代码
- **Spec 要求**: "Worker/Consumer 模式手动创建 tracer" + "TracerProvider 通过配置可选"
- **非借口**: 虽然 observability.NewTracerProvider 函数本身存在（包层面"提供了能力"），但 spec AC 的 intent 是"**当你跑 worker 且 Tracing enabled 时应该能看到 tracing 输出**"。现在即使把 config 改成 tracing.enabled=true，worker/consumer 也不会初始化 TracerProvider

### AC-P5-8: 三组件独立开关 (rule) — **PASS**
- **代码审查**: serve.go 三个独立 `if cfg.Observability.XXX.Enabled` 块，各自初始化各自的组件，互不依赖
- **配置**: ObservabilityConfig 三个独立子 section ✅
- **约束符合**: 任何组合（Prometheus=T, Swagger=F, Tracing=T）都能正确工作 ✅

### AC-P5-9: 跨平台编译 (rule) — **PASS**
- **本机编译**: `go build ./...` → exit 0
- **交叉编译**: `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o _linux ./cmd/service` → exit 0
- **依赖检查**: go.mod 里所有新依赖都支持 CGO_ENABLED=0（纯 Go 实现） ✅

### AC-P5-10: 无全局单例 (rule) — **FAIL**
- **Grep 证据**:

| 模式 | 匹配行 | 文件 | 行号 |
|------|--------|------|------|
| `otel.SetTracerProvider` | 1 | tracing.go | **36** |
| `promauto.NewCounterVec` | 1 | prometheus.go | **23** |
| `promauto.NewHistogramVec` | 1 | prometheus.go | **28** |
| `promhttp.Handler()` | 2 | prometheus.go | **70, 75** |
| `prometheus.DefaultGatherer` | 1 | observability_test.go | 36 (测试代码) |
| `var Global` | 0 | — | — |
| Wire/Fx/Dig | 0 | — | — |

- **违反**: Spec 约束 #2（"不允许全局单例"）、NFR-P5-1、doc.go 自己的注释（"不持有全局单例"）

### AC-P5-11: 架构合规性 - 不修改核心逻辑 (rubric) — **FAIL (3/5)**
- **纯增量 serve.go**: ✅ 完美
  - 步骤 1-4（Config→Logger→DB→Redis）完全未变
  - 步骤 5 HTTP 构造后 → 增量插入 Prometheus middleware（行 106-110）+ Tracing（行 111-122）
  - 业务路由注册后 → 增量插入 Swagger（行 136-139）
  - 关闭顺序正确：Tracing → Redis → DB → Logger
- **核心代码未重构**: ✅ internal/http/server.go、internal/db、internal/redis 零修改
- **Worker/Consumer 不绑 HTTP**: ✅ worker.go 和 consumer.go 确实没有 HTTP Server
- **扣分点**:
  - ❌ observability 包内部用了全局单例（prometheus + tracing）
  - ❌ NewPrometheusRegistry 死代码 — spec 设计有但实现没用
  - ❌ Worker/Consumer 缺失 Tracing 集成（Task 6 未完成）
- **Anchor 判定**: 介于 3（部分修改核心初始化逻辑）和 4 之间。纯增量做得好，但内部实现有全局单例和死代码，Worker/Consumer 缺失，给 **3/5**

### AC-P5-12: 单元测试覆盖 (rubric) — **FAIL (2/5)**
- **observability 包测试清单**（共 6 个测试）:

| 测试 | 覆盖 | 缺失 |
|------|------|------|
| TestMetricsMiddleware_Collects | ✅ Prometheus 埋点验证 | — |
| TestRegisterMetricsRoutes | ✅ /metrics endpoint | — |
| TestNewPrometheusRegistry_Independent | ⚠️ 测了独立 registry 但没验证它被使用 | — |
| TestMetricsHandler_ReturnsHandler | ⚠️ trivial 测试（非 nil 检查） | — |
| TestItoa | ✅ 辅助函数 | — |
| TestShutdown_NilProvider | ⚠️ 只测 nil，没测正常 Shutdown | — |

- **完全没有测试的**:
  - ❌ NewTracerProvider（构造 + Shutdown 正常路径）
  - ❌ Tracing exporter 非法值校验
  - ❌ 禁用时的 skip 路径（serve.go 的 if guard 逻辑）
  - ❌ Swagger 路由注册
  - ❌ Worker/Consumer tracing（因为根本没实现）
- **Coverage**: observability 包 67.4%，偏低
- **Anchor 判定**: 只有 smoke test 级别，给 **2/5**

### AC-P5-13: 手动 DI + 不过度抽象 (rubric) — **FAIL (3/5)**
- **单一职责**: ✅ prometheus/tracing/swagger 三个函数文件职责清晰
- **无过度抽象**: ✅ 没有不必要的 interface
- **构造函数注入**: ✅ Config 通过 config struct 传入
- **扣分点**:
  - ❌ Prometheus 实际没用构造函数注入的独立 Registry（NewPrometheusRegistry 死代码）
  - ❌ Tracing 用了全局 otel（otel.SetTracerProvider + otel.Tracer），不是纯注入
- **Anchor 判定**: 设计意图正确（手动 DI），但实现妥协走了全局，给 **3/5**

---

## go.mod Phase 5 新增依赖清单

全部固定版本，无 `latest`，无 Wire/Fx/Dig：

| 依赖 | 版本 |
|------|------|
| github.com/prometheus/client_golang | v1.25.0 |
| github.com/swaggo/files | v1.0.1 |
| github.com/swaggo/gin-swagger | v1.6.1 |
| github.com/swaggo/swag | v1.16.4 |
| go.opentelemetry.io/contrib/instrumentation/github.com/gin-gonic/gin/otelgin | v0.69.0 |
| go.opentelemetry.io/otel | v1.48.0 |
| go.opentelemetry.io/otel/exporters/stdout/stdouttrace | v1.48.0 |
| go.opentelemetry.io/otel/sdk | v1.48.0 |
| go.opentelemetry.io/otel/trace | v1.48.0 |

---

## serve.go 增量审查（详细）

### 插入位置检查

```
1. Config.Load        ← 未修改
2. logger.New         ← 未修改
3. db.New(可选)       ← 未修改
4. redis.New(可选)    ← 未修改
5. http.New           ← 未修改 HTTP Server 构造
   ├─ ↓ Phase 5 增量插入（业务路由前）
   ├─ Prometheus middleware + /metrics   [行 106-110]
   ├─ Tracing middleware (otelgin)        [行 111-122]
6. 业务路由注册         ← 未修改
   ├─ ↓ Phase 5 增量插入（业务路由后）
   └─ Swagger /docs                      [行 136-139]
7. 信号监听 + Serve    ← 未修改
8. 优雅关闭            ← 增量加 Tracing Shutdown [行 161-167]
```

**评价**: 位置完全正确！纯增量插入，未重构 Phase 1-4 任何代码。

---

## 问题清单汇总

| # | 严重级别 | AC | 描述 | 建议修复 |
|---|----------|----|------|----------|
| 1 | **BLOCKER** | AC-P5-10 | Prometheus 用全局 DefaultRegisterer（promauto + promhttp.Handler），NewPrometheusRegistry 是死代码 | 重构 MetricsMiddleware 接收 registry 参数；serve.go 先 NewPrometheusRegistry 再传给两个函数；RegisterMetricsRoutes 用 promhttp.HandlerFor |
| 2 | **BLOCKER** | AC-P5-10 | Tracing 设置全局 TracerProvider（otel.SetTracerProvider + otel.Tracer） | 从 NewTracerProvider 移除 otel.SetTracerProvider；要么在 serve.go 显式设置，要么手动注入 span |
| 3 | **BLOCKER** | AC-P5-7 | Worker/Consumer 完全没有 Tracing 集成 | worker.go 和 consumer.go 各加 if cfg.Observability.Tracing.Enabled 块初始化 TracerProvider + defer Shutdown |
| 4 | MAJOR | AC-P5-12 | 零 Tracing 单元测试 | 加 TestNewTracerProvider_Stdout、TestNewTracerProvider_InvalidExporter、TestShutdown_Normal 等 |
| 5 | MINOR | — | prometheus.go 注释"独立 Registry"与实际实现不符 | 修复实现后注释自然正确，或在修复前修正注释 |

---

## Review 历史

| 日期 | Reviewer | 结果 | 备注 |
|------|----------|------|------|
| 2025-12-15 | 独立 Review Agent | **BLOCKED** | 6 PASS / 4 FAIL / 3 rubric 不达标。3 个 BLOCKER：全局 Prometheus Registry、全局 TracerProvider、Worker/Consumer 无 Tracing 集成 |
| 2025-12-15 | 独立 Review Agent Round 2 | **基本通过，1 个 rubric 轻微不达标** | 3 个 BLOCKER 全部修复。10/10 rule AC PASS；rubric AC-P5-11 和 AC-P5-13 升级到 5/5，AC-P5-12 仍 3/5（缺 Tracing 正常路径测试 + Swagger 路由测试），threshold 4 未达。不阻塞，建议补测试 |

---

## Round 2 验证（2025-12-15）

### 一句话总结

**3 个 BLOCKER 全部修复到位，10 个 rule AC 全部 PASS；rubric 2 个升级到 5/5，1 个（单元测试覆盖）仍 3/5 未达 threshold 4，但不阻塞**。

---

### 命令验证（Round 2）

| 命令 | Exit Code | 备注 |
|------|-----------|------|
| `go build ./...` | **0** | ✅ |
| `go vet ./...` | **0** | ✅ |
| `go test ./... -count=1 -v` | **0** | ✅ 全量 PASS，observability 7/7 PASS |
| `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o _linux ./cmd/service` | **0** | ✅ 交叉编译通过 |

---

### 全局单例 grep 检查（Round 2 关键）

| 模式 | 匹配数 | 文件:行号 | 评估 |
|------|--------|-----------|------|
| `promauto` | **0** | — | ✅ BLOCKER-1 修复 |
| `promhttp\.Handler\(\)` 无参 | **0** | — | ✅ BLOCKER-1 修复 |
| `otel\.SetTracerProvider` | 2 | tracing.go:23 (注释), tracing.go:48 (SetGlobalTracerProvider 函数体内) | ✅ 只在**显式**公共 SetGlobalTracerProvider 里，NewTracerProvider 已移除 |
| `prometheus\.Default` | 2 | observability_test.go:99 (DefaultGatherer, 测试隔离验证), prometheus.go:12 (注释) | ✅ 测试用 DefaultGatherer 验证独立 registry 不泄露，属于"正确使用" |
| `latest` in go.mod | **0** | — | ✅ |

---

### Round 1 三个 BLOCKER 逐项验证

#### BLOCKER-1: Prometheus 用全局 DefaultRegisterer → **已完全修复 ✅**

| 检查项 | 状态 | 证据 |
|--------|------|------|
| promauto.* 完全移除 | ✅ | grep 零匹配 |
| promhttp.Handler() 无参版本移除 | ✅ | grep 零匹配 |
| MetricsMiddleware 签名改 `(reg *prometheus.Registry)` | ✅ | prometheus.go:23 |
| MetricsMiddleware 内部用 `prometheus.NewCounterVec` + `reg.MustRegister` | ✅ | prometheus.go:24-28 (CounterVec), 30-35 (HistogramVec) |
| RegisterMetricsRoutes 签名改 `(engine, reg)` | ✅ | prometheus.go:73 |
| RegisterMetricsRoutes 内部用 `promhttp.HandlerFor(reg, ...)` | ✅ | prometheus.go:74 |
| serve.go 先 NewPrometheusRegistry() 再传 | ✅ | serve.go:107 `reg := observability.NewPrometheusRegistry()`, 行 108-109 传入 |
| 测试验证独立 Registry 不泄露 | ✅ | observability_test.go:85-108 `TestMetricsMiddleware_NoGlobalLeak` PASS |

#### BLOCKER-2: Tracing 偷偷设置全局 → **已完全修复 ✅**

| 检查项 | 状态 | 证据 |
|--------|------|------|
| `otel.SetTracerProvider(tp)` 从 NewTracerProvider 移除 | ✅ | tracing.go:24-39 的 NewTracerProvider 体内无此调用 |
| 新增 `SetGlobalTracerProvider(tp *sdktrace.TracerProvider)` 公共函数 | ✅ | tracing.go:46-50（nil 保护 + otel.SetTracerProvider 调用） |
| serve.go 显式调 `observability.SetGlobalTracerProvider(tp)` | ✅ | serve.go:120 |
| observability 包其他地方无偷偷设全局 | ✅ | grep 只有注释 + SetGlobalTracerProvider 函数体 |

#### BLOCKER-3: Worker/Consumer 无 Tracing 集成 → **已完全修复 ✅**

| 检查项 | 状态 | 证据 |
|--------|------|------|
| worker.go 加 observability + sdktrace import | ✅ | worker.go:12, 18 |
| worker.go DB/Redis 后加 `if cfg.Observability.Tracing.Enabled` 块 | ✅ | worker.go:99-110（NewTracerProvider + SetGlobalTracerProvider + 日志） |
| worker.go 优雅关闭加 TracerProvider.Shutdown | ✅ | worker.go:139-145（`observability.Shutdown(ctx, tp)`） |
| consumer.go 同理 | ✅ | consumer.go:106-117 初始化 + 行 158-164 Shutdown |

---

### 13 个 AC 重新验证（Round 2 完整清单）

| AC | 类型 | 标题 | R1 结果 | **R2 结果** | R2 评分 |
|----|------|------|---------|-------------|---------|
| AC-P5-1 | rule | 向后兼容 Phase 1-4 | PASS | **PASS** | — |
| AC-P5-2 | rule | 默认 Config 行为不变 | PASS | **PASS** | — |
| AC-P5-3 | rule | Prometheus /metrics endpoint | PASS | **PASS** | — |
| AC-P5-4 | rule | Prometheus 自动埋点 | PASS | **PASS** | — |
| AC-P5-5 | rule | Swagger /docs endpoint | PASS | **PASS** | — |
| AC-P5-6 | rule | OTel 自动 trace（serve） | PASS | **PASS** | — |
| AC-P5-7 | rule | OTel Worker/Consumer 可用 | **FAIL** | **PASS** | — |
| AC-P5-8 | rule | 三组件独立开关 | PASS | **PASS** | — |
| AC-P5-9 | rule | 跨平台编译 | PASS | **PASS** | — |
| AC-P5-10 | rule | 无全局单例 | **FAIL** | **PASS** | — |
| AC-P5-11 | rubric | 架构合规性（不修改核心逻辑） | FAIL (3/5) | **PASS (5/5)** ✅ | 5/5 |
| AC-P5-12 | rubric | 单元测试覆盖 | FAIL (2/5) | **FAIL (3/5)** | 3/5 |
| AC-P5-13 | rubric | 手动 DI + 不过度抽象 | FAIL (3/5) | **PASS (5/5)** ✅ | 5/5 |

**最终结论 Round 2**: **10 PASS / 0 FAIL（rule）+ 2 rubric 达标 / 1 rubric 未达标** — **AC-P5-10 修复，AC-P5-7 修复，AC-P5-11/13 升级**。不阻塞，建议 AC-P5-12 补测试。

---

### 之前 FAIL 的 AC 修复后状态说明

**AC-P5-7** (R1 FAIL → R2 **PASS**):
- Round 1: worker.go / consumer.go 零 observability 代码
- Round 2: 两个文件都加了 `if cfg.Observability.Tracing.Enabled` 块，初始化 NewTracerProvider + SetGlobalTracerProvider + 优雅关闭 Shutdown。代码位置：[worker.go:99-110](file:///E:/code/youyun/go-service-kit/internal/command/worker.go#L99-L110) + [worker.go:139-145](file:///E:/code/youyun/go-service-kit/internal/command/worker.go#L139-L145)，[consumer.go:106-117](file:///E:/code/youyun/go-service-kit/internal/command/consumer.go#L106-L117) + [consumer.go:158-164](file:///E:/code/youyun/go-service-kit/internal/command/consumer.go#L158-L164)

**AC-P5-10** (R1 FAIL → R2 **PASS**):
- Round 1: promauto × 2 + promhttp.Handler() × 2 + otel.SetTracerProvider × 1 全部在 observability 生产代码里
- Round 2: promauto grep 零匹配；promhttp.Handler() grep 零匹配；otel.SetTracerProvider 仅在公共 SetGlobalTracerProvider 函数内（调用方显式决定），NewTracerProvider 完全不设全局

**AC-P5-11** (R1 FAIL 3/5 → R2 **PASS 5/5**):
- Round 1 扣分：observability 内部用全局单例 + NewPrometheusRegistry 死代码 + Worker/Consumer 缺失 Tracing
- Round 2 全部修复，serve.go 纯增量未变，内部实现也符合架构。给满分

**AC-P5-13** (R1 FAIL 3/5 → R2 **PASS 5/5**):
- Round 1 扣分：Prometheus 没用独立 Registry + Tracing 走全局
- Round 2 全部修复，手动 DI 完整链路：NewPrometheusRegistry → MetricsMiddleware(reg) / RegisterMetricsRoutes(engine, reg)。Tracing ：NewTracerProvider 返回值 → SetGlobalTracerProvider 显式调用（调用方决定）。给满分

---

### AC-P5-12 仍未达标详情（3/5，threshold 4）

**observability 包测试现状**（7 个测试）:

| 测试 | 覆盖 | 状态 |
|------|------|------|
| TestMetricsMiddleware_Collects | ✅ Prometheus 埋点验证 | PASS |
| TestRegisterMetricsRoutes | ✅ /metrics endpoint | PASS |
| TestNewPrometheusRegistry_Independent | ✅ 独立 registry 实例 | PASS |
| TestMetricsHandler_ReturnsHandler | ⚠️ nil 检查 | PASS |
| **TestMetricsMiddleware_NoGlobalLeak** | ✅ **Round 1 之后新增**：独立 registry 不泄露 DefaultRegisterer | PASS |
| TestItoa | ✅ 辅助函数 | PASS |
| TestShutdown_NilProvider | ⚠️ 只测 nil | PASS |

**Round 1 之后新增**: TestMetricsMiddleware_NoGlobalLeak（关键隔离测试）

**仍缺失**:
- ❌ NewTracerProvider 正常构造路径（stdout exporter）
- ❌ SetGlobalTracerProvider nil 保护 + 正常路径
- ❌ Shutdown 正常路径（非 nil TracerProvider）
- ❌ Tracing exporter 非法值校验
- ❌ Swagger RegisterSwaggerRoutes 路由注册
- ❌ Disabled skip 路径（serve.go 的 if guard 逻辑）

**建议补加的测试**（优先级从高到低）:
1. `TestNewTracerProvider_Stdout` — 验证能成功构造（返回非 nil + err == nil）
2. `TestNewTracerProvider_InvalidExporter` — 验证 unsupported exporter 返回 error
3. `TestShutdown_NormalProvider` — 验证非 nil provider 能成功 Shutdown
4. `TestSetGlobalTracerProvider_Nil` — 验证 nil 安全
5. `TestRegisterSwaggerRoutes` — 验证 /docs 和 /docs/doc.json 路由存在

---

### Round 2 次要观察（不阻塞）

1. **tracing.go 的 `Tracer(name string)` 函数**（行 59-61）调 `otel.Tracer(name)`，依赖 SetGlobalTracerProvider 被调。这是设计选择——调用方已显式 SetGlobal 了，所以没问题。如果要更纯粹，可以删掉这个函数只留 `TracerFromProvider(tp, name)`，但不阻塞。

2. **worker.go / consumer.go 的 Tracing 初始化后调了 SetGlobalTracerProvider**（worker.go:107, consumer.go:114），但 Worker/Consumer 没有 otelgin middleware。全局设置的目的是让 handler 里的 `otel.Tracer("worker")` 能工作。这是合理设计，不是偷偷设置（调用方显式决定的）。

3. **consumer.go 关闭顺序里有 `time.Sleep(100 * time.Millisecond)`**（consumer.go:181），是给 stdout exporter 留时间 flush。这是 demo 代码的权宜之计，生产环境应该用 Shutdown 的上下文超时。可接受。
