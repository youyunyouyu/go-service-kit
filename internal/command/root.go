// Package command 承载所有 Cobra 子命令的组装逻辑。
package command

import (
	"fmt"

	"github.com/spf13/cobra"
)

// configPath 是 --config flag 的持久化值，serve/worker/consumer 子命令共享。
var configPath string

// NewRootCmd 构造顶级 Cobra 命令，注入版本信息。
// 版本变量由 main() 通过 ldflags 注入并传入此处。
func NewRootCmd(version, commit, buildTime string) *cobra.Command {
	root := &cobra.Command{
		Use:   "go-service-kit",
		Short: "go-service-kit - 企业级 Go 后端脚手架",
		Long: `go-service-kit 是一个模块化单体 (Modular Monolith) 脚手架，
通过 Cobra 子命令驱动 serve / worker / consumer 三种运行模式。`,
		SilenceUsage:  true,
		SilenceErrors: true,
	}

	root.PersistentFlags().StringVarP(&configPath, "config", "c", "config.yaml", "配置文件路径")

	root.AddCommand(newVersionCmd(version, commit, buildTime))
	root.AddCommand(newServeCmd())
	root.AddCommand(newMigrateCmd())
	root.AddCommand(newWorkerCmd())
	root.AddCommand(newConsumerCmd())

	return root
}

// newVersionCmd 返回 version 子命令。
func newVersionCmd(version, commit, buildTime string) *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print build version information",
		Long:  "Print version, git commit, and build time.",
		RunE: func(_ *cobra.Command, _ []string) error {
			fmt.Printf("Version:   %s\n", version)
			fmt.Printf("Commit:    %s\n", commit)
			fmt.Printf("BuildTime: %s\n", buildTime)
			return nil
		},
	}
}

// newServeCmd 的真实实现位于 serve.go。
