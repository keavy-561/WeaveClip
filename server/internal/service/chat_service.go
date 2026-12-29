package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/datatypes"

	"github.com/weaveclip/server/internal/ai"
	"github.com/weaveclip/server/internal/harness"
	"github.com/weaveclip/server/internal/model"
	"github.com/weaveclip/server/internal/repository"
)

// ChatService 对话式编辑（工单 B13）。
type ChatService struct {
	projects  ProjectFinder
	assets    repository.AssetRepository
	timelines *TimelineService
	edits     repository.EditRepository
	llm       ai.LLMClient
	// mock 启发式：LLM 为 MockLLM 时用关键词规则生成操作（便于前端联调）
	mockHeuristic bool
	// agentLLM 非空时走 Agent Harness（tool calling 多轮），否则沿用一次性 JSON 输出链路
	agentLLM harness.LLM
	// agentResolver 按用户解析 BYOK 模型（优先于全局 agentLLM）
	agentResolver func(userID uint) harness.LLM
}

// NewChatService 创建对话编辑服务。
func NewChatService(projects ProjectFinder, assets repository.AssetRepository,
	timelines *TimelineService, edits repository.EditRepository, llm ai.LLMClient) *ChatService {
	return NewChatServiceWithAgent(projects, assets, timelines, edits, llm, nil)
}

// SetAgentLLMResolver 设置按用户解析模型的回调（桌面端 BYOK）。
func (s *ChatService) SetAgentLLMResolver(fn func(userID uint) harness.LLM) { s.agentResolver = fn }

// agentFor 返回本次对话应使用的 Agent 模型。
func (s *ChatService) agentFor(userID uint) harness.LLM {
	if s.agentResolver != nil {
		if l := s.agentResolver(userID); l != nil {
			return l
		}
	}
	return s.agentLLM
}

// NewChatServiceWithAgent 额外注入支持 tool calling 的模型（internal/harness.LLM）；
// 注入后对话编辑走 Agent Harness：模型可先查看时间线/素材，再提交修改操作。
func NewChatServiceWithAgent(projects ProjectFinder, assets repository.AssetRepository,
	timelines *TimelineService, edits repository.EditRepository, llm ai.LLMClient, agentLLM harness.LLM) *ChatService {
	_, isMock := llm.(*ai.MockLLM)
	return &ChatService{
		projects: projects, assets: assets, timelines: timelines, edits: edits, llm: llm,
		mockHeuristic: isMock, agentLLM: agentLLM,
	}
}

// ChatResult 对话编辑结果。
type ChatResult struct {
	Reply      string          `json:"message"`
	Operations []ai.Operation  `json:"operations"`
	Timeline   *model.Timeline `json:"-"` // 无修改时为 nil
}

// Chat 处理一条对话编辑指令（正式应用并落库）。
func (s *ChatService) Chat(projectID, userID uint, message, selectedClipID string) (*ChatResult, error) {
	return s.ChatWithOptions(projectID, userID, message, selectedClipID, false)
}

// ChatWithOptions 处理一条对话编辑指令。
// dryRun=true 时只生成并校验修改操作，不写入时间线版本、不写编辑历史，
// 供前端“AI 剪辑修改单”先预览、用户确认后再走 PUT /timeline 显式落库。
func (s *ChatService) ChatWithOptions(projectID, userID uint, message, selectedClipID string, dryRun bool) (*ChatResult, error) {
	return s.ChatStreamWithOptions(context.Background(), projectID, userID, message, selectedClipID, dryRun, nil)
}

