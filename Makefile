# ============================================================================
# go-service-kit Makefile (Windows 版)
#
# 前置条件（二选一）：
#   1. 安装 Git for Windows（自带 Git Bash，内含 GNU make）
#      下载地址：https://git-scm.com/download/win
#      在 Git Bash 终端中使用本文件：make -f Makefile.win build
#
#   2. 通过 Chocolatey 安装 make：
#      choco install make
#      在 PowerShell 或 cmd 中使用：make -f Makefile.win build
#
# 用法：
#   make -f Makefile.win build          本地构建（输出 .exe）
#   make -f Makefile.win test           运行单元测试
#   make -f Makefile.win vet            go vet
#   make -f Makefile.win lint           golangci-lint run
#   make -f Makefile.win vulncheck      govulncheck ./...
#   make -f Makefile.win swagger        swag init 重新生成 docs/
#   make -f Makefile.win docker-build   构建 Docker 镜像
#   make -f Makefile.win docker-up      docker compose up -d
#   make -f Makefile.win docker-down    docker compose down
#   make -f Makefile.win clean          清理构建产物
#   make -f Makefile.win version        查看版本号
# ============================================================================

BINARY_NAME   := go-service-kit.exe
GO_PKG        := github.com/youyun/go-service-kit
BUILD_VERSION := $(shell git describe --tags --always --dirty 2>nul || echo dev)
BUILD_DIR     := bin

.PHONY: all build test vet lint vulncheck swagger docker-build docker-up docker-down docker-logs clean version

all: vet test build

# ---- Go ----

build:
	@if not exist $(BUILD_DIR) mkdir $(BUILD_DIR)
	set CGO_ENABLED=0 && go build -ldflags="-s -w -X '$(GO_PKG)/cmd/service.BuildVersion=$(BUILD_VERSION)'" -o $(BUILD_DIR)/$(BINARY_NAME) ./cmd/service

start:
	$(BUILD_DIR)/$(BINARY_NAME) serve

test:
	go test ./... -count=1

vet:
	go vet ./...

lint:
	golangci-lint run

vulncheck:
	govulncheck ./...

swagger:
	swag init --generalInfo cmd/service/main.go --output docs --parseDependency --parseInternal

version:
	@echo version: $(BUILD_VERSION)

# ---- Docker ----

DOCKER_IMAGE  := go-service-kit:latest

docker-build:
	docker build ^
		--build-arg BUILD_VERSION=$(BUILD_VERSION) ^
		-t $(DOCKER_IMAGE) ^
		.

docker-up:
	docker compose up -d

docker-down:
	docker compose down

docker-logs:
	docker compose logs -f app

# ---- 清理 ----

clean:
	if exist $(BUILD_DIR) rmdir /s /q $(BUILD_DIR)
	if exist $(BINARY_NAME) del /q $(BINARY_NAME)
