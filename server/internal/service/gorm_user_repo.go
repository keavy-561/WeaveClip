package service

import (
	"errors"

	"gorm.io/gorm"

	"github.com/weaveclip/server/internal/model"
)

// GormUserRepo implements UserRepository using GORM.
type GormUserRepo struct {
	db *gorm.DB
}

// NewGormUserRepo creates a new GormUserRepo.
func NewGormUserRepo(db *gorm.DB) *GormUserRepo {
	return &GormUserRepo{db: db}
}

// GetByEmail finds a user by email.
func (r *GormUserRepo) GetByEmail(email string) (*model.User, error) {
	var user model.User
	err := r.db.Where("email = ?", email).First(&user).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &user, nil
}

// Create inserts a new user.
func (r *GormUserRepo) Create(user *model.User) error {
	return r.db.Create(user).Error
}

// GetByID finds a user by ID.
func (r *GormUserRepo) GetByID(id uint) (*model.User, error) {
	var user model.User
	err := r.db.First(&user, id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &user, nil
}

// GetByCFSub finds a user by Cloudflare auth subject.
func (r *GormUserRepo) GetByCFSub(sub string) (*model.User, error) {
	var user model.User
	err := r.db.Where("cf_sub = ?", sub).First(&user).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &user, nil
}

// Update persists all fields of an existing user.
func (r *GormUserRepo) Update(user *model.User) error {
	return r.db.Save(user).Error
}
