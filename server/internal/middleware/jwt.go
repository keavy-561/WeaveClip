package middleware

import (
	"errors"
	"fmt"
	"time"

	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"github.com/golang-jwt/jwt/v5"
	"github.com/weaveclip/server/internal/config"
	"io"
	"math/big"
	"net/http"
	"strings"
	"sync/atomic"
)

var jwtSecret []byte
var jwtExpiry time.Duration

func InitJWT(secret string, expiry time.Duration) {
	jwtSecret = []byte(secret)
	jwtExpiry = expiry
}

func EnsureJWTInitialized(cfg *config.Config) {
	if len(jwtSecret) == 0 {
		jwtSecret = []byte(cfg.JWT.Secret)
	}
	if jwtExpiry == 0 {
		jwtExpiry = cfg.JWT.Expiry
	}
}

// Claims represents the JWT claims.
type Claims struct {
	UserID uint `json:"user_id"`
	jwt.RegisteredClaims
}

// GenerateToken creates a JWT for the given user ID.
func GenerateToken(userID uint) (string, error) {
	if len(jwtSecret) == 0 {
		return "", errors.New("jwt secret not initialized")
	}
	claims := Claims{
		UserID: userID,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(jwtExpiry)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			NotBefore: jwt.NewNumericDate(time.Now()),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(jwtSecret)
}

// ParseToken validates a JWT and returns the user ID.
func ParseToken(tokenString string) (uint, error) {
	if len(jwtSecret) == 0 {
		return 0, errors.New("jwt secret not initialized")
	}
	token, err := jwt.ParseWithClaims(tokenString, &Claims{}, func(token *jwt.Token) (interface{}, error) {
		return jwtSecret, nil
	}, jwt.WithValidMethods([]string{"HS256"}))
	if err != nil {
		return 0, err
	}
	if claims, ok := token.Claims.(*Claims); ok && token.Valid && claims.UserID > 0 {
		return claims.UserID, nil
	}
	return 0, errors.New("invalid token")
}

// Cloudflare 认证微服务签发的 JWT 约定。
const (
	CFIssuer   = "weaveclip-auth"
	CFAudience = "weaveclip"
)

// CFClaims 是 Cloudflare Worker（auth-worker）签发的访问令牌载荷。
type CFClaims struct {
	Role     string `json:"role"`
	Email    string `json:"email"`
	Name     string `json:"name"`
	Avatar   string `json:"avatar"`
	Provider string `json:"provider"`
	jwt.RegisteredClaims
}

// ParseCFToken 校验认证微服务签发的 HS256 JWT（与 Worker 共用 JWT_SECRET）。
// 必须校验 iss / aud / exp，只接受 HS256。
func ParseCFToken(tokenString string) (*CFClaims, error) {
	if len(jwtSecret) == 0 {
		return nil, errors.New("jwt secret not initialized")
	}
	claims := &CFClaims{}
	token, err := jwt.ParseWithClaims(tokenString, claims, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return jwtSecret, nil
	}, jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer(CFIssuer), jwt.WithAudience(CFAudience), jwt.WithExpirationRequired())
	if err != nil {
		return nil, err
	}
	if !token.Valid || claims.Subject == "" {
		return nil, errors.New("invalid token")
	}
	return claims, nil
}

// ───────────────────────── 非对称验签（ES256） ─────────────────────────
//
// 生产 / 桌面端只持有认证微服务的公钥：Worker 用私钥签发（auth-worker ES256），
// 这里用 CF_AUTH_PUBLIC_KEY_PEM（SPKI PEM）或 CF_AUTH_JWKS_URL（Worker 的 /v1/auth/keys）验签。
// 未配置公钥时回退 HS256（仅本地开发）；桌面模式（APP_ENV=desktop）禁止回退。

var (
	cfPublicKey     *ecdsa.PublicKey
	cfJWKSURL       string
	cfJWKSKeys      atomic.Value // map[string]*ecdsa.PublicKey（按 kid）
	cfJWKSFetchedAt atomic.Int64 // unix 秒
	cfNoHSFallback  atomic.Bool
)

// InitCFAuth 配置验签公钥来源。publicKeyPem 非空时优先使用；否则按 jwksURL 远程获取。
func InitCFAuth(publicKeyPem, jwksURL string, forbidHSFallback bool) error {
	if publicKeyPem != "" {
		key, err := parseECPublicKeyPem(publicKeyPem)
		if err != nil {
			return fmt.Errorf("CF_AUTH_PUBLIC_KEY_PEM invalid: %w", err)
		}
		cfPublicKey = key
	}
	cfJWKSURL = strings.TrimSpace(jwksURL)
	cfNoHSFallback.Store(forbidHSFallback)
	return nil
}

