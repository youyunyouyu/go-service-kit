# go-service-kit Phase 4 Worker 和 Consumer - 需求规格文档

## Overview
- **Summary**: 实现 Worker（后台任务处理器）和 Consumer（消息处理器）两个独立运行模式。三者（serve / worker / consumer）共用同一个 `main.go` + Cobra 子命令，同一个 Docker 镜像。Worker 和 Consumer 不绑定具体消息队列，提供 goroutine 管理 + Context 传播 + 优雅关闭的框架层。
- **Purpose**: 让 go-service-kit 从"只有 HTTP serve"的框架，变成真正支持三种运行模式的模块化单体脚手架。业务团队可以在同一套代码基里写定时任务、消息消费处理，用同一个二进制用不同子命令启动。
- **Target Users**: 需要同一仓库同时承载 HTTP API、后台定时任务、消息消费的后端团队。

## Goals
- 在 `internal/command` 下新增 `worker.go` 和 `consumer.go`，注册为 Cobra 子命令。
- 新增 `internal/worker` 包：Worker 框架——goroutine 管理、Context 传播、等待全部 handler 退出。
- 新增 `internal/consumer` 包：Consumer 框架——MessageSource 抽象、多 handler 分发、Context 取消支持。
- 提供一个 `TaskHandler` 函数类型（不需要 interface）和 `MessageHandler` 函数类型。
- 提供 `MessageSource` interface（需要 interface，因后续有 RabbitMQ/Kafka/Redis Stream 多实现）+ ChannelSource 内置实现。
- Worker 和 Consumer 子命令启动链路与 serve 共享基础设施初始化（config → logger → db → redis），但不初始化 HTTP Server。
- 至少一个示例 TaskHandler + 一个示例 MessageHandler，演示"怎么注册、怎么响应 ctx"。
- 优雅关闭：收到 SIGINT/SIGTERM 后 ctx 取消 → 所有 goroutine 收到信号 → WaitGroup.Wait() → 关闭 Redis → 关闭 DB → Logger.Sync。
- Phase 1 + Phase 2 + Phase 3 所有验收保持通过。

## Non-Goals
- **本轮不实现**：具体消息队列驱动（RabbitMQ、Kafka、NATS、Redis Stream 等）。Consumer 的 MessageSource 本轮只提供 channel 实现作为示例。
- **本轮不实现**：定时调度（cron expression 解析、定时触发）。如果业务需要定时，在 TaskHandler 内部自己实现 `for { select { case <-time.Tick(...): ...; case <-ctx.Done(): return nil } }`。
- **本轮不实现**：分布式任务调度、分布式锁、任务幂等。
- **本轮不实现**：Consumer 的并发度配置（maxWorkers、prefetchCount 等）。Handler 串行处理每条消息。
- **本轮不实现**：Phase 5 监控（Prometheus / Swagger / OpenTelemetry）和 Phase 6 部署（Docker / CI / Makefile）。
- **不引入依赖注入框架**（Wire / Fx / Dig）。
- **不过度抽象**：Worker 本身不抽象成 interface，直接 struct + 方法。TaskHandler 用 `func` 类型，不定义 interface。

## Background & Context
- Phase 1 已交付：单一入口 `cmd/service/main.go`，Cobra 子命令 `serve / version / migrate`，serve.go 启动链路成熟。
- Phase 2 已交付：DB / Redis 可关闭模式（Enabled=false 时跳过初始化，nil 时不参与关闭）。
- Phase 3 已交付：业务模块 system / user，手动依赖注入架构巩固。
- Phase 4 必须严格沿用项目架构约束：
  1. **同一二进制、独立子命令**（原则 #1 + #2 + #3）：serve / worker / consumer 三种模式必须共用同一个 main.go 和 Docker 镜像。用 Cobra 子命令实现，**不创建额外的 `cmd/worker/main.go` 或 `cmd/consumer/main.go`**。
  2. **手动依赖注入**，不使用 Wire/Fx/Dig。
  3. **不允许全局单例**（config、logger、db、redis、worker、consumer 都不能有全局变量）。
  4. **Worker/Consumer 是独立应用模式**（特别提示 #169）：不是 Gin 的附属，不 import `*gin.Context`，不注册 HTTP 路由。
  5. **不进行没有实际用途的抽象**（原则 #12 + 特别提示 #168）：只有 MessageSource 需要 interface（明确会有多种实现）；TaskHandler 用 func；Worker 本身是 struct，不搞 Worker interface。
  6. **组件按需初始化**（原则 #10）：worker/consumer 子命令与 serve 一样，Config 里 database.enabled / redis.enabled 控制是否初始化 DB / Redis。
  7. **所有后台任务必须响应 Context**（原则 NFR-3）。

