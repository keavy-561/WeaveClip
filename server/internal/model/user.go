package model

import "time"

type User struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	Email        string    `gorm:"uniqueIndex;not null" json:"email"`
	PasswordHash string    `gorm:"not null" json:"-"`
	Name         string    `json:"name"`
	Avatar       string    `json:"avatar"`
	// CFSub 为 Cloudflare 认证微服务签发的 JWT subject（用户全局 ID）。
	// 为空表示本地密码账号（仅本地开发 / AUTH_MODE=local 时使用）。
	CFSub *string `gorm:"column:cf_sub;uniqueIndex" json:"-"`
	// Role 与认证微服务 claims.role 对齐：user | demo
	Role      string    `gorm:"column:role;not null;default:user" json:"role,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}
