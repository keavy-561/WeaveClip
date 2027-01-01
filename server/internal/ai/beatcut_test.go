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

func TestSnapMainTrackToBeats_ShrinksDuration(t *testing.T) {
	dsl := &DSLTimeline{
		Version: "1.0", FPS: 30, Duration: 4.10,
		Canvas: DSLCanvas{Width: 1080, Height: 1920},
		Tracks: []DSLTrack{{
			ID: "v1-main", Type: "video",
			Clips: []DSLClip{
				{ID: "c1", AssetID: "1", Type: "video", Start: 0, End: 2.05, TrimIn: 0, TrimOut: 2.05},
				{ID: "c2", AssetID: "1", Type: "video", Start: 2.05, End: 4.10, TrimIn: 2.05, TrimOut: 4.10},
			},
		}},
	}
	if !SnapMainTrackToBeats(dsl, []float64{0, 1, 2, 3, 4}, 0.12) {
		t.Fatal("expected snap to change cuts")
	}
	if dsl.Tracks[0].Clips[1].End != 4.05 {
		t.Fatalf("expected final clip to end at 4.05, got %v", dsl.Tracks[0].Clips[1].End)
	}
	if dsl.Duration != 4.05 {
		t.Fatalf("duration should shrink with the final cut, got %v", dsl.Duration)
	}
}

func TestMapSourceBeatsToTimeline_TrimStartSpeed(t *testing.T) {
	clip := DSLClip{Start: 1, End: 3, TrimIn: 2, TrimOut: 6, Speed: 2}
	got := MapSourceBeatsToTimeline(clip, []float64{1.5, 2, 4, 6, 7})
	want := []float64{1, 2, 3}
	if len(got) != len(want) {
		t.Fatalf("mapped beats = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("mapped beats = %v, want %v", got, want)
		}
	}
}

func TestTimelineBeatsFromSoundtrack_IgnoresUnusedAssets(t *testing.T) {
	dsl := &DSLTimeline{
		Tracks: []DSLTrack{
			{ID: "v1-main", Type: "video", Clips: []DSLClip{{ID: "c1", AssetID: "10", Start: 0, End: 4}}},
			{ID: "a1-music", Type: "audio", Clips: []DSLClip{{ID: "m1", AssetID: "99", Start: 0.5, End: 2.5, TrimIn: 1, TrimOut: 3, Speed: 1}}},
		},
	}
	got := TimelineBeatsFromSoundtrack(dsl, map[string][]float64{
		"88": {0, 1, 2, 3},
		"99": {0.5, 1.0, 2.0, 3.0, 4.0},
	})
	want := []float64{0.5, 1.5, 2.5}
	if len(got) != len(want) {
		t.Fatalf("timeline beats = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("timeline beats = %v, want %v", got, want)
		}
	}
}
