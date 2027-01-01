// renderbench 双渲染模式基准工具（WO17）：同一份时间线 DSL 分别走
// 快速模式（render.Compile + ffmpeg）与特效模式（interchange.ExportOpenFilm + OpenFilm），
// 输出 JSON 结果（墙钟、产物大小、告警），供 doc/render-modes-benchmark.md 复现。
//
// 用法：
//
//	go run ./cmd/renderbench --dsl project.json --asset 1=/path/a.mp4 \
//	  --mode fast --out out-fast.mp4 --width 1280 --height 720 --fps 30 --quality mid
//
// 资源占用建议用 /usr/bin/time -v 包裹采集（峰值 RSS / CPU%）。
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/weaveclip/server/internal/ai"
	"github.com/weaveclip/server/internal/effects"
	"github.com/weaveclip/server/internal/interchange"
	"github.com/weaveclip/server/internal/render"
)

type assetFlag []string

func (a *assetFlag) String() string     { return strings.Join(*a, ",") }
func (a *assetFlag) Set(v string) error { *a = append(*a, v); return nil }

func main() {
	var assets assetFlag
	dslPath := flag.String("dsl", "", "时间线 DSL JSON 文件")
	flag.Var(&assets, "asset", "素材映射 id=/path/to/file（可重复）")
	mode := flag.String("mode", "fast", "fast | effects")
	out := flag.String("out", "out.mp4", "输出文件（绝对路径）")
	width := flag.Int("width", 1280, "输出宽")
	height := flag.Int("height", 720, "输出高")
	fps := flag.Int("fps", 30, "帧率")
	quality := flag.String("quality", "mid", "fast 画质档位 high|mid|low")
	effectsDir := flag.String("effects-dir", "../effects-renderer", "effects-renderer 目录")
	flag.Parse()
	if *dslPath == "" {
		fmt.Fprintln(os.Stderr, "--dsl is required")
		os.Exit(2)
	}
	if err := run(*dslPath, assets, *mode, *out, *width, *height, *fps, *quality, *effectsDir); err != nil {
		fmt.Fprintln(os.Stderr, "renderbench:", err)
		os.Exit(1)
	}
}

func run(dslPath string, assets assetFlag, mode, out string, width, height, fps int, quality, effectsDir string) error {
	raw, err := os.ReadFile(dslPath)
	if err != nil {
		return err
	}
	var dsl ai.DSLTimeline
	if err := json.Unmarshal(raw, &dsl); err != nil {
		return fmt.Errorf("parse dsl: %w", err)
	}
	assetFiles := map[string]string{}
	for _, a := range assets {
		id, p, ok := strings.Cut(a, "=")
		if !ok {
			return fmt.Errorf("bad --asset %q (want id=path)", a)
		}
		assetFiles[id] = p
	}
	outAbs, err := filepath.Abs(out)
	if err != nil {
		return err
	}
	workDir, err := os.MkdirTemp("", "renderbench-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(workDir)

	start := time.Now()
	var warnings []string
	var renderSeconds float64
	switch mode {
	case "fast":
		warnings = render.FastModeWarnings(&dsl)
		plan, err := render.Compile(&dsl, assetFiles, render.Options{
			Width: width, Height: height, FPS: fps, WorkDir: workDir,
			Output: outAbs, Format: "mp4", Quality: quality,
		})
		if err != nil {
			return fmt.Errorf("compile: %w", err)
		}
		if plan.Subtitles != "" && plan.SubtitleFile != "" {
			if err := os.WriteFile(plan.SubtitleFile, []byte(plan.Subtitles), 0o644); err != nil {
				return err
			}
		}
		step := plan.Steps[0]
		cmd := exec.Command(step.Args[0], step.Args[1:]...)
		if log, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("ffmpeg: %w\n%s", err, tail(string(log), 2000))
		}
	case "effects":
		bundleDir := filepath.Join(workDir, "bundle")
		if err := os.MkdirAll(bundleDir, 0o755); err != nil {
			return err
		}
		srcOf := func(id any) string {
			key := fmt.Sprint(id)
			p, ok := assetFiles[key]
			if !ok {
				return ""
			}
			return "assets/" + key + "-" + path.Base(p)
		}
		exported, err := interchange.ExportOpenFilm(&dsl, interchange.ExportOptions{AssetSrc: srcOf, FPS: fps})
		if err != nil {
			return fmt.Errorf("export: %w", err)
		}
		warnings = append(warnings, exported.Warnings...)
		if err := os.WriteFile(filepath.Join(bundleDir, "film.html"), exported.Bundle.FilmHTML, 0o644); err != nil {
			return err
		}
		for rel, data := range exported.Bundle.Subtitles {
			dst := filepath.Join(bundleDir, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(dst, data, 0o644); err != nil {
				return err
			}
		}
		for _, rel := range exported.Bundle.Media {
			base := path.Base(rel)
			key := base
			if i := strings.Index(base, "-"); i > 0 {
				key = base[:i]
			}
			local, ok := assetFiles[key]
			if !ok {
				warnings = append(warnings, fmt.Sprintf("media %s: asset file missing", rel))
				continue
			}
			dst := filepath.Join(bundleDir, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				return err
			}
			if err := copyFile(local, dst); err != nil {
				return err
			}
		}
		scale := 1.0
		if dsl.Canvas.Width > 0 {
			scale = float64(width) / float64(dsl.Canvas.Width)
		}
		warnings = append(warnings, fmt.Sprintf(
			"quality preset %q applies to the fast (FFmpeg) pipeline; effects mode uses OpenFilm's high-quality default encode (CRF 16)", quality))
		runner := effects.FromConfig(effectsDir, "", "")
		if ok, reason := runner.Available(context.Background()); !ok {
			return fmt.Errorf("effects renderer unavailable: %s", reason)
		}
		res, err := runner.Render(context.Background(), bundleDir, outAbs, effects.Options{
			FPS: fps, Scale: scale, Loudness: -14, Timeout: 30 * time.Minute,
		}, nil)
		if err != nil {
			return fmt.Errorf("effects render: %w", err)
		}
		warnings = append(warnings, res.Notes...)
		renderSeconds = res.Seconds
	default:
		return fmt.Errorf("unknown mode %q", mode)
	}
	wall := time.Since(start).Seconds()
	info, err := os.Stat(outAbs)
	if err != nil {
		return fmt.Errorf("output missing: %w", err)
	}
	result := map[string]any{
		"mode": mode, "wallSeconds": round2(wall), "outputBytes": info.Size(),
		"resolution": fmt.Sprintf("%dx%d", width, height), "fps": fps, "warnings": warnings,
	}
	if renderSeconds > 0 {
		result["openfilmRenderSeconds"] = round2(renderSeconds)
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(result)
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

func round2(v float64) float64 { return float64(int64(v*100+0.5)) / 100 }

func tail(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[len(s)-n:]
}
