// Package migrate 封装 golang-migrate，用于 SQL Migration 管理。
//
// 调用方通过 Run() 指定 direction（up / down）和 steps（down 时 = 1 回滚一步）。
// Migration 文件放在项目根 migrations/ 目录，golang-migrate 的 MySQL driver 连接串
// 从 DatabaseOptions.DSN 解析得到（将 user:pass@tcp(host:port)/dbname?params
// 转为 mysql://user:pass@tcp(host:port)/dbname?params）。
package migrate

import (
	"fmt"
	"net/url"

	migrate "github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/mysql" // MySQL driver
	_ "github.com/golang-migrate/migrate/v4/source/file"   // file:// 源
)

// Run 执行 SQL Migration。
//   - direction: "up" 或 "down"
//   - steps:     down 时指定回滚步数，0 表示全部
//
// 注意：调用前需确保 MySQL 可达、migrations/ 目录存在且有 SQL 文件。
func Run(dsn, direction string, steps int) error {
	sourceURL := "file://migrations"
	driverURL, err := buildMySQLDriverURL(dsn)
	if err != nil {
		return fmt.Errorf("build driver url: %w", err)
	}

	m, err := migrate.New(sourceURL, driverURL)
	if err != nil {
		return fmt.Errorf("new migrate: %w", err)
	}
	defer func() { _, _ = m.Close() }()

	switch direction {
	case "up":
		if err := m.Up(); err != nil {
			if err == migrate.ErrNoChange {
				return nil // 无 pending migration 视为成功
			}
			return fmt.Errorf("migrate up: %w", err)
		}
	case "down":
		if steps <= 0 {
			if err := m.Down(); err != nil {
				if err == migrate.ErrNoChange {
					return nil
				}
				return fmt.Errorf("migrate down all: %w", err)
			}
		} else {
			if err := m.Steps(-steps); err != nil {
				if err == migrate.ErrNoChange {
					return nil
				}
				return fmt.Errorf("migrate down %d steps: %w", steps, err)
			}
		}
	default:
		return fmt.Errorf("unknown direction %q, expect 'up' or 'down'", direction)
	}

	return nil
}

// buildMySQLDriverURL 把 GORM DSN 转为 golang-migrate mysql driver URL。
// GORM DSN 示例: root:pass@tcp(127.0.0.1:3306)/mydb?charset=utf8mb4&parseTime=True&loc=Local
// golang-migrate 示例: mysql://root:pass@tcp(127.0.0.1:3306)/mydb?charset=utf8mb4&parseTime=True&loc=Local
func buildMySQLDriverURL(dsn string) (string, error) {
	if dsn == "" {
		return "", fmt.Errorf("empty dsn")
	}

	// 用 parseTime=true 触发 parseURI
	u, err := url.Parse("mysql://" + dsn)
	if err != nil {
		// url.Parse 可能因特殊字符失败，尝试简单拼接
		return "mysql://" + dsn, nil
	}

	if u.Scheme == "" {
		u.Scheme = "mysql"
	}
	return u.String(), nil
}
