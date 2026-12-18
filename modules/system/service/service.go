// Package service 封装 system 模块的业务逻辑。
//
// 设计要点：
//   - System 模块用于展示服务器运行时信息，不写数据库。
//   - 通过构造函数接收 *db.DB，nil 时 DB 状态字段显示 "disabled"。
//   - **不接收** `*gin.Context`，方法参数只有 context.Context。
package service

import (
	"context"
	"fmt"
	"runtime"
	"runtime/debug"
	"time"

	"github.com/youyun/go-service-kit/internal/db"
)

// SystemInfo 是 GET /api/v1/system/info 的返回结构，纯数据结构。
type SystemInfo struct {
	Version       string `json:"version"`
	GoVersion     string `json:"go_version"`
	UptimeSeconds int64  `json:"uptime_seconds"`
	NumGoroutines int    `json:"num_goroutines"`
	DBStatus      string `json:"db_status"`
}

// Service 封装 system 模块的业务逻辑。
type Service struct {
	db       *db.DB
	version  string
	startAt  time.Time
}

// New 通过构造函数注入 DB 和版本号。db 可以为 nil。
// startAt 记录服务启动时间，用于 GetInfo 计算 uptime。
func New(d *db.DB, version string) *Service {
	return &Service{
		db:      d,
		version: version,
		startAt: time.Now(),
	}
}

// GetInfo 返回运行时信息。DB 启用时做一次 Ping；disabled 时返回 "disabled"。
func (s *Service) GetInfo(ctx context.Context) (*SystemInfo, error) {
	dbStatus := "disabled"
	if s.db != nil {
		if err := s.db.Ping(ctx); err != nil {
			dbStatus = fmt.Sprintf("unhealthy: %v", err)
		} else {
			dbStatus = "ok"
		}
	}

	// 构建信息
	goVersion := runtime.Version()
	if bi, ok := debug.ReadBuildInfo(); ok {
		if bi.Main.Version != "" && bi.Main.Version != "(devel)" {
			goVersion = bi.Main.Version
		}
	}

	return &SystemInfo{
		Version:       s.version,
		GoVersion:     goVersion,
		UptimeSeconds: int64(time.Since(s.startAt).Seconds()),
		NumGoroutines: runtime.NumGoroutine(),
		DBStatus:      dbStatus,
	}, nil
}
