package service

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"

	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/weaveclip/server/internal/model"
	"github.com/weaveclip/server/internal/repository"
	"github.com/weaveclip/server/internal/storage"
)

func setupInterchange(t *testing.T) (*InterchangeService, storage.Storage) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	store, err := storage.NewLocalDiskStorage(filepath.Join(t.TempDir(), "objects"), "")
	require.NoError(t, err)
	assetRepo := repository.NewMockAssetRepo(nil)
	projectService := NewProjectService(repository.NewMockProjectRepo())
	uploads := NewUploadService(assetRepo, projectService, store, "", "")
	timelines := NewTimelineService(repository.NewMockTimelineRepo(), projectService)
	return NewInterchangeService(projectService, assetRepo, uploads, timelines, store), store
}

func buildZip(t *testing.T, files map[string][]byte) []byte {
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

const importFilm = `<!doctype html>
<html><head><meta name="viewport" content="width=1280, height=720"></head>
<body>
<section id="v1">
  <video id="a" src="media/a.mp4#t=0,3" at="0" style="width: 640px"></video>
  <img id="b" src="media/cover.png#t=0,2" at="3"></img>
  <video id="missing" src="media/nope.mp4#t=0,2" at="5"></video>
</section>
<section>
  <track kind="captions" src="subs/zh.vtt" srclang="zh" label="中文">
</section>
</body></html>`

const importVTT = "WEBVTT\n\n00:00:00.000 --> 00:00:01.500\n你好\n"

func TestInterchangeService_ImportZipThenExport(t *testing.T) {
	svc, _ := setupInterchange(t)
	body := buildZip(t, map[string][]byte{
		"openfilm/film.html":       []byte(importFilm),
		"openfilm/media/a.mp4":     bytes.Repeat([]byte("v"), 1024),
		"openfilm/media/cover.png": []byte("png"),
		"openfilm/subs/zh.vtt":     []byte(importVTT),
	})
	res, err := svc.ImportOpenFilm(1, 1, body)
	require.NoError(t, err)
	assert.Equal(t, 1, res.Version)
	assert.Equal(t, 3, res.ImportedClips) // a + cover + 1 条字幕
	require.Len(t, res.Assets, 2)
	assert.Equal(t, "media/a.mp4", res.Assets[0].Src)
	assert.Equal(t, "video", res.Assets[0].Type)
	assert.Equal(t, "image", res.Assets[1].Type)
	joined := strings.Join(res.Warnings, "\n")
	assert.Contains(t, joined, `"media/nope.mp4" is not a project asset`)
	assert.NotContains(t, joined, "media/a.mp4")

	// 素材已入库到项目
	assets, _ := svc.assets.ListByProject(1)
	require.Len(t, assets, 2)
	assert.Equal(t, "ready", assets[0].Status)
	assert.Equal(t, int64(1024), assets[0].FileSize)

	// 导出：zip 含 film.html、字幕与媒体本体
	out, err := svc.ExportOpenFilm(1, 1)
	require.NoError(t, err)
	assert.Equal(t, "weaveclip-project-1-openfilm.zip", out.FileName)
	zr, err := zip.NewReader(bytes.NewReader(out.Zip), int64(len(out.Zip)))
	require.NoError(t, err)
	names := map[string]string{}
	for _, f := range zr.File {
		rc, _ := f.Open()
		data, _ := io.ReadAll(rc)
		rc.Close()
		names[f.Name] = string(data)
	}
	assert.Contains(t, names["film.html"], `src="assets/`)
	assert.Contains(t, names["film.html"], `kind="captions"`)
	assert.Contains(t, names, "README.txt")
	assert.Contains(t, names, "subtitles/t1.vtt")
	assert.NotContains(t, names, "subs/zh.vtt") // 原字幕文件不重复打包，导出包只含重新生成的 subtitles/
	assert.Equal(t, strings.Repeat("v", 1024), names["assets/"+itoa(assets[0].ID)+"-a.mp4"])
	assert.Empty(t, out.Warnings)
}

func itoa(n uint) string {
	b, _ := json.Marshal(n)
	return string(b)
}

func TestInterchangeService_ImportHTMLWithoutMedia(t *testing.T) {
	svc, _ := setupInterchange(t)
	_, err := svc.ImportOpenFilm(1, 1, []byte(importFilm))
	// 单个 film.html 没有媒体：所有片段被跳过 → 拒绝导入而不是生成空时间线
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no playable clips")
}

func TestInterchangeService_ImportRejectsBadInput(t *testing.T) {
	svc, _ := setupInterchange(t)
	_, err := svc.ImportOpenFilm(1, 1, []byte("not a zip and not html"))
	require.Error(t, err)
	_, err = svc.ImportOpenFilm(1, 1, buildZip(t, map[string][]byte{"readme.txt": []byte("x")}))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "film.html not found")
	// 不存在的项目 / 非属主
	_, err = svc.ImportOpenFilm(999, 1, []byte(importFilm))
	assert.ErrorIs(t, err, ErrProjectNotFound)
	_, err = svc.ExportOpenFilm(1, 2)
	assert.ErrorIs(t, err, ErrProjectNotFound)
	// 无时间线
	_, err = svc.ExportOpenFilm(1, 1)
	assert.ErrorIs(t, err, ErrTimelineNotFound)
}

func TestInterchangeService_ImportZipBombGuards(t *testing.T) {
	svc, _ := setupInterchange(t)
	_, err := svc.ImportOpenFilm(1, 1, bytes.Repeat([]byte("PK\x03\x04garbage"), 10))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "read zip")

	// 路径穿越
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.CreateHeader(&zip.FileHeader{Name: "../evil.html"})
	_, _ = w.Write([]byte(importFilm))
	_ = zw.Close()
	_, err = svc.ImportOpenFilm(1, 1, buf.Bytes())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "escapes bundle")
}

func TestGuessAssetType(t *testing.T) {
	assert.Equal(t, "video", GuessAssetType("video/mp4; charset=binary", "a.mp4"))
	assert.Equal(t, "audio", GuessAssetType("", "x.WAV"))
	assert.Equal(t, "image", GuessAssetType("", "p.webp"))
	assert.Equal(t, "", GuessAssetType("text/html", "index.html"))
}

// 素材读取失败时导出必须告警而不是静默丢媒体
func TestInterchangeService_ExportWarnsMissingMedia(t *testing.T) {
	svc, store := setupInterchange(t)
	ctx := context.Background()
	require.NoError(t, store.Put(ctx, "projects/1/7/gone.mp4", bytes.NewReader([]byte("x")), 1, "video/mp4"))
	_ = svc.assets.Create(&model.Asset{ProjectID: 1, Type: "video", Status: "ready", FileName: "gone.mp4", StoragePath: "projects/1/7/missing.mp4"})
	assets, _ := svc.assets.ListByProject(1)
	raw := `{"version":"1.0","fps":30,"duration":2,"tracks":[{"id":"v1","type":"video","clips":[{"id":"c1","assetId":"` + itoa(assets[0].ID) + `","type":"video","start":0,"end":2}]}]}`
	_, err := svc.timelines.Save(1, 1, []byte(raw), "test")
	require.NoError(t, err)
	out, err := svc.ExportOpenFilm(1, 1)
	require.NoError(t, err)
	require.Len(t, out.Warnings, 1)
	assert.Contains(t, out.Warnings[0], "could not be read from storage")
}
