package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/weaveclip/server/internal/media"
	"github.com/weaveclip/server/internal/storage"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/weaveclip/server/internal/ai"
	"github.com/weaveclip/server/internal/model"
	"github.com/weaveclip/server/internal/repository"
)

// 生成链路错误。
var (
	ErrGenerationNotFound = errors.New("generation not found")
	ErrNoAssets           = errors.New("no video assets in project")
)

// Answer 澄清追问的回填。
type Answer struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
}

// GenerateService 一句话生成时间线（工单 B12）。
type GenerateService struct {
	generations    repository.GenerationRepository
	projects       ProjectFinder
	assets         repository.AssetRepository
	timelines      *TimelineService
	pipeline       *ai.Pipeline
	store          storage.Storage
	whisperAPIKey  string
	whisperBaseURL string
	// BYOK：按用户解析生成管线与转写配置（返回 nil / 空串时回退上面的全局配置）
	pipelineResolver func(userID uint) *ai.Pipeline
	whisperResolver  func(userID uint) (apiKey, baseURL string)
}

// GenerateOptions 一键生成参数：画幅、目标时长、自动字幕与自动配乐开关。
type GenerateOptions struct {
	AspectRatio string  `json:"aspectRatio"`
	DurationSec float64 `json:"durationSec"`
	AutoCaption *bool   `json:"autoCaption"`
	AutoMusic   *bool   `json:"autoMusic"`
}

// WithMediaTools 注入对象存储与 Whisper 配置，用于生成前补齐 ASR 转写。
func (s *GenerateService) WithMediaTools(store storage.Storage, whisperAPIKey, whisperBaseURL string) *GenerateService {
	s.store = store
	s.whisperAPIKey = whisperAPIKey
	s.whisperBaseURL = whisperBaseURL
	return s
}

// SetPipelineResolver 注入按用户解析的 BYOK 生成管线（返回 nil 时回退全局 pipeline）。
func (s *GenerateService) SetPipelineResolver(fn func(userID uint) *ai.Pipeline) {
	s.pipelineResolver = fn
}

// SetWhisperResolver 注入按用户解析的 BYOK 转写配置（返回空 key 时回退全局配置）。
func (s *GenerateService) SetWhisperResolver(fn func(userID uint) (apiKey, baseURL string)) {
	s.whisperResolver = fn
}

func (s *GenerateService) pipelineFor(userID uint) *ai.Pipeline {
	if s.pipelineResolver != nil {
		if p := s.pipelineResolver(userID); p != nil {
			return p
		}
	}
	return s.pipeline
}

func (s *GenerateService) whisperFor(userID uint) (apiKey, baseURL string) {
	if s.whisperResolver != nil {
		if key, base := s.whisperResolver(userID); strings.TrimSpace(key) != "" {
			return key, base
		}
	}
	return s.whisperAPIKey, s.whisperBaseURL
}

// NewGenerateService 创建生成服务。
func NewGenerateService(generations repository.GenerationRepository, projects ProjectFinder,
	assets repository.AssetRepository, timelines *TimelineService, pipeline *ai.Pipeline) *GenerateService {
	return &GenerateService{generations: generations, projects: projects, assets: assets, timelines: timelines, pipeline: pipeline}
}

// isGeneratableAsset 生成可用的素材类型：视频与图片（图片按名义时长整段使用）。
func isGeneratableAsset(a model.Asset) bool {
	return a.Type == "video" || a.Type == "image"
}

