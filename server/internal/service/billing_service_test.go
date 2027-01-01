package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/weaveclip/server/internal/model"
	"github.com/weaveclip/server/internal/repository"
)

func stripeSig(payload []byte, secret string, ts int64) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(fmt.Sprintf("%d", ts)))
	mac.Write([]byte("."))
	mac.Write(payload)
	return fmt.Sprintf("t=%d,v1=%s", ts, hex.EncodeToString(mac.Sum(nil)))
}

// fakeStripe 模拟 Stripe Checkout Sessions 端点，记录收到的请求并返回可控响应。
type fakeStripe struct {
	srv        *httptest.Server
	calls      int32
	lastForm   url.Values
	lastAuth   string
	lastIdem   string
	statusCode int
	body       string
}

func newFakeStripe(t *testing.T) *fakeStripe {
	t.Helper()
	fs := &fakeStripe{statusCode: 200, body: `{"id":"cs_test_1","url":"https://checkout.stripe.test/c/cs_test_1"}`}
	fs.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&fs.calls, 1)
		if fs.body == `{"id":"cs_test_1","url":"https://checkout.stripe.test/c/cs_test_1"}` {
			// 默认响应按调用序生成唯一 session id（真实 Stripe 每次调用都是新会话）
			fs.body = fmt.Sprintf(`{"id":"cs_test_%d","url":"https://checkout.stripe.test/c/cs_test_%d"}`, n, n)
		}
		if r.URL.Path != "/v1/checkout/sessions" || r.Method != http.MethodPost {
			http.Error(w, "unexpected stripe call", http.StatusNotFound)
			return
		}
		raw, _ := io.ReadAll(r.Body)
		fs.lastForm, _ = url.ParseQuery(string(raw))
		fs.lastAuth = r.Header.Get("Authorization")
		fs.lastIdem = r.Header.Get("Idempotency-Key")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(fs.statusCode)
		_, _ = w.Write([]byte(fs.body))
	}))
	t.Cleanup(fs.srv.Close)
	return fs
}

func newBillingFixture(t *testing.T, stripe *fakeStripe, webhookSecret string) (*BillingService, *MockUserRepo) {
	t.Helper()
	repository.ResetMockOrderStore()
	users := NewMockUserRepo()
	cfg := BillingConfig{StripeWebhookSecret: webhookSecret}
	if stripe != nil {
		cfg.StripeSecretKey = "sk_test_123"
		cfg.StripeAPIBase = stripe.srv.URL
		cfg.SuccessURL = "https://weave.example/app?billing=success"
		cfg.CancelURL = "https://weave.example/app?billing=cancel"
	}
	return NewBillingService(repository.NewMockOrderRepo(), users, cfg), users
}

func makeEvent(eventID, eventType, orderNo, sessionID, paymentStatus string, amount int64, currency string) []byte {
	evt := map[string]any{
		"id":   eventID,
		"type": eventType,
		"data": map[string]any{"object": map[string]any{
			"id":                  sessionID,
			"client_reference_id": orderNo,
			"payment_status":      paymentStatus,
			"amount_total":        amount,
			"currency":            currency,
			"metadata":            map[string]string{"order_no": orderNo},
		}},
	}
	b, _ := json.Marshal(evt)
	return b
}

func TestBilling_PlanCatalog(t *testing.T) {
	svc, _ := newBillingFixture(t, nil, "")
	plans := svc.Plans()
	if len(plans) < 3 {
		t.Fatalf("expected free + monthly + yearly plans, got %d", len(plans))
	}
	byID := map[string]model.Plan{}
	for _, p := range plans {
		byID[p.ID] = p
		if p.PriceCents < 0 || p.Currency == "" || len(p.Features) == 0 {
			t.Fatalf("invalid plan: %+v", p)
		}
	}
	if byID["free"].Purchasable {
		t.Fatal("free plan must not be purchasable")
	}
	if !byID["pro-monthly"].Purchasable || byID["pro-monthly"].Interval != "month" || byID["pro-monthly"].PriceCents != 2900 {
		t.Fatalf("unexpected monthly plan: %+v", byID["pro-monthly"])
	}
	if !byID["pro-yearly"].Purchasable || byID["pro-yearly"].Interval != "year" {
		t.Fatalf("unexpected yearly plan: %+v", byID["pro-yearly"])
	}
	if _, ok := svc.PlanByID("nope"); ok {
		t.Fatal("unknown plan should not resolve")
	}
	if svc.StripeConfigured() {
		t.Fatal("stripe should not be configured without secret key")
	}
}

