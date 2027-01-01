package handler

import (
	"errors"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/weaveclip/server/internal/service"
)

// BillingHandler 支付 API：套餐目录、下单、订单列表、订阅状态与 Stripe Webhook。
type BillingHandler struct {
	billing *service.BillingService
}

// NewBillingHandler 创建支付处理器。
func NewBillingHandler(billing *service.BillingService) *BillingHandler {
	return &BillingHandler{billing: billing}
}

// Plans GET /api/billing/plans（公开）
func (h *BillingHandler) Plans(c *gin.Context) {
	OK(c, gin.H{"plans": h.billing.Plans(), "stripeConfigured": h.billing.StripeConfigured()})
}

type checkoutReq struct {
	PlanID string `json:"planId" binding:"required"`
}

// Checkout POST /api/billing/checkout（鉴权）
func (h *BillingHandler) Checkout(c *gin.Context) {
	var req checkoutReq
	if err := c.ShouldBindJSON(&req); err != nil {
		BadRequest(c, "planId is required")
		return
	}
	order, err := h.billing.Checkout(c.Request.Context(), currentUserID(c), req.PlanID)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrBillingInvalidPlan):
			BadRequest(c, err.Error())
		case errors.Is(err, service.ErrBillingNotConfigured):
			Err(c, http.StatusServiceUnavailable, "BILLING_NOT_CONFIGURED", "billing is not configured on this server")
		default:
			Err(c, http.StatusBadGateway, "PAYMENT_PROVIDER_ERROR", err.Error())
		}
		return
	}
	Created(c, gin.H{"order": order, "checkoutUrl": order.CheckoutURL})
}

// Orders GET /api/billing/orders（鉴权）
func (h *BillingHandler) Orders(c *gin.Context) {
	orders, err := h.billing.Orders(currentUserID(c))
	if err != nil {
		InternalError(c, "failed to list orders")
		return
	}
	OK(c, gin.H{"orders": orders})
}

// Subscription GET /api/billing/subscription（鉴权）
func (h *BillingHandler) Subscription(c *gin.Context) {
	plan, expiresAt, err := h.billing.Subscription(currentUserID(c))
	if err != nil {
		if errors.Is(err, service.ErrUserNotFound) {
			NotFound(c, "user not found")
			return
		}
		InternalError(c, "failed to load subscription")
		return
	}
	OK(c, gin.H{"plan": plan, "planExpiresAt": expiresAt})
}

// Webhook POST /api/billing/webhook（Stripe 调用，签名校验；不使用 JWT）
func (h *BillingHandler) Webhook(c *gin.Context) {
	payload, err := io.ReadAll(io.LimitReader(c.Request.Body, 1<<20))
	if err != nil {
		BadRequest(c, "failed to read payload")
		return
	}
	if err := h.billing.HandleWebhook(payload, c.GetHeader("Stripe-Signature")); err != nil {
		switch {
		case errors.Is(err, service.ErrBillingNotConfigured):
			Err(c, http.StatusServiceUnavailable, "BILLING_NOT_CONFIGURED", "billing webhook secret is not configured")
		case errors.Is(err, service.ErrWebhookSignature):
			Err(c, http.StatusBadRequest, "INVALID_SIGNATURE", "invalid Stripe-Signature")
		case errors.Is(err, service.ErrWebhookEvent), errors.Is(err, service.ErrOrderNotFound):
			Err(c, http.StatusBadRequest, "INVALID_EVENT", err.Error())
		default:
			InternalError(c, "failed to process webhook")
		}
		return
	}
	OK(c, gin.H{"received": true})
}
