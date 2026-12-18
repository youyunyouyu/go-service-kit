# go-service-kit Phase 6 部署和 CI - 实施计划

## 任务概览

| # | Task | 优先级 | 依赖 | 对应 AC |
|---|------|--------|------|---------|
| 1 | Dockerfile（多阶段 + distroless） | high | — | AC-P6-1, AC-P6-2 |
| 2 | .dockerignore + docker-compose.yml | high | Task 1 | AC-P6-3 |
| 3 | Makefile | high | — | AC-P6-4 |
| 4 | .golangci.yml + 手动运行验证 | high | — | AC-P6-5, AC-P6-10 |
| 5 | govulncheck 手动运行 | medium | — | AC-P6-6 |
| 6 | .github/workflows/ci.yml | high | Task 4, 5 | AC-P6-7 |
| 7 | .gitlab-ci.yml | medium | Task 4, 5 | AC-P6-8 |
| 8 | 最终不修改业务代码验证 | high | Task 1-7 | AC-P6-9 |

Dockerfile / Makefile / .golangci.yml 可以并行，因为都是独立新增文件。Task 6/7 依赖 golangci-lint 和 govulncheck 已经过手动验证（CI 配置里引用的命令必须先本地能跑）。

---

## Task 1: Dockerfile

### 目标
创建多阶段 Dockerfile，单一镜像支持三模式切换，distroless runtime 最小化。

### 实现清单
```dockerfile
# ---- Builder ----
FROM golang:1.27-alpine AS builder
RUN apk add --no-cache git ca-certificates tzdata
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build \
    -ldflags="-s -w -X 'github.com/youyun/go-service-kit/cmd/service.BuildVersion=${BUILD_VERSION:-dev}'" \
    -o /go-service-kit ./cmd/service

# ---- Runtime ----
FROM gcr.io/distroless/static:nonroot AS runtime
WORKDIR /
COPY --from=builder /go-service-kit /go-service-kit
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=builder /usr/share/zoneinfo /usr/share/zoneinfo
USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/go-service-kit"]
CMD ["serve"]
```

### Test Requirements
- **TR-D1** (rule): `docker build -t go-service-kit .` exit 0
- **TR-D2** (rule): `docker run --rm go-service-kit version` 输出版本
- **TR-D3** (rule): `docker run --rm -p 8080:8080 go-service-kit serve` → curl localhost:8080/health 200
- **TR-D4** (rule): runtime 镜像 size ≤ 30MB（distroless static:nonroot 基础 ~10MB + 二进制 ~10MB）

---

## Task 2: .dockerignore + docker-compose.yml

### 目标
.dockerignore 排除无用文件加速构建；docker-compose.yml 只有 app 服务。

### .dockerignore
```
.git
.trae
docs/
_linux
_*.err
*.log
tmp/
testdata/
configs/config.yaml      # compose 通过 volume 挂最新版本
configs/config-test.yaml
*.md
```

### docker-compose.yml
```yaml
services:
  app:
    image: go-service-kit:latest
    container_name: go-service-kit
    command: ["serve"]    # 可改为 worker / consumer
    ports:
      - "8080:8080"
    volumes:
      - ./configs/config.yaml:/app/configs/config.yaml:ro
    environment:
      - APP_ENV=dev
      - LOG_MODE=dev
    restart: unless-stopped
    healthcheck:
      test: ["CMD", "/go-service-kit", "version"]
      interval: 30s
      timeout: 5s
      retries: 3
```

### Test Requirements
- **TR-C1** (rule): `docker compose up -d` exit 0，容器 running
- **TR-C2** (rule): `curl http://localhost:8080/health` 200（容器内 config disabled，serve 可启动）

---

## Task 3: Makefile

### 目标
常用 Go 开发 + Docker 命令聚合。

### 实现清单
变量定义：
- `BINARY_NAME := go-service-kit`
- `GO_PKG := github.com/youyun/go-service-kit`
- `BUILD_VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)`

命令（核心）：
- `make build` → `go build -o bin/$(BINARY_NAME) ./cmd/service`
- `make test` → `go test ./... -count=1`
- `make vet` → `go vet ./...`
- `make lint` → `golangci-lint run`
- `make vulncheck` → `govulncheck ./...`
- `make swagger` → `swag init --generalInfo cmd/service/main.go --output docs --parseDependency --parseInternal`
- `make docker-build` → `docker build -t $(BINARY_NAME) --build-arg BUILD_VERSION=$(BUILD_VERSION) .`
- `make docker-up` → `docker compose up -d`
- `make docker-down` → `docker compose down`
- `make clean` → 清理 bin/ 和 _linux 等临时产物

### Test Requirements
- **TR-M1** (rule): `make build` exit 0
- **TR-M2** (rule): `make test` exit 0
- **TR-M3** (rule): `make vet` exit 0

---

## Task 4: .golangci.yml + 手动验证

### 目标
创建 golangci-lint 配置，覆盖 spec FR-P6-6 的核心检查，手动跑一次确保 exit 0。

