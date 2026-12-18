# go-service-kit Phase 1 核心基础框架 - 需求规格文档

## Overview
- **Summary**: 从零开发一个企业级 Go 后端脚手架，本轮（Phase 1）仅实现核心基础框架，包括 Cobra 命令系统、Viper 配置加载、Zap 日志系统、Gin HTTP 服务、配置验证、HTTP 中间件链（Request ID / Recovery / Access Log / CORS）、统一响应、健康检查 / 就绪检查、优雅关闭、版本管理。
- **Purpose**: 为后续 Phase 2–6（MySQL/Redis、业务模块、Worker/Consumer、监控、部署）提供可靠的基础设施底座，确保架构方向正确后再向上叠加。
- **Target Users**: 需要快速启动 Go 微服务 / 模块化单体项目的后端开发团队。

## Goals
- 建立单一 `main.go` 入口 + Cobra 子命令（serve / version）骨架，为后续 worker / consumer 子命令预留扩展点。
- 建立不可变配置结构体，Viper 只在启动阶段解析一次，业务层通过构造函数注入配置值而不依赖 Viper。
- 建立可注入的 Zap Logger，禁止 `log.Fatal` 中断服务，禁止全局 `logger` 变量。
- 建立 Gin HTTP 服务骨架，包含配置验证、统一响应、中间件链（Request ID、Recovery、Access Log、CORS）、健康检查、就绪检查。
- 建立基于 `context.Context` 的优雅关闭机制：`serve` 子命令监听 OS 信号，取消 Context 后关闭 HTTP 服务。
- 通过全部第一阶段验收标准（编译、测试、CLI、启动、健康检查、优雅关闭、日志、跨平台编译）。

## Non-Goals
- **本轮不实现**：MySQL、Redis、SQL Migration、GORM、事务支持。
- **本轮不实现**：业务模块（system / user 示例模块的 Handler / Service / Repository 分层）。
- **本轮不实现**：Worker / Consumer 独立运行入口。
- **本轮不实现**：Prometheus、Swagger、OpenTelemetry。
- **本轮不实现**：Dockerfile、docker-compose、Makefile、CI 配置、golangci-lint、govulncheck。
- **不引入任何依赖注入框架**（Wire、Fx、Dig 均不在范围内）。
- **不引入消息队列**、分布式追踪、链路追踪等外部基础设施。
- **不编写端到端集成测试**，本轮仅要求单元测试与组件级启动验证。

