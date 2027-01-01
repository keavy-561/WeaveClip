// Package jobs 异步任务处理器：server（mock 内联）与 worker（Asynq 消费）共用（工单 B16）。
package jobs

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/weaveclip/server/internal/ai"
	"github.com/weaveclip/server/internal/media"
	"github.com/weaveclip/server/internal/model"
	"github.com/weaveclip/server/internal/queue"
	"github.com/weaveclip/server/internal/repository"
	"github.com/weaveclip/server/internal/storage"
	"gorm.io/gorm"
)

// Deps 任务处理器依赖。
type Deps struct {
	Tasks          repository.TaskResultRepository
	Assets         repository.AssetRepository
	Store          storage.Storage
	Tools          media.Tools
	ToolsOK        bool
	WhisperAPIKey  string
	WhisperBaseURL string
	// WhisperResolver 按项目解析属主的 BYOK Whisper 配置（返回空 key 时回退 WhisperAPIKey/WhisperBaseURL）
	WhisperResolver func(projectID uint) (apiKey, baseURL string)
	LLM             ai.LLMClient
	Vision          ai.VisionClient // 多模态客户端（key 缺失时为 nil，Vision 步骤降级）
	FetchMax        int64
}

// Register 把所有任务处理器注册到队列。
func Register(q *queue.Queue, deps Deps) {
	q.Register(queue.TypeAnalyze, deps.handleAnalyze)
	// 重试耗尽 / 不可重试失败 / panic：统一把 task_results 落为 failed 终态（WO12 申报收口）
	q.SetFailureHook(queue.TypeAnalyze, func(payload []byte, err error) {
		var p analyzePayload
		if json.Unmarshal(payload, &p) != nil {
			return
		}
		deps.markAnalyzeFailed(p.TaskResultID, fmt.Sprintf("analyze failed after retries: %v", err))
	})
}

// analyzePayload analyze 任务参数。
type analyzePayload struct {
	TaskResultID uint   `json:"taskResultId"`
	ProjectID    uint   `json:"projectId"`
	AssetIDs     []uint `json:"assetIds"`
}

// handleAnalyze 分析任务：对每个视频素材做场景检测（ffmpeg）+ ASR（whisper，可选）+ Vision（可选），
// 结果聚合写入 assets.analysis 与 task_results。
func (d Deps) handleAnalyze(ctx context.Context, payload []byte) (err error) {
	var p analyzePayload
	// panic 转可见终态：否则 Asynq 重试耗尽后任务永久卡 running（工单 WO8-18）
	defer func() {
		if r := recover(); r != nil {
			slog.Error("handleAnalyze panic", "panic", r)
			d.markAnalyzeFailed(p.TaskResultID, fmt.Sprintf("analyze panic: %v", r))
			err = nil // 已落终态，重试同一个 panic 没有意义
		}
	}()
	if err := json.Unmarshal(payload, &p); err != nil {
		// payload 损坏不可重试（且无从定位 task 行），记录后放弃（工单 WO8-18）
		slog.Error("decode analyze payload failed", "error", err)
		return nil
	}
	task, err := d.Tasks.Get(p.TaskResultID)
	if err != nil {
		// 行不存在（被删除）时重试无意义；其余错误视为可重试（工单 WO8-18）
		if errors.Is(err, gorm.ErrRecordNotFound) {
			slog.Error("analyze task row missing", "taskResultId", p.TaskResultID)
			return nil
		}
		return fmt.Errorf("load task result %d: %w", p.TaskResultID, err)
	}
	task.Status = "running"
	task.Progress = 5
	_ = d.Tasks.Update(task)

	total := len(p.AssetIDs)
	results := make([]map[string]any, 0, total)
	failed := 0
	for i, assetID := range p.AssetIDs {
		asset, err := d.Assets.Get(assetID)
		if err != nil {
			results = append(results, map[string]any{"assetId": assetID, "status": "not_found"})
			failed++
			continue
		}
		assetResult := d.analyzeAsset(ctx, asset)
		if assetResult["status"] == "failed" {
			failed++
		}
		results = append(results, assetResult)

		// 进度落库（80% 留给收尾）
		task.Progress = 5 + (i+1)*75/maxInt(total, 1)
		_ = d.Tasks.Update(task)
	}

	d.alignMulticam(ctx, p.ProjectID, results)

	task.Status = "completed"
	if failed == total && total > 0 {
		task.Status = "failed"
		task.Error = "all assets failed to analyze"
	}
	task.Progress = 100
	task.Result = mustJSON(map[string]any{"assets": results})
	return d.Tasks.Update(task)
}

