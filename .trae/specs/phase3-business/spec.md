# go-service-kit Phase 3 业务模块 - 需求规格文档

## Overview
- **Summary**: 创建 `system` 和 `user` 两个示例业务模块，实现 Handler / Service / Repository 三层架构、GORM Model、CRUD、分页、参数验证、统一错误处理、业务单元测试。所有业务代码遵循 Phase 1/2 确立的手动依赖注入架构。
- **Purpose**: 将 Phase 1 核心框架 + Phase 2 DB/Redis 基础设施串联起来，交付一个可运行的模块化单体骨架。后续 Phase 4 Worker/Consumer、Phase 5 监控、Phase 6 部署 都将基于本阶段的业务分层继续向上叠加。
- **Target Users**: 后端开发团队，他们需要看到一个"完整可运行"的 Go 服务骨架，以便复制模块模板快速开发新模块。

## Goals
- 创建 `modules/system` 模块：服务器信息查询（运行时间、Version、Go 版本、DB 状态）。
- 创建 `modules/user` 模块：用户 CRUD + 分页查询 + 创建时参数验证 + 邮箱唯一约束。
- 严格遵守 Handler → Service → Repository 分层，每层只依赖下一层，不跨层调用。
- **业务逻辑不依赖 Gin Context**（架构原则 #5）。Service 和 Repository 层接收普通 Go struct，不接收 `*gin.Context`。
- **手动依赖注入**：所有 Service 通过构造函数接收 `*db.DB` / `*redis.Client` 等依赖。Repository 接收 `*gorm.DB`。Handler 接收 Service。
- 使用 golang-migrate 新增 user 表迁移文件。
- 为 Service / Repository / Handler 编写单元测试，覆盖 CRUD 主链路。
- Phase 1 + Phase 2 所有验收标准保持通过（向后兼容）。

## Non-Goals
- **本轮不实现**：Phase 4 Worker/Consumer（后台任务、消息队列消费）。
- **本轮不实现**：Phase 5 监控（Prometheus、Swagger、OpenTelemetry）。
- **本轮不实现**：Phase 6 部署（Dockerfile、CI、Makefile）。
- **本轮不实现**：认证鉴权（JWT、中间件 auth）。
- **本轮不实现**：缓存层（Redis Cache / Cache-Aside）。
- **本轮不实现**：关联查询 / 复杂事务（多表 join、嵌套事务）。
- **本轮不实现**：WebSocket / SSE。
- **本轮不实现**：微服务化、分布式追踪、消息队列。
- **不引入依赖注入框架**（与 Phase 1/2 一致）。

## Background & Context
- Phase 1 已交付：cmd/service/main.go 入口，internal/{command,config,http,logger}，pkg/response。手动依赖注入架构确立。
- Phase 2 已交付：internal/db (GORM + 连接池 + Close + RunInTx)，internal/redis (可关闭模式)，internal/migrate，migrations/000001_init.*。手动依赖注入架构扩展到基础设施层。
- Phase 3 是业务模块层，**必须严格沿用**已确立的架构约束：
  1. 手动依赖注入，不使用 Wire/Fx/Dig。
  2. 不允许全局 DB、Redis、Logger 单例（modules 下也不允许）。
  3. 业务逻辑不能依赖 Gin Context（Service/Repository 层禁止 `*gin.Context` 参数）。
  4. 配置统一由 Viper 加载，业务层不直接依赖 Viper。
  5. 组件按需初始化（serve 子命令内组装，不预初始化）。
- project.md 第三章明确业务模块目录约定：
  ```
  modules/{module}/handler
  modules/{module}/service
  modules/{module}/repository
  modules/{module}/model
  modules/{module}/routes.go
  ```

## 业务模块设计

### system 模块
- **职责**: 提供服务器运行时信息查询，展示 Version、Go 版本、运行时间、DB 就绪状态等。
- **为什么选 system**: 让 Phase 2 的 DB Ping 真实被业务层复用（不只是 health/ready 端点）。实现极简，适合作为模块模板。
- **API**: `GET /api/v1/system/info` 返回 JSON。
- **Service**: 无 DB 写入操作，读取配置 Version + runtime stats。
- **Repository**: 无 GORM 表（可选：调用 db.DB.Ping）。

### user 模块
- **职责**: 完整 CRUD + 分页查询。
- **Model**: User 表字段 `id (PK), name, email (unique), created_at, updated_at`。
- **API**:
  - `GET /api/v1/users?page=1&size=10` 分页列表
  - `GET /api/v1/users/:id` 详情
  - `POST /api/v1/users` 创建（验证 name 必填、email 必填且格式合法、email 唯一）
  - `PUT /api/v1/users/:id` 更新
  - `DELETE /api/v1/users/:id` 删除
