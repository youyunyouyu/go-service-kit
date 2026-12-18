package observability

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/youyun/go-service-kit/internal/config"
)

func TestMetricsMiddleware_Collects(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	reg := NewPrometheusRegistry()

	engine.Use(MetricsMiddleware(reg))
	engine.GET("/test", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	// 发一个请求
	req, _ := http.NewRequest("GET", "/test", nil)
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}

	// 通过独立 registry 的 Handler 验证有计数
	req2, _ := http.NewRequest("GET", "/", nil)
	w2 := httptest.NewRecorder()
	handler := MetricsHandler(reg)
	handler.ServeHTTP(w2, req2)

	if !strings.Contains(w2.Body.String(), "http_requests_total") {
		t.Error("prometheus output should contain http_requests_total")
	}
	if !strings.Contains(w2.Body.String(), "method=\"GET\"") {
		t.Error("prometheus output should contain method=GET")
	}
}

func TestRegisterMetricsRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	reg := NewPrometheusRegistry()
	RegisterMetricsRoutes(engine, reg)

	req, _ := http.NewRequest("GET", "/metrics", nil)
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("/metrics status = %d, want 200", w.Code)
	}
	if w.Header().Get("Content-Type") == "" {
		t.Error("/metrics should have Content-Type header")
	}
}

func TestNewPrometheusRegistry_Independent(t *testing.T) {
	reg := NewPrometheusRegistry()
	if reg == nil {
		t.Fatal("NewPrometheusRegistry returned nil")
	}
	// 两个独立 registry 应该互不影响
	reg2 := NewPrometheusRegistry()
	if reg == reg2 {
		t.Error("NewPrometheusRegistry should return independent instances")
	}
}

func TestMetricsHandler_ReturnsHandler(t *testing.T) {
	reg := NewPrometheusRegistry()
	h := MetricsHandler(reg)
	if h == nil {
		t.Fatal("MetricsHandler returned nil")
	}
}

func TestMetricsMiddleware_NoGlobalLeak(t *testing.T) {
	// 验证 MetricsMiddleware(reg) 注册到传入的 reg，不污染 DefaultRegisterer
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	reg := NewPrometheusRegistry()
	engine.Use(MetricsMiddleware(reg))
	engine.GET("/test", func(c *gin.Context) { c.Status(http.StatusOK) })

	req, _ := http.NewRequest("GET", "/test", nil)
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, req)

	// 验证 DefaultRegisterer 不包含 http_requests_total（独立 registry 隔离）
	// DefaultRegisterer 里只有 prometheus 默认的 process_* / go_* metrics
	metricFamilies, err := prometheus.DefaultGatherer.Gather()
	if err != nil {
		t.Fatal(err)
	}
	for _, mf := range metricFamilies {
		if strings.Contains(mf.GetName(), "http_requests") {
			t.Errorf("http_requests metrics leaked into DefaultRegisterer: %s", mf.GetName())
		}
	}
}

func TestItoa(t *testing.T) {
	cases := map[int]string{
		0:    "0",
		1:    "1",
		42:   "42",
		100:  "100",
		-1:   "-1",
		-42:  "-42",
	}
	for in, want := range cases {
		got := itoa(in)
		if got != want {
			t.Errorf("itoa(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestShutdown_NilProvider(t *testing.T) {
	err := Shutdown(context.Background(), nil)
	if err != nil {
		t.Errorf("Shutdown(nil) should return nil, got %v", err)
	}
}

func TestNewTracerProvider_Stdout(t *testing.T) {
	tp, err := NewTracerProvider(config.TracingConfig{
		Enabled:     true,
		ServiceName: "test-svc",
		Exporter:     "stdout",
	})
	if err != nil {
		t.Fatalf("NewTracerProvider(stdout) error: %v", err)
	}
	if tp == nil {
		t.Fatal("NewTracerProvider returned nil provider")
	}
	defer func() { _ = Shutdown(context.Background(), tp) }()

	// 验证能拿到 tracer
	tr := TracerFromProvider(tp, "test")
	if tr == nil {
		t.Error("TracerFromProvider returned nil")
	}
}

func TestNewTracerProvider_EmptyExporterDefaultsToStdout(t *testing.T) {
	// 空 exporter 应该 fallback 到 stdout
	tp, err := NewTracerProvider(config.TracingConfig{
		Enabled:     true,
		ServiceName: "test-svc",
		Exporter:    "",
	})
	if err != nil {
		t.Fatalf("NewTracerProvider(empty) error: %v", err)
	}
	if tp == nil {
		t.Fatal("NewTracerProvider returned nil")
	}
	defer func() { _ = Shutdown(context.Background(), tp) }()
}

func TestNewTracerProvider_InvalidExporter(t *testing.T) {
	_, err := NewTracerProvider(config.TracingConfig{
		Enabled:     true,
		ServiceName: "test-svc",
		Exporter:    "otlp-grpc", // 本轮不支持
	})
	if err == nil {
		t.Fatal("expected error for unsupported exporter, got nil")
	}
	if !strings.Contains(err.Error(), "unsupported") {
		t.Errorf("error should mention 'unsupported', got %v", err)
	}
}

func TestSetGlobalTracerProvider_Nil(_ *testing.T) {
	// nil 输入不 panic
	SetGlobalTracerProvider(nil)
}

func TestSetGlobalTracerProvider_ThenTracer(t *testing.T) {
	tp, err := NewTracerProvider(config.TracingConfig{
		Enabled:     true,
		ServiceName: "test-svc",
		Exporter:    "stdout",
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = Shutdown(context.Background(), tp) }()

	SetGlobalTracerProvider(tp)
	// 全局 Tracer 应该能拿到（因为我们刚设置了全局）
	tr := Tracer("from-global")
	if tr == nil {
		t.Error("Tracer() returned nil after SetGlobalTracerProvider")
	}
}

func TestShutdown_Normal(t *testing.T) {
	tp, err := NewTracerProvider(config.TracingConfig{
		Enabled:     true,
		ServiceName: "test-svc",
		Exporter:    "stdout",
	})
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := Shutdown(ctx, tp); err != nil {
		t.Errorf("Shutdown normal path error: %v", err)
	}
}
