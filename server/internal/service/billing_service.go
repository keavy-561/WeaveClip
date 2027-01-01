package service

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"

	"github.com/weaveclip/server/internal/model"
	"github.com/weaveclip/server/internal/repository"
)

var (
	// ErrBillingNotConfigured 未配置 Stripe 密钥（或 webhook secret），支付能力不可用。
	ErrBillingNotConfigured = errors.New("billing not configured")
	// ErrBillingInvalidPlan 套餐不存在或不可购买。
	ErrBillingInvalidPlan = errors.New("invalid plan")
	// ErrOrderNotFound 订单不存在。
	ErrOrderNotFound = errors.New("order not found")
	// ErrWebhookSignature Stripe-Signature 校验失败（缺失/不匹配/超出容忍窗口）。
	ErrWebhookSignature = errors.New("invalid webhook signature")
	// ErrWebhookEvent 事件负载非法（缺字段 / 金额或币种与订单不一致）。
	ErrWebhookEvent = errors.New("invalid webhook event")
	// ErrUserNotFound 用户不存在。
	ErrUserNotFound = errors.New("user not found")
)

// BillingConfig 支付配置（来自 config.Billing / 环境变量）。
type BillingConfig struct {
	StripeSecretKey     string
	StripeWebhookSecret string
	StripeAPIBase       string
	SuccessURL          string
	CancelURL           string
}

// BillingService 套餐目录、Stripe Checkout 下单、Webhook 验签与履约。
type BillingService struct {
	orders    repository.OrderRepository
	users     UserRepository
	cfg       BillingConfig
	client    *http.Client
	now       func() time.Time
	webhookMu sync.Mutex
}

// NewBillingService 创建支付服务；未显式配置的地址使用安全默认值。
func NewBillingService(orders repository.OrderRepository, users UserRepository, cfg BillingConfig) *BillingService {
	cfg.StripeSecretKey = strings.TrimSpace(cfg.StripeSecretKey)
	cfg.StripeWebhookSecret = strings.TrimSpace(cfg.StripeWebhookSecret)
	if strings.TrimSpace(cfg.StripeAPIBase) == "" {
		cfg.StripeAPIBase = "https://api.stripe.com"
	}
	cfg.StripeAPIBase = strings.TrimRight(cfg.StripeAPIBase, "/")
	if strings.TrimSpace(cfg.SuccessURL) == "" {
		cfg.SuccessURL = "http://localhost:5173/app?billing=success"
	}
	if strings.TrimSpace(cfg.CancelURL) == "" {
		cfg.CancelURL = "http://localhost:5173/app?billing=cancel"
	}
	return &BillingService{
		orders: orders,
		users:  users,
		cfg:    cfg,
		client: &http.Client{Timeout: 15 * time.Second},
		now:    time.Now,
	}
}

// SetHTTPClient 替换调用 Stripe API 的 HTTP 客户端（测试用）。
func (s *BillingService) SetHTTPClient(c *http.Client) {
	if c != nil {
		s.client = c
	}
}

// StripeConfigured 是否已配置可下单的 Stripe 密钥。
func (s *BillingService) StripeConfigured() bool { return s.cfg.StripeSecretKey != "" }

// Plans 返回套餐目录（定价统一在此维护）。
func (s *BillingService) Plans() []model.Plan {
	return []model.Plan{
		{
			ID: "free", Name: "免费版", PriceCents: 0, Currency: "cny", Interval: "",
			Features: []string{"1080P 导出", "基础 AI 生成额度", "云端模板"}, Purchasable: false,
		},
		{
			ID: "pro-monthly", Name: "Pro 月付", PriceCents: 2900, Currency: "cny", Interval: "month",
			Features: []string{"4K 导出", "更高 AI 生成额度", "自带模型密钥（BYOK）", "全部云端模板", "优先渲染队列"}, Purchasable: true,
		},
		{
			ID: "pro-yearly", Name: "Pro 年付", PriceCents: 19900, Currency: "cny", Interval: "year",
			Features: []string{"4K 导出", "更高 AI 生成额度", "自带模型密钥（BYOK）", "全部云端模板", "优先渲染队列", "约 5.7 折"}, Purchasable: true,
		},
	}
}

