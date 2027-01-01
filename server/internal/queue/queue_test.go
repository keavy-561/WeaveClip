package queue

import (
	"context"
	"sync"
	"testing"
	"time"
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
