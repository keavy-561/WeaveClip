package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/weaveclip/server/internal/effects"
	"github.com/weaveclip/server/internal/interchange"
	"github.com/weaveclip/server/internal/model"
	"github.com/weaveclip/server/internal/render"
)

// EffectsRunner 特效渲染执行器（effects.Runner 实现；测试可注入 stub）。
type EffectsRunner interface {
	Render(ctx context.Context, bundleDir, out string, opts effects.Options, onProgress func(float64)) (*effects.Result, error)
}

// effectsLoudness 与快速模式默认响度归一一致（-14 LUFS）。
const effectsLoudness = -14.0

// renderEffects 特效模式（WO17）：同一份 DSL 经 OpenFilm Protocol 0.1 导出为 film.html 工程，
// 交给 OpenFilm（MIT）的浏览器逐帧渲染管线出片。不支持的特性逐条写入 warnings，不静默丢弃。
func (d RenderDeps) renderEffects(ctx context.Context, p *renderPayload, row *model.Render,
	dsl *aiTimeline, assetFiles map[string]string, workDir string,
	notify func(int, string, string), notifyFinal func(map[string]any),
	fail func(string, ...any) error) error {

	if d.Effects == nil {
		return fail("effects renderer not available on worker: install effects-renderer dependencies (npm ci) and chromium-headless-shell, or use fast mode")
	}
	formatName, ext, contentType, fmtErr := render.FormatInfo(p.Format)
	if fmtErr != nil {
		return fail("invalid render format: %v", fmtErr)
	}

	var warnings []string
	// 1. DSL → OpenFilm 工程（与 interchange 导出端点同一转换层）
	bundleDir := filepath.Join(workDir, "bundle")
	if err := os.MkdirAll(bundleDir, 0o755); err != nil {
		return fail("create bundle dir: %v", err)
	}
	srcOf := func(id any) string {
		key := ""
		switch v := id.(type) {
		case string:
			key = v
		case float64:
			key = fmt.Sprintf("%d", int64(v))
		}
		objectKey, ok := p.AssetKeys[key]
		if !ok || objectKey == "" {
			return ""
		}
		return "assets/" + key + "-" + path.Base(strings.ReplaceAll(objectKey, "\\", "/"))
	}
	exported, err := interchange.ExportOpenFilm(dsl, interchange.ExportOptions{AssetSrc: srcOf, FPS: p.FPS})
	if err != nil {
		return fail("export openfilm bundle: %v", err)
	}
	warnings = append(warnings, exported.Warnings...)
	if err := os.WriteFile(filepath.Join(bundleDir, "film.html"), exported.Bundle.FilmHTML, 0o644); err != nil {
		return fail("write film.html: %v", err)
	}
	for rel, data := range exported.Bundle.Subtitles {
		dst := filepath.Join(bundleDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return fail("create subtitle dir: %v", err)
		}
		if err := os.WriteFile(dst, data, 0o644); err != nil {
			return fail("write subtitle %s: %v", rel, err)
		}
	}
	// 2. 媒体本体进工程目录（已下载到本地的素材文件直接复制）
	for _, rel := range exported.Bundle.Media {
		base := path.Base(rel)
		key := base
		if i := strings.Index(base, "-"); i > 0 {
			key = base[:i]
		}
		local, ok := assetFiles[key]
		if !ok {
			warnings = append(warnings, fmt.Sprintf("media %s: asset file missing; the film will reference a missing source", rel))
			continue
		}
		dst := filepath.Join(bundleDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return fail("create assets dir: %v", err)
		}
		if err := copyFile(local, dst); err != nil {
			return fail("copy asset %s: %v", rel, err)
		}
	}

	// 3. 输出分辨率 → 设备像素比（舞台 = DSL 画布；OpenFilm --scale 按 DPR 放大）
	width, height := 1080, 1920
	if w, h, ok := strings.Cut(p.Resolution, "x"); ok {
		if wi, e1 := strconv.Atoi(w); e1 == nil {
			width = wi
		}
		if hi, e2 := strconv.Atoi(h); e2 == nil {
			height = hi
		}
	}
	scale := 1.0
	if dsl.Canvas.Width > 0 {
		scale = float64(width) / float64(dsl.Canvas.Width)
	}
	if dsl.Canvas.Width > 0 && dsl.Canvas.Height > 0 {
		expectedH := float64(dsl.Canvas.Height) * scale
		if math.Abs(expectedH-float64(height)) > math.Max(2, 0.02*float64(height)) {
			warnings = append(warnings, fmt.Sprintf(
				"requested resolution %dx%d differs from the timeline canvas aspect (%dx%d); effects mode renders at the canvas aspect scaled to %dpx wide (about %.0fpx tall)",
				width, height, dsl.Canvas.Width, dsl.Canvas.Height, width, expectedH))
		}
	}
	// 快速模式的画质档位在 OpenFilm 管线无对应旋钮：如实告知，不假装生效
	warnings = append(warnings, fmt.Sprintf(
		"quality preset %q applies to the fast (FFmpeg) pipeline; effects mode uses OpenFilm's high-quality default encode (CRF 16)", p.Quality))

	// 4. 驱动 OpenFilm 渲染，帧进度映射到 15..90
	row.Progress = 15
	_ = d.Renders.Update(row)
	notify(15, "rendering", "")
	output := filepath.Join(workDir, fmt.Sprintf("render-%d%s", p.RenderID, ext))
	result, err := d.Effects.Render(ctx, bundleDir, output, effects.Options{
		FPS: p.FPS, Scale: scale, Loudness: effectsLoudness, Timeout: 30 * time.Minute,
	}, func(progress float64) {
		pct := 15 + int(progress*75)
		if pct > 90 {
			pct = 90
		}
		_ = d.Renders.UpdateProgress(p.RenderID, pct)
		notify(pct, "rendering", "")
	})
	if err != nil {
		return fail("effects render: %v", err)
	}
	warnings = append(warnings, result.Notes...)

	// 5. 产物上传 + 下载地址（与快速模式同一存储布局）
	row.Progress = 92
	_ = d.Renders.Update(row)
	outFile, err := os.Open(output)
	if err != nil {
		return fail("open output: %v", err)
	}
	info, err := outFile.Stat()
	if err != nil {
		outFile.Close()
		return fail("stat output: %v", err)
	}
	uploadKey := fmt.Sprintf("renders/%d%s", p.RenderID, ext)
	if err := d.Store.Put(ctx, uploadKey, outFile, info.Size(), contentType); err != nil {
		outFile.Close()
		return fail("upload render: %v", err)
	}
	outFile.Close()
	downloadURL, err := d.Store.PresignGet(ctx, uploadKey, 24*time.Hour)
	if err != nil {
		return fail("presign download: %v", err)
	}
	row.Status = "completed"
	row.Progress = 100
	row.DownloadURL = downloadURL
	row.FileSize = info.Size()
	row.Warnings = marshalWarnings(warnings)
	now := time.Now()
	row.CompletedAt = &now
	if err := d.Renders.Update(row); err != nil {
		return err
	}
	notifyFinal(map[string]any{
		"type": "completed", "renderId": p.RenderID, "progress": 100, "downloadUrl": downloadURL,
		"downloadPath": fmt.Sprintf("/api/renders/%d/download", p.RenderID), "format": formatName,
		"mode": "effects", "warnings": warnings, "renderSeconds": result.Seconds,
	})
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// marshalWarnings 告警列表 → JSON（空列表存 null，与模型零值一致）。
func marshalWarnings(warnings []string) []byte {
	if len(warnings) == 0 {
		return nil
	}
	b, err := json.Marshal(warnings)
	if err != nil {
		return nil
	}
	return b
}
