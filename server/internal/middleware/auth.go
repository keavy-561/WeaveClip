package middleware

import (
	"context"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// 认证模式：
//   - local      本地自签 JWT（开发 / 单测 / 旧部署兼容）
//   - cloudflare Cloudflare 认证微服务签发 JWT，Go 只做验签并把外部用户映射为本地用户
const (
	AuthModeLocal      = "local"
	AuthModeCloudflare = "cloudflare"
)

// CFUserProvisioner 把认证微服务的用户身份映射（首次则创建）为本地 users 行。
type CFUserProvisioner interface {
	EnsureCFUser(ctx context.Context, claims *CFClaims) (uint, error)
}

var (
	authMode      = AuthModeLocal
	cfProvisioner CFUserProvisioner
)

// InitAuthMode 设置认证模式与外部用户桥接器（由 main 在启动时调用）。
func InitAuthMode(mode string, provisioner CFUserProvisioner) {
	if mode == "" {
		mode = AuthModeLocal
	}
	authMode = mode
	cfProvisioner = provisioner
}

// CurrentAuthMode 返回当前认证模式。
func CurrentAuthMode() string {
	return authMode
}

// resolveUserID 按当前认证模式解析 Bearer/query token 并返回本地 user_id。
// 失败时已写入响应，返回 ok=false。
func resolveUserID(c *gin.Context, tokenString string) (uint, bool) {
	if authMode == AuthModeCloudflare {
		claims, err := ParseCFTokenContext(c.Request.Context(), tokenString)
		if err != nil {
			abortUnauthorized(c, "invalid token")
			return 0, false
		}
		if cfProvisioner == nil {
			abortServiceUnavailable(c, "auth provisioner not configured")
			return 0, false
		}
		userID, err := cfProvisioner.EnsureCFUser(c.Request.Context(), claims)
		if err != nil {
			abortServiceUnavailable(c, "failed to resolve user identity")
			return 0, false
		}
		return userID, true
	}
	userID, err := ParseToken(tokenString)
	if err != nil {
		abortUnauthorized(c, "invalid token")
		return 0, false
	}
	return userID, true
}

// Auth validates the Bearer JWT and sets user_id in context.
// If token is missing or invalid, it aborts with 401.
func Auth() gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			abortUnauthorized(c, "missing authorization header")
			return
		}
		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			abortUnauthorized(c, "invalid authorization header")
			return
		}
		userID, ok := resolveUserID(c, parts[1])
		if !ok {
			return
		}
		c.Set("user_id", userID)
		c.Next()
	}
}

// WSQueryAuth extracts token from ?token= query parameter for WebSocket handshake.
func WSQueryAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		token := c.Query("token")
		if token == "" {
			abortUnauthorized(c, "missing token")
			return
		}
		userID, ok := resolveUserID(c, token)
		if !ok {
			return
		}
		c.Set("user_id", userID)
		c.Next()
	}
}

func requestIDOf(c *gin.Context) string {
	requestID, _ := c.Get("request_id")
	rid, _ := requestID.(string)
	if rid == "" {
		return "unknown"
	}
	return rid
}

func abortUnauthorized(c *gin.Context, msg string) {
	c.JSON(http.StatusUnauthorized, gin.H{
		"success":    false,
		"code":       "UNAUTHORIZED",
		"message":    msg,
		"request_id": requestIDOf(c),
	})
	c.Abort()
}

func abortServiceUnavailable(c *gin.Context, msg string) {
	c.JSON(http.StatusServiceUnavailable, gin.H{
		"success":    false,
		"code":       "AUTH_UNAVAILABLE",
		"message":    msg,
		"request_id": requestIDOf(c),
	})
	c.Abort()
}