// PlanByID 按 ID 查找套餐。
func (s *BillingService) PlanByID(id string) (model.Plan, bool) {
	for _, p := range s.Plans() {
		if p.ID == id {
			return p, true
		}
	}
	return model.Plan{}, false
}

// Subscription 返回用户当前套餐与到期时间。
func (s *BillingService) Subscription(userID uint) (string, *time.Time, error) {
	user, err := s.users.GetByID(userID)
	if err != nil {
		return "", nil, err
	}
	if user == nil {
		return "", nil, ErrUserNotFound
	}
	plan := user.Plan
	if plan == "" {
		plan = "free"
	}
	// 已过期的付费套餐对外按 free 呈现（数据保留在库里，便于续费/对账）
	if plan != "free" && user.PlanExpiresAt != nil && user.PlanExpiresAt.Before(s.now()) {
		return "free", user.PlanExpiresAt, nil
	}
	return plan, user.PlanExpiresAt, nil
}

func newOrderNo() (string, error) {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return "wc_" + hex.EncodeToString(b), nil
}

func formatCents(cents int64) string {
	return fmt.Sprintf("%d.%02d", cents/100, cents%100)
}

// Checkout 创建本地订单并调用 Stripe Checkout Sessions 获取支付页地址。
func (s *BillingService) Checkout(ctx context.Context, userID uint, planID string) (*model.Order, error) {
	plan, ok := s.PlanByID(strings.TrimSpace(planID))
	if !ok {
		return nil, fmt.Errorf("%w: unknown plan %q", ErrBillingInvalidPlan, planID)
	}
	if !plan.Purchasable {
		return nil, fmt.Errorf("%w: plan %q is not purchasable", ErrBillingInvalidPlan, plan.ID)
	}
	if !s.StripeConfigured() {
		return nil, ErrBillingNotConfigured
	}
	orderNo, err := newOrderNo()
	if err != nil {
		return nil, err
	}
	order := &model.Order{
		OrderNo:     orderNo,
		UserID:      userID,
		PlanID:      plan.ID,
		AmountCents: plan.PriceCents,
		Currency:    plan.Currency,
		Status:      model.OrderPending,
		Provider:    "stripe",
	}
	if err := s.orders.Create(order); err != nil {
		return nil, err
	}

	sessionID, checkoutURL, err := s.createStripeSession(ctx, order, plan)
	if err != nil {
		order.Status = model.OrderFailed
		_ = s.orders.Update(order)
		return nil, err
	}
	order.ProviderSessionID = sessionID
	order.CheckoutURL = checkoutURL
	if err := s.orders.Update(order); err != nil {
		return nil, err
	}
	return order, nil
}

type stripeSessionResp struct {
	ID  string `json:"id"`
	URL string `json:"url"`
}

func (s *BillingService) createStripeSession(ctx context.Context, order *model.Order, plan model.Plan) (string, string, error) {
	form := url.Values{}
	form.Set("mode", "payment")
	form.Set("success_url", s.cfg.SuccessURL)
	form.Set("cancel_url", s.cfg.CancelURL)
	form.Set("client_reference_id", order.OrderNo)
	form.Set("metadata[order_no]", order.OrderNo)
	form.Set("metadata[user_id]", strconv.FormatUint(uint64(order.UserID), 10))
	form.Set("metadata[plan_id]", plan.ID)
	form.Set("line_items[0][quantity]", "1")
	form.Set("line_items[0][price_data][currency]", order.Currency)
	form.Set("line_items[0][price_data][unit_amount]", strconv.FormatInt(order.AmountCents, 10))
	form.Set("line_items[0][price_data][product_data][name]", fmt.Sprintf("Weave %s（%s%s）", plan.Name, order.Currency, formatCents(order.AmountCents)))

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.cfg.StripeAPIBase+"/v1/checkout/sessions", strings.NewReader(form.Encode()))
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Authorization", "Bearer "+s.cfg.StripeSecretKey)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Idempotency-Key", order.OrderNo)

	resp, err := s.client.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("stripe request failed: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", "", fmt.Errorf("read stripe response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		var errBody struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		_ = json.Unmarshal(body, &errBody)
		msg := errBody.Error.Message
		if msg == "" {
			msg = strings.TrimSpace(string(body))
		}
		return "", "", fmt.Errorf("stripe checkout failed (status %d): %s", resp.StatusCode, msg)
	}
	var out stripeSessionResp
	if err := json.Unmarshal(body, &out); err != nil {
		return "", "", fmt.Errorf("decode stripe response: %w", err)
	}
	if out.ID == "" || out.URL == "" {
		return "", "", errors.New("stripe checkout response missing id or url")
	}
	return out.ID, out.URL, nil
}