// StartGeneration 创建生成任务并异步执行管线；需求模糊时返回 need_input。
func (s *GenerateService) StartGeneration(projectID, userID uint, prompt string, answers []Answer, opts ...GenerateOptions) (*model.Generation, error) {
	var opt GenerateOptions
	if len(opts) > 0 {
		opt = opts[0]
	}
	if _, err := s.projects.GetProject(projectID, userID); err != nil {
		return nil, ErrProjectNotFound
	}
	allAssets, err := s.assets.ListByProject(projectID)
	if err != nil {
		return nil, err
	}
	usableAssets := make([]model.Asset, 0, len(allAssets))
	for _, a := range allAssets {
		if isGeneratableAsset(a) {
			usableAssets = append(usableAssets, a)
		}
	}
	if len(usableAssets) == 0 {
		return nil, ErrNoAssets
	}
	if len(answers) > 0 {
		// 把澄清答案追加进 prompt，形成完整需求描述
		var sb strings.Builder
		sb.WriteString(prompt)
		for _, a := range answers {
			sb.WriteString("\n追问：")
			sb.WriteString(a.Question)
			sb.WriteString(" 回答：")
			sb.WriteString(a.Answer)
		}
		prompt = sb.String()
	}

	gen := &model.Generation{ProjectID: projectID, Prompt: prompt, Status: "processing"}
	if err := s.generations.Create(gen); err != nil {
		return nil, err
	}
	go s.run(*gen, userID, usableAssets, opt)
	return gen, nil
}

func (s *GenerateService) ensureAssetTranscript(ctx context.Context, userID uint, asset *model.Asset) {
	if s.store == nil || asset.StoragePath == "" {
		return
	}
	if ai.ExtractTranscriptText(*asset) != "" {
		return
	}
	apiKey, baseURL := s.whisperFor(userID)
	if !media.WhisperAvailable(apiKey) {
		// 本地 whisper 与 API Key 均不可用时直接跳过，避免白白下载大体积素材
		return
	}
	actx, cancel := context.WithTimeout(ctx, 150*time.Second)
	defer cancel()
	local, cleanup, err := media.FetchObject(actx, s.store, asset.StoragePath, 500<<20)
	if err != nil {
		slog.Warn("generate fetch asset for ASR failed", "assetId", asset.ID, "error", err)
		return
	}
	defer cleanup()
	tr, asrErr := media.TranscribeAuto(actx, local, apiKey, baseURL)
	patch := map[string]any{}
	if asrErr != nil {
		if errors.Is(asrErr, media.ErrWhisperUnavailable) {
			patch["transcriptStatus"] = "whisper not available"
		} else {
			patch["transcriptError"] = asrErr.Error()
		}
	} else if tr != nil {
		patch["transcript"] = tr
	}
	if len(patch) > 0 {
		// 数据库侧原子合并，避免覆盖并发 /analyze 刚写入的 scenes/vision 结果
		if uErr := s.assets.MergeAnalysis(asset.ID, patch); uErr != nil {
			slog.Warn("generate save transcript failed", "assetId", asset.ID, "error", uErr)
			return
		}
	}
	// 内存中的 asset.Analysis 同步合并最新补丁供本次生成的字幕映射立即使用
	analysis := map[string]any{}
	if fresh, gErr := s.assets.Get(asset.ID); gErr == nil && fresh != nil && len(fresh.Analysis) > 0 {
		_ = json.Unmarshal(fresh.Analysis, &analysis)
	} else if len(asset.Analysis) > 0 {
		_ = json.Unmarshal(asset.Analysis, &analysis)
	}
	for k, v := range patch {
		analysis[k] = v
	}
	if b, mErr := json.Marshal(analysis); mErr == nil {
		asset.Analysis = b
	}
}

