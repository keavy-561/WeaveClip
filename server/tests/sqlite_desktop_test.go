package tests_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/weaveclip/server/internal/config"
	"github.com/weaveclip/server/internal/database"
	"github.com/weaveclip/server/internal/model"
	"github.com/weaveclip/server/internal/repository"
	"gorm.io/datatypes"
)

// 单机 / 桌面端模式：DATABASE_DRIVER=sqlite 应零外部依赖建表并可读写（含 jsonb 字段与 MergeAnalysis）。
func TestSQLite_DesktopModeRoundTrip(t *testing.T) {
	cfg := &config.Config{}
	cfg.Database.Driver = "sqlite"
	cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "nested", "wc.db")
	db, err := database.Connect(cfg)
	if err != nil {
		t.Fatal(err)
	}
	sub := "usr_cf_1"
	u := &model.User{Email: "a@b.c", Name: "A", CFSub: &sub, Role: "user"}
	if err := db.Create(u).Error; err != nil {
		t.Fatal(err)
	}
	// 本地账号 cf_sub 为 NULL，不与唯一索引冲突
	if err := db.Create(&model.User{Email: "d@e.f", Name: "D", Role: "user"}).Error; err != nil {
		t.Fatalf("second local user must not violate cf_sub unique index: %v", err)
	}

	repo := repository.NewGormAssetRepo(db)
	asset := &model.Asset{ProjectID: 1, FileName: "clip.mp4", StoragePath: "p/clip.mp4", Type: "video", Metadata: datatypes.JSON(`{}`)}
	if err := repo.Create(asset); err != nil {
		t.Fatal(err)
	}
	if err := repo.MergeAnalysis(asset.ID, map[string]any{"duration": 3}); err != nil {
		t.Fatalf("MergeAnalysis on sqlite: %v", err)
	}
	if err := repo.MergeAnalysis(asset.ID, map[string]any{"width": 1920}); err != nil {
		t.Fatal(err)
	}
	got, err := repo.Get(asset.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got.Analysis), "duration") || !strings.Contains(string(got.Analysis), "width") {
		t.Fatalf("analysis not merged: %s", got.Analysis)
	}
	renderRepo := repository.NewGormRenderRepo(db)
	row := &model.Render{ProjectID: 1, Status: "rendering", Progress: 10}
	if err := renderRepo.Create(row); err != nil {
		t.Fatalf("create render: %v", err)
	}
	if err := renderRepo.UpdateProgress(row.ID, 40); err != nil {
		t.Fatalf("sqlite UpdateProgress: %v", err)
	}
	if err := renderRepo.UpdateProgress(row.ID, 25); err != nil {
		t.Fatalf("sqlite UpdateProgress monotonic: %v", err)
	}
	gotRender, err := renderRepo.Get(row.ID)
	if err != nil {
		t.Fatal(err)
	}
	if gotRender.Progress != 40 {
		t.Fatalf("progress should stay monotonic at 40, got %d", gotRender.Progress)
	}

	// 重复连接（AutoMigrate 幂等）
	if _, err := database.Connect(cfg); err != nil {
		t.Fatalf("second connect: %v", err)
	}
}
