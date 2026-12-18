# go-service-kit Phase 3 业务模块 - 实现计划

## Task 1: 创建业务模块目录骨架
- **Status**: `pending`
- **Priority**: high
- **Depends On**: None
- **Description**:
  - 创建 `modules/system/{handler,service,repository,model}` 和 `modules/user/{handler,service,repository,model}` 目录。
  - 创建各包的 `package xxx` 占位文件 + godoc 注释（避免空目录导致 go build 报错）。
  - 严格遵守 project.md 第三章约定。
- **Acceptance Criteria Addressed**: AC-P3-2
- **Test Requirements**:
  - `rule` TR-1.1: 目录树符合约定，`go build ./...` 不报错

---

## Task 2: User GORM Model + Migration
- **Status**: `pending`
- **Priority**: high
- **Depends On**: Task 1
- **Description**:
  - `modules/user/model/user.go`：定义 `User struct { ID uint; Name string; Email string; CreatedAt time.Time; UpdatedAt time.Time }` + 邮箱唯一索引。
  - `migrations/000002_users.up.sql`：CREATE TABLE users（与 GORM struct 字段对齐）。
  - `migrations/000002_users.down.sql`：DROP TABLE users。
- **Acceptance Criteria Addressed**: AC-P3-8
- **Test Requirements**:
  - `rule` TR-2.1: User Model 有 godoc 注释
  - `rule` TR-2.2: up/down 文件成对存在

---

## Task 3: User Repository + Service + Handler + Routes
- **Status**: `pending`
- **Priority**: high
- **Depends On**: Task 2
- **Description**:
  - **Repository** `modules/user/repository/repository.go`：
    - `type Repository struct { db *gorm.DB }`
    - `New(db *gorm.DB) *Repository`
    - `Create(ctx, user) (User, error)` — 返回创建后的 user + 错误
    - `FindByID(ctx, id) (*User, error)` — 不存在返回特定错误
    - `FindPage(ctx, page, size) ([]User, int64, error)` — 返回列表 + 总数（用于分页）
    - `Update(ctx, id, updates) (*User, error)`
    - `Delete(ctx, id) error`
    - `FindByEmail(ctx, email) (*User, error)` — 用于 Service 层检查邮箱唯一
  - **Service** `modules/user/service/service.go`：
    - `type Service struct { repo *Repository }`
    - `New(repo *Repository) *Service` — 构造函数注入 Repository
    - **重要约束**: Service 的所有方法参数都**不包含** `*gin.Context`，只接收普通 struct / 基本类型
    - `CreateUser(ctx, CreateUserRequest) (User, error)` — 内部调用 email 校验 + FindByEmail 唯一检查 + repo.Create
    - `GetUser(ctx, id) (User, error)` — 不存在返回 UserNotFound 哨兵
    - `ListUsers(ctx, page, size) (ListUserResponse, error)` — 返回 items + total + page + size
    - `UpdateUser(ctx, id, UpdateUserRequest) (User, error)`
    - `DeleteUser(ctx, id) error`
    - 定义可哨兵错误：var (UserNotFound, EmailConflict, InvalidEmail, InvalidName ...)
  - **Handler** `modules/user/handler/handler.go`：
    - `type Handler struct { svc *Service }`
    - `New(svc *Service) *Handler`
    - Handler 方法接收 `*gin.Context`（Handler 层可以用），解析 query/path/body，调用 Service，映射 error → HTTP 状态码，统一 response.Response 输出
    - `func (h *Handler) Create(c *gin.Context)` 等
  - **routes.go** `modules/user/routes.go`：
    - `func RegisterRoutes(router *gin.Engine, h *Handler)`
    - 路由组 `/api/v1/users` 下注册全部 CRUD 路由
- **Acceptance Criteria Addressed**: AC-P3-3, AC-P3-4, AC-P3-5, AC-P3-6, AC-P3-10, AC-P3-11
- **Test Requirements**:
  - `rule` TR-3.1: service/ 和 repository/ 层 grep `\*gin\.Context` 无匹配
  - `rule` TR-3.2: modules/user/ 下 grep `^var.*(\*db\.DB|\*redis\.Client|\*gorm\.DB|\*zap\.Logger)` 无匹配
  - `rubric` TR-3.3: 分层清晰度；scale 1-5；anchors 1=混在一起/3=跨层/5=单向依赖；threshold >= 4；evidence=依赖链
  - `rubric` TR-3.4: 手动 DI；scale 1-5；anchors 1=全局/3=混合/5=完全构造函数注入；threshold >= 4

---

