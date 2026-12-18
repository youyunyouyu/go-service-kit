package worker

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"go.uber.org/zap"
)

// nopLogger 用于测试的最小 zap.Logger。
func nopLogger() *zap.Logger {
	l, _ := zap.NewDevelopment()
	return l
}

func TestWorker_Run_ThenCancel(t *testing.T) {
	w := New(nopLogger())
	var ran atomic.Int32

	w.AddHandler(func(ctx context.Context) error {
		ran.Add(1)
		<-ctx.Done()
		return nil
	})

	ctx, cancel := context.WithCancel(context.Background())

	done := make(chan error, 1)
	go func() {
		done <- w.Run(ctx)
	}()

	// 等 handler 启动
	time.Sleep(50 * time.Millisecond)
	if ran.Load() != 1 {
		t.Error("handler should have started")
	}

	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Run returned error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not return after ctx cancel")
	}
}

func TestWorker_AddHandler_Multiple(t *testing.T) {
	w := New(nopLogger())
	var count atomic.Int32

	for i := 0; i < 3; i++ {
		w.AddHandler(func(ctx context.Context) error {
			count.Add(1)
			<-ctx.Done()
			return nil
		})
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- w.Run(ctx) }()

	time.Sleep(50 * time.Millisecond)
	if count.Load() != 3 {
		t.Errorf("expected 3 handlers started, got %d", count.Load())
	}

	cancel()
	select {
	case err := <-done:
		_ = err
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not return")
	}
}

func TestWorker_HandlerError(t *testing.T) {
	w := New(nopLogger())
	var handlerDone atomic.Bool

	// 第一个 handler 立刻返回 error（Worker 应记录但不 panic）
	w.AddHandler(func(_ context.Context) error {
		handlerDone.Store(true)
		return errors.New("boom")
	})

	// 第二个 handler 等 ctx.Done()（让 Worker.Run 不提前退出）
	w.AddHandler(func(ctx context.Context) error {
		<-ctx.Done()
		return nil
	})

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- w.Run(ctx) }()

	time.Sleep(50 * time.Millisecond)
	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Run returned error: %v", err)
		}
		if !handlerDone.Load() {
			t.Error("handler with error should have been called")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not return")
	}
}

func TestWorker_NoHandlers(t *testing.T) {
	w := New(nopLogger())
	ctx, cancel := context.WithCancel(context.Background())

	done := make(chan error, 1)
	go func() { done <- w.Run(ctx) }()

	time.Sleep(50 * time.Millisecond)
	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Run with no handlers should return nil, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not return")
	}
}