func parseECPublicKeyPem(publicKeyPem string) (*ecdsa.PublicKey, error) {
	block, _ := pem.Decode([]byte(publicKeyPem))
	if block == nil {
		return nil, errors.New("no PEM block")
	}
	pub, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	key, ok := pub.(*ecdsa.PublicKey)
	if !ok || key.Curve != elliptic.P256() {
		return nil, errors.New("expected an EC P-256 public key")
	}
	return key, nil
}

type jwksDoc struct {
	Keys []struct {
		Kty string `json:"kty"`
		Crv string `json:"crv"`
		X   string `json:"x"`
		Y   string `json:"y"`
		Kid string `json:"kid"`
	} `json:"keys"`
}

// cfKeyByKid 返回 kid 对应的公钥；本地无缓存或 kid 未知时刷新一次 JWKS。
func cfKeyByKid(ctx context.Context, kid string) (*ecdsa.PublicKey, error) {
	if cfPublicKey != nil {
		return cfPublicKey, nil
	}
	if cfJWKSURL == "" {
		return nil, errors.New("no Cloudflare auth public key configured")
	}
	if m, _ := cfJWKSKeys.Load().(map[string]*ecdsa.PublicKey); m != nil {
		if k, ok := m[kid]; ok && (kid != "" || time.Since(time.Unix(cfJWKSFetchedAt.Load(), 0)) < time.Hour) {
			return k, nil
		}
		if kid == "" && time.Since(time.Unix(cfJWKSFetchedAt.Load(), 0)) < time.Hour {
			return nil, errors.New("token has no kid and JWKS has multiple keys")
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, cfJWKSURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("jwks fetch failed: status %d", resp.StatusCode)
	}
	var doc jwksDoc
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&doc); err != nil {
		return nil, err
	}
	m := make(map[string]*ecdsa.PublicKey, len(doc.Keys))
	for _, k := range doc.Keys {
		if k.Kty != "EC" || k.Crv != "P-256" {
			continue
		}
		xb, err := base64.RawURLEncoding.DecodeString(k.X)
		if err != nil {
			continue
		}
		yb, err := base64.RawURLEncoding.DecodeString(k.Y)
		if err != nil {
			continue
		}
		key := &ecdsa.PublicKey{Curve: elliptic.P256(), X: new(big.Int).SetBytes(xb), Y: new(big.Int).SetBytes(yb)}
		m[k.Kid] = key
	}
	if len(m) == 0 {
		return nil, errors.New("jwks has no usable EC P-256 keys")
	}
	cfJWKSKeys.Store(m)
	cfJWKSFetchedAt.Store(time.Now().Unix())
	if k, ok := m[kid]; ok {
		return k, nil
	}
	// JWKS 未标注 kid 时，仅当只有一把密钥才允许匹配，避免歧义
	if len(m) == 1 {
		for _, k := range m {
			return k, nil
		}
	}
	return nil, errors.New("token kid not found in jwks")
}

// ParseCFTokenContext 与 ParseCFToken 相同，但支持 JWKS 远程获取（需要 ctx）。
func ParseCFTokenContext(ctx context.Context, tokenString string) (*CFClaims, error) {
	// 先看 header，决定算法
	parser := new(jwt.Parser)
	unverified, _, err := parser.ParseUnverified(tokenString, &CFClaims{})
	if err != nil {
		return nil, err
	}
	alg, _ := unverified.Header["alg"].(string)
	kid, _ := unverified.Header["kid"].(string)

	claims := &CFClaims{}
	switch alg {
	case "ES256":
		key, err := cfKeyByKid(ctx, kid)
		if err != nil {
			return nil, err
		}
		token, err := jwt.ParseWithClaims(tokenString, claims, func(*jwt.Token) (interface{}, error) { return key, nil },
			jwt.WithValidMethods([]string{"ES256"}), jwt.WithIssuer(CFIssuer), jwt.WithAudience(CFAudience), jwt.WithExpirationRequired())
		if err != nil {
			return nil, err
		}
		if !token.Valid || claims.Subject == "" {
			return nil, errors.New("invalid token")
		}
		return claims, nil
	case "HS256":
		if cfNoHSFallback.Load() {
			return nil, errors.New("HS256 tokens are not accepted (asymmetric verification required)")
		}
		return ParseCFToken(tokenString)
	default:
		return nil, fmt.Errorf("unexpected signing method: %v", alg)
	}
}

// ParseCFTokenWithCtx 的别名，便于调用方在中间件里传入 request context。
func CFTokenSigningAlg(tokenString string) string {
	unverified, _, err := new(jwt.Parser).ParseUnverified(tokenString, &CFClaims{})
	if err != nil {
		return ""
	}
	alg, _ := unverified.Header["alg"].(string)
	return alg
}
