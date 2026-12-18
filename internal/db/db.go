// Package db 封装 GORM MySQL 客户端。
//
// 设计要点：
//  1. 通过构造函数注入，不暴露全局 DB 单例。
//  2. 内部持有 *gorm.DB 和底层 *sql.DB，Close 时关闭后者释放连接池。
//  3. New 返回前会执行一次 Ping，确保 DSN 正确且数据库可达；
//     Ping 失败时返回 error，serve 子命令会向上传递并以非零退出码终止。
//  4. New 在 DatabaseOptions.Enabled=false 时不应被调用（由上层判断）。
package db

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"go.uber.org/zap"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"github.com/youyun/go-service-kit/internal/config"
)

// DB 包装 gorm.DB 和底层 *sql.DB，便于 Close。
// 业务层通过构造函数接收 *DB，不持有全局实例。
type DB struct {
	*gorm.DB

	// closable 是底层 sql.DB，Close 时调用 closable.Close() 释放连接池。
	closable *sql.DB
}

// New 构造 GORM MySQL 实例并 Ping 验证。
// 调用前应先检查 cfg.Enabled=true。
func New(cfg config.DatabaseOptions, logger *zap.Logger) (*DB, error) {
	gdb, err := gorm.Open(mysql.Open(cfg.DSN), &gorm.Config{
		Logger: newGormZapLogger(logger),
	})
	if err != nil {
		return nil, fmt.Errorf("gorm open: %w", err)
	}

	closable, err := gdb.DB()
	if err != nil {
		return nil, fmt.Errorf("get underlying sql.DB: %w", err)
	}

	// 连接池配置
	if cfg.MaxOpenConns > 0 {
		closable.SetMaxOpenConns(cfg.MaxOpenConns)
	}
	if cfg.MaxIdleConns > 0 {
		closable.SetMaxIdleConns(cfg.MaxIdleConns)
	}
	if cfg.ConnMaxLifetime > 0 {
		closable.SetConnMaxLifetime(cfg.ConnMaxLifetime)
	}
	if cfg.ConnMaxIdleTime > 0 {
		closable.SetConnMaxIdleTime(cfg.ConnMaxIdleTime)
	}

	// Ping 验证连接
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := closable.PingContext(ctx); err != nil {
		_ = closable.Close()
		return nil, fmt.Errorf("ping db: %w", err)
	}

	logger.Info("db connected",
		zap.Int("max_open_conns", cfg.MaxOpenConns),
		zap.Int("max_idle_conns", cfg.MaxIdleConns),
	)

	return &DB{DB: gdb, closable: closable}, nil
}

// Close 关闭底层 sql.DB 连接池。
// 在 serve 子命令的优雅关闭 defer 中调用。
func (d *DB) Close() error {
	if d == nil || d.closable == nil {
		return nil
	}
	return d.closable.Close()
}

// Ping 检查 DB 存活。供 /ready 端点调用。
func (d *DB) Ping(ctx context.Context) error {
	if d == nil || d.closable == nil {
		return fmt.Errorf("db not initialized")
	}
	return d.closable.PingContext(ctx)
}

// RunInTx 在一个事务中执行 fn；fn 返回 error 时回滚，nil 时提交。
// 业务层通过构造函数传入的 *DB 调用此方法，不持有全局 DB。
func (d *DB) RunInTx(ctx context.Context, fn func(tx *gorm.DB) error) error {
	if d == nil {
		return fmt.Errorf("db not initialized")
	}
	return d.WithContext(ctx).Transaction(fn)
}

// gormLoggerAdapter 让 GORM 使用 zap.Logger 输出日志。
// 实现 gormlogger.Interface。
type gormLoggerAdapter struct {
	log *zap.Logger
}

// newGormZapLogger 构造一个 gormlogger.Interface 适配器。
func newGormZapLogger(log *zap.Logger) *gormLoggerAdapter {
	return &gormLoggerAdapter{log: log}
}

// LogMode 返回自身（简化实现）。
func (g *gormLoggerAdapter) LogMode(gormlogger.LogLevel) gormlogger.Interface { return g }

// Info / Warn / Error / Trace 四个方法实现 gormlogger.Interface。
func (g *gormLoggerAdapter) Info(_ context.Context, msg string, args ...any) {
	g.log.Info(msg, zap.Any("args", args))
}
func (g *gormLoggerAdapter) Warn(_ context.Context, msg string, args ...any) {
	g.log.Warn(msg, zap.Any("args", args))
}
func (g *gormLoggerAdapter) Error(_ context.Context, msg string, args ...any) {
	g.log.Error(msg, zap.Any("args", args))
}
func (g *gormLoggerAdapter) Trace(_ context.Context, _ time.Time, fc func() (string, int64), _ error) {
	sql, rows := fc()
	g.log.Debug("gorm trace", zap.String("sql", sql), zap.Int64("rows", rows))
}