// Orders 返回用户的订单列表（最新在前）。
func (s *BillingService) Orders(userID uint) ([]model.Order, error) {
	list, err := s.orders.ListByUser(userID)
	if err != nil {
		return nil, err
	}
	if list == nil {
		list = []model.Order{}
	}
	return list, nil
}

type stripeEvent struct {
	ID   string `json:"id"`
	Type string `json:"type"`
	Data struct {
		Object struct {
			ID                string            `json:"id"`
			ClientReferenceID string            `json:"client_reference_id"`
			PaymentStatus     string            `json:"payment_status"`
			AmountTotal       int64             `json:"amount_total"`
			Currency          string            `json:"currency"`
			Metadata          map[string]string `json:"metadata"`
		} `json:"object"`
	} `json:"data"`
}

const stripeSignatureTolerance = 5 * time.Minute

// verifyStripeSignature 按 Stripe 规范校验 `Stripe-Signature: t=...,v1=...`。
func verifyStripeSignature(payload []byte, header, secret string, now time.Time) error {
	if strings.TrimSpace(header) == "" || secret == "" {
		return ErrWebhookSignature
	}
	var ts int64
	var sigs []string
	for _, part := range strings.Split(header, ",") {
		kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(kv) != 2 {
			continue
		}
		switch kv[0] {
		case "t":
			parsed, err := strconv.ParseInt(kv[1], 10, 64)
			if err != nil {
				return ErrWebhookSignature
			}
			ts = parsed
		case "v1":
			sigs = append(sigs, kv[1])
		}
	}
	if ts <= 0 || len(sigs) == 0 {
		return ErrWebhookSignature
	}
	diff := now.Sub(time.Unix(ts, 0))
	if diff < 0 {
		diff = -diff
	}
	if diff > stripeSignatureTolerance {
		return ErrWebhookSignature
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(strconv.FormatInt(ts, 10)))
	mac.Write([]byte("."))
	mac.Write(payload)
	expected := hex.EncodeToString(mac.Sum(nil))
	for _, sig := range sigs {
		if hmac.Equal([]byte(sig), []byte(expected)) {
			return nil
		}
	}
	return ErrWebhookSignature
}

// HandleWebhook 校验签名并处理 Stripe 事件；重复投递同一事件保持幂等。
func (s *BillingService) HandleWebhook(payload []byte, signatureHeader string) error {
	if s.cfg.StripeWebhookSecret == "" {
		return ErrBillingNotConfigured
	}
	// 串行化履约：Stripe 可能并发重投同一事件，避免两次都读到 pending 造成重复顺延。
	// 多实例部署时应改为数据库行锁 / 条件更新。
	s.webhookMu.Lock()
	defer s.webhookMu.Unlock()
	if err := verifyStripeSignature(payload, signatureHeader, s.cfg.StripeWebhookSecret, s.now()); err != nil {
		return err
	}
	var evt stripeEvent
	if err := json.Unmarshal(payload, &evt); err != nil || evt.ID == "" || evt.Type == "" {
		return fmt.Errorf("%w: malformed event", ErrWebhookEvent)
	}
	obj := evt.Data.Object
	switch evt.Type {
	case "checkout.session.completed", "checkout.session.async_payment_succeeded":
		// 延迟支付方式在 completed 时可能尚未到账，此时等 async_payment_succeeded 再履约
		if obj.PaymentStatus != "paid" {
			return nil
		}
		return s.fulfillOrder(evt.ID, obj.ClientReferenceID, obj.ID, obj.AmountTotal, obj.Currency)
	case "checkout.session.async_payment_failed":
		return s.markTerminal(obj.ClientReferenceID, obj.ID, evt.ID, model.OrderFailed)
	case "checkout.session.expired":
		return s.markTerminal(obj.ClientReferenceID, obj.ID, evt.ID, model.OrderCanceled)
	default:
		// 其余事件不关心，返回 200 避免 Stripe 反复重试
		return nil
	}
}

