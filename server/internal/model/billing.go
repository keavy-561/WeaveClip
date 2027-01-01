package model

import "time"

// Order 支付订单：一次 Checkout 对应一条订单，状态机 pending → paid / canceled / failed。
type Order struct {
	ID                uint       `gorm:"primaryKey" json:"id"`
	OrderNo           string     `gorm:"size:64;uniqueIndex;not null" json:"orderNo"`
	UserID            uint       `gorm:"index;not null" json:"userId"`
	PlanID            string     `gorm:"size:32;not null" json:"planId"`
	AmountCents       int64      `gorm:"not null" json:"amountCents"`
	Currency          string     `gorm:"size:8;not null" json:"currency"`
	Status            string     `gorm:"size:16;not null;index" json:"status"`
	Provider          string     `gorm:"size:16;not null;default:stripe" json:"provider"`
	ProviderSessionID string     `gorm:"size:255;index" json:"providerSessionId,omitempty"`
	ProviderEventID   string     `gorm:"size:255" json:"providerEventId,omitempty"`
	CheckoutURL       string     `gorm:"size:1024" json:"checkoutUrl,omitempty"`
	PaidAt            *time.Time `json:"paidAt,omitempty"`
	// GrantedUntil 本次订单已授予的套餐到期时间（用于回调重试时的幂等收敛）。
	GrantedUntil *time.Time `json:"grantedUntil,omitempty"`
	CreatedAt    time.Time  `json:"createdAt"`
	UpdatedAt    time.Time  `json:"updatedAt"`
}

// Order 状态常量。
const (
	OrderPending  = "pending"
	OrderPaid     = "paid"
	OrderCanceled = "canceled"
	OrderFailed   = "failed"
)

// Plan 套餐目录项（目录由代码定义，不落库；下单时按 ID 计价）。
type Plan struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	PriceCents  int64    `json:"priceCents"`
	Currency    string   `json:"currency"`
	Interval    string   `json:"interval"` // month | year | ""
	Features    []string `json:"features"`
	Purchasable bool     `json:"purchasable"`
}