- **Service**: 业务逻辑（验证、调用 Repository、错误映射）。
- **Repository**: GORM 查询封装（Create / FindByID / FindPage / Update / Delete）。
- **Model**: GORM User struct。

## Functional Requirements
- **FR-1**: serve 子命令启动时注册 `/api/v1/system/*` 和 `/api/v1/users/*` 路由组。
- **FR-2**: system 模块 Service 和 Repository 不依赖 Gin Context，所有参数和返回值都是普通 Go struct。
- **FR-3**: user 模块 Service 和 Repository 不依赖 Gin Context。
- **FR-4**: user 模块 Service 通过构造函数接收 `*db.DB`；Repository 通过构造函数接收 `*gorm.DB`。
- **FR-5**: user 模块 Handler 通过构造函数接收 Service。
- **FR-6**: 创建 User 时 email 必填、格式合法、邮箱唯一。
- **FR-7**: 分页查询接受 page / size 参数，默认 page=1, size=10，max size=100。
- **FR-8**: User 不存在时返回 404；邮箱重复时返回 409；参数校验失败返回 400。
- **FR-9**: 错误响应使用 pkg/response 统一格式。
- **FR-10**: golang-migrate 新增 `000002_users.up.sql` / `000002_users.down.sql`。
- **FR-11**: migrations 子命令 up 执行所有 migration（包括 000001 和 000002）。
- **FR-12**: modules/system 和 modules/user 无全局变量。
- **FR-13**: DB 未启用时（enabled=false），业务路由应 503 或跳过初始化（取决于项目规范，倾向：Serve 时 DB disabled 仍能启动，但业务路由调用到 Service 时若需要 DB 则返回 503）。

## Non-Functional Requirements
- **NFR-1**: 业务 Service 层 error 类型化（用 `fmt.Errorf` 带哨兵或自定义 error，便于 Handler 层映射 HTTP 状态码）。
- **NFR-2**: 不允许在业务层使用 panic 作为常规错误处理（架构原则）。
- **NFR-3**: 不允许业务代码持有全局 DB/Redis/Logger 变量（modules 下禁止）。
- **NFR-4**: 公共方法和关键类型需要清晰 godoc 注释。
- **NFR-5**: 保持跨平台编译通过。
- **NFR-6**: go.mod 依赖版本固定。
- **NFR-7**: **Phase 1 + Phase 2 所有验收保持通过**。

## Constraints
- **Technical**:
  - 业务层不能用 Gin Context（架构原则）。
  - 手动依赖注入（架构原则）。
  - 不引入新的外部依赖（除了 golang-migrate 的 driver 可能已在 Phase 2 引入）。
  - GORM v2 + MySQL。
- **Business**:
  - Phase 3 范围严格限定在 business modules，不提前实现 Phase 4/5/6。
  - 验收未通过不得进入 Phase 4。
- **Dependencies**:
  - MySQL 可达（Phase 2 enabled=true 时）。

## Assumptions
- modules 目录已预留（Phase 1 创建时创建过目录）。
- 业务模块的参数验证用 `net/mail` 做邮箱格式校验，不引入专门验证库（避免额外依赖）。
- 分页结构统一封装在 `pkg/pagination` 或每个模块自己实现（倾向：先让 user 模块自己实现，避免过度抽象）。
- DB disabled 时业务路由返回 503 是合理行为（健康检查仍 200）。

## Acceptance Criteria

### AC-P3-1: 向后兼容 Phase 1 + Phase 2
- **Type**: `rule`
- **Given**: Phase 3 所有代码已实现
- **When**: 执行 `go build ./... && go test ./... && go vet ./...`
- **Then**: 全部 exit=0，Phase 1 + Phase 2 原有测试仍然 PASS
- **Pass Condition**: 三个命令退出码均为 0
- **Evidence**: 命令输出

### AC-P3-2: 目录结构符合 project.md 约定
- **Type**: `rule`
- **Given**: modules/system 和 modules/user 已创建
- **When**: 列出目录树
- **Then**: 每个模块有 handler / service / repository / model / routes.go
- **Pass Condition**: `modules/{system,user}/{handler,service,repository,model}` 存在且含 routes.go
- **Evidence**: 目录树

### AC-P3-3: 业务 Service/Repository 不依赖 Gin Context
- **Type**: `rule`
- **Given**: 业务模块已实现
- **When**: grep modules/ 目录
- **Then**: 无 `*gin.Context` 参数出现在 service/ 或 repository/ 层的函数签名
- **Pass Condition**: grep `modules/**/*.go` for `\*gin\.Context` — 无匹配（handler 层除外）
- **Evidence**: grep 结果

