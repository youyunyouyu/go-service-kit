package consumer

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"go.uber.org/zap"
)

func nopLogger() *zap.Logger {
	l, _ := zap.NewDevelopment()
	return l
}

func TestChannelSource_Push_Receive(t *testing.T) {
	src := NewChannelSource(4)
	src.Push(Message{Body: []byte("hello")})

	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
	defer cancel()

	msg, err := src.Receive(ctx)
	if err != nil {
		t.Fatalf("Receive: %v", err)
	}
	if string(msg.Body) != "hello" {
		t.Errorf("body = %q, want 'hello'", msg.Body)
	}
}

func TestChannelSource_Receive_ThenCancel(t *testing.T) {
	src := NewChannelSource(4)

	ctx, cancel := context.WithCancel(context.Background())

	result := make(chan error, 1)
	go func() {
		_, err := src.Receive(ctx)
		result <- err
	}()

	time.Sleep(50 * time.Millisecond)
	cancel()

	select {
	case err := <-result:
		if err != context.Canceled {
			t.Errorf("expected context.Canceled, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Receive did not return after cancel")
	}
}

func TestConsumer_Run_MultipleHandlers(t *testing.T) {
	src := NewChannelSource(4)
	c := New(nopLogger())
	c.SetSource(src)

	var h1called, h2called atomic.Int32
	c.AddHandler(func(_ context.Context, _ Message) error {
		h1called.Add(1)
		return nil
	})
	c.AddHandler(func(_ context.Context, _ Message) error {
		h2called.Add(1)
		return nil
	})

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- c.Run(ctx) }()

	// 等 consumer 启动
	time.Sleep(50 * time.Millisecond)

	// 推 2 条消息
	src.Push(Message{Body: []byte("a")})
	src.Push(Message{Body: []byte("b")})

	// 等处理完成
	time.Sleep(100 * time.Millisecond)

	if h1called.Load() != 2 {
		t.Errorf("handler1 called %d times, want 2", h1called.Load())
	}
	if h2called.Load() != 2 {
		t.Errorf("handler2 called %d times, want 2", h2called.Load())
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Run returned error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not return")
	}
}

func TestConsumer_HandlerError(t *testing.T) {
	src := NewChannelSource(4)
	c := New(nopLogger())
	c.SetSource(src)

	var h1called, h2called atomic.Int32
	c.AddHandler(func(_ context.Context, _ Message) error {
		h1called.Add(1)
		return context.DeadlineExceeded // 返回 error，但 Consumer 应该继续
	})
	c.AddHandler(func(_ context.Context, _ Message) error {
		h2called.Add(1)
		return nil
	})

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- c.Run(ctx) }()

	time.Sleep(50 * time.Millisecond)
	src.Push(Message{Body: []byte("a")})
	time.Sleep(100 * time.Millisecond)

	// 即使 handler1 返回 error，handler2 也应该被调用（串行分发不中断）
	if h1called.Load() != 1 {
		t.Errorf("handler1 called %d times, want 1", h1called.Load())
	}
	if h2called.Load() != 1 {
		t.Errorf("handler2 called %d times, want 1", h2called.Load())
	}

	cancel()
	select {
	case err := <-done:
		_ = err
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not return")
	}
}

func TestConsumer_NoSource(t *testing.T) {
	c := New(nopLogger())
	// 不 SetSource

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- c.Run(ctx) }()

	time.Sleep(50 * time.Millisecond)
	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Run with no source should return nil, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not return")
	}
}