## 框架设计

### Worker 框架（`internal/worker`）
```
internal/worker/
├── worker.go      Worker struct + Run(ctx) + AddHandler()
└── handler.go     TaskHandler 类型定义 + 示例 handler
```

**Worker struct**：
- 内部字段：`handlers []TaskHandler`、`wg sync.WaitGroup`、`log *zap.Logger`
- `New(log *zap.Logger) *Worker` 构造函数，注入 logger（后续可注入 db / redis 让 handler 也能用）
- `AddHandler(h TaskHandler)` 注册任务处理器，内部 append 到 handlers
- `Run(ctx context.Context) error`：
  1. 遍历 handlers，为每个 handler 起一个 goroutine
  2. goroutine 内调用 h(ctx)，如果返回 error 用 log.Error 记录
  3. goroutine 内用 `wg.Done()` 在 defer 中调用
  4. 主 goroutine 阻塞等待 ctx.Done() 或所有 handler 先退出
  5. ctx.Done() 后等待最多 shutdownTimeout，超时后退出
  6. 返回 nil（正常退出）或 error（超时）

**TaskHandler 类型**：
```go
// TaskHandler 是长期运行的后台任务函数。
// 函数内必须响应 ctx.Done() 以便 Worker 优雅关闭。
// 返回 error 会被 Worker 记录日志，但不会导致 Worker 提前退出。
type TaskHandler func(ctx context.Context) error
```
- 就是 `func` 类型，不定义 interface。

### Consumer 框架（`internal/consumer`）
```
internal/consumer/
├── consumer.go    Consumer struct + Run(ctx) + AddHandler() + SetSource()
├── handler.go     MessageHandler + Message 类型定义 + 示例 handler
└── source.go      MessageSource interface + ChannelSource 实现
```

**Consumer struct**：
- 内部字段：`source MessageSource`、`handlers []MessageHandler`、`wg sync.WaitGroup`、`log *zap.Logger`
- `New(log *zap.Logger) *Consumer` 构造函数
- `SetSource(s MessageSource)` 设置消息源
- `AddHandler(h MessageHandler)` 注册消息处理器
- `Run(ctx context.Context) error`：
  1. 起一个 goroutine 从 source.Receive(ctx) 持续取消息
  2. 每条消息依次调用所有 handler（串行分发，简单直接）
  3. ctx.Done() 或 source 返回 ctx.Err() 时退出 Receive 循环
  4. 等待所有 handler goroutine（如果有）
  5. 返回 nil

**Message 类型**：
```go
type Message struct {
    Body []byte
    Meta map[string]string
}
```

**MessageHandler 类型**：
```go
type MessageHandler func(ctx context.Context, msg Message) error
```

**MessageSource interface**（需要 interface，后续 RabbitMQ/Kafka 都实现它）：
```go
type MessageSource interface {
    // Receive 阻塞直到收到消息或 ctx 取消。
    // ctx 取消时返回 ctx.Err()，不是 nil error。
    Receive(ctx context.Context) (Message, error)
}
```

