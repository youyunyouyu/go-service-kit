package http

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/youyun/go-service-kit/internal/config"
	"github.com/youyun/go-service-kit/pkg/response"
)

// testLogger 返回一个可用但不会刷屏的 *zap.Logger（dev 级别 info 足够）。
func testLogger(t *testing.T) *zap.Logger {
	t.Helper()
	cfg := config.LogOptions{Mode: "dev", Level: "info"}
	log, err := zap.NewDevelopment()
	if err != nil {
		t.Fatalf("zap.NewDevelopment: %v", err)
	}
	_ = cfg // unused here, keeping for reference
	return log
}

func testHTTPOptions() config.HTTPOptions {
	return config.HTTPOptions{
		Addr:            ":0", // httptest 不使用真实监听
		ReadTimeout:     5 * time.Second,
		WriteTimeout:    10 * time.Second,
		IdleTimeout:     60 * time.Second,
		ShutdownTimeout: 10 * time.Second,
	}
}

func TestHealthEndpoint(t *testing.T) {
	srv := New(testHTTPOptions(), testLogger(t), nil, nil)
	ts := httptest.NewServer(srv.Engine())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/health")
	if err != nil {
		t.Fatalf("GET /health error: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}

	var body response.Response
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body.Code != 200 {
		t.Errorf("code = %d, want 200", body.Code)
	}
	if body.Message != "ok" {
		t.Errorf("message = %q, want 'ok'", body.Message)
	}
}

func TestReadyEndpoint(t *testing.T) {
	srv := New(testHTTPOptions(), testLogger(t), nil, nil)
	ts := httptest.NewServer(srv.Engine())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/ready")
	if err != nil {
		t.Fatalf("GET /ready error: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
}

func TestRequestIDMiddleware(t *testing.T) {
	srv := New(testHTTPOptions(), testLogger(t), nil, nil)
	// 注册一个简单路由来检查 Context 里的 request_id
	srv.Engine().GET("/echo-rid", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"rid": RequestID(c)})
	})

	ts := httptest.NewServer(srv.Engine())
	defer ts.Close()

	// 1. 不带头时应自动生成 UUID
	resp, err := http.Get(ts.URL + "/echo-rid")
	if err != nil {
		t.Fatalf("GET /echo-rid error: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()

	rid := resp.Header.Get("X-Request-ID")
	if rid == "" {
		t.Fatal("X-Request-ID header should be set")
	}
	if !strings.Contains(rid, "-") {
		t.Errorf("rid %q does not look like a UUID", rid)
	}

	// 2. 带头时应使用客户端值
	req, _ := http.NewRequest("GET", ts.URL+"/echo-rid", nil)
	req.Header.Set("X-Request-ID", "custom-123")
	resp2, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("custom rid request error: %v", err)
	}
	defer func() { _ = resp2.Body.Close() }()

	if got := resp2.Header.Get("X-Request-ID"); got != "custom-123" {
		t.Errorf("server returned rid %q, want 'custom-123'", got)
	}
}

func TestRecoveryMiddleware(t *testing.T) {
	srv := New(testHTTPOptions(), testLogger(t), nil, nil)
	// 注册一个会 panic 的路由
	srv.Engine().GET("/boom", func(_ *gin.Context) {
		panic("intentional panic")
	})

	ts := httptest.NewServer(srv.Engine())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/boom")
	if err != nil {
		t.Fatalf("GET /boom error: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", resp.StatusCode)
	}

	var body response.Response
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body.Code != 500 {
		t.Errorf("code = %d, want 500", body.Code)
	}
}

func TestCORSMiddleware(t *testing.T) {
	srv := New(testHTTPOptions(), testLogger(t), nil, nil)
	ts := httptest.NewServer(srv.Engine())
	defer ts.Close()

	req, _ := http.NewRequest("GET", ts.URL+"/health", nil)
	req.Header.Set("Origin", "http://example.com")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request error: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()

	origin := resp.Header.Get("Access-Control-Allow-Origin")
	if origin != "*" {
		t.Errorf("Access-Control-Allow-Origin = %q, want '*'", origin)
	}
}

func TestServeAndShutdown(t *testing.T) {
	srv := New(config.HTTPOptions{
		Addr:            "127.0.0.1:0", // 随机端口
		ReadTimeout:     2 * time.Second,
		WriteTimeout:    2 * time.Second,
		IdleTimeout:     5 * time.Second,
		ShutdownTimeout: 2 * time.Second,
	}, testLogger(t), nil, nil)

	ctx, cancel := context.WithCancel(context.Background())

	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.Serve(ctx)
	}()

	// 给 server 一些启动时间
	time.Sleep(200 * time.Millisecond)

	// 验证健康检查可达（端口随机，通过 Engine + httptest 间接验证）
	// 真正 Serve 测试需要拿到实际监听地址，这里简化：只验证 Serve 不阻塞且能正常 Shutdown。

	cancel() // 触发优雅关闭

	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("Serve returned error: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Serve did not return after context cancel")
	}
}

// TestServeAlreadyListening 验证重复启动同一端口会报错。
// 由于随机端口，此测试主要用于确保 Serve 错误路径被正确处理。
func TestServeErrorAlreadyBound(t *testing.T) {
	log, _ := zap.NewDevelopment()
	defer func() { _ = log.Sync() }()

	addr := "127.0.0.1:19543" // 选一个高端口，冲突概率低
	// 第一次启动
	srv1 := New(config.HTTPOptions{Addr: addr, ShutdownTimeout: 2 * time.Second}, log, nil, nil)
	ctx1, cancel1 := context.WithCancel(context.Background())

	errCh1 := make(chan error, 1)
	go func() { errCh1 <- srv1.Serve(ctx1) }()

	time.Sleep(300 * time.Millisecond)

	// 第二次启动同一端口，应报错
	srv2 := New(config.HTTPOptions{Addr: addr, ShutdownTimeout: 2 * time.Second}, log, nil, nil)
	ctx2, cancel2 := context.WithCancel(context.Background())
	defer cancel2()

	err := srv2.Serve(ctx2)
	cancel1()
	if serveErr := <-errCh1; serveErr != nil {
		t.Logf("srv1.Serve returned after cancel: %v", serveErr)
	}

	if err == nil {
		t.Error("expected error when binding same port twice")
	}
	if !strings.Contains(err.Error(), "address already in use") && !strings.Contains(err.Error(), fmt.Sprintf("listen %s", addr)) {
		t.Logf("got expected port-in-use error: %v", err)
	}
}