func TestBilling_CheckoutUnconfiguredAndValidation(t *testing.T) {
	svc, _ := newBillingFixture(t, nil, "")
	if _, err := svc.Checkout(context.Background(), 1, "pro-monthly"); !errors.Is(err, ErrBillingNotConfigured) {
		t.Fatalf("expected ErrBillingNotConfigured, got %v", err)
	}
	if _, err := svc.Checkout(context.Background(), 1, "mystery"); !errors.Is(err, ErrBillingInvalidPlan) {
		t.Fatalf("expected ErrBillingInvalidPlan, got %v", err)
	}
	if _, err := svc.Checkout(context.Background(), 1, "free"); !errors.Is(err, ErrBillingInvalidPlan) {
		t.Fatalf("free plan must not be purchasable, got %v", err)
	}
	plan, exp, err := svc.Subscription(1)
	if err != nil || plan != "free" || exp != nil {
		t.Fatalf("new user should be free, got plan=%q exp=%v err=%v", plan, exp, err)
	}
	if _, _, err := svc.Subscription(9999); !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("expected ErrUserNotFound, got %v", err)
	}
}

func TestBilling_CheckoutCreatesStripeSession(t *testing.T) {
	fs := newFakeStripe(t)
	svc, _ := newBillingFixture(t, fs, "whsec_x")
	if !svc.StripeConfigured() {
		t.Fatal("stripe should be configured")
	}
	order, err := svc.Checkout(context.Background(), 1, " pro-monthly ")
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}
	if order.Status != model.OrderPending || order.ProviderSessionID != "cs_test_1" || order.CheckoutURL != "https://checkout.stripe.test/c/cs_test_1" {
		t.Fatalf("unexpected order: %+v", order)
	}
	if order.AmountCents != 2900 || order.Currency != "cny" || order.PlanID != "pro-monthly" || order.UserID != 1 {
		t.Fatalf("unexpected order pricing: %+v", order)
	}
	if order.OrderNo == "" || !strings.HasPrefix(order.OrderNo, "wc_") {
		t.Fatalf("invalid order no: %q", order.OrderNo)
	}
	// 校验发往 Stripe 的请求
	if fs.lastAuth != "Bearer sk_test_123" {
		t.Fatalf("missing/incorrect stripe auth header: %q", fs.lastAuth)
	}
	if fs.lastIdem != order.OrderNo {
		t.Fatalf("idempotency key should equal order no, got %q", fs.lastIdem)
	}
	f := fs.lastForm
	for k, want := range map[string]string{
		"mode":                                   "payment",
		"success_url":                            "https://weave.example/app?billing=success",
		"cancel_url":                             "https://weave.example/app?billing=cancel",
		"client_reference_id":                    order.OrderNo,
		"metadata[order_no]":                     order.OrderNo,
		"metadata[user_id]":                      "1",
		"metadata[plan_id]":                      "pro-monthly",
		"line_items[0][quantity]":                "1",
		"line_items[0][price_data][currency]":    "cny",
		"line_items[0][price_data][unit_amount]": "2900",
	} {
		if f.Get(k) != want {
			t.Fatalf("stripe form %s = %q, want %q", k, f.Get(k), want)
		}
	}
	if !strings.Contains(f.Get("line_items[0][price_data][product_data][name]"), "29.00") {
		t.Fatalf("product name should include formatted price, got %q", f.Get("line_items[0][price_data][product_data][name]"))
	}
	list, err := svc.Orders(1)
	if err != nil || len(list) != 1 || list[0].OrderNo != order.OrderNo {
		t.Fatalf("orders list mismatch: %+v err=%v", list, err)
	}
}

func TestBilling_CheckoutStripeErrorMarksOrderFailed(t *testing.T) {
	fs := newFakeStripe(t)
	fs.statusCode = 402
	fs.body = `{"error":{"message":"Your card was declined"}}`
	svc, _ := newBillingFixture(t, fs, "whsec_x")
	_, err := svc.Checkout(context.Background(), 1, "pro-yearly")
	if err == nil || !strings.Contains(err.Error(), "Your card was declined") || !strings.Contains(err.Error(), "402") {
		t.Fatalf("expected stripe error surfaced, got %v", err)
	}
	list, _ := svc.Orders(1)
	if len(list) != 1 || list[0].Status != model.OrderFailed {
		t.Fatalf("order should be marked failed, got %+v", list)
	}
}

