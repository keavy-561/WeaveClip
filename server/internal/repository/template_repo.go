package repository

import (
	"errors"
	"sync"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/weaveclip/server/internal/model"
)

// TemplateRepository 模板数据访问接口（云端模板 API）。
type TemplateRepository interface {
	// List 返回内置模板 + 该用户的自定义模板；userID=0 时仅返回内置模板。
	List(userID uint) ([]model.Template, error)
	Get(id uint) (*model.Template, error)
	Create(t *model.Template) error
	Delete(id uint) error
	// EnsureBuiltin 按 Key 幂等写入内置模板：缺失则插入，已存在则跳过（不覆盖用户数据）。
	EnsureBuiltin(templates []model.Template) error
}

// ---- GORM 实现 ----

type gormTemplateRepo struct {
	db *gorm.DB
}

// NewGormTemplateRepo 创建基于 GORM 的模板仓库。
func NewGormTemplateRepo(db *gorm.DB) TemplateRepository {
	return &gormTemplateRepo{db: db}
}

func (r *gormTemplateRepo) List(userID uint) ([]model.Template, error) {
	var out []model.Template
	q := r.db.Model(&model.Template{})
	if userID == 0 {
		q = q.Where("builtin = ?", true)
	} else {
		q = q.Where("builtin = ? OR user_id = ?", true, userID)
	}
	if err := q.Order("builtin DESC, sort_order ASC, id ASC").Find(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}

func (r *gormTemplateRepo) Get(id uint) (*model.Template, error) {
	var t model.Template
	if err := r.db.First(&t, id).Error; err != nil {
		return nil, err
	}
	return &t, nil
}

func (r *gormTemplateRepo) Create(t *model.Template) error {
	return r.db.Create(t).Error
}

func (r *gormTemplateRepo) Delete(id uint) error {
	return r.db.Delete(&model.Template{}, id).Error
}

func (r *gormTemplateRepo) EnsureBuiltin(templates []model.Template) error {
	for i := range templates {
		t := templates[i]
		if t.Key == nil || *t.Key == "" {
			continue
		}
		var existing model.Template
		err := r.db.Where("key = ?", *t.Key).First(&existing).Error
		if err == nil {
			continue
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		t.Builtin = true
		// key 上有唯一约束；并发启动多个实例时用 ON CONFLICT DO NOTHING 保证幂等且不报错。
		if err := r.db.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "key"}},
			DoNothing: true,
		}).Create(&t).Error; err != nil {
			return err
		}
	}
	return nil
}

// ---- Mock 实现（进程内共享存储，MOCK_MODE 与单测共用） ----

var (
	mockTemplateMu    sync.RWMutex
	mockTemplateStore []model.Template
	mockTemplateSeq   uint
)

// MockTemplateRepo 基于进程内切片的模板仓库实现。
type MockTemplateRepo struct{}

// NewMockTemplateRepo 创建 mock 模板仓库（所有实例共享同一份进程内数据）。
func NewMockTemplateRepo() *MockTemplateRepo {
	return &MockTemplateRepo{}
}

// ResetMockTemplateStore 清空 mock 模板（测试用，模拟进程重启；随后可重新 EnsureBuiltin）。
func ResetMockTemplateStore() {
	mockTemplateMu.Lock()
	defer mockTemplateMu.Unlock()
	mockTemplateStore = nil
	mockTemplateSeq = 0
}

func (r *MockTemplateRepo) List(userID uint) ([]model.Template, error) {
	mockTemplateMu.RLock()
	defer mockTemplateMu.RUnlock()
	out := make([]model.Template, 0, len(mockTemplateStore))
	for _, t := range mockTemplateStore {
		if t.Builtin || (userID != 0 && t.UserID != nil && *t.UserID == userID) {
			out = append(out, t)
		}
	}
	// 内置在前（按 SortOrder），自定义在后（按 ID）
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && templateLess(out[j], out[j-1]); j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out, nil
}

func templateLess(a, b model.Template) bool {
	if a.Builtin != b.Builtin {
		return a.Builtin
	}
	if a.Builtin && a.SortOrder != b.SortOrder {
		return a.SortOrder < b.SortOrder
	}
	return a.ID < b.ID
}

func (r *MockTemplateRepo) Get(id uint) (*model.Template, error) {
	mockTemplateMu.RLock()
	defer mockTemplateMu.RUnlock()
	for i := range mockTemplateStore {
		if mockTemplateStore[i].ID == id {
			t := mockTemplateStore[i]
			return &t, nil
		}
	}
	return nil, gorm.ErrRecordNotFound
}

func (r *MockTemplateRepo) Create(t *model.Template) error {
	mockTemplateMu.Lock()
	defer mockTemplateMu.Unlock()
	mockTemplateSeq++
	t.ID = mockTemplateSeq
	mockTemplateStore = append(mockTemplateStore, *t)
	return nil
}

func (r *MockTemplateRepo) Delete(id uint) error {
	mockTemplateMu.Lock()
	defer mockTemplateMu.Unlock()
	for i := range mockTemplateStore {
		if mockTemplateStore[i].ID == id {
			mockTemplateStore = append(mockTemplateStore[:i], mockTemplateStore[i+1:]...)
			return nil
		}
	}
	return nil
}

func (r *MockTemplateRepo) EnsureBuiltin(templates []model.Template) error {
	mockTemplateMu.Lock()
	defer mockTemplateMu.Unlock()
	for _, t := range templates {
		if t.Key == nil || *t.Key == "" {
			continue
		}
		exists := false
		for i := range mockTemplateStore {
			if mockTemplateStore[i].Key != nil && *mockTemplateStore[i].Key == *t.Key {
				exists = true
				break
			}
		}
		if exists {
			continue
		}
		mockTemplateSeq++
		t.ID = mockTemplateSeq
		t.Builtin = true
		mockTemplateStore = append(mockTemplateStore, t)
	}
	return nil
}
