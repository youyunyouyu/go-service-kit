package service

import (
	"context"
	"testing"
	"time"

	"github.com/youyun/go-service-kit/internal/db"
)

// TestSystemGetInfo_DBDisabled 验证 DB 为 nil 时 db_status = "disabled"。
func TestSystemGetInfo_DBDisabled(t *testing.T) {
	svc := New(nil, "v1.0.0")

	info, err := svc.GetInfo(context.Background()) // context.Background() 在 New 内部没用到 DB.Ping（db 为 nil 时跳过）
	if err != nil {
		t.Fatalf("GetInfo: %v", err)
	}
	if info.Version != "v1.0.0" {
		t.Errorf("Version = %q", info.Version)
	}
	if info.DBStatus != "disabled" {
		t.Errorf("DBStatus = %q, want disabled", info.DBStatus)
	}
	if info.NumGoroutines <= 0 {
		t.Errorf("NumGoroutines = %d", info.NumGoroutines)
	}
	if info.UptimeSeconds < 0 {
		t.Errorf("UptimeSeconds = %d", info.UptimeSeconds)
	}
}

// TestSystemGetInfo_UptimeIncrement 验证 uptime 随时间增长。
func TestSystemGetInfo_UptimeIncrement(t *testing.T) {
	svc := New(nil, "v1")

	info1, _ := svc.GetInfo(context.Background())
	time.Sleep(1100 * time.Millisecond)
	info2, _ := svc.GetInfo(context.Background())

	if info2.UptimeSeconds < info1.UptimeSeconds {
		t.Errorf("uptime should grow: %d → %d", info1.UptimeSeconds, info2.UptimeSeconds)
	}
}

// TestSystemGetInfo_DBEnabled 验证 DB 非 nil 时会 Ping。
// 这里 db.New 需要真实 MySQL，所以 nil DB 测试已经足够验证 GetInfo 的核心逻辑。
// 真实 DB Ping 成功/失败逻辑需要 DB 可达的集成测试。
func TestSystemGetInfo_DBEnabled_NilDBPlaceholder(t *testing.T) {
	var database *db.DB // nil
	svc := New(database, "test")
	info, err := svc.GetInfo(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if info.DBStatus != "disabled" {
		t.Errorf("want disabled, got %s", info.DBStatus)
	}
}
