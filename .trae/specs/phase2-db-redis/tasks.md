# go-service-kit Phase 2 MySQL + Redis - 实现计划

## Task 1: 扩展 Config — DB 和 Redis 配置结构
- **Status**: `pending`
- **Priority**: high
- **Depends On**: None
- **Description**:
  - 在 `internal/config/config.go` 中新增 `DatabaseOptions` 和 `RedisOptions`。
  - `DatabaseOptions`: Enabled、DSN、MaxOpenConns、MaxIdleConns、ConnMaxLifetime、AutoMigrate（bool，Phase 2 可设为 false）。
  - `RedisOptions`: Enabled、Addr、Password、DB。
  - `Load()` 函数中新增默认值 + env 前缀 `APP_DB_` / `APP_REDIS_`。
  - 新增 `Validate()` 检查 Enabled=true 时必填字段（DSN / Addr）。
  - 更新 `configs/config.sample.yaml` 和 `configs/config.yaml`。
  - **向后兼容**: DB.Enabled=false / Redis.Enabled=false 为默认值，Phase 1 配置文件不受影响。
- **Acceptance Criteria Addressed**: AC-P2-1（向后兼容）, AC-P2-3, AC-P2-5
- **Test Requirements**:
  - `rule` TR-1.1: 默认 DB.Enabled=false, Redis.Enabled=false 时 Load 成功
  - `rule` TR-1.2: DB.Enabled=true 但无 DSN 时 Validate 返回错误
  - `rule` TR-1.3: 环境变量 `APP_DB_DSN` 覆盖 yaml
  - `rubric` TR-1.4: 向后兼容性；scale 1-5；anchors 1=破坏 Phase 1 配置/3=Phase 1 配置仍能 load 但有警告/5=Phase 1 配置直接能用，默认 DB/Redis disabled；threshold >= 4；evidence=Phase 1 配置文件 load 测试

---

## Task 2: internal/db — GORM MySQL 封装 + 连接池 + Close
- **Status**: `pending`
- **Priority**: high
- **Depends On**: Task 1
- **Description**:
  - 创建 `internal/db/db.go`：
    - `New(cfg config.DatabaseOptions, logger *zap.Logger) (*DB, error)` — 注入式构造；内部调用 `gorm.Open(mysql.Open(dsn), &gorm.Config{})`；配置连接池 `sql.DB().SetMaxOpenConns/SetMaxIdleConns/SetConnMaxLifetime`。
    - `type DB struct { *gorm.DB; closable *sql.DB }`（包装 gorm.DB + 底层 *sql.DB 用于 Close）。
    - `func (d *DB) Close() error` — 关闭底层 *sql.DB。
    - `func (d *DB) Ping(ctx context.Context) error` — 健康检查。
  - **无全局变量**：DB 包只导出构造函数，不设 `DefaultDB` 或全局实例。
  - New 内部 Ping 成功才返回，否则返回 error。
- **Acceptance Criteria Addressed**: AC-P2-2, AC-P2-3, AC-P2-9, AC-P2-11
- **Test Requirements**:
  - `rule` TR-2.1: DB 包无 `var.*gorm.DB` 全局变量（grep 验证）
  - `rule` TR-2.2: Close 方法存在且能正常调用
  - `rubric` TR-2.3: 手动依赖注入；scale 1-5；anchors 1=全局 DB/3=构造函数注入但有全局便捷方法/5=完全注入无全局；threshold >= 4；evidence=grep + 构造函数签名

---

## Task 3: internal/redis — go-redis 封装 + Close
- **Status**: `pending`
- **Priority**: high
- **Depends On**: Task 1
- **Description**:
  - 创建 `internal/redis/redis.go`：
    - `New(cfg config.RedisOptions) (*Client, error)` — 注入式构造；内部 `go-redis.NewClient(&redis.Options{Addr, Password, DB})`。
    - `type Client struct { *redis.Client }`（包装）。
    - `func (c *Client) Close() error` — 关闭底层 Redis 连接。
    - `func (c *Client) Ping(ctx context.Context) error` — 健康检查。
    - **关键约束**：Redis.Enabled=false 时 `New` 返回 `nil, nil`，不初始化、不阻塞调用方。
  - **无全局变量**。
- **Acceptance Criteria Addressed**: AC-P2-4, AC-P2-5, AC-P2-9, AC-P2-11
- **Test Requirements**:
  - `rule` TR-3.1: Redis.Enabled=false 时 New 返回 nil 不报错
  - `rule` TR-3.2: Redis 包无 `var.*redis.Client` 全局变量（grep 验证）
  - `rule` TR-3.3: Close 方法存在