### AC-P3-4: 手动依赖注入 + 无全局单例（modules 下）
- **Type**: `rule`
- **Given**: 业务模块已实现
- **When**: grep modules/ 目录
- **Then**: 无全局 `*db.DB` / `*redis.Client` / `*gorm.DB` / `*zap.Logger` 变量
- **Pass Condition**: grep `modules/**/*.go` for `^var.*(\*db\.DB|\*redis\.Client|\*gorm\.DB|\*zap\.Logger)` — 0 匹配
- **Evidence**: grep 结果

### AC-P3-5: User CRUD + 分页可用
- **Type**: `rule`
- **Given**: DB enabled 且 MySQL 可达
- **When**: 调用 POST /api/v1/users → GET /api/v1/users → GET /api/v1/users/:id → PUT /api/v1/users/:id → DELETE /api/v1/users/:id
- **Then**: 全部按预期返回成功状态码
- **Pass Condition**: curl 序列正确返回；CRUD 数据可持久化
- **Evidence**: curl 输出

### AC-P3-6: 参数验证 + 统一错误处理
- **Type**: `rule`
- **Given**: DB enabled
- **When**: POST /api/v1/users 传入空 email / 非法格式 / 重复 email
- **Then**: 分别返回 400 / 400 / 409，统一 response.Response 格式
- **Pass Condition**: 三种错误场景都返回正确 HTTP status + 统一 Response
- **Evidence**: curl 响应体

### AC-P3-7: System info 端点
- **Type**: `rule`
- **Given**: serve 正在运行
- **When**: GET /api/v1/system/info
- **Then**: 返回 Version、Go 版本、运行时间、DB 状态
- **Pass Condition**: 响应 JSON 含 version / go_version / uptime_seconds / db_status 字段
- **Evidence**: curl 输出

### AC-P3-8: golang-migrate 新增 users 迁移
- **Type**: `rule`
- **Given**: migrations 目录
- **When**: 列出 migrations 文件
- **Then**: 存在 `000002_users.up.sql` 和 `000002_users.down.sql`
- **Pass Condition**: 两个文件存在且成对
- **Evidence**: 文件列表

### AC-P3-9: 跨平台编译
- **Type**: `rule`
- **Given**: Windows + Linux
- **When**: 分别编译
- **Then**: 两次均 exit=0
- **Pass Condition**: exit=0
- **Evidence**: 命令输出

### AC-P3-10: 架构合规性（手动 DI + 无全局单例）
- **Type**: `rubric`
- **Dimension**: 业务模块层的架构合规性
- **Scale**: 1-5
- **Anchors**: 1 = 业务层用了全局 DB/Logger 或 Gin Context；3 = 部分函数签名仍有 *gin.Context 参数；5 = 所有 Service/Repository 通过构造函数注入依赖，零 *gin.Context 参数，零全局变量
- **Pass Threshold**: >= 4
- **Evidence**: grep 结果 + 代码审查

### AC-P3-11: 分层清晰度
- **Type**: `rubric`
- **Dimension**: Handler / Service / Repository 分层清晰度
- **Scale**: 1-5
- **Anchors**: 1 = 代码混在一起不分层；3 = 分层但有跨层调用；5 = 严格 Handler→Service→Repository 单向依赖，每层职责单一
- **Pass Threshold**: >= 4
- **Evidence**: 依赖链分析

### AC-P3-12: 单元测试覆盖关键路径
- **Type**: `rubric`
- **Dimension**: 业务层单元测试覆盖
- **Scale**: 1-5
- **Anchors**: 1 = 无测试；3 = 仅部分模块有测试；5 = system/user Service + Repository 层都有测试覆盖 CRUD 主链路 + 错误路径
- **Pass Threshold**: >= 4
- **Evidence**: `go test -cover ./modules/...` 输出

## Open Questions
- [ ] 参数验证是否引入专门验证库（validator/v10）？倾向用 `net/mail` 做邮箱，手写简单字段校验，避免额外依赖。
- [ ] User 密码字段？Phase 3 暂不涉及认证，只做 name + email 基本字段。
- [ ] DB disabled 时业务路由 503 还是直接 panic？倾向在 Handler 构造时若 Service 构造函数需要 DB 且 DB 为 nil，返回构造错误（serve 启动失败）。但 Project rule 要求 DB disabled 时 serve 能启动。解法：Service 构造函数接收 DB 指针，nil 时各方法返回"服务不可用"错误，Handler 映射为 503。
- [ ] 是否创建 pkg/pagination 包？先让 user 模块自己实现，避免过度抽象。
