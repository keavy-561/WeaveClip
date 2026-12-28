package ai

import (
	"encoding/json"
	"testing"

	"github.com/weaveclip/server/internal/model"
	"gorm.io/datatypes"
)

func TestBuildTranscriptCaptionsMapsTrimAndSpeed(t *testing.T) {
	assets := []model.Asset{{
		ID: 7, Type: "video", Duration: 12,
		Analysis: datatypes.JSON(`{"transcript":{"text":"你好世界","segments":[{"start":1,"end":2.5,"text":"前半句"},{"start":3,"end":5,"text":"中间句"},{"start":11,"end":12,"text":"片尾旁白"}]}}`),
	}}
	dsl := &DSLTimeline{
		Canvas: DSLCanvas{Width: 1080, Height: 1920}, FPS: 30, Duration: 4,
		Tracks: []DSLTrack{{
			ID: "v1-main", Type: "video",
			Clips: []DSLClip{{ID: "c1", AssetID: "7", Start: 0, End: 4, TrimIn: 2, Speed: 2}},
		}},
	}
	caps := BuildTranscriptCaptions(dsl, assets)
	// src range [2, 10]；seg1 只重叠 [2,2.5] -> tl [0,0.35](最小 0.35 保护)，seg2 [3,5] -> tl [0.5,1.5]；seg3 超出源区间
	if len(caps) != 2 {
		t.Fatalf("expected 2 captions, got %d: %+v", len(caps), caps)
	}
	if caps[0].Text != "前半句" || caps[1].Text != "中间句" || caps[1].Start < 0.49 || caps[1].End > 1.51 {
		t.Fatalf("unexpected mapping: %+v", caps)
	}
	// 拼进 text 轨后必须过 Validate（不重叠、不超长）
	dsl.Tracks = append(dsl.Tracks, DSLTrack{ID: "t1-caption", Type: "text", Clips: caps})
	if err := dsl.Validate(); err != nil {
		t.Fatalf("dsl validation failed: %v", err)
	}
}

func TestSummarizeAssetsIncludesTranscript(t *testing.T) {
	raw, _ := json.Marshal(map[string]any{"transcript": map[string]any{"text": "今天带大家逛东京"}})
	out := SummarizeAssets([]model.Asset{{ID: 1, Type: "video", Duration: 8, Analysis: raw}})
	if len(out) != 1 || out[0].Transcript != "今天带大家逛东京" {
		t.Fatalf("expected transcript in asset summary, got %+v", out)
	}
}

func TestBuildTranscriptCaptionsSkipsShortIntervalWithoutPanic(t *testing.T) {
	// 第一句被下一句起点裁到 <0.2s 丢弃后，第二句遍历不能索引空 clips[-1]
	dsl := &DSLTimeline{
		FPS: 30, Duration: 10,
		Canvas: DSLCanvas{Width: 1920, Height: 1080},
		Tracks: []DSLTrack{{ID: "v1-main", Type: "video", Clips: []DSLClip{{
			ID: "c1", Type: "video", AssetID: "7", Start: 0, End: 5, TrimIn: 0, Speed: 1,
		}}}},
	}
	analysis := datatypes.JSON(`{"transcript":{"segments":[{"start":0,"end":1.0,"text":"a"},{"start":0.1,"end":0.5,"text":"b"}]}}`)
	assets := []model.Asset{{ID: 7, Type: "video", Analysis: analysis}}
	caps := BuildTranscriptCaptions(dsl, assets)
	if len(caps) == 0 || caps[0].Text != "b" {
		t.Fatalf("expected remaining interval 'b' to be emitted safely, got %+v", caps)
	}
}