---

## Task 4: internal/migrate — golang-migrate 封装
- **Status**: `pending`
- **Priority**: medium
- **Depends On**: Task 2
- **Description**:
  - 创建 `internal/migrate/migrate.go`：
    - `Run(cfg config.DatabaseOptions, direction string, steps int) error`。
    - 内部调用 `migrate.New("file://migrations", fmt.Sprintf("mysql://..."))`，然后 Up() / Down()。
  - SQL 驱动连接串格式参考 golang-migrate mysql driver：`mysql://user:pass@tcp(host:port)/dbname`。
  - 从 config.DatabaseOptions.DSN 解析出各部分（或用额外 driver URL 配置）。
- **Acceptance Criteria Addressed**: AC-P2-7
- **Test Requirements**:
  - `rule` TR-4.1: Run 函数接受 direction 参数（up/down），可编译通过

---

## Task 5: migrations/ 目录 + 初始 SQL 文件
- **Status**: `pending`
- **Priority**: medium
- **Depends On**: None
- **Description**:
  - 创建 `migrations/` 目录。
  - 创建 `000001_init.up.sql` 和 `000001_init.down.sql`：
    - up：创建一个最小占位表，用于验证 golang-migrate 流程（例 `CREATE TABLE health (id INT PRIMARY KEY)`）。
    - down：DROP 该表。
  - **只做验证用**，Phase 3 有业务模型时再新增 Migration。
- **Acceptance Criteria Addressed**: AC-P2-7
- **Test Requirements**:
  - `rule` TR-5.1: migrations 目录存在，含 up/down 成对文件

---

## Task 6: 更新 /ready 端点 — 真实 DB/Redis 检查
- **Status**: `pending`
- **Priority**: high
- **Depends On**: Task 2, Task 3
- **Description**:
  - 修改 `internal/http/server.go`：
    - Server 新增 `db *db.DB` 和 `redis *redis.Client` 可选字段（enabled 时非 nil）。
    - `New(cfg, logger, db, redis) *Server` 构造函数增加两个可选参数。
    - 新增 `SetInfra(db, redis)` 或改为构造函数参数注入（后者更符合 Phase 1 架构）。
    - readyHandler 改为异步检查：DB.Enabled 时 Ping；Redis.Enabled 时 Ping；任一失败则 ready 返回非 ready 状态 + 详情。
    - ready 响应体：`{"status": "ready", "checks": {"db": "ok|fail|disabled", "redis": "ok|fail|disabled"}}`。
  - **向后兼容**: DB/Redis 全部 disabled 时 ready 应与 Phase 1 行为一致（status=ready）。
- **Acceptance Criteria Addressed**: AC-P2-6, AC-P2-1
- **Test Requirements**:
  - `rule` TR-6.1: DB/Redis 都 disabled 时 ready 返回 status=ready（向后兼容 Phase 1）
  - `rule` TR-6.2: DB/Redis 都 enabled 且可达时 checks 两个字段都为 ok
  - `rule` TR-6.3: 任一不可达时 ready 整体失败并反映哪个组件失败

---

## Task 7: 更新 serve 子命令 — DB/Redis 初始化 + 优雅关闭链路
- **Status**: `pending`
- **Priority**: high
- **Depends On**: Task 1, Task 2, Task 3, Task 6
- **Description**:
  - 修改 `internal/command/serve.go` RunE：
    - 加载 config 后，新增 DB.Enabled 判断：启用则 `db.New(cfg, logger)`；失败则向上返回 error（serve 退出非零）。
    - 新增 Redis.Enabled 判断：启用则 `redis.New(cfg)`；失败则向上返回 error。
    - 将 db / redis 注入 http.New()。
    - 优雅关闭 defer 顺序调整：Logger.Sync 移到最后，先 HTTP Shutdown → Redis Close → DB Close。
    - 任一 Close 失败只记录 warn 日志，不改变退出码。
- **Acceptance Criteria Addressed**: AC-P2-3, AC-P2-4, AC-P2-5, AC-P2-9, AC-P2-11, AC-P2-1
- **Test Requirements**:
  - `rule` TR-7.1: DB.Enabled=false, Redis.Enabled=false 时 serve 正常启动（向后兼容 Phase 1）
  - `rule` TR-7.2: DB.Enabled=true 但 MySQL 不可达时 serve 返回非零退出码
  - `rule` TR-7.3: Redis.Enabled=true 但 Redis 不可达时 serve 返回非零退出码
  - `rule` TR-7.4: 优雅关闭顺序正确（日志输出链路验证）

---

