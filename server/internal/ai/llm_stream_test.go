package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMessageStreamExtractorHandlesChunkSplitsAndEscapes(t *testing.T) {
	raw := `{"operations":[{"type":"delete","clipId":"c1"}],"message":"你好\"织影\"\n第二行 emoji: 😀 end"}`
	// 注意 message 放在 operations 之后，也测试字段乱序
	for _, oneByteStep := range []bool{false, true} {
		ex := NewMessageStreamExtractor()
		var got strings.Builder
		if oneByteStep {
			for i := 0; i < len(raw); i++ {
				got.WriteString(ex.Push(raw[i : i+1]))
			}
		} else {
			for i := 0; i < len(raw); i += 7 {
				end := i + 7
				if end > len(raw) {
					end = len(raw)
				}
				got.WriteString(ex.Push(raw[i:end]))
			}
		}
		assert.Equal(t, "你好\"织影\"\n第二行 emoji: 😀 end", got.String(), "extractor must decode escapes and surrogate pairs without leaking JSON")
	}
}

func TestAnthropicClientCompleteStreamParsesSSE(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/v1/messages", r.URL.Path)
		assert.Equal(t, "test-key", r.Header.Get("x-api-key"))
		var body map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		assert.Equal(t, true, body["stream"])
		w.Header().Set("Content-Type", "text/event-stream")
		fl := w.(http.Flusher)
		events := []string{
			`{"type":"message_start"}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Hel"}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"lo"}}`,
			`{"type":"message_stop"}`,
		}
		for _, e := range events {
			fmt.Fprintf(w, "event: message\ndata: %s\n\n", e)
			fl.Flush()
		}
	}))
	defer srv.Close()

	client := NewAnthropicClient("test-key", "claude-test").WithBaseURL(srv.URL)
	var deltas []string
	full, err := client.CompleteStream(context.Background(), "sys", []Message{{Role: "user", Content: "hi"}}, func(s string) error {
		deltas = append(deltas, s)
		return nil
	})
	require.NoError(t, err)
	assert.Equal(t, "Hello", full)
	assert.Equal(t, []string{"Hel", "lo"}, deltas)
}

func TestAnthropicStreamMaxTokensTruncationFails(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"{\"}}\n\n")
		fmt.Fprint(w, "event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"max_tokens\"}}\n\n")
	}))
	defer srv.Close()
	client := NewAnthropicClient("k", "").WithBaseURL(srv.URL)
	_, err := client.CompleteStream(context.Background(), "", []Message{{Role: "user", Content: "x"}}, nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "max_tokens")
}

func TestOpenAIClientCompleteAndStream(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/v1/chat/completions", r.URL.Path)
		assert.Equal(t, "Bearer sk-openai", r.Header.Get("Authorization"))
		var body map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		if body["stream"] == true {
			w.Header().Set("Content-Type", "text/event-stream")
			fl := w.(http.Flusher)
			fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"{\"}}]}\n\n")
			fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"}}]}\n\n")
			fmt.Fprint(w, "data: [DONE]\n\n")
			fl.Flush()
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"choices":[{"message":{"content":"non-stream ok"},"finish_reason":"stop"}]}`)
	}))
	defer srv.Close()
	client := NewOpenAIClient("sk-openai", "gpt-test", srv.URL+"/v1")

	full, err := client.Complete(context.Background(), "sys", []Message{{Role: "user", Content: "hi"}})
	require.NoError(t, err)
	assert.Equal(t, "non-stream ok", full)

	var collected strings.Builder
	full, err = client.CompleteStream(context.Background(), "sys", []Message{{Role: "user", Content: "hi"}}, func(s string) error {
		collected.WriteString(s)
		return nil
	})
	require.NoError(t, err)
	assert.Equal(t, "{ok", full)
	assert.Equal(t, "{ok", collected.String())
}

func TestBuildLLMClientUsesOpenAIKeyAndSafeVision(t *testing.T) {
	c := BuildLLMClient(LLMConfig{OpenAIKey: "sk-test", OpenAIModel: "custom"})
	_, isOpenAI := c.(*OpenAIClient)
	assert.True(t, isOpenAI, "OPENAI_API_KEY must select OpenAIClient even without Anthropic key")
	// MockLLM 与非 Vision 客户端安全转换不 panic
	_ = AsVisionClient(c)
	assert.Nil(t, AsVisionClient(struct{ LLMClient }{nil}))
}

func TestApplyOperationsExtendedAndSpeedTrim(t *testing.T) {
	raw := []byte(`{"version":"1.0","fps":30,"duration":10,"tracks":[
	  {"id":"v1-main","type":"video","clips":[{"id":"c1","assetId":"1","type":"video","start":0,"end":4,"trimIn":0,"trimOut":4,"speed":2}]},
	  {"id":"v2-pip","type":"video","clips":[{"id":"p1","assetId":"2","type":"video","start":3,"end":6}]}
	]}`)
	var dsl DSLTimeline
	require.NoError(t, json.Unmarshal(raw, &dsl))

	b := 15.0
	// speed=2 且 trim 0.5~3.5 → 源区间 3 秒，播放时长应为 1.5 秒
	tin, tout := 0.5, 3.5
	sp := 2.0
	vol := 0.6
	next, err := ApplyOperations(&dsl, []Operation{
		{Type: "trim", ClipID: "c1", TrimIn: &tin, TrimOut: &tout},
		{Type: "change_speed", ClipID: "c1", Speed: &sp},
		{Type: "change_volume", ClipID: "c1", Volume: &vol},
		{Type: "adjust_color", ClipID: "c1", Brightness: &b},
		{Type: "set_transition", ClipID: "c1", Transition: "wipeleft"},
		{Type: "add_clip", AssetID: "3", Duration: &sp},
	})
	require.NoError(t, err)
	require.NoError(t, next.Validate())
	// trim 0.5~3.5 (源 3s) 在 speed=2 下播放 1.5s；随后 change_speed 仍为 2，长度保持 1.5s
	main := next.Tracks[0]
	require.NotEmpty(t, main.Clips)
	assert.InDelta(t, 1.5, main.Clips[0].End-main.Clips[0].Start, 0.001)
	assert.Equal(t, "wipeleft", main.Clips[0].Transition)
	require.NotNil(t, main.Clips[0].Volume)
	assert.InDelta(t, 0.6, *main.Clips[0].Volume, 0.001)
	require.NotNil(t, main.Clips[0].Brightness)
	assert.InDelta(t, 15.0, *main.Clips[0].Brightness, 0.001)
	// 主轨新增 3s 片段后总时长 4.5s；画中画轨保持原 start=3 不被挤回 0
	assert.Len(t, main.Clips, 2)
	for _, tr := range next.Tracks {
		if tr.ID == "v2-pip" {
			assert.InDelta(t, 3.0, tr.Clips[0].Start, 0.001, "PiP overlay timing must be preserved")
		}
	}
}
