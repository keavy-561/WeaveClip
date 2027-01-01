package media

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/weaveclip/server/internal/storage"
)

// FetchObject 把存储对象下载到本地临时文件（分析/渲染管线共用）。
// 优先走 Storage.Get，避免内部任务依赖对外预签名 URL（本地盘签名后 HTTP 回环会 403）。
// 返回临时文件路径与清理函数；maxBytes 限制下载大小。
func FetchObject(ctx context.Context, store storage.Storage, key string, maxBytes int64) (string, func(), error) {
	if store == nil {
		return "", nil, fmt.Errorf("storage unavailable")
	}
	rc, err := store.Get(ctx, key)
	if err != nil {
		return "", nil, fmt.Errorf("fetch object %s: %w", key, err)
	}
	defer rc.Close()

	tmp, err := os.CreateTemp("", "weaveclip-obj-*"+filepath.Ext(key))
	if err != nil {
		return "", nil, fmt.Errorf("create temp file: %w", err)
	}
	cleanup := func() { os.Remove(tmp.Name()) }
	// 读 maxBytes+1 检出超限：LimitReader 静默截断会把残缺文件喂给 ffmpeg/whisper（工单 WO8-20）
	written, copyErr := io.Copy(tmp, io.LimitReader(rc, maxBytes+1))
	closeErr := tmp.Close()
	if copyErr != nil {
		cleanup()
		return "", nil, fmt.Errorf("download object %s: %w", key, copyErr)
	}
	if closeErr != nil {
		cleanup()
		return "", nil, closeErr
	}
	if written > maxBytes {
		cleanup()
		return "", nil, fmt.Errorf("object %s exceeds size limit %d", key, maxBytes)
	}
	return tmp.Name(), cleanup, nil
}