// markAnalyzeFailed 把分析任务标记为 failed 终态（panic 兜底，工单 WO8-18）。
func (d Deps) markAnalyzeFailed(taskResultID uint, msg string) {
	if taskResultID == 0 {
		return
	}
	task, err := d.Tasks.Get(taskResultID)
	if err != nil {
		slog.Error("mark analyze failed: load task", "taskResultId", taskResultID, "error", err)
		return
	}
	if task.Status == "completed" || task.Status == "failed" {
		return
	}
	task.Status = "failed"
	task.Error = msg
	_ = d.Tasks.Update(task)
}

// whisperFor 返回本次分析使用的 Whisper 配置：优先项目属主的 BYOK 设置，其次服务端全局配置。
func (d Deps) whisperFor(projectID uint) (apiKey, baseURL string) {
	if d.WhisperResolver != nil {
		if key, base := d.WhisperResolver(projectID); strings.TrimSpace(key) != "" {
			return key, base
		}
	}
	return d.WhisperAPIKey, d.WhisperBaseURL
}

// analyzeAsset 处理单个素材；失败记录在返回值中而不中断整个任务。
func (d Deps) analyzeAsset(ctx context.Context, asset *model.Asset) map[string]any {
	out := map[string]any{"assetId": asset.ID, "status": "processed"}
	analysis := map[string]any{"processedAt": time.Now().UTC().Format(time.RFC3339)}

	if asset.Type != "video" && asset.Type != "audio" {
		analysis["status"] = "skipped"
		analysis["reason"] = "only video/audio assets are analyzed"
		out["status"] = "skipped"
		d.saveAnalysis(asset, analysis)
		return out
	}
	// 纯音频转写无需 ffmpeg 场景检测/抽帧：仅在非音频素材或无 ASR 可用性时跳过
	if !d.ToolsOK && asset.Type != "audio" {
		analysis["status"] = "skipped"
		analysis["reason"] = "ffmpeg/ffprobe not available"
		out["status"] = "skipped"
		d.saveAnalysis(asset, analysis)
		return out
	}
	whisperKey, whisperBaseURL := d.whisperFor(asset.ProjectID)
	if asset.Type == "audio" && !media.WhisperAvailable(whisperKey) && !d.ToolsOK {
		analysis["status"] = "skipped"
		analysis["transcriptStatus"] = "whisper not available"
		analysis["reason"] = "whisper not available"
		out["status"] = "skipped"
		d.saveAnalysis(asset, analysis)
		return out
	}

	local, cleanup, err := media.FetchObject(ctx, d.Store, asset.StoragePath, d.fetchMax())
	if err != nil {
		analysis["status"] = "failed"
		analysis["error"] = err.Error()
		out["status"] = "failed"
		d.saveAnalysis(asset, analysis)
		return out
	}
	defer cleanup()

	// 1) 场景检测（仅视频）
	if asset.Type == "video" {
		scenes, sceneErr := media.DetectScenes(ctx, d.Tools, local)
		if sceneErr != nil {
			analysis["scenesError"] = sceneErr.Error()
		} else {
			analysis["scenes"] = scenes
			analysis["clipsAnalyzed"] = len(scenes)
		}
	}

	// 1b) 节奏点检测：智能踩点混剪与后续对齐使用，不依赖 Whisper / LLM。
	if d.ToolsOK {
		if grid, beatErr := media.DetectBeats(ctx, d.Tools, local); beatErr != nil {
			analysis["beatsError"] = beatErr.Error()
		} else if grid != nil {
			analysis["beats"] = grid
		}
	}

	// 2) Whisper ASR（本地 whisper CLI 优先，否则 OpenAI 兼容 Whisper API）
	if transcript, asrErr := media.TranscribeAuto(ctx, local, whisperKey, whisperBaseURL); asrErr != nil {
		if errors.Is(asrErr, media.ErrWhisperUnavailable) {
			analysis["transcriptStatus"] = "whisper not available"
		} else {
			analysis["transcriptError"] = asrErr.Error()
		}
	} else if transcript != nil {
		analysis["transcript"] = transcript
	}

	// 3) Vision 分析（多模态 LLM 可用时）：抽帧 → 结构化内容理解
	if asset.Type != "video" {
		analysis["visionStatus"] = "skipped for audio"
	} else if !d.ToolsOK {
		analysis["visionStatus"] = "skipped (ffmpeg unavailable)"
	} else if d.Vision == nil {
		analysis["visionStatus"] = "not configured"
	} else if visionErr := d.runVision(ctx, local, asset, analysis); visionErr != nil {
		analysis["visionStatus"] = "failed"
		analysis["visionError"] = visionErr.Error()
	} else {
		analysis["visionStatus"] = "succeeded"
	}

	d.saveAnalysis(asset, analysis)
	return out
}

