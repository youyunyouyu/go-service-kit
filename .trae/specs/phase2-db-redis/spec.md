# go-service-kit Phase 2 MySQL + Redis - 需求规格文档

## Overview
- **Summary**: 在 Phase 1 核心基础框架之上，引入 GORM MySQL、连接池、数据库健康检查、go-redis 客户端、Redis 健康检查、SQL Migration、事务支持。所有新增基础设施遵循 Phase 1 已确立的手动依赖注入架构。
- **Purpose**: 为 Phase 3 业务模块提供数据访问层底座；同时在 Phase 1 已经通过的 `/ready` 端点中增加真实的 DB/Redis 就绪检查。
- **Target Users**: 后端开发团队，他们需要在 Phase 3 写业务模块时能直接注入 DB、Redis、事务对象进行 CRUD 和缓存操作。

## Goals
- 引入 `internal/db` 包封装 GORM MySQL，通过构造函数注入，无全局单例。
- 建立连接池配置（MaxOpenConns / MaxIdleConns / ConnMaxLifetime）。
- 引入 `internal/redis` 包封装 go-redis，通过构造函数注入。
- DB 和 Redis 都支持 Ping 健康检查，且都有 Close 方法。
- Redis 必须可关闭，配置关闭时不阻塞 serve 子命令启动。
- 引入 SQL Migration（用 golang-migrate/migrate），支持 `go run . migrate up/down` 子命令。
- 提供事务辅助函数 `RunInTx(ctx, *gorm.DB, func(tx *gorm.DB) error) error`。
- Phase 1 的 `/ready` 端点扩展为真实检查 DB + Redis（可独立开关）。
- Phase 1 所有验收标准保持通过（向后兼容）。

## Non-Goals
- **本轮不实现**：具体的业务模型（User/System 等），那是 Phase 3 的事。
- **本轮不实现**：Worker / Consumer、业务队列消费、分布式锁。
- **本轮不实现**：PostgreSQL、SQLite 等其他数据库，本轮只支持 MySQL。
- **本轮不实现**：Redis 集群、Sentinel、读写分离。
- **本轮不实现**：数据库中间件（慢查询日志、审计日志、分库分表）。
- **本轮不实现**：Prometheus 指标、OpenTelemetry tracing、Swagger 文档。
- **不引入依赖注入框架**（与 Phase 1 一致）。

## Background & Context
- Phase 1 已交付并独立审查 pass：cmd/service/main.go 入口，internal/{command,config,http,logger}，pkg/response。所有组件均通过构造函数注入，无全局单例，无 log.Fatal，手动依赖注入。
- Phase 2 的新增包 **必须沿用 Phase 1 的架构原则**：
  1. 手动依赖注入，不使用 Wire/Fx/Dig。
  2. 不允许全局 DB、Redis 单例。
  3. 基础设施通过构造函数注入。
  4. 配置统一由 Viper 加载，但业务层不直接依赖 Viper。
- project.md 第六章执行规则同样适用于 Phase 2：
  1. 先制定实施计划。
  2. 不得提前实现 Phase 3。
  3. 完成后执行编译、测试、静态检查。
  4. 输出真实测试结果。
  5. 等待用户验收后再开始下一阶段。

## Functional Requirements
- **FR-1**: serve 子命令在配置启用 DB 时，初始化 GORM MySQL 连接并 Ping；连接失败时返回非零退出码。
- **FR-2**: serve 子命令在配置启用 Redis 时，初始化 go-redis 客户端并 Ping；连接失败时返回非零退出码。
- **FR-3**: DB 连接支持连接池配置（MaxOpenConns、MaxIdleConns、ConnMaxLifetime）。
- **FR-4**: DB 提供 `io.Closer` 风格的 Close 方法，支持优雅关闭。
- **FR-5**: Redis 提供 Close 方法，支持优雅关闭。
- **FR-6**: Redis 必须可关闭：配置 `enabled: false` 时，Redis 不被初始化、不阻塞启动、不参与优雅关闭。
- **FR-7**: `GET /ready` 端点：DB 启用时检查 DB Ping；Redis 启用时检查 Redis Ping；任一配置为 disabled 时跳过。
- **FR-8**: 新增 `migrate` 子命令：`migrate up` 执行所有 pending SQL Migration；`migrate down` 回滚一步。
- **FR-9**: SQL Migration 文件放在 `migrations/` 目录，遵循 golang-migrate 约定（如 `000001_init.up.sql` / `000001_init.down.sql`）。
- **FR-10**: 事务支持：提供 `RunInTx(ctx, *gorm.DB, func(tx *gorm.DB) error) error` 辅助函数，业务层在其中使用 `tx` 完成操作，不持有全局 DB。
- **FR-11**: serve 子命令优雅关闭时，按顺序关闭：HTTP Server → Redis → DB → Logger。
- **FR-12**: DB 配置支持环境变量覆盖（`DB_DSN`、`DB_MAX_OPEN_CONNS` 等，前缀 `APP_DB_` / `APP_REDIS_`）。

