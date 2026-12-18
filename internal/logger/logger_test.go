package logger

import (
	"testing"

	"go.uber.org/zap"

	"github.com/youyun/go-service-kit/internal/config"
)

func TestNewDevMode(t *testing.T) {
	log, err := New(config.LogOptions{Mode: "dev", Level: "info"})
	if err != nil {
		t.Fatalf("New(dev) error = %v", err)
	}
	if log == nil {
		t.Fatal("New(dev) returned nil logger")
	}
	defer Sync(log)

	// 应该能正常输出
	log.Info("test log", zap.String("k", "v"))
}

func TestNewProdMode(t *testing.T) {
	log, err := New(config.LogOptions{Mode: "prod", Level: "warn"})
	if err != nil {
		t.Fatalf("New(prod) error = %v", err)
	}
	if log == nil {
		t.Fatal("New(prod) returned nil logger")
	}
	defer Sync(log)

	// debug / info 在 warn 级别应该不输出
	log.Debug("should not appear")
	log.Warn("should appear")
}

func TestNewUnknownMode(t *testing.T) {
	_, err := New(config.LogOptions{Mode: "unknown", Level: "info"})
	if err == nil {
		t.Fatal("expected error for unknown log mode")
	}
}

func TestNewInvalidLevel(t *testing.T) {
	_, err := New(config.LogOptions{Mode: "dev", Level: "foo"})
	if err == nil {
		t.Fatal("expected error for invalid log level")
	}
}

func TestSyncNil(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("Sync(nil) panicked: %v", r)
		}
	}()
	Sync(nil)
}