func (s *BillingService) findOrder(orderNo, sessionID string) (*model.Order, error) {
	var order *model.Order
	var err error
	if orderNo != "" {
		order, err = s.orders.GetByOrderNo(orderNo)
	} else if sessionID != "" {
		order, err = s.orders.GetBySessionID(sessionID)
	} else {
		return nil, ErrOrderNotFound
	}
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrOrderNotFound
		}
		return nil, err
	}
	return order, nil
}

func (s *BillingService) markTerminal(orderNo, sessionID, eventID, status string) error {
	order, err := s.findOrder(orderNo, sessionID)
	if err != nil {
		return err
	}
	if order.Status != model.OrderPending {
		// 已支付/终态订单不被过期或失败事件覆盖
		return nil
	}
	order.Status = status
	order.ProviderEventID = eventID
	if order.ProviderSessionID == "" {
		order.ProviderSessionID = sessionID
	}
	return s.orders.Update(order)
}

func addBillingInterval(base time.Time, interval string) time.Time {
	switch interval {
	case "year":
		return base.AddDate(1, 0, 0)
	default:
		return base.AddDate(0, 1, 0)
	}
}

// fulfillOrder 履约：订单置 paid → 用户套餐与到期时间延长（重复投递不重复延长）。
func (s *BillingService) fulfillOrder(eventID, orderNo, sessionID string, amountTotal int64, currency string) error {
	order, err := s.findOrder(orderNo, sessionID)
	if err != nil {
		return err
	}
	if amountTotal != order.AmountCents {
		return fmt.Errorf("%w: amount mismatch (paid %d, expected %d)", ErrWebhookEvent, amountTotal, order.AmountCents)
	}
	if currency != "" && !strings.EqualFold(currency, order.Currency) {
		return fmt.Errorf("%w: currency mismatch (paid %s, expected %s)", ErrWebhookEvent, currency, order.Currency)
	}
	plan, ok := s.PlanByID(order.PlanID)
	if !ok {
		return fmt.Errorf("%w: order %s references unknown plan %q", ErrWebhookEvent, order.OrderNo, order.PlanID)
	}
	user, err := s.users.GetByID(order.UserID)
	if err != nil {
		return err
	}
	if user == nil {
		return fmt.Errorf("%w: user %d not found", ErrWebhookEvent, order.UserID)
	}

	now := s.now()
	if order.Status != model.OrderPaid || order.GrantedUntil == nil {
		base := now
		if user.PlanExpiresAt != nil && user.PlanExpiresAt.After(now) {
			// 续费：从现有到期时间顺延
			base = *user.PlanExpiresAt
		}
		grantedUntil := addBillingInterval(base, plan.Interval)
		order.Status = model.OrderPaid
		order.PaidAt = &now
		order.GrantedUntil = &grantedUntil
		order.ProviderEventID = eventID
		if order.ProviderSessionID == "" {
			order.ProviderSessionID = sessionID
		}
		if err := s.orders.Update(order); err != nil {
			return err
		}
	}
	// 收敛用户套餐：订单已授予的到期时间晚于用户当前到期时间时才更新（重试幂等）
	needsUpdate := user.Plan != order.PlanID ||
		user.PlanExpiresAt == nil || user.PlanExpiresAt.Before(*order.GrantedUntil)
	if needsUpdate {
		user.Plan = order.PlanID
		until := *order.GrantedUntil
		if user.PlanExpiresAt != nil && user.PlanExpiresAt.After(until) {
			until = *user.PlanExpiresAt
		}
		user.PlanExpiresAt = &until
		if err := s.users.Update(user); err != nil {
			return err
		}
	}
	return nil
}
