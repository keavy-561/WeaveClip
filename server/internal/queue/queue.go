// Package queue 异步任务队列：真实模式走 Asynq(Redis)，mock 模式用内联 goroutine 执行器（工单 B14）。
package queue

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/hibiken/asynq"

	"github.com/weaveclip/server/internal/metrics"
)

// 任务类型常量。
const (
	TypeAnalyze = "analyze:project"
	TypeRender  = "render:render"
)

// Handler 任务处理器：payload 为 JSON 编码的任务参数。
type Handler func(ctx context.Context, payload []byte) error

// Queue 任务队列门面。
type Queue struct {
	mock     bool
	client   *asynq.Client
	mux      *asynq.ServeMux
	handlers map[string]Handler
	redisOpt asynq.RedisClientOpt
	nextID   int64

	// inlineActive 记录 mock 模式正在内联执行的任务数（供 /metrics 与 Stats 观测）。
	inlineMu     sync.Mutex
	inlineActive map[string]*atomic.Int64
}

// Stat 单个队列的实时深度（真实模式来自 asynq Inspector，mock 模式为内联在途数）。
type Stat struct {
	Type      string
	Pending   int
	Active    int
	Scheduled int
	Retry     int
}

// New 创建队列：redisAddr 为空时进入 mock 模式（内联执行，无需 Redis）。
func New(redisAddr string) *Queue {
	return NewWithAuth(redisAddr, "", 0)
}

// NewWithAuth 创建带 Redis 密码与 DB 编号的队列（生产 Redis 常启用 AUTH）。
func NewWithAuth(redisAddr, password string, db int) *Queue {
	q := &Queue{handlers: map[string]Handler{}, inlineActive: map[string]*atomic.Int64{}}
	if redisAddr == "" {
		q.mock = true
		q.mux = asynq.NewServeMux()
		return q
	}
	q.redisOpt = asynq.RedisClientOpt{Addr: redisAddr, Password: password, DB: db}
	q.client = asynq.NewClient(q.redisOpt)
	q.mux = asynq.NewServeMux()
	return q
}

// Mock reports whether the queue runs in inline mock mode.
func (q *Queue) Mock() bool { return q.mock }

// Register 注册任务处理器（两种模式共用同一份注册逻辑）。
func (q *Queue) Register(typeName string, h Handler) {
	// 统一包装：记录处理结果计数（真实与 mock 两种执行路径共用）
	wrapped := func(ctx context.Context, payload []byte) error {
		err := h(ctx, payload)
		metrics.Default().RecordProcessed(typeName, err == nil)
		return err
	}
	q.handlers[typeName] = wrapped
	q.mux.HandleFunc(typeName, func(ctx context.Context, t *asynq.Task) error {
		return wrapped(ctx, t.Payload())
	})
}

func (q *Queue) inlineCounter(typeName string) *atomic.Int64 {
	q.inlineMu.Lock()
	defer q.inlineMu.Unlock()
	c, ok := q.inlineActive[typeName]
	if !ok {
		c = &atomic.Int64{}
		q.inlineActive[typeName] = c
	}
	return c
}

// Stats 返回各队列的实时深度；真实模式查询 asynq（Redis），mock 模式返回内联在途数（Pending 恒为 0）。
func (q *Queue) Stats(ctx context.Context) ([]Stat, error) {
	types := []string{TypeAnalyze, TypeRender}
	out := make([]Stat, 0, len(types))
	if q.mock {
		for _, t := range types {
			out = append(out, Stat{Type: t, Active: int(q.inlineCounter(t).Load())})
		}
		return out, nil
	}
	insp := asynq.NewInspector(q.redisOpt)
	defer func() { _ = insp.Close() }()
	for _, t := range types {
		info, err := insp.GetQueueInfo(t)
		if err != nil {
			return nil, fmt.Errorf("inspect queue %s: %w", t, err)
		}
		out = append(out, Stat{Type: t, Pending: info.Pending, Active: info.Active, Scheduled: info.Scheduled, Retry: info.Retry})
	}
	return out, nil
}

// Enqueue 入队：mock 模式直接 goroutine 内联执行。
func (q *Queue) Enqueue(ctx context.Context, typeName string, payload any) (string, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("marshal task payload: %w", err)
	}
	if q.mock {
		taskID := fmt.Sprintf("inline-%s-%d", typeName, atomic.AddInt64(&q.nextID, 1))
		if h, ok := q.handlers[typeName]; ok {
			metrics.Default().RecordEnqueue(typeName)
			active := q.inlineCounter(typeName)
			active.Add(1)
			go func() {
				defer active.Add(-1)
				defer func() {
					if r := recover(); r != nil {
						metrics.Default().RecordProcessed(typeName, false)
						slog.Error("inline task panic", "type", typeName, "panic", r)
					}
				}()
				if err := h(context.Background(), data); err != nil {
					slog.Error("inline task failed", "type", typeName, "error", err)
				}
			}()
		}
		return taskID, nil
	}
	info, err := q.client.EnqueueContext(ctx, asynq.NewTask(typeName, data),
		asynq.MaxRetry(3), asynq.Timeout(15*time.Minute), asynq.Queue(typeName))
	if err != nil {
		return "", fmt.Errorf("enqueue %s: %w", typeName, err)
	}
	metrics.Default().RecordEnqueue(typeName)
	return info.ID, nil
}

// RunWorker 启动 worker 消费循环（阻塞）；mock 模式无 worker。
func (q *Queue) RunWorker() error {
	if q.mock {
		return fmt.Errorf("queue: worker not available in mock mode")
	}
	srv := asynq.NewServer(q.redisOpt, asynq.Config{
		Concurrency: 2,
		Queues: map[string]int{
			TypeAnalyze: 5,
			TypeRender:  5,
		},
	})
	return srv.Run(q.mux)
}
