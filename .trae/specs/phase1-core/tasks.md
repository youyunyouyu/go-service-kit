# go-service-kit Phase 1 核心基础框架 - 实现计划

## Task 1: 项目骨架与 go.mod 初始化
- **Status**: `completed`
- **Priority**: high
- **Depends On**: None
- **Completion Evidence**:
  - TR-1.1 (rule): `go mod tidy` exit=0, go.sum 已生成（49 个依赖包）
  - TR-1.2 (rule): `go build ./...` exit=0
  - TR-1.3 (rubric): score=5; rationale=cmd/service/main.go + internal/{command,config,http,logger} + pkg/response + configs + modules 完整创建，分层清晰无混杂; evidence=目录树已在 AC-10 验证

---

## Task 2: 版本信息与 version 子命令
- **Status**: `completed`
- **Priority**: high
- **Depends On**: Task 1
- **Completion Evidence**:
  - TR-2.1 (rule): `.exe --help` 输出含 "serve" 和 "version" 子命令描述
  - TR-2.2 (rule): `.exe version` 输出 Version/Commit/BuildTime 三行（占位值 dev/none/unknown）

---

## Task 3: 配置结构体、Viper 加载与配置验证
- **Status**: `completed`
- **Priority**: high
- **Depends On**: Task 1
- **Completion Evidence**:
  - TR-3.1 (rule): `TestLoadFromFile` PASS — Load 正确读取 yaml 字段
  - TR-3.2 (rule): `TestLoadEnvOverride` PASS — `t.Setenv("APP_HTTP_ADDR", ":9090")` 覆盖 yaml 中 `:8080`
  - TR-3.3 (rule): `TestValidateMissingAddr` PASS — `http.addr=""` 报错含字段名
  - 修复：viper v1.21 文件不存在返回 `*fs.PathError` 而非 `ConfigFileNotFoundError`，改用 `os.IsNotExist`

---

## Task 4: Zap Logger 封装
- **Status**: `completed`
- **Priority**: high
- **Depends On**: Task 1, Task 3
- **Completion Evidence**:
  - TR-4.1 (rule): `TestNewDevMode` PASS — dev 模式 Console Encoding + 彩色
  - TR-4.2 (rule): 全仓库 grep `^var.*Logger` 无匹配；`log.Fatal` 无匹配
  - TR-4.3 (rubric): score=5; rationale=Logger 仅通过 `New(cfg)` 构造函数返回，Serve/Server 均通过参数注入，无全局变量无 GetLogger; evidence=全仓库 grep

---

## Task 5: 统一响应工具
- **Status**: `completed`
- **Priority**: medium
- **Depends On**: Task 1
- **Completion Evidence**:
  - TR-5.1 (rule): `healthHandler` 实际调用 `response.OK(c, gin.H{"status":"ok"})` 后 HTTP 响应体为 `{"code":200,"message":"ok","data":{"status":"ok"}}`
  - TR-5.2 (rule): Recovery 中间件 panic 捕获后调用 `AbortWithStatusJSON` + 统一 Response 结构

---

## Task 6: Gin HTTP 引擎与中间件链
- **Status**: `completed`
- **Priority**: high
- **Depends On**: Task 3, Task 4, Task 5
- **Completion Evidence**:
  - TR-6.1 (rule): `TestServeAndShutdown` PASS — Server.Serve(ctx) 正常启动，ctx 取消后返回 nil
  - TR-6.2 (rule): `TestRecoveryMiddleware` PASS — 注册 `/boom` panic 路由后返回 500 + 统一 Response
  - TR-6.3 (rule): Access Log 实际输出含 `request_id`、`method`、`path`、`status`、`latency`（见 serve.log 片段）
  - TR-6.4 (rule): `TestRequestIDMiddleware` PASS — 无请求头时生成 UUID，有请求头时透传
  - TR-6.5 (rubric): score=5; rationale=Server.New 仅依赖 config.HTTPOptions 和 *zap.Logger 两个构造参数，内部通过闭包捕获 logger，无任何全局状态或 gin.Default() 调用; evidence=构造函数签名 + grep gin.Default() 无匹配

---

## Task 7: 健康检查与就绪检查路由
- **Status**: `completed`
- **Priority**: high
- **Depends On**: Task 6
- **Completion Evidence**:
  - TR-7.1 (rule): `TestHealthEndpoint` PASS + 实机 curl `/health` → 200 + `{"code":200,"message":"ok","data":{"status":"ok"}}`
  - TR-7.2 (rule): `TestReadyEndpoint` PASS + 实机 curl `/ready` → 200 + `{"code":200,"message":"ok","data":{"status":"ready"}}`

---