## Task 8: 新增 migrate 子命令
- **Status**: `pending`
- **Priority**: medium
- **Depends On**: Task 4, Task 5
- **Description**:
  - 修改 `internal/command/root.go`：`NewRootCmd` 中 `root.AddCommand(newMigrateCmd(configPath))`。
  - 创建 `internal/command/migrate.go`：
    - `migrate` 子命令含 `up` 和 `down` 两个子命令。
    - 内部调用 `migrate.Run(cfg, "up", 0)` 或 `migrate.Run(cfg, "down", 1)`。
    - 失败时向上返回 error。
- **Acceptance Criteria Addressed**: AC-P2-7
- **Test Requirements**:
  - `rule` TR-8.1: `go run . --help` 含 migrate 子命令
  - `rule` TR-8.2: `go run . migrate --help` 含 up / down 子命令

---

## Task 9: 事务辅助函数
- **Status**: `pending`
- **Priority**: medium
- **Depends On**: Task 2
- **Description**:
  - 在 `internal/db/db.go` 或新建 `pkg/dbutil/tx.go`：
    - `RunInTx(ctx context.Context, d *DB, fn func(tx *gorm.DB) error) error`。
    - 内部 `d.DB.WithContext(ctx).Transaction(fn)`。
  - 确保传入的 `d *DB` 是构造函数注入的实例，不是全局。
- **Acceptance Criteria Addressed**: AC-P2-8
- **Test Requirements**:
  - `rule` TR-9.1: RunInTx 回调返回 nil 时事务成功
  - `rule` TR-9.2: RunInTx 回调返回 error 时事务回滚（可通过 mock 或 sqlite 内存 DB 验证）

---

## Task 10: 单元测试 + 向后兼容验证
- **Status**: `pending`
- **Priority**: high
- **Depends On**: Task 1–9
- **Description**:
  - 扩展 `internal/config/config_test.go`：新增 DB/Redis 配置加载 + env 覆盖 + Validate 测试。
  - 创建 `internal/db/db_test.go`：构造函数（enabled=false 路径 / enabled=true 模拟），Close/Ping 测试。
  - 创建 `internal/redis/redis_test.go`：构造函数 enabled=false 路径测试。
  - 扩展 `internal/http/server_test.go`：Server 构造函数增加 db/redis nil 时向后兼容 ready 端点。
  - **向后兼容验证**：Phase 1 原有所有测试仍然 PASS；`go vet ./...` 0 警告。
- **Acceptance Criteria Addressed**: AC-P2-1, AC-P2-12
- **Test Requirements**:
  - `rule` TR-10.1: 全部测试 exit=0，Phase 1 原有测试仍然 PASS
  - `rule` TR-10.2: `go vet ./...` 0 警告
  - `rubric` TR-10.3: 向后兼容性；scale 1-5；anchors 1=Phase 1 测试大面积失败/3=Phase 1 部分测试失败/5=Phase 1 全部测试 PASS，Phase 2 新测试覆盖关键路径；threshold >= 4；evidence=测试输出

---

## Task 11: 跨平台编译 + 向后兼容最终验收
- **Status**: `pending`
- **Priority**: high
- **Depends On**: Task 1–10
- **Description**:
  - Windows 本机：`go build ./... && go test ./... && go vet ./...`。
  - Linux 交叉编译：`CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build`。
  - 向后兼容：`configs/config.yaml` 默认 DB/Redis disabled，serve 正常启动，health/ready 正常。
  - 架构合规 grep：无全局 DB/Redis 变量。
- **Acceptance Criteria Addressed**: AC-P2-1, AC-P2-10, AC-P2-11
- **Test Requirements**:
  - `rule` TR-11.1: 全部命令 exit=0
  - `rule` TR-11.2: 默认配置（DB/Redis disabled）serve 启动成功，Phase 1 所有验收保持通过
  - `rubric` TR-11.3: 架构合规性；scale 1-5；anchors 1=有全局单例/3=部分/5=完全构造函数注入无全局；threshold >= 4；evidence=grep

---

## Task 12: 最终验收 + 独立审查
- **Status**: `pending`
- **Priority**: high
- **Depends On**: Task 1–11
- **Description**:
  - 汇总 Phase 2 所有 AC 的真实命令输出证据。
  - 启动独立 Reviewer（fresh context）执行完整 Phase 2 审查 + 向后兼容 Phase 1 检查。
- **Acceptance Criteria Addressed**: AC-P2-1 ~ AC-P2-12
- **Test Requirements**:
  - `rule` TR-12.1: 独立审查 exit=pass
  - `rubric` TR-12.2: 向后兼容 + 架构 + 质量 综合评分 >= 4