func TestBilling_WebhookSignatureVerification(t *testing.T) {
	svc, _ := newBillingFixture(t, nil, "whsec_secret")
	payload := makeEvent("evt_1", "ping", "", "", "", 0, "")

	if err := svc.HandleWebhook(payload, ""); !errors.Is(err, ErrWebhookSignature) {
		t.Fatalf("missing header: %v", err)
	}
	if err := svc.HandleWebhook(payload, "garbage"); !errors.Is(err, ErrWebhookSignature) {
		t.Fatalf("malformed header: %v", err)
	}
	if err := svc.HandleWebhook(payload, stripeSig(payload, "whsec_wrong", time.Now().Unix())); !errors.Is(err, ErrWebhookSignature) {
		t.Fatalf("wrong secret: %v", err)
	}
	if err := svc.HandleWebhook(payload, stripeSig(payload, "whsec_secret", time.Now().Add(-10*time.Minute).Unix())); !errors.Is(err, ErrWebhookSignature) {
		t.Fatalf("stale timestamp: %v", err)
	}
	// 正确签名 + 未知事件类型：忽略并成功
	if err := svc.HandleWebhook(payload, stripeSig(payload, "whsec_secret", time.Now().Unix())); err != nil {
		t.Fatalf("valid ping should return nil, got %v", err)
	}
	// 未配置 webhook secret
	svcNoSecret, _ := newBillingFixture(t, nil, "")
	if err := svcNoSecret.HandleWebhook(payload, stripeSig(payload, "whsec_secret", time.Now().Unix())); !errors.Is(err, ErrBillingNotConfigured) {
		t.Fatalf("expected ErrBillingNotConfigured, got %v", err)
	}
}

func TestBilling_WebhookFulfillIdempotentAndRenewal(t *testing.T) {
	fs := newFakeStripe(t)
	svc, users := newBillingFixture(t, fs, "whsec_secret")

	order1, err := svc.Checkout(context.Background(), 1, "pro-monthly")
	if err != nil {
		t.Fatal(err)
	}

	// 1) 未到账的 completed 不履约
	unpaid := makeEvent("evt_unpaid", "checkout.session.completed", order1.OrderNo, "cs_test_1", "unpaid", 2900, "cny")
	if err := svc.HandleWebhook(unpaid, stripeSig(unpaid, "whsec_secret", time.Now().Unix())); err != nil {
		t.Fatalf("unpaid completed should be ignored, got %v", err)
	}
	if plan, _, _ := svc.Subscription(1); plan != "free" {
		t.Fatalf("plan should stay free while unpaid, got %q", plan)
	}

	// 2) 金额不一致拒绝履约
	badAmount := makeEvent("evt_bad", "checkout.session.completed", order1.OrderNo, "cs_test_1", "paid", 1, "cny")
	if err := svc.HandleWebhook(badAmount, stripeSig(badAmount, "whsec_secret", time.Now().Unix())); !errors.Is(err, ErrWebhookEvent) {
		t.Fatalf("amount mismatch expected ErrWebhookEvent, got %v", err)
	}
	badCurrency := makeEvent("evt_bad_cur", "checkout.session.completed", order1.OrderNo, "cs_test_1", "paid", 2900, "usd")
	if err := svc.HandleWebhook(badCurrency, stripeSig(badCurrency, "whsec_secret", time.Now().Unix())); !errors.Is(err, ErrWebhookEvent) {
		t.Fatalf("currency mismatch expected ErrWebhookEvent, got %v", err)
	}

	// 3) 正常履约
	paid := makeEvent("evt_paid_1", "checkout.session.completed", order1.OrderNo, "cs_test_1", "paid", 2900, "cny")
	if err := svc.HandleWebhook(paid, stripeSig(paid, "whsec_secret", time.Now().Unix())); err != nil {
		t.Fatalf("fulfill: %v", err)
	}
	plan, exp1, err := svc.Subscription(1)
	if err != nil || plan != "pro-monthly" || exp1 == nil {
		t.Fatalf("subscription after payment: plan=%q exp=%v err=%v", plan, exp1, err)
	}
	if d := time.Until(*exp1); d < 27*24*time.Hour || d > 32*24*time.Hour {
		t.Fatalf("monthly expiry should be ~1 month from now, got %v", d)
	}
	orders, _ := svc.Orders(1)
	if len(orders) != 1 || orders[0].Status != model.OrderPaid || orders[0].PaidAt == nil || orders[0].GrantedUntil == nil {
		t.Fatalf("order should be paid with paidAt/grantedUntil, got %+v", orders)
	}

	// 4) 重放同一事件：幂等，不重复延长
	if err := svc.HandleWebhook(paid, stripeSig(paid, "whsec_secret", time.Now().Unix())); err != nil {
		t.Fatalf("replay: %v", err)
	}
	_, expAfterReplay, _ := svc.Subscription(1)
	if !expAfterReplay.Equal(*exp1) {
		t.Fatalf("replay must not extend expiry: before=%v after=%v", exp1, expAfterReplay)
	}

	// 5) 续费：第二单从现有到期时间顺延一个月
	order2, err := svc.Checkout(context.Background(), 1, "pro-monthly")
	if err != nil {
		t.Fatal(err)
	}
	paid2 := makeEvent("evt_paid_2", "checkout.session.completed", order2.OrderNo, "cs_test_1", "paid", 2900, "cny")
	if err := svc.HandleWebhook(paid2, stripeSig(paid2, "whsec_secret", time.Now().Unix())); err != nil {
		t.Fatalf("renew: %v", err)
	}
	_, exp2, _ := svc.Subscription(1)
	wantExp2 := exp1.AddDate(0, 1, 0)
	if !exp2.Equal(wantExp2) {
		t.Fatalf("renewal should extend from previous expiry: got %v want %v", exp2, wantExp2)
	}

	// 6) 已支付订单收到 expired 事件不被覆盖
	expired := makeEvent("evt_exp", "checkout.session.expired", order1.OrderNo, "cs_test_1", "", 0, "")
	if err := svc.HandleWebhook(expired, stripeSig(expired, "whsec_secret", time.Now().Unix())); err != nil {
		t.Fatalf("expired on paid order: %v", err)
	}
	orders, _ = svc.Orders(1)
	for _, o := range orders {
		if o.Status != model.OrderPaid {
			t.Fatalf("paid order must not be overwritten by expired event: %+v", o)
		}
	}
	// 用户数据里的套餐字段已落库
	u, _ := users.GetByID(1)
	if u == nil || u.Plan != "pro-monthly" || u.PlanExpiresAt == nil {
		t.Fatalf("user plan not persisted: %+v", u)
	}
}

