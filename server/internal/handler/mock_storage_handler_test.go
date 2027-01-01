package handler

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/weaveclip/server/internal/storage"
)

func TestMockStorageHandler_RequiresValidSignature(t *testing.T) {
	gin.SetMode(gin.TestMode)
	root := t.TempDir()
	h := NewMockStorageHandler(root, "sign-secret")
	r := gin.New()
	r.Any("/api/mock-storage/*key", h.Handle)

	unsigned := httptest.NewRequest(http.MethodPut, "/api/mock-storage/projects/1/a.bin", bytes.NewReader([]byte("hello")))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, unsigned)
	assert.Equal(t, http.StatusForbidden, w.Code)

	exp := time.Now().Add(time.Minute).Unix()
	sig := storage.MockStorageSignature("sign-secret", http.MethodPut, "projects/1/a.bin", exp)
	q := url.Values{}
	q.Set("exp", strconv.FormatInt(exp, 10))
	q.Set("sig", sig)
	signed := httptest.NewRequest(http.MethodPut, "/api/mock-storage/projects/1/a.bin?"+q.Encode(), bytes.NewReader([]byte("hello")))
	w = httptest.NewRecorder()
	r.ServeHTTP(w, signed)
	require.Equal(t, http.StatusOK, w.Code)
	got, err := os.ReadFile(filepath.Join(root, "projects/1/a.bin"))
	require.NoError(t, err)
	assert.Equal(t, "hello", string(got))
}