// ChatStreamWithOptions 与 ChatWithOptions 语义一致（含 dryRun 不落库），但当底层 LLM 支持流式推理时
// 通过 onDelta 逐 token 回调自然语言回复（实时解析模型 JSON 中的 message 字段，避免把原始 JSON 推给用户）。
// ctx 传入请求上下文，客户端断连时自动取消上游模型请求。
func (s *ChatService) ChatStreamWithOptions(ctx context.Context, projectID, userID uint, message, selectedClipID string, dryRun bool, onDelta func(string) error) (*ChatResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	project, err := s.projects.GetProject(projectID, userID)
	if err != nil {
		return nil, ErrProjectNotFound
	}
	latest, err := s.timelines.GetLatest(projectID, userID)
	if err != nil {
		if !errors.Is(err, ErrTimelineNotFound) {
			return nil, err
		}
		if dryRun {
			// 预览模式只构造内存空时间线，绝不自动持久化
			rawEmpty, buildErr := buildEmptyTimelineJSON(project.Duration)
			if buildErr != nil {
				return nil, buildErr
			}
			latest = &model.Timeline{ProjectID: projectID, Version: 0, TimelineJSON: rawEmpty}
		} else {
			// 新项目尚未保存过时间线：自动初始化一条空时间线，让对话编辑开箱即用。
			latest, err = s.initEmptyTimeline(projectID, project.Duration)
			if err != nil {
				return nil, err
			}
		}
	}
	assets, err := s.assets.ListByProject(projectID)
	if err != nil {
		return nil, err
	}

	var dsl ai.DSLTimeline
	if err := json.Unmarshal(latest.TimelineJSON, &dsl); err != nil {
		return nil, fmt.Errorf("stored timeline invalid: %w", err)
	}

	agentLLM := s.agentFor(userID)
	var output *ai.ChatAgentOutput
	if s.mockHeuristic && agentLLM == nil {
		output = heuristicChat(message, selectedClipID, &dsl, assets)
		if onDelta != nil && output.Message != "" {
			if dErr := onDelta(output.Message); dErr != nil {
				return nil, dErr
			}
		}
	} else if agentLLM != nil {
		// Agent Harness：工具内部已顺序应用并校验操作，dsl 即为最新时间线
		agent, applied := NewHarnessAgent(HarnessAgentConfig{LLM: agentLLM}, &dsl, assets)
		output, err = runHarnessChat(ctx, agent, applied, message, selectedClipID, onDelta)
		if err != nil {
			return nil, err
		}
		result := &ChatResult{Reply: output.Message, Operations: output.Operations}
		if len(output.Operations) == 0 {
			return result, nil
		}
		if err := s.persistChatResult(projectID, latest, &dsl, output, message, dryRun, result); err != nil {
			return nil, err
		}
		return result, nil
	} else {
		output, err = s.llmChat(ctx, &dsl, assets, message, selectedClipID, onDelta)
		if err != nil {
			return nil, err
		}
	}

	result := &ChatResult{Reply: output.Message, Operations: output.Operations}
	if len(output.Operations) == 0 {
		return result, nil
	}

	newDSL, err := ai.ApplyOperations(&dsl, output.Operations)
	if err != nil {
		return nil, fmt.Errorf("apply operations: %w", err)
	}
	if err := s.persistChatResult(projectID, latest, newDSL, output, message, dryRun, result); err != nil {
		return nil, err
	}
	return result, nil
}

// persistChatResult 校验应用后的时间线并落库（dryRun 时只返回预览），同时写入编辑历史。
func (s *ChatService) persistChatResult(projectID uint, latest *model.Timeline, newDSL *ai.DSLTimeline,
	output *ai.ChatAgentOutput, message string, dryRun bool, result *ChatResult) error {
	// 应用后的时间线必须可直接渲染：全量校验（含同轨无重叠），LLM 产出非法时
	// 明确报错而不是把脏数据落库（工单 WO8-13）
	if err := newDSL.Validate(); err != nil {
		return fmt.Errorf("applied timeline invalid: %w", err)
	}
	raw, err := newDSL.Marshal()
	if err != nil {
		return err
	}
	if dryRun {
		// 仅返回内存预览结果，不落库；正式版本由前端确认修改单后显式 PUT 保存
		result.Timeline = &model.Timeline{ProjectID: projectID, Version: latest.Version, TimelineJSON: datatypes.JSON(raw)}
		return nil
	}
	timeline, err := s.timelines.SaveInternal(projectID, raw, "AI chat edit")
	if err != nil {
		return err
	}
	result.Timeline = timeline

	// 记录编辑历史（Phase 3 验收：每次编辑写入 edits 表）
	opJSON, _ := json.Marshal(output.Operations)
	_ = s.edits.Create(&model.Edit{
		ProjectID:  projectID,
		Message:    message,
		Operation:  datatypes.JSON(opJSON),
		BeforeJSON: datatypes.JSON(latest.TimelineJSON),
		AfterJSON:  datatypes.JSON(raw),
	})
	return nil
}

// initEmptyTimeline 为尚无持久化时间线的项目创建版本 1 空时间线。
// 时长取项目目标时长，非法时回退 30s（DSL 校验要求 duration > 0）。
func (s *ChatService) initEmptyTimeline(projectID uint, duration int) (*model.Timeline, error) {
	if duration <= 0 {
		duration = 30
	}
	raw, err := buildEmptyTimelineJSON(duration)
	if err != nil {
		return nil, err
	}
	return s.timelines.SaveInternal(projectID, raw, "initial empty timeline")
}

func buildEmptyTimelineJSON(duration int) (datatypes.JSON, error) {
	if duration <= 0 {
		duration = 30
	}
	empty := ai.DSLTimeline{
		Version:  "1.0",
		FPS:      30,
		Duration: float64(duration),
		Canvas:   ai.DSLCanvas{Width: 1080, Height: 1920},
		Tracks:   []ai.DSLTrack{},
	}
	b, err := empty.Marshal()
	return datatypes.JSON(b), err
}

