package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/weaveclip/server/internal/model"
	"github.com/weaveclip/server/internal/queue"
	"github.com/weaveclip/server/internal/render"
	"github.com/weaveclip/server/internal/repository"
)

// RenderService 渲染任务编排（工单 B18；双渲染模式 WO17）。
type RenderService struct {
	renders   repository.RenderRepository
	projects  ProjectFinder
	timelines *TimelineService
	assets    repository.AssetRepository
	q         *queue.Queue
	// effectsCheck 特效模式可用性预检（main 注入 effects.Runner.Available）；nil 时不做预检，worker 兜底报错。
	effectsCheck func(ctx context.Context) (bool, string)
}

// SetEffectsAvailability 注入特效渲染可用性预检。
func (s *RenderService) SetEffectsAvailability(fn func(ctx context.Context) (bool, string)) {
	s.effectsCheck = fn
}

// NewRenderService 创建渲染服务。
func NewRenderService(renders repository.RenderRepository, projects ProjectFinder,
	timelines *TimelineService, assets repository.AssetRepository, q *queue.Queue) *RenderService {
	return &RenderService{renders: renders, projects: projects, timelines: timelines, assets: assets, q: q}
}

// StartRender 取项目最新时间线创建渲染任务并入队。
var (
	ErrUnsupportedRenderFormat = fmt.Errorf("unsupported render format")
	ErrUnsupportedRenderMode   = fmt.Errorf("unsupported render mode")
	ErrEffectsUnavailable      = fmt.Errorf("effects renderer unavailable")
)

// NormalizeRenderMode 渲染模式归一化：空 → fast（默认）；仅 fast|effects。
func NormalizeRenderMode(mode string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "", "fast":
		return "fast", nil
	case "effects":
		return "effects", nil
	default:
		return "", ErrUnsupportedRenderMode
	}
}

func (s *RenderService) StartRender(projectID, userID uint, format, resolution string, fps int, quality, mode string) (*model.Render, error) {
	canonicalMode, modeErr := NormalizeRenderMode(mode)
	if modeErr != nil {
		return nil, modeErr
	}
	if canonicalMode == "effects" && s.effectsCheck != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		if ok, reason := s.effectsCheck(ctx); !ok {
			return nil, fmt.Errorf("%w: %s", ErrEffectsUnavailable, reason)
		}
	}
	canonical, _, _, fmtErr := render.FormatInfo(format)
	if fmtErr != nil {
		return nil, ErrUnsupportedRenderFormat
	}
	switch strings.ToLower(strings.TrimSpace(quality)) {
	case "high":
		quality = "high"
	case "low":
		quality = "low"
	default:
		quality = "mid"
	}
	proj, err := s.projects.GetProject(projectID, userID)
	if err != nil {
		return nil, ErrProjectNotFound
	}
	latest, err := s.timelines.GetLatest(projectID, userID)
	if err != nil {
		if err == ErrTimelineNotFound {
			return nil, ErrTimelineNotFound
		}
		return nil, err
	}
	resolution = resolveRenderResolution(resolution, latest.TimelineJSON, proj.AspectRatio)
	if fps <= 0 {
		fps = 30
	}
	render := &model.Render{
		ProjectID:  projectID,
		Format:     canonical,
		Resolution: resolution,
		FPS:        fps,
		Mode:       canonicalMode,
		Status:     "pending",
	}
	if err := s.renders.Create(render); err != nil {
		return nil, err
	}
	// 素材存储 key 快照：worker 经 storage 下载
	assetKeys := map[string]string{}
	if all, err := s.assets.ListByProject(projectID); err == nil {
		for _, a := range all {
			assetKeys[fmt.Sprintf("%d", a.ID)] = a.StoragePath
		}
	}
	taskID, err := s.q.Enqueue(context.Background(), queue.TypeRender, map[string]any{
		"renderId":        render.ID,
		"projectId":       projectID,
		"timelineVersion": latest.Version,
		"resolution":      resolution,
		"fps":             fps,
		"format":          canonical,
		"quality":         quality,
		"mode":            canonicalMode,
		"timelineJson":    json.RawMessage(latest.TimelineJSON),
		"assetKeys":       assetKeys,
	})
	if err != nil {
		render.Status = "failed"
		render.Error = err.Error()
		_ = s.renders.Update(render)
		return nil, err
	}
	_ = taskID // renders 表未存 task_id（task_results 承担轨迹），保留入队返回值占位
	render.Status = "queued"
	if err := s.renders.Update(render); err != nil {
		return nil, err
	}
	return render, nil
}

