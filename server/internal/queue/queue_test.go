package queue

import (
	"context"
	"sync"
	"testing"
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
