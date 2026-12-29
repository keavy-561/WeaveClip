package middleware

import (
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/weaveclip/server/internal/config"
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