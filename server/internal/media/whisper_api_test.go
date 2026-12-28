package media

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTranscribeWithAPIMultipartAndResult(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/v1/audio/transcriptions", r.URL.Path)
		assert.Equal(t, "Bearer sk-test", r.Header.Get("Authorization"))
		require.NoError(t, r.ParseMultipartForm(32<<20))
		assert.Equal(t, "whisper-1", r.FormValue("model"))
		_, fh, err := r.FormFile("file")
		require.NoError(t, err)
		// 确认音频字节非空
		assert.Greater(t, fh.Size, int64(0))
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"text":"你好世界","segments":[{"start":0,"end":1.5,"text":"你好"},{"start":1.5,"end":3,"text":"世界"}]}`)
	}))
	defer srv.Close()

	dir := t.TempDir()
	mp3 := filepath.Join(dir, "voice.mp3")
	require.NoError(t, os.WriteFile(mp3, []byte("fake-mp3-bytes-for-test"), 0o644))

	res, err := TranscribeWithAPI(context.Background(), "sk-test", srv.URL+"/v1", "whisper-1", mp3)
	require.NoError(t, err)
	assert.Equal(t, "你好世界", res["text"])
	segs, ok := res["segments"].([]map[string]any)
	require.True(t, ok)
	assert.Len(t, segs, 2)
	assert.False(t, strings.Contains(res["text"].(string), "error"))
}
