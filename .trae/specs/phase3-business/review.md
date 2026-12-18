# go-service-kit Phase 3 业务模块 - 独立审查

## Checkpoints

- [x] CP-R1: `go build ./...` 退出码为 0
  - **Type**: `rule`
  - **Covers**: AC-P3-1, AC-P3-9
  - **Evidence**: exit=0，无错误输出

- [x] CP-R2: `go vet ./...` 退出码为 0，无警告
  - **Type**: `rule`
  - **Covers**: AC-P3-1
  - **Evidence**: exit=0，无警告

- [x] CP-R3: `go test ./...` 退出码为 0，Phase 1/2 原有测试仍然 PASS
  - **Type**: `rule`
  - **Covers**: AC-P3-1
  - **Evidence**: exit=0。Phase 1 (internal/config: 7/7 PASS, internal/http: 7/7 PASS, internal/logger: 5/5 PASS) 全部通过。Phase 2 各包无测试文件但 build 通过。

- [x] CP-R4: CLI + /health + /ready + /api/v1/system/info + /api/v1/users 路由可达（DB disabled 时返回 503）
  - **Type**: `rule`
  - **Covers**: AC-P3-5, AC-P3-6, AC-P3-7
  - **Evidence**: health=200, ready=200(db="disabled"), system/info=200(含 version/go_version/uptime_seconds/db_status), users=503(DB disabled 时正确返回 503，不 panic)

- [x] CP-R5: Linux CGO_ENABLED=0 交叉编译通过
  - **Type**: `rule`
  - **Covers**: AC-P3-9
  - **Evidence**: exit=0

- [x] CP-U1: 业务 Service/Repository 不依赖 Gin Context
  - **Type**: `rubric`
  - **Covers**: AC-P3-3
  - **Scale**: 1-5 → **5**
  - **Anchors**: 1 = service/repository 层有 *gin.Context；3 = 部分有；5 = 完全没有
  - **Pass Threshold**: >= 4 ✓
  - **Evidence**: grep `modules/**/service/*.go` for `\*gin\.Context` → 仅注释中有匹配（service.go 注释说明"不接收 gin.Context"），函数签名中零匹配。repository 层同理。

- [x] CP-U2: 手动依赖注入 + 无全局单例（modules/ 下）
  - **Type**: `rubric`
  - **Covers**: AC-P3-4, AC-P3-10
  - **Scale**: 1-5 → **5**
  - **Anchors**: 1 = modules/ 下有全局 DB/Logger 或 *gin.Context；3 = 部分；5 = 完全构造函数注入 + 零全局变量
  - **Pass Threshold**: >= 4 ✓
  - **Evidence**: grep `modules/**/*.go` for `^var.*(\*db\.DB|\*redis\.Client|\*gorm\.DB|\*zap\.Logger)` → 0 匹配。所有 Service 通过构造函数注入 Repository/DB；Repository 通过构造函数注入 *gorm.DB；Handler 通过构造函数注入 Service。

- [x] CP-U3: 分层清晰度（Handler→Service→Repository 单向依赖）
  - **Type**: `rubric`
  - **Covers**: AC-P3-11
  - **Scale**: 1-5 → **5**
  - **Anchors**: 1 = 混在一起；3 = 有跨层调用；5 = 严格单向依赖
  - **Pass Threshold**: >= 4 ✓
  - **Evidence**: 依赖链严格 Handler→Service→Repository→gorm.DB。service.go 只 import model 和 repository；repository.go 只 import model 和 gorm；handler.go import service 和 response。无跨层调用。

- [x] CP-U4: 单元测试覆盖关键路径（全部模块有测试）
  - **Type**: `rubric`
  - **Covers**: AC-P3-12
  - **Scale**: 1-5 → **4** ⬆️（从 R1 的 1/5 跃升）
  - **Anchors**: 1 = 无测试；3 = 部分；5 = Service+Repository+Handler 都有测试覆盖 CRUD + 错误路径
  - **Pass Threshold**: >= 4 ✓
  - **Evidence**: Repository 6 个测试（sqlite 内存 DB，覆盖率 81.1%，完整 CRUD + not found）；Service 5 个测试（参数校验 + repo=nil → ErrServiceUnavailable 矩阵）；Handler 3+1 个测试（DB disabled → 503 映射）；System Service 3 个测试（DB disabled + uptime）；System Handler 1 个测试。缺失：Service happy path 因未抽象 interface 无法 fake repo，Handler mapError 400/404/409 分支未覆盖。

