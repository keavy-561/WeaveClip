package repository

import (
	"encoding/json"
	"testing"

	"github.com/weaveclip/server/internal/model"
	"gorm.io/datatypes"
)

func TestMockAssetRepoMergeAnalysisPreservesConcurrentKeys(t *testing.T) {
	repo := NewMockAssetRepo([]model.Asset{{
		ID: 9, Type: "video",
		Analysis: datatypes.JSON(`{"scenes":[{"time":1.5}],"vision":{"strongMoments":[{"time":2}]}}`),
	}})
	if err := repo.MergeAnalysis(9, map[string]any{"transcript": map[string]any{"text": "hello"}}); err != nil {
		t.Fatal(err)
	}
	got, err := repo.Get(9)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(got.Analysis, &m); err != nil {
		t.Fatal(err)
	}
	if m["transcript"] == nil || m["scenes"] == nil || m["vision"] == nil {
		t.Fatalf("expected scenes, vision and transcript to all survive merge, got %v", m)
	}
}