**ChannelSource**（内置实现，本轮唯一实现）：
```go
// ChannelSource 基于 buffered channel 的消息源，用于本地开发和单元测试。
// 后续 RabbitSource / KafkaSource / RedisStreamSource 都会实现 MessageSource。
type ChannelSource struct {
    ch chan Message
}

func NewChannelSource(buf int) *ChannelSource { ... }
func (c *ChannelSource) Push(msg Message) { c.ch <- msg }  // 用于测试/示例
func (c *ChannelSource) Receive(ctx context.Context) (Message, error) { ... }
```

### 子命令启动链路

**worker 子命令（`internal/command/worker.go`）**：
```
Load Config → New Logger → New DB(enabled?可选) → New Redis(enabled?可选)
→ New Worker(log) → AddHandler(示例TaskHandler)
→ 监听信号（ctx,cancel + sigCh）→ Worker.Run(ctx)
→ 反向关闭：Redis → DB → Logger（defer最后执行）
```

**consumer 子命令（`internal/command/consumer.go`）**：
```
Load Config → New Logger → New DB(enabled?可选) → New Redis(enabled?可选)
→ New Consumer(log)
→ NewChannelSource(bufSize) → 往 channel 推送几条示例消息（演示用）
→ Consumer.SetSource(source) → Consumer.AddHandler(示例MessageHandler)
→ 监听信号 → Consumer.Run(ctx)
→ 反向关闭
```

### 优雅关闭顺序
与 serve 完全一致（反向）：
1. Worker.Run / Consumer.Run 收到 ctx.Done() 返回
2. Redis.Close()（如果 enabled）
3. DB.Close()（如果 enabled）
4. Logger.Sync()（defer 自动执行）

### 新增配置
本轮**不新增** Config 字段。Worker/Consumer 完全复用 `config.Config` 现有 section（App / HTTP / Log / Database / Redis）。后续 Phase 5 或真正接入消息队列时再新增 `worker` / `consumer` config section。

### 示例 Handler
- **Worker 示例**：`taskEcho`，每秒打一条 `worker heartbeat` 日志，ctx.Done() 时返回 nil。
- **Consumer 示例**：`messagePrinter`，从 Message.Body 打印一行日志。示例子命令会预推 3 条消息到 ChannelSource，然后 Ctrl+C 时优雅退出。

## Functional Requirements
- **FR-1**: `go run . --help` 应显示 `worker` 和 `consumer` 子命令说明。
- **FR-2**: `go run . worker` 启动 Worker 框架，运行至少一个 TaskHandler，日志中有 handler goroutine 启动信息。
- **FR-3**: `go run . consumer` 启动 Consumer 框架，运行至少一个 MessageHandler，能够从 ChannelSource 收到消息。
- **FR-4**: worker 和 consumer 子命令都支持 SIGINT/SIGTERM 优雅关闭，日志中可见 `received shutdown signal` + `all handlers stopped` + `db closed` + `redis closed`。
- **FR-5**: Worker 内部所有 goroutine 通过 `wg sync.WaitGroup` 跟踪，Run() 等待全部退出后才返回。
- **FR-6**: Consumer 内部所有 goroutine 响应 ctx.Done()，不留下不受控 goroutine。
- **FR-7**: DB disabled（enabled=false）时 worker / consumer 也能启动、运行、关闭，不 panic。
- **FR-8**: Redis disabled（enabled=false）时 worker / consumer 也能启动、运行、关闭。
- **FR-9**: Worker 和 Consumer 框架不 import Gin，不 import `*gin.Context`。
- **FR-10**: Worker 和 Consumer 框架不持有全局单例（无 `var GlobalWorker` 等）。

## Non-Functional Requirements
- **NFR-1**: 所有框架内的 error 显式处理（errcheck 通过）。
- **NFR-2**: 不使用 panic 作为常规错误处理。
- **NFR-3**: 不使用 `log.Fatal` 中断运行中的服务。
- **NFR-4**: 公共类型和方法需要清晰 godoc 注释。
- **NFR-5**: 保持跨平台编译（Windows + Linux CGO_ENABLED=0）。
- **NFR-6**: go.mod 依赖版本固定。
- **NFR-7**: Phase 1 + Phase 2 + Phase 3 所有验收保持通过。

