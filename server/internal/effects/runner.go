// Package effects 驱动特效模式渲染：调用 effects-renderer 适配层（Node），
// 由 OpenFilm（MIT）的 Playwright Chromium 逐帧渲染管线出片。本包不含渲染逻辑，
// 只负责进程编排、进度/告警解析与可用性自检（工单 WO17）。
package effects

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Options 特效渲染参数。
type Options struct {
	FPS      int     // 0 → 适配层默认 30
	Scale    float64 // 设备像素比（输出宽 / 舞台宽）；0 或 1 → 不传
	Loudness float64 // 目标响度 LUFS；0 → 不传（OpenFilm 仅防削波）
	Workers  int     // 并行浏览器数；0 → OpenFilm 自行决定
	Timeout  time.Duration
}

// Result 渲染结果。
type Result struct {
	Out     string   `json:"out"`
	Seconds float64  `json:"seconds"`
	Notes   []string `json:"notes"`
}

// Runner 特效渲染进程编排。
type Runner struct {
	Node   string // node 可执行文件（默认 "node"）
	Script string // effects-renderer/render.mjs 绝对路径
	// BrowsersPath 覆盖 PLAYWRIGHT_BROWSERS_PATH：服务端渲染必须指向可写、
	// 且装有匹配版本 chromium-headless-shell 的目录（机器预装目录可能只读/版本不符）。
	BrowsersPath string
	// ExtraEnv 追加环境变量（如 PLAYWRIGHT_DOWNLOAD_HOST 镜像）。
	ExtraEnv []string
}

// NewRunner 创建 runner；script 为 render.mjs 路径。
func NewRunner(node, script, browsersPath string) *Runner {
	if node == "" {
		node = "node"
	}
	return &Runner{Node: node, Script: script, BrowsersPath: browsersPath}
}

// DefaultBrowsersPath 服务端默认浏览器目录（可写）。
func DefaultBrowsersPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".cache", "ms-playwright")
}

func (r *Runner) env() []string {
	env := os.Environ()
	if r.BrowsersPath != "" {
		env = append(env, "PLAYWRIGHT_BROWSERS_PATH="+r.BrowsersPath)
	}
	env = append(env, r.ExtraEnv...)
	return env
}

// CheckResult 可用性自检结果。
type CheckResult struct {
	OK      bool           `json:"ok"`
	Reason  string         `json:"reason"`
	Details map[string]any `json:"details"`
}

// Available 运行适配层 --check（10s 超时）。node/脚本缺失直接返回不可用原因。
func (r *Runner) Available(ctx context.Context) (bool, string) {
	if r == nil || r.Script == "" {
		return false, "effects renderer not configured"
	}
	if _, err := os.Stat(r.Script); err != nil {
		return false, fmt.Sprintf("effects renderer script missing: %s", r.Script)
	}
	if _, err := exec.LookPath(r.Node); err != nil {
		return false, fmt.Sprintf("node executable %q not found", r.Node)
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, r.Node, r.Script, "--check")
	cmd.Env = r.env()
	out, err := cmd.Output()
	if err != nil {
		return false, fmt.Sprintf("effects renderer check failed: %v", err)
	}
	var res CheckResult
	if err := json.Unmarshal(out, &res); err != nil {
		return false, fmt.Sprintf("effects renderer check: malformed answer: %v", err)
	}
	return res.OK, res.Reason
}

// jsonLine 适配层输出的一行 JSON。
type jsonLine struct {
	Type     string   `json:"type"`
	Progress float64  `json:"progress"`
	Text     string   `json:"text"`
	OK       bool     `json:"ok"`
	Out      string   `json:"out"`
	Seconds  float64  `json:"seconds"`
	Notes    []string `json:"notes"`
	Message  string   `json:"message"`
}

// Render 在 bundleDir（OpenFilm Protocol 0.1 工程）上执行特效渲染，产物写到 out。
// onProgress 收到 0..1 的帧进度（可能为 nil）。
func (r *Runner) Render(ctx context.Context, bundleDir, out string, opts Options, onProgress func(float64)) (*Result, error) {
	if r == nil || r.Script == "" {
		return nil, fmt.Errorf("effects renderer not configured")
	}
	args := []string{r.Script, "--bundle", bundleDir, "--out", out}
	if opts.FPS > 0 {
		args = append(args, "--fps", fmt.Sprintf("%d", opts.FPS))
	}
	if opts.Scale > 0 && opts.Scale != 1 {
		args = append(args, "--scale", fmt.Sprintf("%.6f", opts.Scale))
	}
	if opts.Loudness != 0 {
		args = append(args, "--loudness", fmt.Sprintf("%.1f", opts.Loudness))
	}
	if opts.Workers > 0 {
		args = append(args, "--workers", fmt.Sprintf("%d", opts.Workers))
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Minute
	}
	args = append(args, "--timeout", fmt.Sprintf("%d", int(timeout.Seconds())))
	ctx, cancel := context.WithTimeout(ctx, timeout+30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, r.Node, args...)
	cmd.Env = r.env()
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("effects renderer stdout pipe: %w", err)
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start effects renderer: %w", err)
	}
	var result *Result
	var renderErr string
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || !strings.HasPrefix(line, "{") {
			continue
		}
		var ev jsonLine
		if json.Unmarshal([]byte(line), &ev) != nil {
			continue
		}
		switch ev.Type {
		case "progress":
			if onProgress != nil {
				onProgress(ev.Progress)
			}
		case "result":
			result = &Result{Out: ev.Out, Seconds: ev.Seconds, Notes: ev.Notes}
		case "error":
			renderErr = ev.Message
		}
	}
	waitErr := cmd.Wait()
	if renderErr != "" {
		return nil, fmt.Errorf("effects render: %s", renderErr)
	}
	if waitErr != nil {
		return nil, fmt.Errorf("effects renderer: %v (%s)", waitErr, strings.TrimSpace(stderr.String()))
	}
	if result == nil {
		return nil, fmt.Errorf("effects renderer produced no result (%s)", strings.TrimSpace(stderr.String()))
	}
	return result, nil
}

// FromConfig 按配置构建 runner：script = <rendererDir>/render.mjs（绝对路径），
// browsersPath 为空时用 DefaultBrowsersPath（可写目录，避开只读/版本不符的机器预装目录）。
func FromConfig(rendererDir, nodePath, browsersPath string) *Runner {
	script := filepath.Join(rendererDir, "render.mjs")
	if abs, err := filepath.Abs(script); err == nil {
		script = abs
	}
	if browsersPath == "" {
		browsersPath = DefaultBrowsersPath()
	}
	return NewRunner(nodePath, script, browsersPath)
}
