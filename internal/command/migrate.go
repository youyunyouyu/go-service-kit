package command

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/youyun/go-service-kit/internal/config"
	migratepkg "github.com/youyun/go-service-kit/internal/migrate"
)

// newMigrateCmd 返回 migrate 子命令，用于执行 SQL Migration。
//
//	go run . migrate up   —— 执行所有 pending migration
//	go run . migrate down —— 回滚一步
func newMigrateCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "migrate",
		Short: "Run SQL migrations",
		Long:  "Run SQL migrations using golang-migrate. Requires MySQL to be reachable.",
		// 自身不直接执行，子命令 up/down 才执行
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}

	cmd.AddCommand(newMigrateUpCmd())
	cmd.AddCommand(newMigrateDownCmd())
	return cmd
}

func newMigrateUpCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "up",
		Short: "Run all pending migrations",
		RunE: func(_ *cobra.Command, _ []string) error {
			cfg, err := config.Load(configPath)
			if err != nil {
				return fmt.Errorf("load config: %w", err)
			}
			if !cfg.Database.Enabled {
				return fmt.Errorf("database must be enabled in config to run migrations")
			}
			if err := migratepkg.Run(cfg.Database.DSN, "up", 0); err != nil {
				return fmt.Errorf("migrate up: %w", err)
			}
			fmt.Println("migrate up: ok")
			return nil
		},
	}
}

func newMigrateDownCmd() *cobra.Command {
	var steps int
	cmd := &cobra.Command{
		Use:   "down",
		Short: "Roll back migrations (default: 1 step)",
		RunE: func(_ *cobra.Command, _ []string) error {
			cfg, err := config.Load(configPath)
			if err != nil {
				return fmt.Errorf("load config: %w", err)
			}
			if !cfg.Database.Enabled {
				return fmt.Errorf("database must be enabled in config to run migrations")
			}
			if err := migratepkg.Run(cfg.Database.DSN, "down", steps); err != nil {
				return fmt.Errorf("migrate down: %w", err)
			}
			fmt.Printf("migrate down %d step(s): ok\n", steps)
			return nil
		},
	}
	cmd.Flags().IntVarP(&steps, "steps", "s", 1, "number of steps to roll back (0 = all)")
	return cmd
}