## Constraints
- **Technical**:
  - 不引入新外部依赖（Worker/Consumer 只用标准库 + 已有的 zap）。
  - 手动依赖注入，不使用 Wire/Fx/Dig。
  - 不创建额外的 `cmd/worker/main.go` 或 `cmd/consumer/main.go`（单一入口 + 子命令模式）。
- **Business**:
  - Phase 4 范围严格限定在 Worker/Consumer 框架 + 子命令 + 示例 handler。
  - 不提前实现 Phase 5（监控）或 Phase 6（部署）。
  - 验收未通过不得进入 Phase 5。

## Assumptions
- Worker 和 Consumer 子命令使用与 serve 相同的 Config 和 Logger，不单独加载。
- 框架本身不自动注入 DB/Redis 到 handler — handler 如果需要 DB，通过 `New(log, db, redis)` 把 db/redis 也传进去。本轮为简洁 Worker 构造函数只收 log（因为示例 handler 不需要 DB），但不阻止后续扩展。
- Consumer 消息分发串行（每条消息依次过所有 handler），不做并发度控制（项目原则 #12 不过度抽象）。
- ChannelSource 的 Push 方法用于子命令 demo 和单元测试，后续消息队列实现不会有这个方法。

## Acceptance Criteria

### AC-P4-1: 向后兼容 Phase 1-3
- **Type**: `rule`
- **Given**: Phase 4 所有代码已实现
- **When**: 执行 `go build ./... && go test ./... && go vet ./...`
- **Then**: 全部 exit=0，Phase 1/2/3 原有测试仍然 PASS
- **Pass Condition**: 三个命令退出码均为 0
- **Evidence**: 命令输出

### AC-P4-2: CLI --help 显示 worker + consumer
- **Type**: `rule`
- **Given**: 项目已构建
- **When**: 执行 `go run . --help`
- **Then**: 输出包含 `worker` 和 `consumer` 子命令说明
- **Pass Condition**: 输出中可找到 "worker" 和 "consumer"
- **Evidence**: 命令输出

### AC-P4-3: worker 子命令可启动和优雅关闭
- **Type**: `rule`
- **Given**: 配置文件存在且 DB/Redis disabled
- **When**: 执行 `go run . worker`，等 1 秒，发送 Ctrl+C
- **Then**: 日志显示 worker 启动 → handler goroutine 启动 → 收到信号 → 等待 handler 退出 → 退出
- **Pass Condition**: 进程退出码 = 0，日志包含 graceful shutdown 相关信息
- **Evidence**: 控制台日志

### AC-P4-4: consumer 子命令可启动和优雅关闭
- **Type**: `rule`
- **Given**: 配置文件存在且 DB/Redis disabled
- **When**: 执行 `go run . consumer`，等 1 秒，发送 Ctrl+C
- **Then**: 日志显示 consumer 启动 → 收到消息 → 收到信号 → 退出
- **Pass Condition**: 进程退出码 = 0，日志包含示例消息处理记录
- **Evidence**: 控制台日志

### AC-P4-5: DB disabled 时 worker/consumer 正常运行
- **Type**: `rule`
- **Given**: `configs/config.yaml` 中 database.enabled=false, redis.enabled=false
- **When**: 执行 worker / consumer 子命令
- **Then**: 不 panic，正常启动和关闭
- **Pass Condition**: 无 panic，退出码 0
- **Evidence**: 控制台日志（应含 `database disabled, skipping` 和 `redis disabled, skipping`）

### AC-P4-6: Worker/Consumer 框架无 Gin 依赖
- **Type**: `rule`
- **Given**: Worker 和 Consumer 已实现
- **When**: grep `internal/worker/**/*.go` 和 `internal/consumer/**/*.go`
- **Then**: 无 `gin` / `*gin.Context` / `github.com/gin-gonic/gin` 引用
- **Pass Condition**: grep 结果 0 匹配
- **Evidence**: grep 输出