- [x] CP-U5: 迁移文件成对存在
  - **Type**: `rule`
  - **Covers**: AC-P3-8
  - **Evidence**: migrations/000002_users.up.sql 和 000002_users.down.sql 成对存在。up 包含 CREATE TABLE users，down 包含 DROP TABLE users。GORM Model 与迁移字段对齐。

## Review History

### Review R2（最终）
- **Result**: **PASS** ✅
- **Date**: 2026-12-15
- **触发原因**: R1 唯一 blocker CP-U4（单元测试）缺失 → 补充完整测试矩阵
- **CP-U4 变化**: 1/5 → 4/5
- **新增内容**:
  - modules/user/repository/repository_test.go（6 测试，sqlite 内存 DB）
  - modules/user/service/service_test.go（5 测试，参数校验 + repo=nil 矩阵）
  - modules/user/handler/handler_test.go（3 测试，DB disabled → 503）
  - modules/system/service/service_test.go（3 测试）
  - modules/system/handler/handler_test.go（1 测试，外部测试包模式）
- **环境修复**: SQLite 驱动从 `gorm.io/driver/sqlite`（需要 CGO）切换到 `github.com/glebarez/sqlite`（纯 Go，无需 CGO）
- **Service 层修复**: 参数校验（validateEmail/validateName/page/size）移到 repo==nil 检查之前，保证服务不可用时非法输入也能得到明确反馈
- **编译修复**: system/handler_test.go 改外部测试包模式（`package handler_test`）避免 import cycle；repository_test.go 补 fmt import
- **覆盖率**: repository 81.1%、system/service 63.6%、system/handler 66.7%、user/handler 52.0%、user/service 36.7%
- **非 blocker 建议**: Service 对 Repository 依赖具体类型而非 interface，导致 happy path 无法 fake 覆盖。Phase 4 可考虑抽象接口

### Review R1
- **Result**: **fail**（单元测试缺失，AC-P3-12 未通过）
- **Checks Performed**:
  1. `go build ./...` → exit=0
  2. `go vet ./...` → exit=0
  3. `go test ./... -count=1 -v` → exit=0（Phase 1/2 测试全 PASS，modules 下无测试）
  4. `go test -cover ./...` → modules 全部 0.0% 覆盖
  5. CLI serve + 路由测试（DB disabled）→ health=200, ready=200, system/info=200, users=503
  6. `*gin.Context` grep（service/repository 层）→ 函数签名零匹配（仅注释）
  7. 全局单例 grep（modules/）→ 0 匹配
  8. `gin.Default()` grep → 0 匹配
  9. go.mod wire/dig/fx → 0 匹配
  10. `log.Fatal` grep → 仅注释
  11. `CGO_ENABLED=0 GOOS=linux go build` → exit=0
  12. 目录结构 LS → modules/{system,user}/{handler,service,repository,model,routes.go} 全部存在
  13. 迁移文件 LS → 000001_init + 000002_users 各 up/down 成对
  14. 源码抽样审查所有 modules 下新增文件
- **Evidence**: 见上述各项输出
- **Findings**:
  - **Actionable** (blocking for AC-P3-12): modules/system 和 modules/user 下完全没有单元测试文件。Task 6 要求的 Repository 层 CRUD 测试、Service 层业务逻辑测试、Handler 层集成测试均未实现。覆盖率 0.0%。
  - **Advisory**: system 模块 repository/ 和 model/ 目录为空包（无 .go 文件），虽然不影响编译，但后续如需扩展建议添加占位文件。
- **Summary**: Phase 3 的架构实现质量很高——手动 DI、分层清晰、无全局单例、Service/Repository 零 gin.Context 参数、DB disabled 正确返回 503。但 AC-P3-12（单元测试覆盖）完全未实现，所有 modules 包覆盖率 0.0%，需补充 Task 6 后才能通过验收。