// GetRender 查询渲染任务（属主校验）。
func (s *RenderService) GetRender(id, userID uint) (*model.Render, error) {
	render, err := s.renders.Get(id)
	if err != nil {
		return nil, ErrTaskNotFound
	}
	if _, err := s.projects.GetProject(render.ProjectID, userID); err != nil {
		return nil, ErrTaskNotFound
	}
	return render, nil
}

// LoadTimelineJSON 供渲染任务加载指定版本时间线（内部调用，已在上层校验属主）。
func (s *RenderService) LoadTimelineJSON(projectID uint, version int) (json.RawMessage, error) {
	timeline, err := s.timelines.GetVersionInternal(projectID, version)
	if err != nil {
		return nil, err
	}
	return json.RawMessage(timeline.TimelineJSON), nil
}

// resolveRenderResolution 把清晰度档位（720p/1080p/2160p）或 WxH 字符串解析为偶数像素 WxH，
// 档位模式按项目时间线画布（或项目画幅）宽高比计算短边，避免把横屏项目渲染成默认竖屏。
func resolveRenderResolution(resolution string, timelineJSON []byte, aspectRatio string) string {
	type dims struct{ w, h float64 }
	canvas := dims{}
	var raw struct {
		Width  float64 `json:"width"`
		Height float64 `json:"height"`
		Canvas struct {
			Width  float64 `json:"width"`
			Height float64 `json:"height"`
		} `json:"canvas"`
	}
	if json.Unmarshal(timelineJSON, &raw) == nil {
		cw, ch := raw.Canvas.Width, raw.Canvas.Height
		if cw <= 0 || ch <= 0 {
			cw, ch = raw.Width, raw.Height
		}
		if cw > 0 && ch > 0 {
			canvas = dims{cw, ch}
		}
	}
	ratio := 16.0 / 9.0
	if canvas.w > 0 && canvas.h > 0 {
		ratio = canvas.w / canvas.h
	} else {
		switch aspectRatio {
		case "9:16":
			ratio = 9.0 / 16.0
		case "1:1":
			ratio = 1
		case "4:3":
			ratio = 4.0 / 3.0
		}
	}

	// 显式 WxH 直接采用（规整为正偶数）
	res := strings.TrimSpace(strings.ToLower(resolution))
	if wStr, hStr, ok := strings.Cut(res, "x"); ok {
		w, e1 := strconv.Atoi(wStr)
		h, e2 := strconv.Atoi(hStr)
		if e1 == nil && e2 == nil && w >= 16 && h >= 16 && w <= 7680 && h <= 7680 {
			if w%2 != 0 {
				w++
			}
			if h%2 != 0 {
				h++
			}
			return fmt.Sprintf("%dx%d", w, h)
		}
	}

	shortSide := 1080.0
	switch res {
	case "720p", "hd":
		shortSide = 720
	case "2160p", "4k", "uhd":
		shortSide = 2160
	}
	var w, h float64
	if ratio >= 1 {
		h = shortSide
		w = shortSide * ratio
	} else {
		w = shortSide
		h = shortSide / ratio
	}
	wi, hi := int(w), int(h)
	if wi%2 != 0 {
		wi++
	}
	if hi%2 != 0 {
		hi++
	}
	return fmt.Sprintf("%dx%d", wi, hi)
}
