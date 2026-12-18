# go-service-kit Phase 6 部署和 CI - 需求规格文档

## Overview
- **Summary**: 为 go-service-kit 补充生产级部署配置和 CI pipeline：Dockerfile（三模式共用镜像）、docker-compose.yml、Makefile、GitHub Actions、GitLab CI、golangci-lint 配置、govulncheck 集成。
- **Purpose**: 让项目可以一键构建容器、一键本地启动、push 即触发 CI 质量门禁，满足"工程就绪"的最低标准。
- **Target Users**: 开发者（本地开发/调试）、运维（部署/运维）、CI 系统（自动化构建/测试/静态检查）。

## Goals

### Dockerfile
- 多阶段构建：builder 阶段（golang:1.27）+ runtime 阶段（distroless/static:nonroot）。
- CGO_ENABLED=0, GOOS=linux, GOARCH=amd64 —— 与 Phase 5 交叉编译一致。
- 单一镜像，通过 CMD 参数切换 `serve` / `worker` / `consumer` / `migrate` / `version`。
- 构建参数：`--build-arg BUILD_VERSION=xxx` 注入版本号。
- 符合架构原则 #3：三种模式使用同一个 Docker 镜像。

### docker-compose.yml
- 只有 app 一个服务（DB/Redis 默认 disabled，用户按需挂载外部 MySQL/Redis）。
- configs 通过 volume 挂载 `./configs/config.yaml`。
- expose HTTP port（config 里的 HTTP.Addr 端口）。
- 通过 `command` 切换模式：默认 `serve`，可改 `worker` / `consumer`。
- `.env` 文件支持环境变量覆盖。

### Makefile
- `make build` —— `go build ./cmd/service`
- `make test` —— `go test ./... -count=1`
- `make vet` —— `go vet ./...`
- `make lint` —— `golangci-lint run`
- `make vulncheck` —— `govulncheck ./...`
- `make docker-build` —— `docker build -t go-service-kit .`
- `make docker-up` —— `docker compose up -d`
- `make docker-down` —— `docker compose down`
- `make clean` —— 清理构建产物
- `make swagger` —— `swag init`（Phase 5 的 swagger 生成命令）
- Windows 兼容：命令定义用 `ifeq ($(OS),Windows_NT)` 处理路径差异（Makefile 在 Windows 上用 git-bash 或 WSL，PowerShell 用户可以直接用 Go 命令）

### GitHub Actions
- 文件：`.github/workflows/ci.yml`
- 触发：push to main/master，PR to main/master
- Job 矩阵：Ubuntu latest，Go 1.27（显式版本号）
- Steps：
  1. Checkout
  2. Setup Go
  3. Cache go module
  4. `go build ./...`
  5. `go vet ./...`
  6. `go test ./... -count=1 -cover`
  7. `golangci-lint run`（用官方 action 安装）
  8. `govulncheck ./...`（`go install golang.org/x/vuln/cmd/govulncheck@latest` 安装）
  9. 交叉编译产物上传 artifact（Linux amd64 + Windows amd64）
- **不做**：Docker image build & push（scope 限定基础 CI）

### GitLab CI
- 文件：`.gitlab-ci.yml`
- stages: build → test → lint → vulncheck → cross-compile
- Runner: docker（镜像 `golang:1.27`）
- 步骤与 GitHub Actions 对齐（build + vet + test + golangci-lint + govulncheck + 交叉编译 artifact）
- **不做**：Docker image build & push

### golangci-lint 配置
- 文件：`.golangci.yml`
- 版本：`run: go`（跟随项目 Go 版本 1.27）
- 启用的 linter：
  - `errcheck`（核心，project.md 代码质量要求）
  - `gosimple` / `staticcheck` / `unused`（标准静态检查三件套）
  - `govet`（内置 vet）
  - `ineffassign` / `unconvert` / `prealloc`（性能/代码质量）
  - `goimports`（import 排序）
  - `gocritic`（高级代码检查）
  - `revive`（可配置风格检查，禁用与项目冲突的规则如 `var-naming`、`receiver-naming`）
- 禁用：
  - `funlen` / `cyclop` / `nestif` / `gocyclo`（项目已有中等复杂度代码块，暂不限制函数长度/圈复杂度）
  - `exhaustive`（枚举覆盖非关键）
  - `stylecheck`（与 revive 重叠）
- timeout: 5m

### govulncheck
- 不新增配置文件，直接在 CI 里 `go install golang.org/x/vuln/cmd/govulncheck@latest && govulncheck ./...`
- Makefile 里 `make vulncheck` 同样

## Non-Goals（严格限定范围）
- **不做** Docker image push 到 registry（CI scope 限定基础 CI）
- **不做** k8s manifests / Helm chart / ArgoCD
- **不做** compose 里包含 MySQL + Redis（用户选择了"只有 app"）
- **不做** compose 里包含 Prometheus + Grafana
- **不做** GitHub Actions 里的 security audit（CodeQL 等）
- **不做** 业务代码修改（Phase 1-5 代码不碰）
- **不新增** Go 依赖（Dockerfile 里的工具链不算 go.mod 依赖）

## Background & Context
- Phase 1-5 全部 PASS，build/vet/test/交叉编译全绿。
- Module: `github.com/youyun/go-service-kit`，Go 1.27.3。
- 三模式：serve / worker / consumer / migrate / version（全部来自同一二进制 `cmd/service/main.go`）。
- DB/Redis 默认 disabled，Dockerfile 的 runtime 镜像不需要 MySQL client / Redis client（纯 Go）。
- 无全局单例、无 Wire/Fx/Dig、手动 DI 架构保持不变。

