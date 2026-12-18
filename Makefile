# ============================================================================
# go-service-kit Makefile
#
# 用法：
#   make build          本地构建
#   make test           运行单元测试
#   make vet            go vet
#   make lint           golangci-lint run
#   make vulncheck      govulncheck ./...
#   make swagger        swag init 重新生成 docs/
#   make docker-build   构建 Docker 镜像
#   make docker-up      docker compose up -d
#   make docker-down    docker compose down
#   make clean          清理构建产物
#
# 跨平台说明：
#   Makefile 推荐在 Git Bash / WSL / Linux 下使用。
#   Windows PowerShell 用户可直接运行：
#     go build ./cmd/service && go test ./... -count=1 && go vet ./...
# ============================================================================

BINARY_NAME   := go-service-kit
GO_PKG        := github.com/youyun/go-service-kit
BUILD_VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
BUILD_DIR     := bin

.PHONY: all build test vet lint vulncheck swagger docker-build docker-up docker-down clean version

all: vet test build

# ---- Go ----

build:
	@mkdir -p $(BUILD_DIR)
	CGO_ENABLED=0 go build -ldflags="-s -w -X '$(GO_PKG)/cmd/service.BuildVersion=$(BUILD_VERSION)'" -o $(BUILD_DIR)/$(BINARY_NAME) ./cmd/service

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
	@echo "version: $(BUILD_VERSION)"

# ---- Docker ----

DOCKER_IMAGE  := $(BINARY_NAME):latest

docker-build:
	docker build \
		--build-arg BUILD_VERSION=$(BUILD_VERSION) \
		-t $(DOCKER_IMAGE) \
		.

docker-up:
	docker compose up -d

docker-down:
	docker compose down

docker-logs:
	docker compose logs -f app

# ---- 清理 ----

clean:
	rm -rf $(BUILD_DIR)
	rm -f _linux _linux_test
	rm -f $(BINARY_NAME)