func TestBilling_WebhookTerminalStatesAndExpiredSubscription(t *testing.T) {
	fs := newFakeStripe(t)
	svc, users := newBillingFixture(t, fs, "whsec_secret")

	// 订单未支付被 expired → canceled
	order1, err := svc.Checkout(context.Background(), 1, "pro-monthly")
	if err != nil {
		t.Fatal(err)
	}
	exp := makeEvent("evt_exp_1", "checkout.session.expired", order1.OrderNo, "cs_test_1", "", 0, "")
	if err := svc.HandleWebhook(exp, stripeSig(exp, "whsec_secret", time.Now().Unix())); err != nil {
		t.Fatal(err)
	}
	// 订单异步支付失败 → failed
	order2, err := svc.Checkout(context.Background(), 1, "pro-yearly")
	if err != nil {
		t.Fatal(err)
	}
	fail := makeEvent("evt_fail_1", "checkout.session.async_payment_failed", order2.OrderNo, "cs_test_1", "unpaid", 0, "")
	if err := svc.HandleWebhook(fail, stripeSig(fail, "whsec_secret", time.Now().Unix())); err != nil {
		t.Fatal(err)
	}
	orders, _ := svc.Orders(1)
	statuses := map[string]string{}
	for _, o := range orders {
		statuses[o.OrderNo] = o.Status
	}
	if statuses[order1.OrderNo] != model.OrderCanceled || statuses[order2.OrderNo] != model.OrderFailed {
		t.Fatalf("unexpected terminal statuses: %+v", statuses)
	}

	// 找不到订单的支付成功事件 → ErrOrderNotFound
	ghost := makeEvent("evt_ghost", "checkout.session.completed", "wc_missing", "cs_missing", "paid", 2900, "cny")
	if err := svc.HandleWebhook(ghost, stripeSig(ghost, "whsec_secret", time.Now().Unix())); !errors.Is(err, ErrOrderNotFound) {
		t.Fatalf("expected ErrOrderNotFound, got %v", err)
	}
	// 无 client_reference_id 时可用 session id 回查
	order3, err := svc.Checkout(context.Background(), 1, "pro-yearly")
	if err != nil {
		t.Fatal(err)
	}
	bySession := makeEvent("evt_paid_sess", "checkout.session.async_payment_succeeded", "", order3.ProviderSessionID, "paid", 19900, "cny")
	if err := svc.HandleWebhook(bySession, stripeSig(bySession, "whsec_secret", time.Now().Unix())); err != nil {
		t.Fatalf("fulfill by session id: %v", err)
	}
	plan, _, _ := svc.Subscription(1)
	if plan != "pro-yearly" {
		t.Fatalf("expected pro-yearly, got %q", plan)
	}

	// 套餐过期后对外按 free 呈现
	u, _ := users.GetByID(1)
	past := time.Now().Add(-time.Hour)
	u.PlanExpiresAt = &past
	if err := users.Update(u); err != nil {
		t.Fatal(err)
	}
	if plan, _, _ := svc.Subscription(1); plan != "free" {
		t.Fatalf("expired paid plan should read as free, got %q", plan)
	}
}
