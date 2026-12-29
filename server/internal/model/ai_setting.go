package model

import "time"

// AISetting 用户自定义模型服务（BYOK）。桌面端只保存在本机 SQLite；服务器模式下按用户隔离。
type AISetting struct {
	UserID    uint      `gorm:"primaryKey" json:"-"`
	Kind      string    `gorm:"not null;default:openai" json:"kind"` // openai | anthropic
	BaseURL   string    `json:"baseUrl"`
	APIKey    string    `json:"-"`
	Model     string    `json:"model"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}
