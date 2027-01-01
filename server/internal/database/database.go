package database

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/glebarez/sqlite"
	gormpostgres "gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/weaveclip/server/internal/config"
	"github.com/weaveclip/server/internal/model"
	"github.com/weaveclip/server/migrations"
)

// Connect establishes a PostgreSQL connection and runs versioned migrations.
// In non-mock mode, connection failure causes an immediate exit.
// In mock mode (MOCK_MODE=true), it returns nil without attempting connection.
func Connect(cfg *config.Config) (*gorm.DB, error) {
	if isMockMode() {
		slog.Warn("MOCK_MODE enabled, skipping database connection")
		return nil, nil
	}

	if cfg.Database.Driver == "sqlite" {
		return connectSQLite(cfg)
	}
	db, err := gorm.Open(gormpostgres.Open(cfg.DSN()), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Warn),
	})
	if err != nil {
		return nil, fmt.Errorf("database connect failed: %w", err)
	}

	sqlDB, err := db.DB()
	if err == nil {
		sqlDB.SetMaxOpenConns(20)
		sqlDB.SetMaxIdleConns(5)
		sqlDB.SetConnMaxLifetime(time.Hour)
	}

	// Run versioned migrations instead of autoMigrate
	if err := runMigrations(db); err != nil {
		return nil, fmt.Errorf("migrations failed: %w", err)
	}

	slog.Info("database connected", "host", cfg.Database.Host, "db", cfg.Database.DBName)
	return db, nil
}

func runMigrations(db *gorm.DB) error {
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	migrationsDir := "migrations"
	if _, err := os.Stat(migrationsDir); os.IsNotExist(err) {
		slog.Warn("migrations directory not found, skipping migrations")
		return nil
	}
	// 并发启动（server + worker 同时冷启动）可能在 pg 目录表唯一约束上冲突，
	// 对这类瞬时错误做有限次重试（迁移脚本全部 IF NOT EXISTS，重试安全）
	var upErr error
	for attempt := 0; attempt < 5; attempt++ {
		upErr = migrations.Up(sqlDB, migrationsDir)
		if upErr == nil {
			return nil
		}
		msg := upErr.Error()
		if !strings.Contains(msg, "duplicate key") && !strings.Contains(msg, "23505") {
			return upErr
		}
		slog.Warn("concurrent migration conflict, retrying", "attempt", attempt+1)
		time.Sleep(2 * time.Second)
	}
	return upErr
}

// MustConnect is like Connect but exits the process on failure in non-mock mode.
func MustConnect(cfg *config.Config) *gorm.DB {
	return MustConnectWithOptions(cfg, true)
}

// MustConnectWithOptions 连接数据库；migrate=false 时跳过迁移（worker 进程用，
// 避免 server/worker 并发冷启动时在 pg 目录表上产生唯一约束冲突）。
func MustConnectWithOptions(cfg *config.Config, migrate bool) *gorm.DB {
	if migrate {
		db, err := Connect(cfg)
		if err != nil {
			slog.Error("database connection required but failed", "error", err)
			fmt.Fprintf(os.Stderr, "FATAL: %v\n", err)
			os.Exit(1)
		}
		return db
	}

	if isMockMode() {
		slog.Warn("MOCK_MODE enabled, skipping database connection")
		return nil
	}
	if cfg.Database.Driver == "sqlite" {
		// SQLite 的 AutoMigrate 幂等且无并发目录表冲突，直接走完整连接
		return MustConnectWithOptions(cfg, true)
	}
	db, err := gorm.Open(gormpostgres.Open(cfg.DSN()), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Warn),
	})
	if err != nil {
		slog.Error("database connection required but failed", "error", err)
		fmt.Fprintf(os.Stderr, "FATAL: %v\n", err)
		os.Exit(1)
	}
	sqlDB, dbErr := db.DB()
	if dbErr == nil {
		sqlDB.SetMaxOpenConns(20)
		sqlDB.SetMaxIdleConns(5)
		sqlDB.SetConnMaxLifetime(time.Hour)
	}
	return db
}

func isMockMode() bool {
	return os.Getenv("MOCK_MODE") == "true"
}

// IsMockMode reports whether MOCK_MODE is enabled.
func IsMockMode() bool {
	return isMockMode()
}

// IsSQLite reports whether db is the single-machine SQLite connection (desktop mode).
// 单机模式没有 Redis，渲染进度需要像 mock 模式一样由本进程 Hub 直推。
func IsSQLite(db *gorm.DB) bool {
	if db == nil || db.Dialector == nil {
		return false
	}
	return db.Dialector.Name() == "sqlite"
}

// MockProjects constructs mock project data for fallback.
func MockProjects() []model.Project {
	now := time.Now()
	return []model.Project{
		{ID: 1, Name: "NYC Travel Vlog", UserID: 1, Status: "ready", Duration: 45, AspectRatio: "9:16", Style: "energetic", CreatedAt: now.Add(-72 * time.Hour), UpdatedAt: now.Add(-48 * time.Hour)},
		{ID: 2, Name: "Product Teaser", UserID: 1, Status: "draft", Duration: 30, AspectRatio: "16:9", Style: "cinematic", CreatedAt: now.Add(-24 * time.Hour), UpdatedAt: now.Add(-24 * time.Hour)},
		{ID: 3, Name: "Beach Day Reel", UserID: 1, Status: "ready", Duration: 60, AspectRatio: "9:16", Style: "minimal", CreatedAt: now.Add(-96 * time.Hour), UpdatedAt: now.Add(-90 * time.Hour)},
	}
}

// connectSQLite 单机 / 桌面端模式：零外部依赖，数据库为一个文件（默认 ./data/weaveclip.db）。
// PostgreSQL 迁移脚本含有 PG 专属语法，这里改为 GORM AutoMigrate 建表；模型变更时直接改 struct 即可。
func connectSQLite(cfg *config.Config) (*gorm.DB, error) {
	path := cfg.Database.SQLitePath
	if path == "" {
		path = "./data/weaveclip.db"
	}
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("sqlite mkdir: %w", err)
		}
	}
	db, err := gorm.Open(sqlite.Open(path), &gorm.Config{Logger: logger.Default.LogMode(logger.Warn)})
	if err != nil {
		return nil, fmt.Errorf("sqlite open failed: %w", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	// SQLite 写入是库级锁：单连接避免 "database is locked"
	sqlDB.SetMaxOpenConns(1)
	sqlDB.SetConnMaxIdleTime(10 * time.Minute)
	for _, pragma := range []string{"PRAGMA journal_mode = WAL", "PRAGMA busy_timeout = 5000", "PRAGMA foreign_keys = ON"} {
		if err := db.Exec(pragma).Error; err != nil {
			return nil, fmt.Errorf("sqlite pragma: %w", err)
		}
	}
	if err := autoMigrateSQLite(db); err != nil {
		return nil, fmt.Errorf("sqlite automigrate: %w", err)
	}
	slog.Info("database connected", "driver", "sqlite", "path", path)
	return db, nil
}

// SQLiteModels 单机模式需要建表的模型清单（新增模型时同步追加）。
var SQLiteModels = []any{
	&model.User{}, &model.Project{}, &model.Asset{}, &model.Timeline{},
	&model.Edit{}, &model.Generation{}, &model.Render{}, &model.TaskResult{}, &model.AISetting{},
	&model.Template{}, &model.Order{},
}

func autoMigrateSQLite(db *gorm.DB) error {
	return db.AutoMigrate(SQLiteModels...)
}