### .golangci.yml 配置要点
```yaml
version: "2"
run:
  timeout: 5m
linters:
  enable:
    - errcheck
    - gosimple
    - govet
    - ineffassign
    - staticcheck
    - unused
    - goimports
    - unconvert
    - prealloc
    - gocritic
    - revive
  disable:
    - funlen
    - cyclop
    - nestif
    - gocyclo
    - exhaustive
    - stylecheck
linters-settings:
  revive:
    rules:
      - name: var-naming
        disabled: true
      - name: receiver-naming
        disabled: true
      - name: error-naming
        disabled: true
  gocritic:
    enabled-checks:
      - appendCombine
      - boolExprSimplify
      - builtinShadow
      - httpDynPath
      - indexAlloc
      - methodExprCall
      - nilValReturn
      - octalLiteral
      - rangeValCopy
      - stringSimplify
      - truncateCmp
      - underef
      - unlambda
      - unslice
      - unwrapMakeIndex
issues:
  exclude-use-default: false
  max-issues-per-linter: 50
```

### 手动安装 + 验证
```
go install github.com/golangci/golangci-lint/cmd/golangci-lint@v1.64.0
golangci-lint run
```
**关键**：固定版本号 `@v1.64.0`（Go 1.27 兼容的最新版本）。

### Test Requirements
- **TR-L1** (rule): `golangci-lint run` exit 0（允许有 warning，但无 error）
- **TR-L2** (rubric): 配置覆盖 errcheck + staticcheck + gosimple + unused + govet + goimports + gocritic（>= 5 核心 linter）

---

## Task 5: govulncheck 手动验证

### 目标
安装 govulncheck 并跑一次，确认项目依赖无已知漏洞。

### 手动安装 + 验证
```
go install golang.org/x/vuln/cmd/govulncheck@latest   # 等等，spec 要求固定版本
# 应该是：
go install golang.org/x/vuln/cmd/govulncheck@v0.2.0
govulncheck ./...
```
**注意**：v0.2.0 可能太旧，实际查一下最新稳定 tag，然后固定那个版本。

### Test Requirements
- **TR-V1** (rule): `govulncheck ./...` exit 0（无高危/严重漏洞）

---

## Task 6: .github/workflows/ci.yml

### 目标
GitHub Actions CI pipeline。

### 实现清单
```yaml
name: CI

on:
  push:
    branches: [main, master]
  pull_request:
    branches: [main, master]

jobs:
  ci:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with:
          go-version: '1.27'
          cache: true
      - run: go build ./...
      - run: go vet ./...
      - run: go test ./... -count=1 -cover
      - run: go install github.com/golangci/golangci-lint/cmd/golangci-lint@v1.64.0
      - run: golangci-lint run
      - run: go install golang.org/x/vuln/cmd/govulncheck@v0.2.0
      - run: govulncheck ./...
      # 交叉编译 artifacts
      - run: CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o bin/go-service-kit-linux-amd64 ./cmd/service
      - run: CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o bin/go-service-kit-windows-amd64.exe ./cmd/service
      - uses: actions/upload-artifact@v4
        with:
          name: binaries
          path: bin/
```

### Test Requirements
- **TR-G1** (rule): YAML 语法合法（可用 yamllint 或 github-actions-linter 验证）
- **TR-G2** (rule): 版本号全部固定（action 用 @v4/@v5，golangci-lint 用 @v1.64.0，govulncheck 用固定版本）

---

## Task 7: .gitlab-ci.yml

### 目标
GitLab CI pipeline。

### 实现清单
```yaml
stages:
  - build
  - test
  - lint
  - vulncheck
  - cross-compile

variables:
  GO_VERSION: "1.27"
  GOLANGCI_LINT_VERSION: "v1.64.0"
  GOVULNCHECK_VERSION: "v0.2.0"

default:
  image: golang:1.27

build:
  stage: build
  script:
    - go build ./...

test:
  stage: test
  script:
    - go test ./... -count=1 -cover

lint:
  stage: lint
  script:
    - go install github.com/golangci/golangci-lint/cmd/golangci-lint@$GOLANGCI_LINT_VERSION
    - golangci-lint run

vulncheck:
  stage: vulncheck
  script:
    - go install golang.org/x/vuln/cmd/govulncheck@$GOVULNCHECK_VERSION
    - govulncheck ./...

cross-compile:
  stage: cross-compile
  script:
    - CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o bin/go-service-kit-linux-amd64 ./cmd/service
    - CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o bin/go-service-kit-windows-amd64.exe ./cmd/service
  artifacts:
    paths:
      - bin/
    expire_in: 1 week
```

### Test Requirements
- **TR-GL1** (rule): YAML 语法合法
- **TR-GL2** (rule): stages 顺序正确（build → test → lint → vulncheck → cross-compile）

---

## Task 8: 最终验证

### 检查清单
1. `git diff --name-only` —— 只有新增文件（Phase 1-5 代码零修改）
2. 所有新增文件都存在：Dockerfile, .dockerignore, docker-compose.yml, Makefile, .golangci.yml, .github/workflows/ci.yml, .gitlab-ci.yml
3. 手动跑一遍 golangci-lint，exit 0
4. 手动跑一遍 govulncheck，exit 0
5. 如果 Docker 可用：`docker build` + `docker compose up -d` 验证

### Test Requirements
- **TR-All1** (rule): 以上全部通过
