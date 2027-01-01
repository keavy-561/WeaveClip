package handler

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/weaveclip/server/internal/repository"
	"github.com/weaveclip/server/internal/service"
	"github.com/weaveclip/server/internal/storage"
)

// buildInterchangeZip 构造 OpenFilm 工程 zip。
func buildInterchangeZip(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, data := range files {
		w, err := zw.Create(name)
		require.NoError(t, err)
		_, err = w.Write(data)
		require.NoError(t, err)
	}
	require.NoError(t, zw.Close())
	return buf.Bytes()
}

const interchangeFilm = `<!doctype html>
<html><head><meta name="viewport" content="width=1280, height=720"></head>
<body>
<section id="v1">
  <video id="a" src="media/a.mp4#t=0,3" at="0"></video>
  <video id="missing" src="media/nope.mp4#t=0,2" at="3"></video>
</section>
</body></html>`

func setupInterchangeRouter(t *testing.T, withUser bool) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	store, err := storage.NewLocalDiskStorage(filepath.Join(t.TempDir(), "objects"), "")
	require.NoError(t, err)
	assetRepo := repository.NewMockAssetRepo(nil)
	projectService := service.NewProjectService(repository.NewMockProjectRepo())
	uploads := service.NewUploadService(assetRepo, projectService, store, "", "")
	timelines := service.NewTimelineService(repository.NewMockTimelineRepo(), projectService)
	h := NewInterchangeHandler(service.NewInterchangeService(projectService, assetRepo, uploads, timelines, store))
	router := gin.New()
	if withUser {
		router.Use(func(c *gin.Context) { c.Set("user_id", uint(1)); c.Next() })
	}
	router.POST("/api/projects/:id/interchange/openfilm/import", h.ImportOpenFilm)
	router.POST("/api/projects/:id/interchange/openfilm/export", h.ExportOpenFilm)
	return router
}

func TestInterchangeHandler_ImportExport(t *testing.T) {
	body := buildInterchangeZip(t, map[string][]byte{
		"film.html":   []byte(interchangeFilm),
		"media/a.mp4": []byte("v"),
	})

	// 未登录（无 user_id 上下文）→ 项目非属主 404
	w := httptest.NewRecorder()
	setupInterchangeRouter(t, false).ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/projects/1/interchange/openfilm/import", bytes.NewReader(body)))
	assert.Equal(t, http.StatusNotFound, w.Code)

	router := setupInterchangeRouter(t, true)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/projects/1/interchange/openfilm/import", bytes.NewReader(body)))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var resp struct {
		Import service.ImportResultDTO `json:"import"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, 1, resp.Import.Version)
	assert.Equal(t, 1, resp.Import.ImportedClips)
	require.Len(t, resp.Import.Warnings, 1) // nope.mp4 缺失告警透出
	assert.Contains(t, resp.Import.Warnings[0], "nope.mp4")

	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/projects/1/interchange/openfilm/export", nil))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Equal(t, `attachment; filename="weaveclip-project-1-openfilm.zip"`, w.Header().Get("Content-Disposition"))
	assert.Equal(t, "application/zip", w.Header().Get("Content-Type"))
	assert.True(t, strings.HasPrefix(w.Body.String(), "PK"))

	// 非法输入 → 400
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/projects/1/interchange/openfilm/import", strings.NewReader("<html></html>")))
	assert.Equal(t, http.StatusBadRequest, w.Code)
}