## 约束（硬规则）
1. **不修改 Phase 1-5 业务代码**（Dockerfile / Makefile / CI 文件都是新增，不改 existing）。
2. **CGO_ENABLED=0**（Dockerfile builder 和 runtime 都用纯 Go 构建）。
3. **依赖版本固定**（golangci-lint / govulncheck 在 CI 里用 `@vX.Y.Z`，不 `@latest`）。
4. **跨平台兼容**（Makefile 在 Windows Git Bash 和 Linux 都能跑，CI 主要 Linux 但交叉编译出 Windows 产物）。
5. **安全基线**（runtime 镜像用 distroless，非 root 用户，不装 ssh/bash）。

## 功能需求

### FR-P6-1: Dockerfile 多阶段构建
- 构建产物是单个二进制 `/go-service-kit`
- 通过 `CMD ["serve"]` 默认 serve 模式，docker run 时可覆盖 `docker run go-service-kit worker`

### FR-P6-2: docker-compose.yml 单一 app 服务
- 默认 command: serve
- config volume 挂载
- ports 映射 HTTP_PORT

### FR-P6-3: Makefile 常用命令
- build / test / vet / lint / vulncheck / docker-build / docker-up / docker-down / clean / swagger

### FR-P6-4: GitHub Actions CI pipeline
- push/PR 触发
- build → vet → test（含 coverage）→ golangci-lint → govulncheck → 交叉编译 artifact

### FR-P6-5: GitLab CI pipeline
- stages 与 GitHub Actions 对齐
- 交叉编译 artifact

### FR-P6-6: golangci-lint 配置
- 覆盖 errcheck + staticcheck + gosimple + unused + govet 核心检查
- timeout 合理，不 blocker

### FR-P6-7: govulncheck 集成
- Makefile + GitHub Actions + GitLab CI 都跑

## 非功能需求
- **NFR-P6-1**: Dockerfile builder 阶段利用 go module cache（COPY go.mod go.sum 先 download，再 COPY 源码）
- **NFR-P6-2**: Dockerfile runtime 镜像最小化（distroless/static:nonroot，~10MB）
- **NFR-P6-3**: CI pipeline 单次运行时间 ≤ 5 分钟（含 lint + vulncheck）
- **NFR-P6-4**: Makefile 在 Windows Git Bash / WSL / Linux 都能跑

## Acceptance Criteria

### AC-P6-1: Dockerfile 构建成功
- **Type**: `rule`
- **Given**: Dockerfile 已创建
- **When**: 执行 `docker build -t go-service-kit .`
- **Then**: 构建 exit 0，生成的镜像能 `docker run go-service-kit version` 输出版本
- **Pass**: exit 0

### AC-P6-2: Docker 三模式可切换
- **Type**: `rule`
- **Given**: Docker image 已构建
- **When**: 执行 `docker run go-service-kit serve` / `worker` / `consumer`
- **Then**: 三种模式都能正常启动（默认 disabled config，serve 启动后 /health 返回 200）
- **Pass**: 不 panic，serve 模式 curl /health 200

### AC-P6-3: docker-compose 启动成功
- **Type**: `rule`
- **Given**: docker-compose.yml 已创建
- **When**: 执行 `docker compose up -d`
- **Then**: app 容器启动，curl http://localhost:HTTP_PORT/health 返回 200
- **Pass**: 200 OK

### AC-P6-4: Makefile 命令可用
- **Type**: `rule`
- **Given**: Makefile 已创建，在 Linux 或 Git Bash 环境
- **When**: 依次执行 `make build` / `make test` / `make vet`
- **Then**: 各自 exit 0
- **Pass**: 三个命令都 exit 0

### AC-P6-5: golangci-lint 通过
- **Type**: `rule`
- **Given**: .golangci.yml 已创建，golangci-lint 已安装
- **When**: 执行 `golangci-lint run`
- **Then**: exit 0，无 error 级别的 lint 发现
- **Pass**: exit 0

### AC-P6-6: govulncheck 通过
- **Type**: `rule`
- **Given**: govulncheck 已安装
- **When**: 执行 `govulncheck ./...`
- **Then**: exit 0（无已知漏洞，或只有低危）
- **Pass**: exit 0

### AC-P6-7: GitHub Actions YAML 合法
- **Type**: `rule`
- **Given**: .github/workflows/ci.yml 已创建
- **When**: 检查 YAML 语法 / 用 `act` 或 GitHub Actions linter 验证
- **Then**: YAML 语法正确，jobs/steps 结构合法
- **Pass**: 无 YAML 解析错误

### AC-P6-8: GitLab CI YAML 合法
- **Type**: `rule`
- **Given**: .gitlab-ci.yml 已创建
- **When**: 检查 YAML 语法
- **Then**: YAML 语法正确，stages/scripts 结构合法
- **Pass**: 无 YAML 解析错误

### AC-P6-9: 不修改 Phase 1-5 代码
- **Type**: `rule`
- **Given**: Phase 6 所有文件已创建
- **When**: 对比 git diff（排除新增文件）
- **Then**: 无 Phase 1-5 业务代码修改
- **Pass**: git diff --name-only 只含新增文件

### AC-P6-10: golangci-lint 配置覆盖核心检查
- **Type**: `rubric`
- **Scale**: 1-5，Pass >= 4
- **Anchors**: 1 = 只有 govet；3 = 含 staticcheck + gosimple + unused；5 = 含 errcheck + staticcheck + gosimple + unused + govet + goimports + gocritic
- **Pass Threshold**: >= 4
- **Evidence**: .golangci.yml 内容