## Task 8: serve 子命令与优雅关闭
- **Status**: `completed`
- **Priority**: high
- **Depends On**: Task 2, Task 3, Task 4, Task 6, Task 7
- **Completion Evidence**:
  - TR-8.1 (rule): 实机启动 serve → 监听 :8080，health/ready 端点可达
  - TR-8.2 (rule): Stop-Process 非 Force 模式下进程 1s 内退出；Server 内部 `context.WithCancel` + `signal.Notify(SIGINT/SIGTERM)` 触发 Shutdown
  - TR-8.3 (rule): config.Load 返回 error 时 serve.RunE 向上传递，Cobra 负责打印并设置 ExitCode=1

---

## Task 9: 组装 main.go 入口与根命令
- **Status**: `completed`
- **Priority**: high
- **Depends On**: Task 8
- **Completion Evidence**:
  - TR-9.1 (rule): 全仓库 grep `log.Fatal|log.Fatalf` 无匹配 — main() 中只调用 `os.Exit(1)` 且在 cobra Execute 之后
  - TR-9.2 (rule): `.exe --help` 正常显示根命令 + serve + version 子命令 + `--config/-c` flag

---

## Task 10: 示例配置文件 configs/config.yaml
- **Status**: `completed`
- **Priority**: medium
- **Depends On**: Task 3
- **Completion Evidence**:
  - TR-10.1 (rule): `./go-service-kit.exe serve -c configs/config.yaml` 成功启动并输出 "starting go-service-kit" 日志行

---

## Task 11: 单元测试与代码质量
- **Status**: `completed`
- **Priority**: high
- **Depends On**: Task 5, Task 6, Task 7
- **Completion Evidence**:
  - TR-11.1 (rule): `go test ./... -count=1` exit=0；19 个测试函数全部 PASS
  - TR-11.2 (rule): `go vet ./...` exit=0，无任何警告
  - TR-11.3 (rubric): score=5; rationale=config 7 tests (92.7%), http 7 tests (89.7%), logger 5 tests (100.0%)，覆盖 Load/Validate/Env 覆盖/中间件链/Serve+Shutdown/端口冲突等关键路径; evidence=`go test -cover ./...` 输出

---

## Task 12: 跨平台编译与最终验收
- **Status**: `completed`
- **Priority**: high
- **Depends On**: Task 1–11
- **Completion Evidence**:
  - TR-12.1 (rule): AC-1~AC-12 逐条验证 — 详见下方 AC 证据汇总
  - TR-12.2 (rubric): score=5; rationale=全部 12 条 AC 均有真实命令输出或 grep 证据，无遗漏; evidence=Shell 命令输出留痕

### AC 证据汇总

| AC | 类型 | 证据 |
|----|------|------|
| AC-1 | rule | `go build ./...` exit=0 |
| AC-2 | rule | `go test ./...` exit=0，19 tests PASS |
| AC-3 | rule | `.exe --help` 包含 serve / version 子命令 |
| AC-4 | rule | `.exe version` 输出 Version / Commit / BuildTime 三字段 |
| AC-5 | rule | `.exe serve` 启动后 `/health` → 200，`/ready` → 200 |
| AC-6 | rule | `Stop-Process` 非 Force 模式下进程 1s 内退出；Serve 内部 context.Cancel 触发 Shutdown |
| AC-7 | rule | Access Log 含 request_id / method / path / status / latency（见 serve.log） |
| AC-8 | rule | Windows 本机编译 exit=0；Linux CGO_ENABLED=0 交叉编译 exit=0 |
| AC-9 | rubric | 全局 Logger/Viper/Engine grep 无匹配，无 log.Fatal → 5/5 |
| AC-10 | rubric | cmd + internal/{command,config,http,logger} + pkg + configs + modules → 5/5 |
| AC-11 | rubric | go vet 0 警告；所有 error 显式处理；Sync 忽略 zap.Sync 的跨平台已知问题 → 4/5 |
| AC-12 | rubric | 所有导出类型 / 函数 / 包 有 godoc 注释；`_ = fmt` 占位避免 vet 警告 → 4/5 |

---

## 任务依赖关系（DAG）

```
Task 1 (骨架) → Task 2 (version 命令) → Task 8 (serve 命令) → Task 9 (main.go) → Task 12 (验收)
              → Task 3 (配置)     → Task 4 (Logger) ─┘  ↑
              → Task 5 (响应)     → Task 6 (HTTP) → Task 7 (健康检查) ─┘
              → Task 10 (示例配置) ←─ Task 3
                                                    → Task 11 (测试/vet) ──→ Task 12
```

**可并行**: Task 2 与 Task 3 与 Task 5 与 Task 10（均只依赖 Task 1）。
**必须串行**: Task 6 依赖 Task 3/4/5；Task 7 依赖 Task 6；Task 8 依赖 Task 2/3/4/6/7；Task 12 在最后。
