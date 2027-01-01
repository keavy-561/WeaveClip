package service

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"

	"github.com/weaveclip/server/internal/model"
	"github.com/weaveclip/server/internal/repository"
)

// stubProjectRepo 项目仓库桩：可注入 Get 错误。
type stubProjectRepo struct {
	project *model.Project
	getErr  error
}

func (r *stubProjectRepo) ListByUser(userID uint) ([]model.Project, error) { return nil, nil }
func (r *stubProjectRepo) Get(id uint) (*model.Project, error) {
	if r.getErr != nil {
		return nil, r.getErr
	}
	if r.project == nil || r.project.ID != id {
		return nil, gorm.ErrRecordNotFound
	}
	return r.project, nil
}
func (r *stubProjectRepo) Create(p *model.Project) error { return nil }
func (r *stubProjectRepo) Update(p *model.Project) error { return nil }
func (r *stubProjectRepo) Delete(id uint) error          { return nil }

var _ repository.ProjectRepository = (*stubProjectRepo)(nil)

// GetProject：记录不存在 → 哨兵 404；数据库故障必须原样上抛，不伪装成 404。
func TestProjectService_GetProjectErrorMapping(t *testing.T) {
	dbDown := errors.New("connection refused")
	svc := NewProjectService(&stubProjectRepo{getErr: dbDown})
	if _, err := svc.GetProject(1, 1); !errors.Is(err, dbDown) {
		t.Fatalf("db failure should propagate, got %v", err)
	}

	svc = NewProjectService(&stubProjectRepo{})
	if _, err := svc.GetProject(1, 1); !errors.Is(err, ErrProjectNotFound) {
		t.Fatalf("missing project should map to ErrProjectNotFound, got %v", err)
	}

	svc = NewProjectService(&stubProjectRepo{project: &model.Project{ID: 1, UserID: 2}})
	if _, err := svc.GetProject(1, 1); !errors.Is(err, ErrProjectNotFound) {
		t.Fatalf("foreign project should map to ErrProjectNotFound, got %v", err)
	}
}

// 唯一约束判定：优先按 pg 错误码 23505 精确判定；其他 pg 错误码即使文案相近也不算。
func TestIsDuplicateKeyError_PgCodeTakesPrecedence(t *testing.T) {
	if !isDuplicateKeyError(&pgconn.PgError{Code: "23505"}) {
		t.Fatal("pg code 23505 must be duplicate key")
	}
	if isDuplicateKeyError(&pgconn.PgError{Code: "23503", Message: "unique constraint"}) {
		t.Fatal("pg code 23503 (fk violation) must not be treated as duplicate key")
	}
	if !isDuplicateKeyError(errors.New("ERROR: duplicate key value violates unique constraint")) {
		t.Fatal("driver-agnostic string fallback should still work")
	}
	if isDuplicateKeyError(nil) || isDuplicateKeyError(errors.New("boom")) {
		t.Fatal("nil / unrelated error must not be duplicate key")
	}
}
