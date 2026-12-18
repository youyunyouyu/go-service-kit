# go-service-kit 最终开发任务书

请根据本规范开发一个企业级、可复用的 Go 后端脚手架。

## 一、项目定位

项目名称：go-service-kit

架构：模块化单体（Modular Monolith）。

技术栈：
- Go
- Cobra
- Gin
- Viper
- Zap
- GORM
- MySQL
- go-redis
- Prometheus
- Swagger
- OpenTelemetry

依赖注入：手动依赖注入，不使用 Wire、Fx、Dig。

## 二、必须遵循的架构原则

1. 一个代码仓库、一个统一构建产物。
2. serve、worker、consumer 可以独立运行。
3. 三种模式可以使用同一个 Docker 镜像。
4. 业务模块采用纵向模块化组织。
5. 业务逻辑不能依赖 Gin Context。
6. 不允许全局 DB、Redis、Logger 单例。
7. 基础设施通过构造函数注入。
8. 使用 Context 管理服务生命周期。
9. 配置统一由 Viper 加载，但业务层不能直接依赖 Viper。
10. 组件按需初始化。
11. 使用 SQL Migration 管理数据库结构。
12. 不进行没有实际用途的抽象和过度设计。

## 三、目录规范

采用本任务书第二部分定义的最终目录结构。

业务模块统一使用：

modules/{module}/handler
modules/{module}/service
modules/{module}/repository
modules/{module}/model
modules/{module}/routes.go

## 四、开发阶段

### Phase 1：核心基础框架

实现：
- Cobra 命令系统。
- Viper 配置加载。
- Zap 日志系统。
- Gin HTTP 服务。
- 配置验证。
- HTTP 统一响应。
- Request ID。
- Recovery。
- Access Log。
- CORS。
- 健康检查。
- 就绪检查。
- 优雅关闭。
- 版本管理。

### Phase 2：MySQL 和 Redis

实现：
- GORM MySQL。
- 数据库连接池。
- 数据库健康检查。
- Redis 客户端。
- Redis 健康检查。
- SQL Migration。
- 事务支持。

Redis 必须可以关闭，不使用时不能阻碍服务启动。

### Phase 3：业务模块

创建 system 和 user 示例模块。

实现 Handler、Service、Repository 分层。
实现 CRUD、参数验证、分页、统一错误处理。
编写单元测试。

### Phase 4：Worker 和 Consumer

实现独立运行入口。
支持多个任务处理器和消息处理器。
支持 Context 取消和优雅关闭。
暂时不绑定具体消息队列。

### Phase 5：监控和文档

实现 Prometheus、Swagger、OpenTelemetry。
支持健康状态和基础设施状态监控。

### Phase 6：部署和 CI

实现：
- Dockerfile。
- docker-compose.yml。
- Makefile。
- GitHub Actions。
- GitLab CI。
- golangci-lint。
- govulncheck。
- 自动化测试。

## 五、代码质量要求

- 所有错误必须显式处理。
- 不允许忽略初始化错误。
- 不允许在业务层使用 panic 作为常规错误处理。
- 不允许使用不受控的 goroutine。
- 不允许通过 log.Fatal 中断运行中的服务。
- 所有数据库连接必须能够关闭。
- 所有后台任务必须响应 Context。
- 所有公共方法和关键接口需要清晰注释。
- 避免不必要的接口抽象。
- 依赖版本固定。
- 保持跨平台开发能力，重点兼容 Windows 和 Linux。

## 六、开发执行规则

1. 先阅读整个任务书。
2. 先制定实施计划。
3. 创建项目骨架。
4. 第一轮只实现 Phase 1。
5. 不得提前实现全部阶段。
6. 每个阶段完成后执行编译、测试、静态检查。
7. 不得为了通过测试而删除有效功能或跳过测试。
8. 输出真实测试结果。
9. 更新 README 和开发文档。
10. 等待用户验收后再开始下一阶段。

## 七、第一阶段验收标准

执行：

go build ./...
go test ./...
go run . --help
go run . version
go run . serve

验证：
- CLI 命令正常。
- 配置加载正常。
- 环境变量覆盖正常。
- Gin 可以正常启动。
- 健康检查正常。
- 优雅关闭正常。
- 日志正常。
- Windows 和 Linux 编译正常。

第一阶段完成后，提交目录结构、关键代码说明、运行方法、测试报告及待办事项。

开发时特别注意的三个问题
1. 不要过度抽象。 手动依赖注入不意味着每个结构体都要设计一个接口。只有存在多实现、测试替换或明确边界时才定义接口。
2. 不要把 Worker 和 Consumer 做成 Gin 的附属功能。 它们是独立应用模式，只共享基础设施和业务模块。
3. 不要把配置管理散落到各个模块。 所有配置在启动阶段解析、校验，形成不可变的配置结构体，再注入模块