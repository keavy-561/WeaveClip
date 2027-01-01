package model

import "time"

// Template 云端模板：内置模板 Builtin=true 且 UserID 为空；用户自建模板归属创建者。
type Template struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	Key         *string   `gorm:"size:64;uniqueIndex" json:"key,omitempty"` // 内置模板稳定标识（自定义模板为空）
	Title       string    `gorm:"size:120;not null" json:"title"`
	Description string    `gorm:"size:500;not null;default:''" json:"description"`
	Prompt      string    `gorm:"type:text;not null" json:"prompt"` // 一句话描述预填文案
	Category    string    `gorm:"size:32;not null;default:''" json:"category"`
	AspectRatio string    `gorm:"size:8;not null;default:'16:9'" json:"aspectRatio"`
	DurationSec float64   `gorm:"not null;default:15" json:"durationSec"`
	CoverURL    string    `gorm:"size:512;not null;default:''" json:"coverUrl"`
	UsesCount   int       `gorm:"not null;default:0" json:"usesCount"`
	Builtin     bool      `gorm:"not null;default:false;index" json:"builtin"`
	UserID      *uint     `gorm:"index" json:"userId,omitempty"`
	SortOrder   int       `gorm:"not null;default:0" json:"sortOrder"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}
