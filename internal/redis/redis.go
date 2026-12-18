// Package redis 封装 go-redis 客户端。
//
// 设计要点：
//  1. 通过构造函数注入，不暴露全局 Client 单例。
//  2. Enabled=false 时 New 返回 (nil, nil) —— 可关闭模式是本包的核心约束。
//     调用方（serve 子命令、/ready 端点）必须先判断返回值是否为 nil。
//  3. Close / Ping 方法提供给优雅关闭链路和健康检查端点使用。
package redis

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/youyun/go-service-kit/internal/config"
)

// Client 包装 go-redis 客户端，提供 Close / Ping。
// 业务层通过构造函数接收 *Client，不持有全局实例。
// 当配置 Enabled=false 时，Client 为 nil，调用方需判空。
type Client struct {
	*redis.Client
}

// New 构造 go-redis 客户端并 Ping 验证。
//
// 返回值语义：
//   - Enabled=false → (nil, nil) —— 调用方跳过后续 Redis 相关操作
//   - Enabled=true 且连接成功 → (*Client, nil)
//   - Enabled=true 但连接失败 → (nil, error)
func New(cfg config.RedisOptions) (*Client, error) {
	if !cfg.Enabled {
		// 可关闭模式：Disabled → nil, nil，不阻塞 serve 启动
		return nil, nil
	}

	if cfg.Addr == "" {
		return nil, fmt.Errorf("redis.addr is required when redis.enabled=true")
	}

	opts := &redis.Options{
		Addr:     cfg.Addr,
		Password: cfg.Password,
		DB:       cfg.DB,
		// Phase 2 先用合理默认值，业务层可通过 config 扩展调参
		DialTimeout:  5 * time.Second,
		ReadTimeout:  3 * time.Second,
		WriteTimeout: 3 * time.Second,
		PoolSize:     10,
	}

	inner := redis.NewClient(opts)

	// Ping 验证连接
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := inner.Ping(ctx).Err(); err != nil {
		_ = inner.Close()
		return nil, fmt.Errorf("redis ping: %w", err)
	}

	return &Client{Client: inner}, nil
}

// Close 关闭 Redis 客户端。
// 在 serve 子命令的优雅关闭 defer 中调用；nil Receiver 安全返回 nil。
func (c *Client) Close() error {
	if c == nil || c.Client == nil {
		return nil
	}
	return c.Client.Close()
}

// Ping 检查 Redis 存活。供 /ready 端点调用；nil Receiver 返回错误。
func (c *Client) Ping(ctx context.Context) error {
	if c == nil || c.Client == nil {
		return fmt.Errorf("redis not initialized")
	}
	return c.Client.Ping(ctx).Err()
}
