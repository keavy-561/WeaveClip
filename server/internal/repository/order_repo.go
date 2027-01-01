package repository

import (
	"sync"

	"gorm.io/gorm"

	"github.com/weaveclip/server/internal/model"
)

// OrderRepository 支付订单数据访问接口。
type OrderRepository interface {
	Create(o *model.Order) error
	// GetByOrderNo / GetBySessionID 找不到时返回 gorm.ErrRecordNotFound。
	GetByOrderNo(orderNo string) (*model.Order, error)
	GetBySessionID(sessionID string) (*model.Order, error)
	Update(o *model.Order) error
	ListByUser(userID uint) ([]model.Order, error)
}

// ---- GORM 实现 ----

type gormOrderRepo struct {
	db *gorm.DB
}

// NewGormOrderRepo 创建基于 GORM 的订单仓库。
func NewGormOrderRepo(db *gorm.DB) OrderRepository {
	return &gormOrderRepo{db: db}
}

func (r *gormOrderRepo) Create(o *model.Order) error {
	return r.db.Create(o).Error
}

func (r *gormOrderRepo) GetByOrderNo(orderNo string) (*model.Order, error) {
	var o model.Order
	if err := r.db.Where("order_no = ?", orderNo).First(&o).Error; err != nil {
		return nil, err
	}
	return &o, nil
}

func (r *gormOrderRepo) GetBySessionID(sessionID string) (*model.Order, error) {
	if sessionID == "" {
		return nil, gorm.ErrRecordNotFound
	}
	var o model.Order
	if err := r.db.Where("provider_session_id = ?", sessionID).First(&o).Error; err != nil {
		return nil, err
	}
	return &o, nil
}

func (r *gormOrderRepo) Update(o *model.Order) error {
	return r.db.Save(o).Error
}

func (r *gormOrderRepo) ListByUser(userID uint) ([]model.Order, error) {
	var out []model.Order
	if err := r.db.Where("user_id = ?", userID).Order("created_at DESC, id DESC").Find(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}

// ---- Mock 实现（进程内共享存储） ----

var (
	mockOrderMu    sync.RWMutex
	mockOrderStore []model.Order
	mockOrderSeq   uint
)

// MockOrderRepo 基于进程内切片的订单仓库实现。
type MockOrderRepo struct{}

// NewMockOrderRepo 创建 mock 订单仓库（所有实例共享同一份进程内数据）。
func NewMockOrderRepo() *MockOrderRepo { return &MockOrderRepo{} }

// ResetMockOrderStore 清空 mock 订单（测试用）。
func ResetMockOrderStore() {
	mockOrderMu.Lock()
	defer mockOrderMu.Unlock()
	mockOrderStore = nil
	mockOrderSeq = 0
}

func (r *MockOrderRepo) Create(o *model.Order) error {
	mockOrderMu.Lock()
	defer mockOrderMu.Unlock()
	mockOrderSeq++
	o.ID = mockOrderSeq
	mockOrderStore = append(mockOrderStore, *o)
	return nil
}

func (r *MockOrderRepo) GetByOrderNo(orderNo string) (*model.Order, error) {
	mockOrderMu.RLock()
	defer mockOrderMu.RUnlock()
	for i := range mockOrderStore {
		if mockOrderStore[i].OrderNo == orderNo {
			o := mockOrderStore[i]
			return &o, nil
		}
	}
	return nil, gorm.ErrRecordNotFound
}

func (r *MockOrderRepo) GetBySessionID(sessionID string) (*model.Order, error) {
	mockOrderMu.RLock()
	defer mockOrderMu.RUnlock()
	if sessionID == "" {
		return nil, gorm.ErrRecordNotFound
	}
	for i := range mockOrderStore {
		if mockOrderStore[i].ProviderSessionID == sessionID {
			o := mockOrderStore[i]
			return &o, nil
		}
	}
	return nil, gorm.ErrRecordNotFound
}

func (r *MockOrderRepo) Update(o *model.Order) error {
	mockOrderMu.Lock()
	defer mockOrderMu.Unlock()
	for i := range mockOrderStore {
		if mockOrderStore[i].ID == o.ID {
			mockOrderStore[i] = *o
			return nil
		}
	}
	return gorm.ErrRecordNotFound
}

func (r *MockOrderRepo) ListByUser(userID uint) ([]model.Order, error) {
	mockOrderMu.RLock()
	defer mockOrderMu.RUnlock()
	out := make([]model.Order, 0)
	for i := len(mockOrderStore) - 1; i >= 0; i-- {
		if mockOrderStore[i].UserID == userID {
			out = append(out, mockOrderStore[i])
		}
	}
	return out, nil
}