## Non-Functional Requirements
- **NFR-1**: DB 和 Redis 初始化失败时，serve 子命令返回非零退出码并打印错误到 stderr；不得 panic。
- **NFR-2**: DB 和 Redis Close 错误在优雅关闭阶段只记录日志，不改变退出码（关闭阶段已经在退出流程）。
- **NFR-3**: 所有 error 显式处理；禁止忽略初始化错误（errcheck 通过）。
- **NFR-4**: 禁止使用全局 DB / Redis 变量；所有业务层通过构造函数接收实例。
- **NFR-5**: 公共方法和关键接口需要清晰注释（godoc 风格）。
- **NFR-6**: 不进行没有实际用途的抽象；事务辅助函数只在业务层有明确使用场景时再定义（本轮先提供，等 Phase 3 使用）。
- **NFR-7**: 保持跨平台开发能力，Windows 和 Linux 编译均应通过。
- **NFR-8**: go.mod 依赖版本固定，所有新增依赖（gorm、mysql driver、go-redis、golang-migrate）锁定具体版本。
- **NFR-9**: **Phase 1 所有验收标准保持通过**。Phase 2 的改动不得破坏 Phase 1 已通过的编译、测试、vet、CLI、serve、health、跨平台编译、架构合规等验收。

## Constraints
- **Technical**:
  - GORM v2 官方 + MySQL Driver（`gorm.io/driver/mysql`）。
  - go-redis v9（`github.com/redis/go-redis/v9`）。
  - golang-migrate CLI + Go library（`github.com/golang-migrate/migrate/v4`，同时需要 MySQL driver）。
  - 手动依赖注入，不使用 Wire/Fx/Dig。
  - MySQL 5.7+ 或 8.0+，go-redis v8 兼容 Redis 6+。
- **Business**:
  - 不引入 Phase 3 的业务模型；Migration 文件可以为空或仅建一个占位表（如 `schema_migrations` 是 golang-migrate 自动维护的）。
  - 验收未通过不得进入 Phase 3。
- **Dependencies**:
  - 开发机器可以连接到 MySQL 和 Redis（如果没有，单元测试通过 httptest 和连接池配置验证；集成测试可通过 Docker 临时启动）。

## Assumptions
- 用户开发环境可能没有常驻 MySQL / Redis；Phase 2 的单元测试会使用 `DB.Enabled=false` / `Redis.Enabled=false` 路径，或使用 sqlite for gorm 做纯逻辑测试（可选优化）。
- Migration 文件由 golang-migrate 管理；`migrate` 子命令是可选的，用户也可以使用 `migrate` CLI 直接操作。
- 事务辅助函数 `RunInTx` 本轮先提供，Phase 3 业务模块实际使用。
- serve 子命令的 DB/Redis 初始化在 Serve 前串行执行；任一失败整个 serve 终止。

## Acceptance Criteria

### AC-P2-1: Phase 1 验收标准保持通过（向后兼容）
- **Type**: `rule`
- **Given**: Phase 2 所有代码已实现
- **When**: 执行 `go build ./... && go test ./... && go vet ./...`
- **Then**: 全部 exit=0，Phase 1 原有测试仍然 PASS
- **Pass Condition**: 三个命令退出码均为 0
- **Evidence**: 命令输出

### AC-P2-2: DB 构造函数注入 + 连接池配置
- **Type**: `rule`
- **Given**: `internal/db` 包已创建
- **When**: 用连接池配置（MaxOpenConns / MaxIdleConns / ConnMaxLifetime）构造 DB
- **Then**: 返回一个可 Close 的 DB 对象；无全局 `*gorm.DB` 变量
- **Pass Condition**: `internal/db` 包编译通过且 `New(cfg)` 返回值实现 Close；grep `^var.*gorm\.DB` 无匹配
- **Evidence**: 代码 + grep

### AC-P2-3: DB 启用时 serve 启动并 Ping
- **Type**: `rule`
- **Given**: 配置 `db.enabled: true` 且 MySQL 可达
- **When**: 执行 `go run . serve`
- **Then**: DB Ping 成功后才启动 HTTP 服务；如果 MySQL 不可达，serve 返回非零退出码
- **Pass Condition**: Ping 失败时 exit ≠ 0
- **Evidence**: serve 子命令 RunE 错误处理链路

