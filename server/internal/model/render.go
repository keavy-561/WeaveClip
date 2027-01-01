package model

import (
	"time"

	"gorm.io/datatypes"
)

type Render struct {
	ID         uint   `gorm:"primaryKey" json:"id"`
	ProjectID  uint   `gorm:"not null;index" json:"projectId"`
	Format     string `gorm:"default:'mp4'" json:"format"`
	Resolution string `gorm:"default:'1080x1920'" json:"resolution"`
	FPS        int    `gorm:"default:30" json:"fps"`
	// Mode 渲染引擎：fast（Go+FFmpeg，默认）| effects（OpenFilm 浏览器逐帧，WO17）
	Mode        string `gorm:"default:'fast'" json:"mode"`
	Status      string `gorm:"default:'pending'" json:"status"` // pending | rendering | completed | failed
	Progress    int    `gorm:"default:0" json:"progress"`
	DownloadURL string `json:"downloadUrl"`
	FileSize    int64  `json:"fileSize"`
	Error       string `json:"error"`
	// Warnings 引擎能力边界告警（JSON 数组）：不支持/被近似的特性逐条记录，不静默丢弃（WO17）
	Warnings    datatypes.JSON `gorm:"type:jsonb" json:"warnings"`
	CreatedAt   time.Time      `json:"createdAt"`
	CompletedAt *time.Time     `json:"completedAt"`
}
