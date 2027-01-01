package service

import (
	"encoding/json"
	"testing"

	"github.com/weaveclip/server/internal/ai"
	"github.com/weaveclip/server/internal/model"
	"gorm.io/datatypes"
)

func TestPostProcessDSLEnrichesCanvasCaptionsAndBGM(t *testing.T) {
	rawDoc := ai.DSLTimeline{
		Version: "1.0", FPS: 30, Duration: 4,
		Canvas: ai.DSLCanvas{Width: 1080, Height: 1920},
		Tracks: []ai.DSLTrack{{
			ID: "v1-main", Type: "video",
			Clips: []ai.DSLClip{{ID: "c1", AssetID: "10", Start: 0, End: 4}},
		}},
	}
	raw, _ := json.Marshal(rawDoc)
	auto := true
	assets := []model.Asset{{
		ID: 10, Type: "video", Duration: 10,
		Analysis: datatypes.JSON(`{"transcript":{"text":"欢迎来到织剪","segments":[{"start":0.5,"end":2.5,"text":"欢迎来到织剪"}]}}`),
	}}
	all := append(append([]model.Asset{}, assets...), model.Asset{ID: 99, Type: "audio", Duration: 20})
	svc := &GenerateService{}
	out := svc.postProcessDSL(raw, assets, all, GenerateOptions{AspectRatio: "16:9", AutoCaption: &auto, AutoMusic: &auto})

	var doc ai.DSLTimeline
	if err := json.Unmarshal(out, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Canvas.Width != 1920 || doc.Canvas.Height != 1080 {
		t.Fatalf("canvas not updated: %+v", doc.Canvas)
	}
	textClips := 0
	audioClips := 0
	for _, tr := range doc.Tracks {
		if tr.Type == "text" {
			textClips += len(tr.Clips)
		}
		if tr.Type == "audio" {
			audioClips += len(tr.Clips)
		}
	}
	if textClips != 1 || audioClips != 1 {
		t.Fatalf("expected 1 caption and 1 bgm clip, got text=%d audio=%d", textClips, audioClips)
	}
	if err := doc.Validate(); err != nil {
		t.Fatalf("post processed dsl invalid: %v", err)
	}
}

func TestPostProcessDSLSnapsCutsToBeats(t *testing.T) {
	rawDoc := ai.DSLTimeline{
		Version: "1.0", FPS: 30, Duration: 4,
		Canvas: ai.DSLCanvas{Width: 1080, Height: 1920},
		Tracks: []ai.DSLTrack{{
			ID: "v1-main", Type: "video",
			Clips: []ai.DSLClip{
				{ID: "c1", AssetID: "10", Type: "video", Start: 0, End: 1.95, TrimIn: 0, TrimOut: 1.95},
				{ID: "c2", AssetID: "10", Type: "video", Start: 1.95, End: 4, TrimIn: 1.95, TrimOut: 4},
			},
		}},
	}
	off := false
	rawDoc.Tracks = append(rawDoc.Tracks, ai.DSLTrack{
		ID: "a1-music", Type: "audio",
		Clips: []ai.DSLClip{{ID: "bgm", AssetID: "99", Type: "audio", Start: 0, End: 4, TrimIn: 0, TrimOut: 4, Speed: 1}},
	})
	raw, err := json.Marshal(rawDoc)
	if err != nil {
		t.Fatalf("marshal dsl: %v", err)
	}
	all := []model.Asset{{
		ID: 99, Type: "audio", Duration: 8,
		Analysis: datatypes.JSON(`{"beats":{"times":[0,1,2,3,4],"bpm":120}}`),
	}}
	svc := &GenerateService{}
	out := svc.postProcessDSL(raw, nil, all, GenerateOptions{AutoCaption: &off, AutoMusic: &off})
	var doc ai.DSLTimeline
	if err := json.Unmarshal(out, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Tracks[0].Clips[0].End != 2 {
		t.Fatalf("expected beat-snapped cut at 2s, got %v", doc.Tracks[0].Clips[0].End)
	}
}

func TestPostProcessDSLIgnoresUnusedAudioBeats(t *testing.T) {
	rawDoc := ai.DSLTimeline{
		Version: "1.0", FPS: 30, Duration: 4,
		Canvas: ai.DSLCanvas{Width: 1080, Height: 1920},
		Tracks: []ai.DSLTrack{{
			ID: "v1-main", Type: "video",
			Clips: []ai.DSLClip{
				{ID: "c1", AssetID: "10", Type: "video", Start: 0, End: 1.95, TrimIn: 0, TrimOut: 1.95},
				{ID: "c2", AssetID: "10", Type: "video", Start: 1.95, End: 4, TrimIn: 1.95, TrimOut: 4},
			},
		}},
	}
	raw, _ := json.Marshal(rawDoc)
	off := false
	all := []model.Asset{{
		ID: 99, Type: "audio", Duration: 8,
		Analysis: datatypes.JSON(`{"beats":{"times":[0,1,2,3,4],"bpm":120}}`),
	}}
	svc := &GenerateService{}
	out := svc.postProcessDSL(raw, nil, all, GenerateOptions{AutoCaption: &off, AutoMusic: &off})
	var doc ai.DSLTimeline
	if err := json.Unmarshal(out, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Tracks[0].Clips[0].End != 1.95 {
		t.Fatalf("unused soundtrack beats must not snap cuts, got %v", doc.Tracks[0].Clips[0].End)
	}
}

func TestPostProcessDSLReusesExistingEmptyAudioTrack(t *testing.T) {
	rawDoc := ai.DSLTimeline{
		Version: "1.0", FPS: 30, Duration: 6,
		Canvas: ai.DSLCanvas{Width: 1080, Height: 1920},
		Tracks: []ai.DSLTrack{
			{ID: "v1-main", Type: "video", Clips: []ai.DSLClip{{ID: "c1", AssetID: "10", Type: "video", Start: 0, End: 6}}},
			{ID: "a1-music", Type: "audio", Name: "音乐", Clips: []ai.DSLClip{}},
		},
	}
	raw, _ := json.Marshal(rawDoc)
	auto := true
	all := []model.Asset{{ID: 99, Type: "audio", Duration: 20}}
	svc := &GenerateService{}
	out := svc.postProcessDSL(raw, []model.Asset{}, all, GenerateOptions{AutoMusic: &auto})
	var doc ai.DSLTimeline
	if err := json.Unmarshal(out, &doc); err != nil {
		t.Fatal(err)
	}
	audioTracks := 0
	for _, tr := range doc.Tracks {
		if tr.Type == "audio" {
			audioTracks++
			if tr.ID != "a1-music" || len(tr.Clips) != 1 {
				t.Fatalf("expected BGM placed into existing a1-music track, got %+v", tr)
			}
		}
	}
	if audioTracks != 1 {
		t.Fatalf("expected exactly 1 audio track, got %d", audioTracks)
	}
	if err := doc.Validate(); err != nil {
		t.Fatalf("dsl invalid: %v", err)
	}
}