### AC-P2-4: Redis 构造函数注入 + 可关闭
- **Type**: `rule`
- **Given**: `internal/redis` 包已创建
- **When**: 构造 Redis 客户端
- **Then**: 返回一个可 Close 的客户端；无全局变量
- **Pass Condition**: grep `^var.*redis\.Client` 无匹配
- **Evidence**: grep

### AC-P2-5: Redis 可关闭且配置 disabled 时不阻塞启动
- **Type**: `rule`
- **Given**: 配置 `redis.enabled: false`
- **When**: 执行 `go run . serve`
- **Then**: Redis 不被初始化，serve 正常启动
- **Pass Condition**: 启动日志中无 Redis 相关 Ping 输出；HTTP 服务在 1 秒内就绪
- **Evidence**: 启动日志

### AC-P2-6: /ready 端点扩展真实检查
- **Type**: `rule`
- **Given**: DB 和 Redis 均启用且可达
- **When**: 请求 `GET /ready`
- **Then**: 响应 JSON 包含 DB 和 Redis 的健康状态；任一不可达整个 ready 返回失败状态
- **Pass Condition**: JSON 含 `db` 和 `redis` 字段；任 Ping 失败时 ready 整体失败
- **Evidence**: curl 响应体

### AC-P2-7: golang-migrate 集成
- **Type**: `rule`
- **Given**: `migrations/` 目录存在 SQL 文件
- **When**: 执行 `go run . migrate up`
- **Then**: 所有 pending migration 执行成功
- **Pass Condition**: exit=0 且 golang-migrate 维护的 `schema_migrations` 表记录最新版本
- **Evidence**: migrate 子命令输出

### AC-P2-8: 事务辅助函数
- **Type**: `rule`
- **Given**: 业务代码调用事务辅助函数
- **When**: 回调返回 nil
- **Then**: 事务提交；当回调返回 error 时事务回滚
- **Pass Condition**: 单元测试覆盖提交和回滚两种路径
- **Evidence**: `internal/db` 或 `pkg/dbutil` 包测试

### AC-P2-9: 优雅关闭顺序
- **Type**: `rule`
- **Given**: DB 和 Redis 均启用，serve 正在运行
- **When**: 发送 SIGINT
- **Then**: 按 HTTP Server → Redis → DB → Logger 的顺序关闭
- **Pass Condition**: serve 子命令日志包含每条组件的关闭信息
- **Evidence**: 日志输出

### AC-P2-10: 跨平台编译
- **Type**: `rule`
- **Given**: Windows 和 Linux 各一次
- **When**: 分别执行 `go build ./...`（本机）和 `CGO_ENABLED=0 GOOS=linux go build`
- **Then**: 两次均 exit=0
- **Pass Condition**: 两次编译退出码均为 0
- **Evidence**: 命令输出

### AC-P2-11: 架构原则（手动依赖注入 + 无全局单例）
- **Type**: `rubric`
- **Dimension**: 新增基础设施的架构合规性
- **Scale**: 1-5
- **Anchors**: 1 = 新增全局 DB/Redis 单例或引入 Wire/Fx/Dig；3 = 部分组件仍有全局可访问变量但业务层已通过构造函数注入；5 = DB/Redis/Migrate 全部通过构造函数注入，无 `var GlobalXxx` 模式
- **Pass Threshold**: >= 4
- **Evidence**: grep `^var` 与构造函数签名

### AC-P2-12: 错误处理质量
- **Type**: `rubric`
- **Dimension**: DB/Redis 初始化与关闭阶段的显式错误处理
- **Scale**: 1-5
- **Anchors**: 1 = 大量 `_ = err` 或 `defer Close()` 忽略错误；3 = 初始化阶段正确处理错误，关闭阶段少量忽略；5 = 所有 error 显式处理，关闭阶段忽略有注释说明
- **Pass Threshold**: >= 4
- **Evidence**: `go vet ./...` + 人工代码检查

## Open Questions
- [ ] MySQL 开发环境是否可达？单元测试使用 `DB.Enabled=false` 路径可在无 MySQL 环境下通过，但集成测试需要真实 MySQL。实现时如果不可达，提供 Docker Compose 脚本作为可选测试方式。
- [ ] SQL Migration 文件的初始状态：Phase 2 不引入业务模型，是否创建一个空 Migration（仅 `CREATE TABLE` 测试表）？倾向创建一个最小 Migration 验证流程。
- [ ] golang-migrate 集成方式：在 `internal/migrate` 包中封装，然后添加 `migrate` 子命令到 root.go？倾向后者，方便 `go run . migrate up`。