## Background & Context
- 需求源头：仓库根目录 [project.md](file:///e:/code/youyun/go-service-kit/project.md) 是唯一的需求来源，共定义 6 个开发阶段和明确的执行规则。
- 执行规则（project.md 第六章）明确要求：
  1. 第一轮只实现 Phase 1；
  2. 不得提前实现全部阶段；
  3. 每个阶段完成后执行编译、测试、静态检查；
  4. 输出真实测试结果；
  5. 等待用户验收后再开始下一阶段。
- 架构约束（project.md 第二章）：
  - 手动依赖注入，不使用 Wire/Fx/Dig；
  - 不允许全局 DB、Redis、Logger 单例；
  - 业务逻辑不能依赖 Gin Context；
  - 配置统一由 Viper 加载，但业务层不能直接依赖 Viper；
  - 组件按需初始化。
- 技术栈固定：Go + Cobra + Gin + Viper + Zap（Phase 1 范围内）。

## Functional Requirements
- **FR-1**: `go run . --help` 应打印顶级命令帮助。
- **FR-2**: `go run . version` 应打印版本、Git Commit、构建时间。
- **FR-3**: `go run . serve` 应按配置启动 Gin HTTP 服务。
- **FR-4**: 支持 `-c` / `--config` 指定配置文件路径，默认读取 `config.yaml`。
- **FR-5**: 支持环境变量覆盖配置（如 `APP_HTTP_ADDR` 覆盖 `http.addr`）。
- **FR-6**: 配置加载完成后必须验证必填字段，验证失败时 `serve` 子命令返回非零退出码并打印错误。
- **FR-7**: HTTP 中间件链顺序：Request ID → Recovery → Access Log → CORS → 路由处理器。
- **FR-8**: 统一响应结构：`{"code": 0, "message": "ok", "data": ...}`，HTTP 状态码与 `code` 一致。
- **FR-9**: 健康检查端点 `GET /health` 始终返回 200 与 `{"status": "ok"}`。
- **FR-10**: 就绪检查端点 `GET /ready` 始终返回 200 与 `{"status": "ready"}`（本轮无基础设施依赖）。
- **FR-11**: 优雅关闭：收到 `SIGINT` / `SIGTERM` 后，Gin HTTP server 调用 `Shutdown(ctx)` 等待最多 10 秒。
- **FR-12**: Access Log 中间件使用 Zap 输出，包含请求 ID、方法、路径、状态码、耗时。
- **FR-13**: Recovery 中间件捕获 panic 后返回 500，请求 ID 由 Access Log 记录。
- **FR-14**: CORS 中间件默认允许所有来源（开发阶段合理默认值），可通过配置收紧。

## Non-Functional Requirements
- **NFR-1**: 所有错误必须显式处理，禁止忽略初始化错误（errcheck 通过）。
- **NFR-2**: 禁止在业务层使用 `panic` 作为常规错误处理，panic 仅在无法恢复的初始化失败时出现。
- **NFR-3**: 禁止使用不受控的 goroutine；所有后台任务必须能通过 Context 取消。
- **NFR-4**: 禁止通过 `log.Fatal` 中断运行中的服务；初始化阶段的致命错误应返回 error 由 Cobra 处理。
- **NFR-5**: 公共方法和关键接口需要清晰注释（godoc 风格）。
- **NFR-6**: 不进行没有实际用途的抽象和过度设计；只有存在多实现、测试替换或明确边界时才定义接口。
- **NFR-7**: 保持跨平台开发能力，Windows 和 Linux 编译均应通过。
- **NFR-8**: `go.mod` 依赖版本固定（使用具体版本，禁止 `latest`）。

## Constraints
- **Technical**:
  - Go 版本：当前环境已安装的最新稳定版（实现时 `go version` 确认并在 go.mod 中声明）。
  - Cobra、Gin、Viper、Zap 为 Phase 1 唯一允许的外部依赖（间接依赖除外）。
  - 手动依赖注入，不使用 Wire/Fx/Dig。
- **Business**:
  - 不跳过任何第一阶段验收步骤。
  - 验收未通过不得进入 Phase 2。
- **Dependencies**:
  - 网络可用，可拉取 `go.sum` 所需模块代理。
  - Windows 与 Linux 交叉编译需要 CGO_ENABLED=0（Gin 默认支持）。

## Assumptions
- 用户环境已安装 Go 1.21+（实际实现时会探测）。
- 用户接受 Go 社区推荐的目录结构（cmd / internal / pkg / modules 模式）。
- 健康检查与就绪检查在 Phase 1 只做进程存活检查即可，基础设施依赖（DB、Redis）会在 Phase 2 补充。
- 版本信息通过 `-ldflags "-X main.Version=..." -X main.Commit=..." -X main.BuildTime=..."` 在 Makefile/CI 中注入，当前阶段先用空字符串占位。

## Acceptance Criteria

### AC-1: 编译通过
- **Type**: `rule`
- **Given**: 空仓库已生成 Phase 1 骨架代码
- **When**: 执行 `go build ./...`
- **Then**: 退出码为 0，无错误输出
- **Pass Condition**: `go build ./...` 退出码 = 0
- **Evidence**: 命令输出 + go.sum 文件存在

### AC-2: 测试通过
- **Type**: `rule`
- **Given**: Phase 1 单元测试已编写
- **When**: 执行 `go test ./...`
- **Then**: 所有包测试 PASS
- **Pass Condition**: `go test ./...` 退出码 = 0
- **Evidence**: 命令输出包含 `PASS` 无 `FAIL`

### AC-3: CLI --help 可用
- **Type**: `rule`
- **Given**: 项目已构建
- **When**: 执行 `go run . --help`
- **Then**: 打印顶级命令帮助，包含 `serve` 和 `version` 子命令说明
- **Pass Condition**: 输出包含 "serve" 和 "version" 子命令
- **Evidence**: 命令输出

### AC-4: version 命令可用
- **Type**: `rule`
- **Given**: 项目已构建
- **When**: 执行 `go run . version`
- **Then**: 输出包含 version、commit、build time 三个字段（值可为占位）
- **Pass Condition**: 输出包含三个字段名
- **Evidence**: 命令输出

### AC-5: serve 子命令可启动 Gin HTTP 服务
- **Type**: `rule`
- **Given**: 配置文件存在且合法
- **When**: 执行 `go run . serve`
- **Then**: 服务在配置的监听地址启动，健康检查端点可访问
- **Pass Condition**: `curl http://localhost:{port}/health` 返回 200 和 `{"status":"ok"}`
- **Evidence**: 服务日志 + curl 响应

### AC-6: 优雅关闭
- **Type**: `rule`
- **Given**: Gin 服务正在运行
- **When**: 发送 `SIGINT`（Windows 下 Ctrl+C）
- **Then**: HTTP server 在 10 秒内完成 Shutdown，进程退出码为 0
- **Pass Condition**: 日志包含优雅关闭相关信息且进程正常退出
- **Evidence**: 服务日志

### AC-7: 日志系统正常
- **Type**: `rule`
- **Given**: 服务启动并处理过至少一个请求
- **When**: 查看控制台 / 日志文件
- **Then**: 使用 Zap 输出，Access Log 包含 Request ID、方法、路径、状态码、耗时
- **Pass Condition**: 日志格式为 JSON（开发模式可切换为 Console）且包含上述字段
- **Evidence**: 服务日志片段

### AC-8: 跨平台编译
- **Type**: `rule`
- **Given**: Windows 环境和 Linux 环境各一次
- **When**: `CGO_ENABLED=0 GOOS=linux go build ./...` 和本机 `go build ./...`
- **Then**: 两次编译均成功
- **Pass Condition**: 两次编译退出码均为 0
- **Evidence**: 两次命令输出

### AC-9: 架构原则不被破坏（手动依赖注入 + 无全局单例）
- **Type**: `rubric`
- **Dimension**: 手动依赖注入与无全局单例的合规性
- **Scale**: 1-5
- **Anchors**: 1 = 存在全局 DB/Logger/Redis 单例或使用 Wire/Fx/Dig；3 = 部分组件仍有全局可访问变量但业务层已通过构造函数注入；5 = 所有基础设施（Logger、Config、Gin Engine）均通过构造函数逐层注入，无 `var GlobalXxx` 模式，无 DI 框架引入
- **Pass Threshold**: >= 4
- **Evidence**: 代码审查 grep `^var` 与构造函数签名

### AC-10: 目录结构符合模块化单体约定
- **Type**: `rubric`
- **Dimension**: 目录结构规范性
- **Scale**: 1-5
- **Anchors**: 1 = 所有代码混杂在 main.go 与 utils/ 中；3 = 有 cmd/internal 分层但 internal 下未按职责拆分；5 = cmd/{app}/main.go 作为入口，internal/config、internal/logger、internal/http 等基础设施按职责独立，modules/{name} 为业务模块预留
- **Pass Threshold**: >= 4
- **Evidence**: 仓库目录树

### AC-11: 错误处理质量
- **Type**: `rubric`
- **Dimension**: 显式错误处理与无静默忽略
- **Scale**: 1-5
- **Anchors**: 1 = 大量 `_ = err` 或 `defer x.Close()` 忽略错误；3 = 主要初始化路径正确处理错误，少量 defer 关闭忽略；5 = 所有返回 error 的调用均显式处理，defer Close 的错误按需记录或显式忽略并加注释，无 `log.Fatal`
- **Pass Threshold**: >= 4
- **Evidence**: `go vet ./...` + 人工代码检查

### AC-12: 代码注释与可读性
- **Type**: `rubric`
- **Dimension**: 公共 API 文档与代码可读性
- **Scale**: 1-5
- **Anchors**: 1 = 无任何注释；3 = 关键结构体和函数有简单注释；5 = 所有导出类型、函数、包均有 godoc 注释，命名清晰无缩写
- **Pass Threshold**: >= 3
- **Evidence**: `go doc ./...` 输出 + 源码抽样

## Open Questions
- [ ] Go 具体版本号待实现时探测并在 go.mod 锁定（假设 >= 1.21）。
- [ ] 日志文件输出路径是否在 Phase 1 就需要实现，还是仅控制台输出（倾向仅控制台，Phase 2 再扩展）。
- [ ] 配置文件格式仅 YAML 还是同时支持 JSON/TOML（倾向仅 YAML，符合 project.md 中 `config.yaml` 默认值）。
- [ ] `cmd/` 下入口命名：当前只有 `serve`，是采用 `cmd/service/main.go` 还是直接 `cmd/serve/main.go`（倾向 `cmd/service/main.go`，为后续 worker/consumer 独立可执行文件预留 `cmd/worker/main.go` 入口位）。
