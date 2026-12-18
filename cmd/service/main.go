// Package main 是 go-service-kit 的唯一入口。
//
// 通过 Cobra 子命令驱动 serve / worker / consumer / migrate / version 等运行模式；
// 版本变量由 Makefile / CI 使用 -ldflags 注入：
//
//	go build -ldflags "-X main.Version=v1.0.0 -X main.Commit=abc1234 -X main.BuildTime=2026-01-01T00:00:00Z" .
//
// Swagger 注解由 `swag init` 扫描生成。
//
//	@title			go-service-kit API
//	@version		v0.5.0
//	@description	Modular Monolith scaffold — 示例业务模块包含 system 和 user。
//	@BasePath		/api/v1
package main

import (
	"os"

	"github.com/youyun/go-service-kit/internal/command"
)

// 版本信息占位变量，构建时通过 ldflags 注入。
var (
	Version   = "dev"
	Commit    = "none"
	BuildTime = "unknown"
)

func main() {
	root := command.NewRootCmd(Version, Commit, BuildTime)
	if err := root.Execute(); err != nil {
		// cobra 已负责打印错误并设置 ExitCode，这里直接以 1 退出
		os.Exit(1)
	}
}
