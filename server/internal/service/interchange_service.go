package service

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/weaveclip/server/internal/ai"
	"github.com/weaveclip/server/internal/interchange"
	"github.com/weaveclip/server/internal/model"
	"github.com/weaveclip/server/internal/repository"
	"github.com/weaveclip/server/internal/storage"
)

// 互通错误（handler 映射为 400/404/500）。
var (
	ErrInvalidInterchange = errors.New("invalid interchange payload")
)

const (
	// maxInterchangeUpload 导入包上限 1GB（zip 内含媒体）。
	maxInterchangeUpload = 1 << 30
	// maxZipEntries / maxZipTotal 防 zip 炸弹。
	maxZipEntries = 4096
	maxZipTotal   = int64(2) << 30
)

// InterchangeService OpenFilm Protocol 0.1 互通（WO16）：film.html ⇄ WeaveClip DSL。
type InterchangeService struct {
	projects  ProjectFinder
	assets    repository.AssetRepository
	uploads   *UploadService
	timelines *TimelineService
	store     storage.Storage
}

// NewInterchangeService 创建互通服务。
func NewInterchangeService(projects ProjectFinder, assets repository.AssetRepository, uploads *UploadService,
	timelines *TimelineService, store storage.Storage) *InterchangeService {
	return &InterchangeService{projects: projects, assets: assets, uploads: uploads, timelines: timelines, store: store}
}

// InterchangeAsset 导入时新建（或复用）的项目素材。
type InterchangeAsset struct {
	ID       uint   `json:"id"`
	FileName string `json:"fileName"`
	Type     string `json:"type"`
	Src      string `json:"src"` // film.html 中引用的相对路径
}

// ImportResultDTO 导入结果。
type ImportResultDTO struct {
	Version       int                `json:"version"`
	ImportedClips int                `json:"importedClips"`
	Assets        []InterchangeAsset `json:"assets"`
	Warnings      []string           `json:"warnings"`
}

// ExportResultDTO 导出结果。
type ExportResultDTO struct {
	FileName string   `json:"-"`
	Zip      []byte   `json:"-"`
	Warnings []string `json:"warnings"`
}

// bundleFile 解包后的文件（路径相对于 film.html 所在目录）。
type bundleFile struct {
	name string
	data []byte
}

// ImportOpenFilm 导入 OpenFilm 工程（zip 或单个 film.html），把媒体入库为项目素材，
// 时间线转换后保存为新版本。
func (s *InterchangeService) ImportOpenFilm(projectID, userID uint, body []byte) (*ImportResultDTO, error) {
	if len(body) == 0 {
		return nil, fmt.Errorf("%w: empty body", ErrInvalidInterchange)
	}
	if len(body) > maxInterchangeUpload {
		return nil, fmt.Errorf("%w: payload exceeds %d bytes", ErrInvalidInterchange, maxInterchangeUpload)
	}
	if _, err := s.projects.GetProject(projectID, userID); err != nil {
		return nil, ErrProjectNotFound
	}
	film, files, err := unpackFilmBundle(body)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidInterchange, err)
	}
	parsed, err := interchange.ParseOpenFilm(film.data)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidInterchange, err)
	}
	doc := parsed.Doc
	if len(doc.Tracks) == 0 && len(doc.Captions) == 0 {
		return nil, fmt.Errorf("%w: film.html has no <section> tracks", ErrInvalidInterchange)
	}

	index := map[string]*bundleFile{}
	for i := range files {
		index[normalizeBundlePath(files[i].name)] = &files[i]
	}
	// film.html 内的 src 相对 film.html 所在目录
	base := path.Dir(film.name)
	resolve := func(src string) *bundleFile {
		if f, ok := index[normalizeBundlePath(path.Join(base, src))]; ok {
			return f
		}
		// 工程把媒体放在别处（如 ../media/）时按文件名兜底：唯一命中才采用，避免认错同名文件
		var hit *bundleFile
		for i := range files {
			if path.Base(files[i].name) == path.Base(src) {
				if hit != nil {
					return nil
				}
				hit = &files[i]
			}
		}
		return hit
	}

	assetInfo := map[string]interchange.AssetInfo{}
	var created []InterchangeAsset
	importAssets := map[string]bool{}
	for ti := range doc.Tracks {
		for ci := range doc.Tracks[ti].Clips {
			importAssets[doc.Tracks[ti].Clips[ci].Src] = true
		}
	}
	srcs := make([]string, 0, len(importAssets))
	for src := range importAssets {
		srcs = append(srcs, src)
	}
	sort.Strings(srcs) // 入库顺序稳定（响应与日志可复现）
	for _, src := range srcs {
		f := resolve(src)
		if f == nil {
			continue // 解析不到的素材由转换层告警并跳过，不造假
		}
		asset, err := s.uploads.ImportBytes(projectID, f.name, contentTypeFor(f.name), f.data)
		if err != nil {
			return nil, fmt.Errorf("import asset %q: %w", src, err)
		}
		info := interchange.AssetInfo{ID: fmt.Sprintf("%d", asset.ID), Duration: asset.Duration, Width: asset.Width, Height: asset.Height}
		if info.Duration <= 0 && asset.Type == "image" {
			// 图片无"时长"：以片段 #t 声明为准（转换层在无 #t 时跳过）
			info.Duration = 0
		}
		assetInfo[src] = info
		created = append(created, InterchangeAsset{ID: asset.ID, FileName: asset.FileName, Type: asset.Type, Src: src})
	}

	res := interchange.ImportOptions{
		ResolveAsset: func(src string) (interchange.AssetInfo, bool) {
			info, ok := assetInfo[src]
			return info, ok
		},
		ResolveCaption: func(src string) ([]byte, bool) {
			f := resolve(src)
			if f == nil {
				return nil, false
			}
			return f.data, true
		},
	}
	result, err := interchange.ImportOpenFilm(doc, res)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidInterchange, err)
	}
	result.Warnings = append(parsed.Warnings, result.Warnings...)
	raw, err := json.Marshal(result.Timeline)
	if err != nil {
		return nil, err
	}
	tl, err := s.timelines.SaveInternal(projectID, raw, "openfilm-import")
	if err != nil {
		return nil, err
	}
	if created == nil {
		created = []InterchangeAsset{}
	}
	return &ImportResultDTO{
		Version: tl.Version, ImportedClips: result.ImportedClips,
		Assets: created, Warnings: nonNil(result.Warnings),
	}, nil
}

