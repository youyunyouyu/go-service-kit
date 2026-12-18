# go-service-kit Phase 4 Worker/Consumer - 实施计划

## 任务概览

| # | Task | 优先级 | 依赖 | 对应 AC |
|---|------|--------|------|---------|
| 1 | Worker 框架（internal/worker） | high | — | AC-P4-6, AC-P4-7, AC-P4-9, AC-P4-10, AC-P4-11 |
| 2 | Consumer 框架（internal/consumer） | high | — | AC-P4-6, AC-P4-7, AC-P4-9, AC-P4-10, AC-P4-11 |
| 3 | worker Cobra 子命令 | high | Task 1 | AC-P4-2, AC-P4-3, AC-P4-5 |
| 4 | consumer Cobra 子命令 | high | Task 2 | AC-P4-2, AC-P4-4, AC-P4-5 |
| 5 | 全量验证（build+vet+test+CLI+路由+grep） | high | Task 1-4 | AC-P4-1, AC-P4-8 |

Task 1/2 可并行，Task 3 依赖 Task 1，Task 4 依赖 Task 2，Task 5 依赖 Task 3/4。

---

## Task 1: Worker 框架（internal/worker）

### 目标
创建 `internal/worker` 包，提供 goroutine 管理 + Context 传播 + 优雅等待的后台任务框架。

### 实现清单
1. 创建 `internal/worker/worker.go`：
   - `Worker` struct：`handlers []TaskHandler`、`wg sync.WaitGroup`、`log *zap.Logger`
   - `New(log *zap.Logger) *Worker` 构造函数
   - `AddHandler(h TaskHandler)` 方法
   - `Run(ctx context.Context) error`：遍历 handlers 起 goroutine、用 WG 跟踪、ctx.Done() 后等待全部退出
2. 创建 `internal/worker/handler.go`：
   - `TaskHandler func(ctx context.Context) error` 类型定义
   - `TaskEcho(ctx, name, interval time.Duration)` 示例 handler：周期性打 heartbeat 日志，ctx.Done() 返回 nil
3. 创建 `internal/worker/worker_test.go`（单元测试）：
   - TestWorker_Run_ThenCancel：注册一个 handler，启动后 cancel ctx，验证 Run() 返回且 handler 收到取消
   - TestWorker_AddHandler_Multiple：注册多个 handler，验证全部启动且正确退出
   - TestWorker_HandlerError：handler 返回 error 时 Worker 记录日志但不 panic

### Test Requirements
- **TR-W1** (rule): `go test ./internal/worker/... -count=1 -v` exit=0，所有 test PASS
- **TR-W2** (rule): `go vet ./internal/worker/...` exit=0
- **TR-W3** (rule): grep `internal/worker/*.go` for `gin` → 0 匹配
- **TR-W4** (rule): grep `internal/worker/*.go` for `^var (Global|worker|Worker)` → 0 匹配
- **TR-W5** (rubric): Worker.Run 正确响应 ctx.Done()，所有 handler goroutine 退出，无泄漏 — scale 1-5, pass >= 4

### 完成证据
- `internal/worker/worker.go`、`handler.go`、`worker_test.go` 存在
- `go test -cover ./internal/worker/...` 覆盖率数字

---

## Task 2: Consumer 框架（internal/consumer）

### 目标
创建 `internal/consumer` 包，提供 MessageSource 抽象 + 多 handler 串行分发 + Context 取消的消息消费框架。本轮只实现 ChannelSource（纯 Go，无外部依赖）。

### 实现清单
1. 创建 `internal/consumer/consumer.go`：
   - `Consumer` struct：`source MessageSource`、`handlers []MessageHandler`、`wg sync.WaitGroup`、`log *zap.Logger`
   - `New(log *zap.Logger) *Consumer` 构造函数
   - `SetSource(s MessageSource)` 方法
   - `AddHandler(h MessageHandler)` 方法
   - `Run(ctx context.Context) error`：从 source.Receive 循环取消息，每条依次调用所有 handler，ctx.Done() 时退出
2. 创建 `internal/consumer/handler.go`：
   - `Message` struct：`Body []byte`、`Meta map[string]string`
   - `MessageHandler func(ctx context.Context, msg Message) error` 类型
   - `MessagePrinter(prefix string) MessageHandler` 示例 handler：打印 `{prefix} body={msg.Body}`
3. 创建 `internal/consumer/source.go`：
   - `MessageSource` interface（需要 interface，后续 RabbitMQ/Kafka 多实现）：
     ```go
     Receive(ctx context.Context) (Message, error)
     ```
   - `ChannelSource` struct：`ch chan Message`
   - `NewChannelSource(buf int) *ChannelSource`
   - `(*ChannelSource) Push(msg Message)` — demo/测试用，往 channel 推消息
   - `(*ChannelSource) Receive(ctx context.Context)` — select case 接收或 ctx.Done()
4. 创建 `internal/consumer/consumer_test.go`（单元测试）：
   - TestChannelSource_Receive_ThenCancel：起 goroutine Receive，cancel ctx，验证返回 ctx.Err()
   - TestChannelSource_Push_Receive：Push 一条消息，Receive 收到
   - TestConsumer_Run_MultipleHandlers：Consumer 注册 2 个 handler，Push 消息，验证都被调用
   - TestConsumer_HandlerError：handler 返回 error，Consumer 记录日志继续下一条