### AC-P4-7: Worker/Consumer 框架无全局单例
- **Type**: `rule`
- **Given**: Worker 和 Consumer 已实现
- **When**: grep `internal/worker/**/*.go` 和 `internal/consumer/**/*.go`
- **Then**: 无 `var Global*`、无 `var worker *Worker`、无 `var consumer *Consumer` 模式
- **Pass Condition**: `^var (Global|worker|consumer|Worker|Consumer)` grep 0 匹配
- **Evidence**: grep 输出

### AC-P4-8: 跨平台编译
- **Type**: `rule`
- **Given**: Windows 环境
- **When**: 本机 `go build ./...` 和 `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o _linux ./cmd/service`
- **Then**: 两次均 exit=0
- **Pass Condition**: 两次退出码均为 0
- **Evidence**: 命令输出

### AC-P4-9: 优雅关闭质量（所有 goroutine 响应 ctx）
- **Type**: `rubric`
- **Dimension**: Worker/Consumer 框架是否正确响应 Context 取消，无 goroutine 泄漏
- **Scale**: 1-5
- **Anchors**: 1 = goroutine 不响应 ctx.Done()，关闭时强杀；3 = 部分 handler 响应 ctx 但 Run() 不等待全部退出；5 = 所有 goroutine 通过 WG 跟踪，ctx 取消后 Run() 等待全部退出，无泄漏
- **Pass Threshold**: >= 4
- **Evidence**: 代码审查（WaitGroup + ctx.Done() 检查点）+ goroutine 泄漏测试

### AC-P4-10: 架构合规性（手动 DI + 无过度抽象）
- **Type**: `rubric`
- **Dimension**: Worker/Consumer 框架是否符合"手动依赖注入 + 不进行没有实际用途的抽象"原则
- **Scale**: 1-5
- **Anchors**: 1 = Worker interface + Consumer interface + 每层都是 interface；3 = 部分不必要的抽象；5 = Worker/Consumer 是具体 struct，TaskHandler 是 func，MessageSource 是唯一 interface（明确多实现用途），手动 New() 构造
- **Pass Threshold**: >= 4
- **Evidence**: 代码审查

### AC-P4-11: 单元测试覆盖
- **Type**: `rubric`
- **Dimension**: Worker/Consumer 框架单元测试覆盖
- **Scale**: 1-5
- **Anchors**: 1 = 无测试；3 = 只有 smoke test；5 = Worker.Run + AddHandler + ctx cancel 测试 + Consumer.Run + ChannelSource.Receive + handler error 路径测试
- **Pass Threshold**: >= 4
- **Evidence**: `go test -cover ./internal/worker/... ./internal/consumer/...` 输出

## Open Questions
- [ ] Worker 构造函数要不要注入 DB / Redis？倾向：本轮只注入 Logger（示例 handler 不需要 DB），但构造函数签名留扩展余地（`func New(log *zap.Logger, opts ...WorkerOption)` 或直接 `func New(log *zap.Logger, db *db.DB, redis *goredis.Client)`）。但原则 #12 说"不进行没有实际用途的抽象"，所以倾向本轮先只收 log，后续需要时加参数。
- [ ] Consumer 的 ChannelSource Push 方法是为 demo 和测试准备的，后续接入 RabbitMQ 时 ChannelSource 会保留（测试用），生产用 RabbitSource。这个设计 OK。
- [ ] Worker/Consumer 要不要有自己的健康检查端点？不，它们不初始化 HTTP Server。需要监控时 Phase 5 加 Prometheus pull（主进程）或 push 模式（worker/consumer 推到 Pushgateway）。这是 Phase 5 的事。
- [ ] worker / consumer 子命令要不要像 serve 那样有自己的 shutdown_timeout 配置？暂时用固定的 10 秒（与 serve.go 一致），后续 Phase 4.1 再加配置 section。