func (s *GenerateService) postProcessDSL(raw []byte, usableAssets, allAssets []model.Asset, opt GenerateOptions) []byte {
	var doc ai.DSLTimeline
	if err := json.Unmarshal(raw, &doc); err != nil || len(doc.Tracks) == 0 {
		return raw
	}
	autoCaption := opt.AutoCaption == nil || *opt.AutoCaption
	autoMusic := opt.AutoMusic == nil || *opt.AutoMusic
	if opt.AspectRatio != "" {
		doc.Canvas = ai.CanvasForRatio(opt.AspectRatio)
	}
	changed := opt.AspectRatio != ""
	if autoCaption {
		caps := ai.BuildTranscriptCaptions(&doc, usableAssets)
		if len(caps) > 0 {
			overlapsExisting := func(st, en float64) bool {
				for ti := range doc.Tracks {
					if doc.Tracks[ti].Type != "text" {
						continue
					}
					for _, c := range doc.Tracks[ti].Clips {
						if st < c.End-0.001 && en > c.Start+0.001 {
							return true
						}
					}
				}
				return false
			}
			accepted := make([]ai.DSLClip, 0, len(caps))
			lastEnd := -1.0
			for _, c := range caps {
				if c.Start < lastEnd || overlapsExisting(c.Start, c.End) {
					continue
				}
				accepted = append(accepted, c)
				lastEnd = c.End
			}
			if len(accepted) > 0 {
				foundText := false
				for ti := range doc.Tracks {
					if doc.Tracks[ti].Type == "text" {
						doc.Tracks[ti].Clips = append(doc.Tracks[ti].Clips, accepted...)
						foundText = true
						break
					}
				}
				if !foundText {
					doc.Tracks = append(doc.Tracks, ai.DSLTrack{ID: "t1-caption", Type: "text", Name: "字幕", Clips: accepted})
				}
				changed = true
			}
		}
	}
	if autoMusic {
		hasAudioClips := false
		for _, tr := range doc.Tracks {
			if tr.Type == "audio" && len(tr.Clips) > 0 {
				hasAudioClips = true
				break
			}
		}
		if !hasAudioClips {
			for _, a := range allAssets {
				if a.Type != "audio" {
					continue
				}
				end := doc.Duration
				if a.Duration > 0.5 && a.Duration < end {
					end = a.Duration
				}
				vol := 0.25
				bgmClip := ai.DSLClip{
					ID: "bgm-auto-1", AssetID: strconv.Itoa(int(a.ID)), Type: "audio",
					Start: 0, End: round3Float(end), Speed: 1, Volume: &vol,
				}
				// 优先复用已有的空 audio 轨道（如 canonical a1-music），避免生成前端无法编辑的额外音轨
				reusedIdx := -1
				for idx := range doc.Tracks {
					if doc.Tracks[idx].Type == "audio" {
						reusedIdx = idx
						break
					}
				}
				if reusedIdx >= 0 {
					doc.Tracks[reusedIdx].Clips = append(doc.Tracks[reusedIdx].Clips, bgmClip)
				} else {
					doc.Tracks = append(doc.Tracks, ai.DSLTrack{
						ID:    "a1-music",
						Type:  "audio",
						Name:  "背景音乐",
						Clips: []ai.DSLClip{bgmClip},
					})
				}
				changed = true
				break
			}
		}
	}
	if beats := ai.TimelineBeatsFromSoundtrack(&doc, assetBeatMap(allAssets)); len(beats) > 0 {
		if ai.SnapMainTrackToBeats(&doc, beats, 0.12) {
			changed = true
		}
	}
	if !changed {
		return raw
	}
	if err := doc.Validate(); err != nil {
		slog.Warn("generated enriched DSL failed validation, fallback to raw", "error", err)
		return raw
	}
	out, mErr := json.Marshal(doc)
	if mErr != nil {
		return raw
	}
	return out
}

func round3Float(v float64) float64 {
	return float64(int(v*1000+0.5)) / 1000
}

func assetBeatMap(assets []model.Asset) map[string][]float64 {
	out := make(map[string][]float64, len(assets))
	for _, a := range assets {
		if times := extractBeatTimes(a.Analysis); len(times) > 0 {
			out[strconv.Itoa(int(a.ID))] = times
		}
	}
	return out
}

func extractBeatTimes(raw []byte) []float64 {
	if len(raw) == 0 {
		return nil
	}
	var analysis map[string]any
	if err := json.Unmarshal(raw, &analysis); err != nil {
		return nil
	}
	beats, _ := analysis["beats"].(map[string]any)
	if beats == nil {
		return nil
	}
	rawTimes, _ := beats["times"].([]any)
	out := make([]float64, 0, len(rawTimes))
	for _, v := range rawTimes {
		if f, ok := v.(float64); ok {
			out = append(out, f)
		}
	}
	return out
}

