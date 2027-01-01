package ai

import "testing"

func TestSnapMainTrackToBeats(t *testing.T) {
	dsl := &DSLTimeline{
		Version: "1.0", FPS: 30, Duration: 4,
		Canvas: DSLCanvas{Width: 1080, Height: 1920},
		Tracks: []DSLTrack{{
			ID: "v1-main", Type: "video",
			Clips: []DSLClip{
				{ID: "c1", AssetID: "1", Type: "video", Start: 0, End: 1.95, TrimIn: 0, TrimOut: 1.95},
				{ID: "c2", AssetID: "1", Type: "video", Start: 1.95, End: 4, TrimIn: 1.95, TrimOut: 4},
			},
		}},
	}
	if !SnapMainTrackToBeats(dsl, []float64{0, 1, 2, 3, 4}, 0.12) {
		t.Fatal("expected snap to change cuts")
	}
	if dsl.Tracks[0].Clips[0].End != 2 {
		t.Fatalf("expected first cut snapped to 2, got %v", dsl.Tracks[0].Clips[0].End)
	}
	if dsl.Tracks[0].Clips[1].Start != 2 {
		t.Fatalf("expected contiguous second clip, got %v", dsl.Tracks[0].Clips[1].Start)
	}
	if err := dsl.Validate(); err != nil {
		t.Fatal(err)
	}
}
