package handler

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/weaveclip/server/internal/repository"
	"github.com/weaveclip/server/internal/service"
)

func signBillingPayload(payload []byte, secret string, ts int64) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(fmt.Sprintf("%d", ts)))
	mac.Write([]byte("."))
	mac.Write(payload)
	return fmt.Sprintf("t=%d,v1=%s", ts, hex.EncodeToString(mac.Sum(nil)))
}

func newBillingTestRouter(secret string) *gin.Engine {
	gin.SetMode(gin.TestMode)
	repository.ResetMockOrderStore()
	svc := service.NewBillingService(repository.NewMockOrderRepo(), service.NewMockUserRepo(), service.BillingConfig{
		StripeWebhookSecret: secret,
	})
	h := NewBillingHandler(svc)
	r := gin.New()
	public := r.Group("/api/billing")
	public.GET("/plans", h.Plans)
	public.POST("/webhook", h.Webhook)
	authed := r.Group("/api/billing", func(c *gin.Context) { c.Set("user_id", uint(1)); c.Next() })
	authed.GET("/subscription", h.Subscription)
	authed.GET("/orders", h.Orders)
	authed.POST("/checkout", h.Checkout)
	return r
}

func TestBillingHandler_PlansSubscriptionOrdersCheckout(t *testing.T) {
	r := newBillingTestRouter("whsec_handler")

	// 套餐目录公开可读：未配置 Stripe 时 stripeConfigured=false
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/billing/plans", nil))
	if w.Code != 200 {
		t.Fatalf("plans status=%d body=%s", w.Code, w.Body.String())
	}
	var plansResp struct {
		Plans []struct {
			ID string `json:"id"`
		} `json:"plans"`
		StripeConfigured bool `json:"stripeConfigured"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &plansResp); err != nil {
		t.Fatal(err)
	}
	if len(plansResp.Plans) < 3 || plansResp.StripeConfigured {
		t.Fatalf("unexpected plans response: %s", w.Body.String())
	}

	// 订阅状态：默认 free
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/billing/subscription", nil))
	if w.Code != 200 || !bytes.Contains(w.Body.Bytes(), []byte(`"plan":"free"`)) {
		t.Fatalf("subscription status=%d body=%s", w.Code, w.Body.String())
	}
	// 订单列表：空数组而非 null
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/billing/orders", nil))
	if w.Code != 200 || !bytes.Contains(w.Body.Bytes(), []byte(`"orders":[]`)) {
		t.Fatalf("orders status=%d body=%s", w.Code, w.Body.String())
	}

	// 下单：缺 planId → 400
	w = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/billing/checkout", bytes.NewReader([]byte(`{}`)))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	if w.Code != 400 {
		t.Fatalf("missing planId expected 400, got %d", w.Code)
	}
	// 下单：未知套餐 → 400
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/billing/checkout", bytes.NewReader([]byte(`{"planId":"nope"}`)))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	if w.Code != 400 {
		t.Fatalf("unknown plan expected 400, got %d body=%s", w.Code, w.Body.String())
	}
	// 下单：合法套餐但未配置 Stripe → 503 BILLING_NOT_CONFIGURED
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/billing/checkout", bytes.NewReader([]byte(`{"planId":"pro-monthly"}`)))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	if w.Code != 503 || !bytes.Contains(w.Body.Bytes(), []byte("BILLING_NOT_CONFIGURED")) {
		t.Fatalf("unconfigured checkout expected 503, got %d body=%s", w.Code, w.Body.String())
	}
}

func TestBillingHandler_Webhook(t *testing.T) {
	r := newBillingTestRouter("whsec_handler")
	payload := []byte(`{"id":"evt_ping","type":"customer.created","data":{"object":{}}}`)

	// 无签名 → 400 INVALID_SIGNATURE
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/billing/webhook", bytes.NewReader(payload)))
	if w.Code != 400 || !bytes.Contains(w.Body.Bytes(), []byte("INVALID_SIGNATURE")) {
		t.Fatalf("unsigned webhook expected 400, got %d body=%s", w.Code, w.Body.String())
	}
	// 正确签名 → 200
	w = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/billing/webhook", bytes.NewReader(payload))
	req.Header.Set("Stripe-Signature", signBillingPayload(payload, "whsec_handler", time.Now().Unix()))
	r.ServeHTTP(w, req)
	if w.Code != 200 || !bytes.Contains(w.Body.Bytes(), []byte(`"received":true`)) {
		t.Fatalf("signed webhook expected 200, got %d body=%s", w.Code, w.Body.String())
	}
	// 已签名的支付成功事件但订单不存在 → 400 INVALID_EVENT
	ghost := []byte(`{"id":"evt_g","type":"checkout.session.completed","data":{"object":{"id":"cs_x","client_reference_id":"wc_missing","payment_status":"paid","amount_total":2900,"currency":"cny"}}}`)
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/billing/webhook", bytes.NewReader(ghost))
	req.Header.Set("Stripe-Signature", signBillingPayload(ghost, "whsec_handler", time.Now().Unix()))
	r.ServeHTTP(w, req)
	if w.Code != 400 || !bytes.Contains(w.Body.Bytes(), []byte("INVALID_EVENT")) {
		t.Fatalf("ghost order expected 400, got %d body=%s", w.Code, w.Body.String())
	}
	// 未配置 webhook secret → 503
	rNoSecret := newBillingTestRouter("")
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/billing/webhook", bytes.NewReader(payload))
	req.Header.Set("Stripe-Signature", signBillingPayload(payload, "whsec_handler", time.Now().Unix()))
	rNoSecret.ServeHTTP(w, req)
	if w.Code != 503 || !bytes.Contains(w.Body.Bytes(), []byte("BILLING_NOT_CONFIGURED")) {
		t.Fatalf("unconfigured webhook expected 503, got %d body=%s", w.Code, w.Body.String())
	}
}