func (s *ChatService) llmChat(ctx context.Context, dsl *ai.DSLTimeline, assets []model.Asset, message, selectedClipID string, onDelta func(string) error) (*ai.ChatAgentOutput, error) {
	input, err := json.Marshal(map[string]any{
		"timeline":       dsl,
		"assets":         ai.SummarizeAssets(assets),
		"selectedClipId": selectedClipID,
		"message":        message,
	})
	if err != nil {
		return nil, err
	}
	if onDelta != nil {
		if streamer, ok := s.llm.(ai.StreamingLLMClient); ok {
			extractor := ai.NewMessageStreamExtractor()
			fullText, err := streamer.CompleteStream(ctx, ai.ChatSystem, []ai.Message{{Role: "user", Content: string(input)}}, func(token string) error {
				delta := extractor.Push(token)
				if delta == "" {
					return nil
				}
				return onDelta(delta)
			})
			if err != nil {
				return nil, fmt.Errorf("chat llm stream: %w", err)
			}
			out, parseErr := ai.ParseChatAgentOutput(fullText)
			if parseErr != nil {
				return nil, fmt.Errorf("chat llm parse: %w", parseErr)
			}
			return out, nil
		}
	}
	text, err := s.llm.Complete(ctx, ai.ChatSystem, []ai.Message{{Role: "user", Content: string(input)}})
	if err != nil {
		return nil, fmt.Errorf("chat llm: %w", err)
	}
	out, err := ai.ParseChatAgentOutput(text)
	if err != nil {
		return nil, err
	}
	if onDelta != nil && out.Message != "" {
		if dErr := onDelta(out.Message); dErr != nil {
			return nil, dErr
		}
	}
	return out, nil
}

// heuristicChat mock 模式：按关键词生成确定性操作，便于前端联调。
func heuristicChat(message, selectedClipID string, dsl *ai.DSLTimeline, assets []model.Asset) *ai.ChatAgentOutput {
	msg := strings.ToLower(message)
	out := &ai.ChatAgentOutput{Operations: []ai.Operation{}}

	// 选中的片段：优先 selectedClipID，否则取 video 轨最后一个
	clipID := selectedClipID
	if clipID == "" && len(dsl.Tracks) > 0 {
		for ti := len(dsl.Tracks) - 1; ti >= 0; ti-- {
			if dsl.Tracks[ti].Type == "video" && len(dsl.Tracks[ti].Clips) > 0 {
				clipID = dsl.Tracks[ti].Clips[len(dsl.Tracks[ti].Clips)-1].ID
				break
			}
		}
	}

	// 空时间轴（新项目自动初始化为空）没有可操作的片段：clip 级指令直接给引导，
	// 不产出找不到片段的 operation（ApplyOperations 会报错，整条对话 500）
	if clipID == "" && targetsClipOp(msg) {
		out.Message = "时间轴还是空的，先拖入素材再让我编辑片段。"
		return out
	}

	switch {
	case strings.Contains(msg, "删") || strings.Contains(msg, "delete"):
		out.Operations = append(out.Operations, ai.Operation{Type: "delete", ClipID: clipID})
		out.Message = "已删除片段（mock）"
	case strings.Contains(msg, "缩短") || strings.Contains(msg, "trim"):
		one := 1.0
		three := 3.0
		out.Operations = append(out.Operations, ai.Operation{Type: "trim", ClipID: clipID, TrimIn: &one, TrimOut: &three})
		out.Message = "已把片段修剪为 2 秒（mock）"
	case strings.Contains(msg, "换") || strings.Contains(msg, "replace"):
		if len(assets) > 0 {
			out.Operations = append(out.Operations, ai.Operation{
				Type: "replace", ClipID: clipID, AssetID: fmt.Sprintf("%d", assets[0].ID)})
			out.Message = "已替换片段素材（mock）"
		}
	case strings.Contains(msg, "字幕") || strings.Contains(msg, "caption"):
		out.Operations = append(out.Operations, ai.Operation{Type: "add_caption", ClipID: clipID, Caption: message})
		out.Message = "已添加字幕（mock）"
	case strings.Contains(msg, "开头") || strings.Contains(msg, "reorder"):
		zero := 0
		out.Operations = append(out.Operations, ai.Operation{Type: "reorder", ClipID: clipID, NewIndex: &zero})
		out.Message = "已把片段移到开头（mock）"
	default:
		out.Message = "收到！这是 mock 模式的回复，配置 ANTHROPIC_API_KEY 后可获得真实的 AI 编辑能力。"
	}
	return out
}

// targetsClipOp 判断消息是否指向片段级操作。删/修剪/替换/重排/加字幕五类
// operation 都要求目标片段存在（ApplyOperations 对找不到的片段直接报错）。
func targetsClipOp(msg string) bool {
	return strings.Contains(msg, "删") || strings.Contains(msg, "delete") ||
		strings.Contains(msg, "缩短") || strings.Contains(msg, "trim") ||
		strings.Contains(msg, "换") || strings.Contains(msg, "replace") ||
		strings.Contains(msg, "开头") || strings.Contains(msg, "reorder") ||
		strings.Contains(msg, "字幕") || strings.Contains(msg, "caption")
}
