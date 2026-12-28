package tests

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/weaveclip/server/internal/ai"
	"github.com/weaveclip/server/internal/model"
	"github.com/weaveclip/server/internal/repository"
	"github.com/weaveclip/server/internal/service"
)

func newAITestStack(t *testing.T, llm ai.LLMClient) (*service.GenerateService, *service.ChatService, *service.TimelineService, repository.AssetRepository) {
	t.Helper()
	repository.ResetMockProjectStore()
	repository.AddMockProject(model.Project{ID: 1, UserID: 1, Name: "AI Test"})
	projectSvc := service.NewProjectService(repository.NewMockProjectRepo())
	assetRepo := repository.NewMockAssetRepo(nil)
	timelineSvc := service.NewTimelineService(repository.NewMockTimelineRepo(), projectSvc)
	generationRepo := repository.NewMockGenerationRepo()
	editRepo := repository.NewMockEditRepo()

	pipeline := ai.NewPipeline(llm)
	if _, ok := llm.(*ai.MockLLM); ok {
		pipeline.EnableHeuristic = true
	}
	genSvc := service.NewGenerateService(generationRepo, projectSvc, assetRepo, timelineSvc, pipeline)
	chatSvc := service.NewChatService(projectSvc, assetRepo, timelineSvc, editRepo, llm)
	return genSvc, chatSvc, timelineSvc, assetRepo
}

func TestGenerateService_MockHeuristicFlow(t *testing.T) {
	genSvc, _, _, assetRepo := newAITestStack(t, ai.NewMockLLM())

	// 无素材 → 422 语义错误
	_, err := genSvc.StartGeneration(1, 1, "剪一个视频", nil)
	assert.ErrorIs(t, err, service.ErrNoAssets)

	// 注入两个素材
	require.NoError(t, assetRepo.Create(&model.Asset{ID: 1, ProjectID: 1, Type: "video", FileName: "a.mp4", Duration: 6, Status: "ready"}))
	require.NoError(t, assetRepo.Create(&model.Asset{ID: 2, ProjectID: 1, Type: "video", FileName: "b.mp4", Duration: 6, Status: "ready"}))

	gen, err := genSvc.StartGeneration(1, 1, "剪一个10秒的视频", nil)
	require.NoError(t, err)
	assert.Equal(t, "processing", gen.Status)

	// 轮询直到完成（异步管线）
	deadline := time.Now().Add(5 * time.Second)
	var done *model.Generation
	for time.Now().Before(deadline) {
		g, err := genSvc.GetGeneration(gen.ID, 1)
		require.NoError(t, err)
		if g.Status == "completed" || g.Status == "failed" || g.Status == "need_input" {
			done = g
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	require.NotNil(t, done, "generation did not finish in time")
	assert.Equal(t, "completed", done.Status, "error: %s", done.Error)

	var result map[string]any
	require.NoError(t, json.Unmarshal(done.Result, &result))
	assert.Contains(t, result, "dsl")
	assert.Contains(t, result, "timelineVersion")
}

func TestChatService_MockHeuristicDelete(t *testing.T) {
	_, chatSvc, timelineSvc, assetRepo := newAITestStack(t, ai.NewMockLLM())
	require.NoError(t, assetRepo.Create(&model.Asset{ID: 1, ProjectID: 1, Type: "video", FileName: "a.mp4", Duration: 6, Status: "ready"}))

	// 先造一个时间线版本
	_, err := timelineSvc.SaveInternal(1, []byte(`{"version":"1.0","fps":30,"duration":6,"canvas":{"width":1080,"height":1920},"tracks":[{"id":"v1","type":"video","clips":[{"id":"c1","assetId":"1","type":"video","start":0,"end":6}]}]}`), "seed")
	require.NoError(t, err)

	result, err := chatSvc.Chat(1, 1, "把那个片段删掉", "c1")
	require.NoError(t, err)
	assert.NotEmpty(t, result.Operations)
	require.NotNil(t, result.Timeline)
	assert.Equal(t, 2, result.Timeline.Version)
}

// 新项目尚无时间线时，Chat 不应报 ErrTimelineNotFound，而是自动初始化一条空时间线，
// 保证编辑器 AI 面板对新项目开箱即用（旧行为会让新项目完全无法对话编辑）。
func TestChatService_NoTimelineAutoInitializes(t *testing.T) {
	_, chatSvc, timelineSvc, _ := newAITestStack(t, ai.NewMockLLM())

	// 前置：确实没有时间线
	_, err := timelineSvc.GetLatest(1, 1)
	require.ErrorIs(t, err, service.ErrTimelineNotFound)

	// 非片段级指令：成功返回 mock 回复，无操作、不落新版本
	result, err := chatSvc.Chat(1, 1, "随便改改", "")
	require.NoError(t, err)
	assert.NotEmpty(t, result.Reply)
	assert.Empty(t, result.Operations)
	assert.Nil(t, result.Timeline)

	// 空时间线已被自动创建为版本 1
	tl, err := timelineSvc.GetLatest(1, 1)
	require.NoError(t, err)
	assert.Equal(t, 1, tl.Version)
	var dsl ai.DSLTimeline
	require.NoError(t, json.Unmarshal(tl.TimelineJSON, &dsl))
	assert.Empty(t, dsl.Tracks)

	// 空时间轴上的片段级指令：给出引导文案，而不是产出找不到目标片段的 operation
	result, err = chatSvc.Chat(1, 1, "把那个片段删掉", "")
	require.NoError(t, err)
	assert.Empty(t, result.Operations)
	assert.Nil(t, result.Timeline)
	assert.Contains(t, result.Reply, "时间轴还是空的")
}

func TestChatService_DryRunDoesNotPersist(t *testing.T) {
	_, chatSvc, timelineSvc, assetRepo := newAITestStack(t, ai.NewMockLLM())
	require.NoError(t, assetRepo.Create(&model.Asset{ID: 1, ProjectID: 1, Type: "video", FileName: "a.mp4", Duration: 6, Status: "ready"}))

	// 1) 全新无时间线项目：dryRun 不得触发自动初始化落库
	_, err := chatSvc.ChatWithOptions(1, 1, "随便改改", "", true)
	require.NoError(t, err)
	_, err = timelineSvc.GetLatest(1, 1)
	require.ErrorIs(t, err, service.ErrTimelineNotFound, "dryRun must not persist an initialized timeline")

	// 2) 已有时间线项目：dryRun 返回操作，但版本号与内容不变
	_, err = timelineSvc.SaveInternal(1, []byte(`{"version":"1.0","fps":30,"duration":6,"canvas":{"width":1080,"height":1920},"tracks":[{"id":"v1","type":"video","clips":[{"id":"c1","assetId":"1","type":"video","start":0,"end":6}]}]}`), "seed")
	require.NoError(t, err)

	res, err := chatSvc.ChatWithOptions(1, 1, "把那个片段删掉", "c1", true)
	require.NoError(t, err)
	require.NotEmpty(t, res.Operations)
	assert.Equal(t, "delete", res.Operations[0].Type)

	tl, err := timelineSvc.GetLatest(1, 1)
	require.NoError(t, err)
	assert.Equal(t, 1, tl.Version, "dryRun must not create a new timeline version")
	assert.Contains(t, string(tl.TimelineJSON), `"id":"c1"`, "dryRun must not delete clips in stored timeline")

	// 3) 非 dryRun 仍然正式应用落库
	res2, err := chatSvc.Chat(1, 1, "把那个片段删掉", "c1")
	require.NoError(t, err)
	require.NotNil(t, res2.Timeline)
	assert.Equal(t, 2, res2.Timeline.Version)
}