### Test Requirements
- **TR-C1** (rule): `go test ./internal/consumer/... -count=1 -v` exit=0
- **TR-C2** (rule): `go vet ./internal/consumer/...` exit=0
- **TR-C3** (rule): grep `internal/consumer/*.go` for `gin` → 0 匹配
- **TR-C4** (rule): grep `internal/consumer/*.go` for `^var (Global|consumer|Consumer)` → 0 匹配
- **TR-C5** (rubric): Consumer.Run + MessageSource 正确响应 ctx.Done()，无 goroutine 泄漏 — scale 1-5, pass >= 4

### 完成证据
- `internal/consumer/consumer.go`、`handler.go`、`source.go`、`consumer_test.go` 存在
- `go test -cover ./internal/consumer/...` 覆盖率数字

---

## Task 3: worker Cobra 子命令

### 目标
在 `internal/command` 下新增 `worker.go`，实现 newWorkerCmd()，启动链路与 serve 共享基础设施初始化。

### 实现清单
1. 创建 `internal/command/worker.go`：
   - `newWorkerCmd() *cobra.Command`
   - RunE 启动链路（完全复用 serve.go 前半段的初始化模式）：
     ```
     Load Config → New Logger → New DB(enabled?) → New Redis(enabled?)
     → New Worker(log) → AddHandler(worker.TaskEcho(..., 1*time.Second))
     → ctx + cancel + sigCh（与 serve.go 完全相同的信号监听模式）
     → worker.Run(ctx)
     → 反向关闭：Redis → DB → Logger(defer)
     ```
2. 修改 `internal/command/root.go`：
   - `root.AddCommand(newWorkerCmd())` 在 `newMigrateCmd()` 之后

### Test Requirements
- **TR-WCmd1** (rule): `go run . --help` 输出包含 "worker"
- **TR-WCmd2** (rule): `go run . worker` 启动 → 日志中有 `worker starting` → Ctrl+C → 日志中有 `received shutdown signal` + `db closed` + `worker stopped`
- **TR-WCmd3** (rule): DB disabled / Redis disabled 时 worker 正常启动和关闭，不 panic

### 完成证据
- `internal/command/worker.go` 存在，`root.go` 已注册
- 手动运行 `go run . worker` + Ctrl+C 的日志输出

---

## Task 4: consumer Cobra 子命令

### 目标
在 `internal/command` 下新增 `consumer.go`，启动链路与 serve 共享基础设施初始化。

### 实现清单
1. 创建 `internal/command/consumer.go`：
   - `newConsumerCmd() *cobra.Command`
   - RunE 启动链路：
     ```
     Load Config → New Logger → New DB(enabled?) → New Redis(enabled?)
     → New Consumer(log)
     → NewChannelSource(16)
     → Consumer.SetSource(source)
     → Consumer.AddHandler(consumer.MessagePrinter("demo"))
     → 起一个 goroutine 往 source.Push 3 条示例消息（演示用）
     → ctx + cancel + sigCh
     → consumer.Run(ctx)
     → 反向关闭
     ```
2. 修改 `internal/command/root.go`：
   - `root.AddCommand(newConsumerCmd())`

### Test Requirements
- **TR-CCmd1** (rule): `go run . --help` 输出包含 "consumer"
- **TR-CCmd2** (rule): `go run . consumer` 启动 → 日志中有 `consumer starting` + 示例消息处理记录 → Ctrl+C → 优雅关闭
- **TR-CCmd3** (rule): DB disabled / Redis disabled 时 consumer 正常启动和关闭

### 完成证据
- `internal/command/consumer.go` 存在，`root.go` 已注册
- 手动运行 `go run . consumer` + Ctrl+C 的日志输出

---

## Task 5: 全量验证 + 架构合规性检查

### 目标
Phase 4 实现完成后，执行完整的构建、测试、CLI 验证、架构合规性 grep，确保 Phase 1-3 全部保持 PASS，Phase 4 达到验收标准。

### 检查清单（执行顺序）
1. `go build ./...` → exit=0
2. `go vet ./...` → exit=0
3. `go test ./... -count=1 -v` → 全量 PASS（含 Phase 1/2/3 原有测试）
4. `go test -cover ./internal/worker/... ./internal/consumer/...` → 输出覆盖率
5. `go run . --help` → 包含 serve / worker / consumer / migrate / version
6. `go run . worker` → 1秒后 Ctrl+C → 优雅关闭日志
7. `go run . consumer` → 1秒后 Ctrl+C → 优雅关闭日志 + 示例消息打印
8. grep 架构合规性：
   - `internal/worker/**/*.go` 和 `internal/consumer/**/*.go` 中 gin 引用 → 0
   - `internal/worker/**/*.go` 和 `internal/consumer/**/*.go` 中全局单例 → 0
   - `modules/**/*.go` 保持 phase3 的合规状态（不要碰）
9. 交叉编译：`CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o _linux ./cmd/service` → exit=0

### Test Requirements
- **TR-All1** (rule): 以上所有检查退出码均为 0，CLI 命令行为符合预期
- **TR-All2** (rubric): 架构合规性（手动 DI + 无全局单例 + 无 Gin + 不过度抽象）— scale 1-5, pass >= 4

### 完成证据
- 所有命令的完整输出
- grep 结果
- CLI 运行的日志片段
