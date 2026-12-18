package observability

import (
	"context"
	"fmt"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/stdout/stdouttrace"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"

	"github.com/youyun/go-service-kit/internal/config"
)

// NewTracerProvider 构造 TracerProvider。
//
// 本轮只实现 stdout exporter（开发用）。
// 后续 Phase 5.1 可扩展 OTLP gRPC/HTTP exporter。
// Exporter 非法值会 fallback 到 stdout 并返回 error 让调用方决定是否降级。
//
// 注意：本函数不设置全局 TracerProvider —— 由调用方显式控制是否需要全局
// （例如 otelgin 等 instrument 依赖全局，serve.go 会在成功构造后自己调 otel.SetTracerProvider）。
func NewTracerProvider(cfg config.TracingConfig) (*sdktrace.TracerProvider, error) {
	if cfg.Exporter != "" && cfg.Exporter != "stdout" {
		return nil, fmt.Errorf("unsupported tracing exporter %q (only 'stdout' supported in Phase 5)", cfg.Exporter)
	}

	exporter, err := stdouttrace.New(stdouttrace.WithPrettyPrint())
	if err != nil {
		return nil, fmt.Errorf("stdouttrace.New: %w", err)
	}

	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exporter),
		// Resource 用默认值；service_name 通过 Tracer 名字体现。
	)
	return tp, nil
}

// SetGlobalTracerProvider 把 tp 设置为全局 TracerProvider。
// 只有在需要使用 otelgin / otelhttp 等依赖全局的 instrument 时才需要调用。
// 纯手动创建 span（tp.Tracer("x").Start(ctx, "y")）不需要调用。
//
// observability 包本身不自动调用，调用方自己决定是否设置。
func SetGlobalTracerProvider(tp *sdktrace.TracerProvider) {
	if tp != nil {
		otel.SetTracerProvider(tp)
	}
}

// TracerFromProvider 从指定 TracerProvider 获取命名 tracer。
func TracerFromProvider(tp *sdktrace.TracerProvider, name string) trace.Tracer {
	return tp.Tracer(name)
}

// Tracer 返回当前全局 TracerProvider 的命名 tracer。
// 等价于 otel.Tracer(name)，仅当 SetGlobalTracerProvider 被调用后才有意义。
func Tracer(name string) trace.Tracer {
	return otel.Tracer(name)
}

// Shutdown 阻塞 flush TracerProvider，最多等 5 秒。
func Shutdown(ctx context.Context, tp *sdktrace.TracerProvider) error {
	if tp == nil {
		return nil
	}
	shutdownCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return tp.Shutdown(shutdownCtx)
}