// ExportOpenFilm 把项目当前时间线导出为 OpenFilm 工程 zip（film.html + 字幕 + 媒体）。
func (s *InterchangeService) ExportOpenFilm(projectID, userID uint) (*ExportResultDTO, error) {
	if _, err := s.projects.GetProject(projectID, userID); err != nil {
		return nil, ErrProjectNotFound
	}
	tl, err := s.timelines.GetLatest(projectID, userID)
	if err != nil {
		return nil, err
	}
	var dsl ai.DSLTimeline
	if err := json.Unmarshal(tl.TimelineJSON, &dsl); err != nil {
		return nil, fmt.Errorf("%w: malformed dsl: %v", ErrInvalidTimeline, err)
	}
	assets, err := s.assets.ListByProject(projectID)
	if err != nil {
		return nil, err
	}
	byID := map[string]model.Asset{}
	for _, a := range assets {
		byID[fmt.Sprintf("%d", a.ID)] = a
	}
	// 导出路径带素材 ID 前缀：同名文件不冲突，且与项目存储布局一一对应
	srcOf := func(id any) string {
		key := ""
		switch v := id.(type) {
		case string:
			key = v
		case float64:
			key = fmt.Sprintf("%d", int64(v))
		}
		a, ok := byID[key]
		if !ok || a.StoragePath == "" {
			return ""
		}
		return fmt.Sprintf("assets/%s-%s", key, path.Base(strings.ReplaceAll(a.FileName, "\\", "/")))
	}
	result, err := interchange.ExportOpenFilm(&dsl, interchange.ExportOptions{AssetSrc: srcOf})
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidInterchange, err)
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	// 文本文件压缩，媒体文件仅存储（已压缩格式再压无收益）
	putText := func(name string, data []byte) error {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate})
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	}
	if err := putText("film.html", result.Bundle.FilmHTML); err != nil {
		return nil, err
	}
	for name, data := range result.Bundle.Subtitles {
		if err := putText(name, data); err != nil {
			return nil, err
		}
	}
	var readme strings.Builder
	readme.WriteString("WeaveClip → OpenFilm export (OpenFilm Protocol 0.1)\n\n")
	readme.WriteString("Open film.html in the OpenFilm app or any Chromium-based renderer that implements the protocol.\n")
	readme.WriteString("Media referenced by film.html is stored under assets/.\n")
	if len(result.Warnings) > 0 {
		readme.WriteString("\nConversion notes:\n")
		for _, w := range result.Warnings {
			readme.WriteString("- " + w + "\n")
		}
	}
	if err := putText("README.txt", []byte(readme.String())); err != nil {
		return nil, err
	}
	missing := []string{}
	for _, rel := range result.Bundle.Media {
		key := assetKeyFromRel(rel)
		a, ok := byID[key]
		if !ok {
			missing = append(missing, rel)
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		rc, err := s.store.Get(ctx, a.StoragePath)
		cancel()
		if err != nil {
			missing = append(missing, rel)
			continue
		}
		w, err := zw.CreateHeader(&zip.FileHeader{Name: rel, Method: zip.Store})
		if err != nil {
			rc.Close()
			return nil, err
		}
		_, copyErr := io.Copy(w, rc)
		rc.Close()
		if copyErr != nil {
			return nil, copyErr
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	warnings := append([]string(nil), result.Warnings...)
	for _, m := range missing {
		warnings = append(warnings, fmt.Sprintf("media %s could not be read from storage and is missing from the zip", m))
	}
	return &ExportResultDTO{FileName: fmt.Sprintf("weaveclip-project-%d-openfilm.zip", projectID), Zip: buf.Bytes(), Warnings: nonNil(warnings)}, nil
}

func assetKeyFromRel(rel string) string {
	base := path.Base(rel)
	if i := strings.Index(base, "-"); i > 0 {
		return base[:i]
	}
	return ""
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// contentTypeFor 按扩展名给出对象 Content-Type（存储层写入用）。
func contentTypeFor(name string) string {
	switch strings.ToLower(path.Ext(name)) {
	case ".mp4", ".m4v":
		return "video/mp4"
	case ".mov":
		return "video/quicktime"
	case ".webm":
		return "video/webm"
	case ".mkv":
		return "video/x-matroska"
	case ".mp3":
		return "audio/mpeg"
	case ".wav":
		return "audio/wav"
	case ".m4a", ".aac":
		return "audio/mp4"
	case ".ogg":
		return "audio/ogg"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".png":
		return "image/png"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	default:
		return "application/octet-stream"
	}
}

// normalizeBundlePath 统一分隔符并去掉 ./ 前缀。
func normalizeBundlePath(p string) string {
	p = strings.ReplaceAll(p, "\\", "/")
	for strings.HasPrefix(p, "./") {
		p = p[2:]
	}
	return path.Clean(p)
}

// unpackFilmBundle 识别 zip / 单个 film.html，返回 film.html 与其余文件。
func unpackFilmBundle(body []byte) (*bundleFile, []bundleFile, error) {
	if len(body) < 4 || body[0] != 'P' || body[1] != 'K' {
		return &bundleFile{name: "film.html", data: body}, nil, nil
	}
	zr, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		return nil, nil, fmt.Errorf("read zip: %v", err)
	}
	if len(zr.File) > maxZipEntries {
		return nil, nil, fmt.Errorf("zip has too many entries (%d > %d)", len(zr.File), maxZipEntries)
	}
	var files []bundleFile
	var total int64
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		name := normalizeBundlePath(f.Name)
		if strings.HasPrefix(name, "../") || strings.Contains(name, "/../") {
			return nil, nil, fmt.Errorf("zip entry escapes bundle: %s", f.Name)
		}
		rc, err := f.Open()
		if err != nil {
			return nil, nil, err
		}
		// 实际解压字节数受 maxZipTotal 与单文件上限双重限制，不信任头部声明
		data, err := io.ReadAll(io.LimitReader(rc, maxZipTotal-total+1))
		rc.Close()
		if err != nil {
			return nil, nil, err
		}
		total += int64(len(data))
		if total > maxZipTotal {
			return nil, nil, fmt.Errorf("zip uncompressed size exceeds %d bytes", maxZipTotal)
		}
		files = append(files, bundleFile{name: name, data: data})
	}
	var film *bundleFile
	for i := range files {
		if path.Base(files[i].name) != "film.html" {
			continue
		}
		if film == nil || depth(files[i].name) < depth(film.name) {
			film = &files[i]
		}
	}
	if film == nil {
		return nil, nil, errors.New("film.html not found in zip")
	}
	return film, files, nil
}

func depth(p string) int { return strings.Count(p, "/") }