// runVision 抽帧后调用多模态 LLM 产出结构化分析（strongMoments 等）。
func (d Deps) runVision(ctx context.Context, localFile string, asset *model.Asset, analysis map[string]any) error {
	total := asset.Duration
	if total <= 0 {
		total = 6
	}
	// 取三个采样点：开头/中段/后段
	seconds := []float64{0.5, total / 2, total * 0.9}
	frames, err := media.ExtractFramesAt(ctx, d.Tools, localFile, seconds)
	if err != nil {
		return err
	}
	defer media.CleanupFiles(frames)

	images := make([]ai.VisionImage, 0, len(frames))
	for _, f := range frames {
		data, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		images = append(images, ai.VisionImage{Base64: base64.StdEncoding.EncodeToString(data), MediaType: "image/jpeg"})
	}
	if len(images) == 0 {
		return fmt.Errorf("no readable frames")
	}

	const visionSystem = `你是视频素材内容分析器。根据给出的采样帧输出 JSON：
{strongMoments:[{time(number,秒),reason(string)}], talkingHead(bool,是否口播人物), bRoll:[{time,reason}(空镜/转场素材)], duplicates:[{timeA,timeB}(疑似重复画面)]}。
time 以素材时长 %.1f 秒为基准估算。只输出 JSON。`
	text := fmt.Sprintf(visionSystem, total)
	out, err := d.Vision.CompleteVision(ctx, text, "素材文件名："+asset.FileName, images)
	if err != nil {
		return err
	}
	var vision map[string]any
	if err := ai.UnmarshalLooseJSON(out, &vision); err != nil {
		return fmt.Errorf("parse vision output: %w", err)
	}
	analysis["vision"] = vision
	return nil
}

// alignMulticam 对项目内多路视频做音频互相关，写入 multicam.offsetSec（相对第一路视频）。
func (d Deps) alignMulticam(ctx context.Context, projectID uint, results []map[string]any) {
	if !d.ToolsOK || d.Assets == nil || d.Store == nil {
		return
	}
	assets, err := d.Assets.ListByProject(projectID)
	if err != nil {
		return
	}
	videos := make([]model.Asset, 0, len(assets))
	for _, a := range assets {
		if a.Type == "video" && a.StoragePath != "" {
			videos = append(videos, a)
		}
	}
	if len(videos) < 2 {
		return
	}
	if len(videos) > 4 {
		videos = videos[:4]
	}
	locals := make([]string, len(videos))
	cleanups := make([]func(), len(videos))
	defer func() {
		for _, c := range cleanups {
			if c != nil {
				c()
			}
		}
	}()
	for i, a := range videos {
		local, cleanup, fetchErr := media.FetchObject(ctx, d.Store, a.StoragePath, d.fetchMax())
		if fetchErr != nil {
			slog.Warn("multicam fetch failed", "assetId", a.ID, "error", fetchErr)
			continue
		}
		locals[i] = local
		cleanups[i] = cleanup
	}
	if locals[0] == "" {
		return
	}
	refID := videos[0].ID
	for i := range videos {
		if locals[i] == "" {
			continue
		}
		patch := map[string]any{
			"multicam": map[string]any{
				"referenceAssetId": refID,
				"offsetSec":        0.0,
				"score":            1.0,
			},
		}
		if i > 0 {
			aligned, alignErr := media.AlignAudio(ctx, d.Tools, locals[0], locals[i])
			if alignErr != nil {
				slog.Warn("multicam align failed", "assetId", videos[i].ID, "error", alignErr)
				continue
			}
			if aligned == nil || aligned.Score <= 0 {
				slog.Warn("multicam align rejected: insufficient overlap or score", "assetId", videos[i].ID)
				continue
			}
			patch["multicam"] = map[string]any{
				"referenceAssetId": refID,
				"offsetSec":        aligned.OffsetSec,
				"score":            aligned.Score,
			}
		}
		if err := d.Assets.MergeAnalysis(videos[i].ID, patch); err != nil {
			slog.Warn("multicam save failed", "assetId", videos[i].ID, "error", err)
		}
		for _, r := range results {
			if id, ok := r["assetId"].(uint); ok && id == videos[i].ID {
				r["multicam"] = patch["multicam"]
			}
		}
	}
}

func (d Deps) saveAnalysis(asset *model.Asset, analysis map[string]any) {
	b, err := json.Marshal(analysis)
	if err != nil {
		slog.Error("marshal analysis", "assetId", asset.ID, "error", err)
		return
	}
	// 单列更新：分析耗时最长数分钟，整行回写会覆盖上传管线并发写入的
	// metadata/探针字段（工单 WO8-10）
	if err := d.Assets.UpdateAnalysis(asset.ID, b); err != nil {
		slog.Error("save analysis", "assetId", asset.ID, "error", err)
	}
}

func (d Deps) fetchMax() int64 {
	if d.FetchMax > 0 {
		return d.FetchMax
	}
	return 500 << 20
}

func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		return []byte(`{}`)
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
