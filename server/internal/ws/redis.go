package ws

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

// RenderNotifier 渲染进度通知回调（jobs 包使用）。
type RenderNotifier func(renderID string, payload any)

func redisClient(addr, password string, db int) *redis.Client {
	return redis.NewClient(&redis.Options{Addr: addr, Password: password, DB: db})
}

// RedisNotifier 跨进程通知：worker/server 经 Redis pub/sub 转发进度。
func RedisNotifier(addr string) RenderNotifier {
	return RedisNotifierAuth(addr, "", 0)
}

// RedisNotifierAuth 带密码与 DB 的 Redis 通知器。
func RedisNotifierAuth(addr, password string, db int) RenderNotifier {
	rdb := redisClient(addr, password, db)
	return func(renderID string, payload any) {
		data, err := json.Marshal(payload)
		if err != nil {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := rdb.Publish(ctx, "ws:render:"+renderID, data).Err(); err != nil {
			slog.Warn("redis publish render progress failed", "renderId", renderID, "error", err)
		}
	}
}

// StartRedisBridge server 侧订阅渲染进度频道并转发到本地 Hub。
// worker 进程发布 → server 桥接 → WebSocket 客户端。
func StartRedisBridge(addr string, hub *Hub) {
	StartRedisBridgeAuth(addr, "", 0, hub)
}

// StartRedisBridgeAuth 带密码与 DB 的 Redis 桥接。终态消息走阻塞投递，避免缓冲满时丢失 completed/error。
func StartRedisBridgeAuth(addr, password string, db int, hub *Hub) {
	rdb := redisClient(addr, password, db)
	ctx := context.Background()
	pubsub := rdb.PSubscribe(ctx, "ws:render:*")
	go func() {
		defer pubsub.Close()
		slog.Info("redis render bridge started", "addr", addr)
		for msg := range pubsub.Channel() {
			renderID := strings.TrimPrefix(msg.Channel, "ws:render:")
			payload := []byte(msg.Payload)
			if isFinalRenderPayload(payload) {
				hub.BroadcastBlockingRaw(renderID, payload, 5*time.Second)
				continue
			}
			hub.BroadcastRaw(renderID, payload)
		}
	}()
}

func isFinalRenderPayload(payload []byte) bool {
	var msg struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(payload, &msg); err != nil {
		return false
	}
	return msg.Type == "completed" || msg.Type == "error"
}