## Task 4: System Service + Handler + Routes
- **Status**: `pending`
- **Priority**: medium
- **Depends On**: Task 1
- **Description**:
  - **Service** `modules/system/service/service.go`：
    - `type Service struct { db *db.DB }` — 接收 DB（nil 也能运行，因为 info 主要是 runtime 信息）
    - `New(d *db.DB) *Service`
    - `GetInfo(ctx) (SystemInfo, error)` — 返回 version / go_version / uptime / db_status
    - SystemInfo 是普通 struct，不依赖 gin.Context
  - **Repository**（可选，system 模块没有 GORM 表，可以跳过或只做 Ping 封装）
  - **Handler** `modules/system/handler/handler.go`：
    - `New(svc *Service) *Handler`
    - `func (h *Handler) Info(c *gin.Context)`
  - **routes.go** `modules/system/routes.go`：`/api/v1/system/info`
- **Acceptance Criteria Addressed**: AC-P3-3, AC-P3-4, AC-P3-7
- **Test Requirements**:
  - `rule` TR-4.1: service/ 层无 `*gin.Context` 参数
  - `rule` TR-4.2: modules/system/ 无全局单例

---

## Task 5: 注册业务路由到 serve 子命令
- **Status**: `pending`
- **Priority**: high
- **Depends On**: Task 3, Task 4
- **Description**:
  - 修改 `internal/command/serve.go`，在 `http.New` 创建 Server 后、Serve 前，构造 user.Service / system.Service → user.Handler / system.Handler → RegisterRoutes。
  - DB enabled=true 时传入真实 *db.DB；DB disabled 时传入 nil（Service 内部各方法需要 DB 时返回"服务不可用"错误，Handler 映射为 503）。
  - 所有初始化通过构造函数完成，**不引入全局变量**。
  - 关闭顺序保持不变：HTTP → Redis → DB → Logger。
- **Acceptance Criteria Addressed**: AC-P3-5, AC-P3-6, AC-P3-7
- **Test Requirements**:
  - `rule` TR-5.1: DB enabled 时 serve 启动后 user/system 路由可达
  - `rule` TR-5.2: DB disabled 时 serve 启动后业务路由返回 503（不 panic）

---

## Task 6: 单元测试
- **Status**: `pending`
- **Priority**: high
- **Depends On**: Task 3, Task 4
- **Description**:
  - Repository 层测试：用 sqlite driver 或 mock。倾向：引入 `gorm.io/driver/sqlite` 做内存 DB（仅测试），模拟真实数据库行为。
    - TestCreateUser_Success
    - TestCreateUser_DuplicateEmail_Conflict
    - TestFindByID_NotFound
    - TestFindPage_ReturnsCorrectTotal
  - Service 层测试：mock Repository，验证业务逻辑（email 校验、唯一检查）。
    - TestCreateUser_InvalidEmail
    - TestCreateUser_Success
    - TestListUsers_DefaultPagination
  - Handler 层测试：httptest 启动 Server，验证请求/响应。
    - TestCreateUser_Integration
  - **向后兼容**: Phase 1 + Phase 2 所有测试仍然 PASS
- **Acceptance Criteria Addressed**: AC-P3-1, AC-P3-12
- **Test Requirements**:
  - `rule` TR-6.1: `go test ./...` exit=0，Phase 1/2 原有测试仍然 PASS
  - `rule` TR-6.2: `go vet ./...` exit=0
  - `rubric` TR-6.3: 测试覆盖率；scale 1-5；anchors 1=无测试/3=部分/5=Service+Repository+Handler 都有测试；threshold >= 4

---

## Task 7: 跨平台编译 + 完整验收
- **Status**: `pending`
- **Priority**: high
- **Depends On**: Task 1–6
- **Description**:
  - Windows 本机 + Linux 交叉编译。
  - 完整执行 AC-P3-1 ~ AC-P3-12 验收清单。
  - grep modules/ 确认无 `*gin.Context` 在 service/repository 层、无全局单例。
- **Acceptance Criteria Addressed**: AC-P3-1, AC-P3-9, AC-P3-10, AC-P3-11
- **Test Requirements**:
  - `rule` TR-7.1: 全部命令 exit=0
  - `rubric` TR-7.2: 综合架构 + 分层 + 向后兼容评分 >= 4

---

## Task 8: 独立审查
- **Status**: `pending`
- **Priority**: high
- **Depends On**: Task 1–7
- **Description**:
  - 启动独立 Reviewer（fresh context）执行完整 Phase 3 审查 + Phase 1/2 向后兼容检查。
- **Acceptance Criteria Addressed**: AC-P3-1 ~ AC-P3-12
- **Test Requirements**:
  - `rule` TR-8.1: 独立审查 pass
