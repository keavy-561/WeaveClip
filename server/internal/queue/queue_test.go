package queue

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/hibiken/asynq"
)

func TestInlineQueue_ConcurrentEnqueueAssignsUniqueIDs(t *testing.T) {
	q := New("")
	q.Register(TypeAnalyze, func(ctx context.Context, payload []byte) error { return nil })

	const n = 32
	ids := make([]string, n)
	var wg sync.WaitGroup
	wg.Add(n)
	for i := 0; i < n; i++ {
		go func(i int) {
			defer wg.Done()
			id, err := q.Enqueue(context.Background(), TypeAnalyze, map[string]int{"i": i})
			if err != nil {
				t.Errorf("enqueue: %v", err)
				return
			}
			ids[i] = id
		}(i)
	}
	wg.Wait()
	seen := map[string]bool{}
	for _, id := range ids {
		if id == "" {
			t.Fatal("empty task id")
		}
		if seen[id] {
			t.Fatalf("duplicate inline task id %s", id)
		}
		seen[id] = true
	}
}

func TestQueue_MockStatsReportsInlineActiveAndTypes(t *testing.T) {
	q := New("")
	stats, err := q.Stats(context.Background())
	if err != nil {
		t.Fatalf("stats: %v", err)
	}
	if len(stats) != 2 {
		t.Fatalf("expected analyze + render stats, got %+v", stats)
	}
	seen := map[string]bool{}
	for _, s := range stats {
		seen[s.Type] = true
		if s.Pending != 0 || s.Active != 0 {
			t.Fatalf("idle mock queue should report zero depth, got %+v", s)
		}
	}
	if !seen[TypeAnalyze] || !seen[TypeRender] {
		t.Fatalf("missing queue types: %+v", stats)
	}

	// 阻塞中的内联任务应被 Stats 记为 Active=1
	started := make(chan struct{})
	release := make(chan struct{})
	q.Register(TypeRender, func(ctx context.Context, payload []byte) error {
		close(started)
		<-release
		return nil
	})
	if _, err := q.Enqueue(context.Background(), TypeRender, map[string]int{"renderId": 1}); err != nil {
		t.Fatal(err)
	}
	<-started
	stats, _ = q.Stats(context.Background())
	for _, s := range stats {
		if s.Type == TypeRender && s.Active != 1 {
			t.Fatalf("in-flight inline task should be active, got %+v", s)
		}
	}
	close(release)
	deadline := time.Now().Add(time.Second)
	for {
		stats, _ = q.Stats(context.Background())
		active := 0
		for _, s := range stats {
			if s.Type == TypeRender {
				active = s.Active
			}
		}
		if active == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("active count did not drop after task finished")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// 内联失败（无重试机会）必须触发终态失败钩子，且只触发一次。
func TestQueue_InlineFailureTriggersFailureHookOnce(t *testing.T) {
	q := New("")
	var calls int
	var gotErr error
	var mu sync.Mutex
	done := make(chan struct{}, 1)
	q.Register(TypeRender, func(ctx context.Context, payload []byte) error {
		return context.DeadlineExceeded
	})
	q.SetFailureHook(TypeRender, func(payload []byte, err error) {
		mu.Lock()
		calls++
		gotErr = err
		mu.Unlock()
		done <- struct{}{}
	})
	if _, err := q.Enqueue(context.Background(), TypeRender, map[string]int{"renderId": 7}); err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("failure hook not invoked")
	}
	time.Sleep(20 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	if calls != 1 {
		t.Fatalf("failure hook called %d times, want 1", calls)
	}
	if gotErr == nil {
		t.Fatal("failure hook should receive the handler error")
	}
}

// handler panic：统一包装兜底为 SkipRetry 错误并触发终态钩子，进程不崩。
func TestQueue_PanicRecoveredAndHookFired(t *testing.T) {
	q := New("")
	done := make(chan error, 1)
	q.Register(TypeAnalyze, func(ctx context.Context, payload []byte) error {
		panic("boom")
	})
	q.SetFailureHook(TypeAnalyze, func(payload []byte, err error) { done <- err })
	if _, err := q.Enqueue(context.Background(), TypeAnalyze, map[string]int{"taskResultId": 3}); err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	select {
	case err := <-done:
		if err == nil || !errors.Is(err, asynq.SkipRetry) {
			t.Fatalf("panic should map to SkipRetry error, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("panic failure hook not invoked")
	}
}

// 成功任务不触发失败钩子；未注册钩子的类型失败也不 panic。
func TestQueue_SuccessDoesNotFireHookAndMissingHookIsSafe(t *testing.T) {
	q := New("")
	fired := make(chan struct{}, 1)
	q.Register(TypeAnalyze, func(ctx context.Context, payload []byte) error { return nil })
	q.SetFailureHook(TypeAnalyze, func(payload []byte, err error) { fired <- struct{}{} })
	q.Register(TypeRender, func(ctx context.Context, payload []byte) error { return context.Canceled })
	if _, err := q.Enqueue(context.Background(), TypeAnalyze, nil); err != nil {
		t.Fatalf("enqueue analyze: %v", err)
	}
	if _, err := q.Enqueue(context.Background(), TypeRender, nil); err != nil {
		t.Fatalf("enqueue render: %v", err)
	}
	select {
	case <-fired:
		t.Fatal("success must not fire failure hook")
	case <-time.After(100 * time.Millisecond):
	}
}
