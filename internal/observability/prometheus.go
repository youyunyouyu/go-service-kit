package observability

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// NewPrometheusRegistry 返回一个独立的 Registry（不使用 prometheus.DefaultRegisterer）。
// 使用独立 registry 避免与其他库注册的全局 metrics 冲突。
func NewPrometheusRegistry() *prometheus.Registry {
	return prometheus.NewRegistry()
}

// MetricsMiddleware 返回一个 Gin HandlerFunc，自动采集：
//   - http_requests_total（CounterVec）：method + path + status 标签
//   - http_request_duration_seconds（HistogramVec）：method + path 标签
//
// metrics 注册到传入的 reg（独立 Registry），不触碰全局 DefaultRegisterer。
func MetricsMiddleware(reg *prometheus.Registry) gin.HandlerFunc {
	requests := prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "http_requests_total",
		Help: "Total number of HTTP requests made.",
	}, []string{"method", "path", "status"})
	reg.MustRegister(requests)

	durations := prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "http_request_duration_seconds",
		Help:    "HTTP request latency in seconds.",
		Buckets: prometheus.DefBuckets,
	}, []string{"method", "path"})
	reg.MustRegister(durations)

	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		latency := time.Since(start)
		status := c.Writer.Status()

		requests.WithLabelValues(c.Request.Method, c.FullPath(), itoa(status)).Inc()
		durations.WithLabelValues(c.Request.Method, c.FullPath()).Observe(latency.Seconds())
	}
}

// itoa 简单的 int→string，避免引入 strconv。
func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	neg := i < 0
	if neg {
		i = -i
	}
	var buf [20]byte
	pos := len(buf)
	for i > 0 {
		pos--
		buf[pos] = byte('0' + i%10)
		i /= 10
	}
	if neg {
		pos--
		buf[pos] = '-'
	}
	return string(buf[pos:])
}

// RegisterMetricsRoutes 在 Gin Engine 上注册 GET /metrics。
// 使用 promhttp.HandlerFor(reg) 从指定 Registry 采集（不触碰全局）。
func RegisterMetricsRoutes(engine *gin.Engine, reg *prometheus.Registry) {
	engine.GET("/metrics", gin.WrapH(promhttp.HandlerFor(reg, promhttp.HandlerOpts{})))
}

// MetricsHandler 返回一个 http.Handler（用于 httptest 和直接集成）。
func MetricsHandler(reg *prometheus.Registry) http.Handler {
	return promhttp.HandlerFor(reg, promhttp.HandlerOpts{})
}