func (s *GenerateService) run(gen model.Generation, userID uint, _ []model.Asset, opt GenerateOptions) {
	defer func() {
		if r := recover(); r != nil {
			slog.Error("generate pipeline panic", "generationId", gen.ID, "panic", r)
			s.fail(&gen, fmt.Sprintf("internal panic: %v", r))
		}
	}()
	autoCaption := opt.AutoCaption == nil || *opt.AutoCaption
	allAssets, lerr := s.assets.ListByProject(gen.ProjectID)
	if lerr != nil || len(allAssets) == 0 {
		allAssets, _ = s.assets.ListByProject(gen.ProjectID)
	}
	usableAssets := make([]model.Asset, 0, len(allAssets))
	for i := range allAssets {
		a := &allAssets[i]
		if a.Type == "video" || a.Type == "image" {
			usableAssets = append(usableAssets, *a)
		}
	}
	if autoCaption && s.store != nil {
		for i := range allAssets {
			a := &allAssets[i]
			if a.Type == "video" || a.Type == "audio" {
				s.ensureAssetTranscript(context.Background(), userID, a)
			}
		}
		byID := map[uint]model.Asset{}
		for _, a := range allAssets {
			byID[a.ID] = a
		}
		for i := range usableAssets {
			if fresh, ok := byID[usableAssets[i].ID]; ok {
				usableAssets[i] = fresh
			}
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	runPrompt := gen.Prompt
	if opt.AspectRatio != "" || opt.DurationSec > 0 {
		ratio := opt.AspectRatio
		if ratio == "" {
			ratio = "16:9"
		}
		runPrompt = fmt.Sprintf("%s\n【创作约束】画幅比例 %s，目标成片时长约 %.0f 秒（用户明确选择的参数，请优先遵守）。",
			runPrompt, ratio, opt.DurationSec)
	}
	result, err := s.pipelineFor(userID).Run(ctx, runPrompt, usableAssets)
	if err != nil {
		if errors.Is(err, ai.ErrLLMNotConfigured) {
			s.fail(&gen, "llm not configured")
			return
		}
		s.fail(&gen, err.Error())
		return
	}
	if result.Intent.NeedMirroring && len(result.Intent.ClarifyingQs) > 0 {
		// 需求模糊：AI 主动追问（Phase 2 验收项）
		gen.Status = "need_input"
		gen.Result = mustJSON(map[string]any{"questions": result.Intent.ClarifyingQs})
		s.save(&gen)
		return
	}
	// DSL 落库为新的时间线版本（叠加自动字幕、画幅和 BGM 轨道）
	dslRaw := s.postProcessDSL([]byte(result.DSLRaw), usableAssets, allAssets, opt)
	timeline, err := s.timelines.SaveInternal(gen.ProjectID, dslRaw, "AI generate")
	if err != nil {
		// 落库失败退回仅写 generations，生成状态仍算完成但无 timelineVersion
		slog.Warn("save generated timeline failed", "generationId", gen.ID, "error", err)
	}
	gen.Status = "completed"
	resultPayload := map[string]any{"dsl": json.RawMessage(dslRaw)}
	if timeline != nil {
		resultPayload["timelineVersion"] = timeline.Version
		resultPayload["timelineId"] = timeline.ID
	}
	gen.Result = mustJSON(resultPayload)
	s.save(&gen)
}

func (s *GenerateService) fail(gen *model.Generation, msg string) {
	gen.Status = "failed"
	gen.Error = msg
	s.save(gen)
}

func (s *GenerateService) save(gen *model.Generation) {
	if err := s.generations.Update(gen); err != nil {
		slog.Error("update generation failed", "generationId", gen.ID, "error", err)
	}
}

// GetGeneration 查询生成状态（属主校验）。
func (s *GenerateService) GetGeneration(id, userID uint) (*model.Generation, error) {
	gen, err := s.generations.Get(id)
	if err != nil {
		return nil, ErrGenerationNotFound
	}
	if _, err := s.projects.GetProject(gen.ProjectID, userID); err != nil {
		return nil, ErrGenerationNotFound
	}
	return gen, nil
}

func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		return []byte(`{}`)
	}
	return b
}
