package middleware

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeProvisioner struct {
	calls  int
	userID uint
	err    error
	last   *CFClaims
}

func (f *fakeProvisioner) EnsureCFUser(_ context.Context, claims *CFClaims) (uint, error) {
	f.calls++
	f.last = claims
	if f.err != nil {
		return 0, f.err
	}
	return f.userID, nil
}

func signCFToken(t *testing.T, secret string, claims CFClaims, method jwt.SigningMethod) string {
	t.Helper()
	token := jwt.NewWithClaims(method, claims)
	signed, err := token.SignedString([]byte(secret))
	require.NoError(t, err)
	return signed
}

func validCFClaims(now time.Time) CFClaims {
	return CFClaims{
		Role: "user", Email: "cf@weaveclip.dev", Name: "CF User", Provider: "google",
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    CFIssuer,
			Audience:  jwt.ClaimStrings{CFAudience},
			Subject:   "usr_cf_1",
			ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour)),
			IssuedAt:  jwt.NewNumericDate(now),
		},
	}
}

func runAuthWithToken(token string) (*httptest.ResponseRecorder, *gin.Context) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/api/projects", nil)
	c.Request.Header.Set("Authorization", "Bearer "+token)
	Auth()(c)
	return w, c
}

func TestCloudflareAuthMode(t *testing.T) {
	const secret = "shared_cf_secret_for_tests"
	InitJWT(secret, time.Hour)
	t.Cleanup(func() {
		InitAuthMode(AuthModeLocal, nil)
		InitJWT("test_secret", time.Hour)
	})

	provisioner := &fakeProvisioner{userID: 77}
	InitAuthMode(AuthModeCloudflare, provisioner)

	t.Run("valid CF token provisions local user", func(t *testing.T) {
		provisioner.calls = 0
		token := signCFToken(t, secret, validCFClaims(time.Now()), jwt.SigningMethodHS256)
		w, c := runAuthWithToken(token)
		assert.Equal(t, 200, w.Code)
		assert.Equal(t, 1, provisioner.calls)
		require.NotNil(t, provisioner.last)
		assert.Equal(t, "usr_cf_1", provisioner.last.Subject)
		assert.Equal(t, "user", provisioner.last.Role)
		userID, exists := c.Get("user_id")
		assert.True(t, exists)
		assert.Equal(t, uint(77), userID.(uint))
	})

	t.Run("rejects wrong audience and issuer", func(t *testing.T) {
		badAud := validCFClaims(time.Now())
		badAud.Audience = jwt.ClaimStrings{"someone-else"}
		w, _ := runAuthWithToken(signCFToken(t, secret, badAud, jwt.SigningMethodHS256))
		assert.Equal(t, 401, w.Code)

		badIss := validCFClaims(time.Now())
		badIss.Issuer = "evil"
		w, _ = runAuthWithToken(signCFToken(t, secret, badIss, jwt.SigningMethodHS256))
		assert.Equal(t, 401, w.Code)
	})

	t.Run("rejects expired token and non-HS256 method", func(t *testing.T) {
		expired := validCFClaims(time.Now())
		expired.ExpiresAt = jwt.NewNumericDate(time.Now().Add(-2 * time.Hour))
		w, _ := runAuthWithToken(signCFToken(t, secret, expired, jwt.SigningMethodHS256))
		assert.Equal(t, 401, w.Code)

		wrongAlg := signCFToken(t, secret, validCFClaims(time.Now()), jwt.SigningMethodHS512)
		w, _ = runAuthWithToken(wrongAlg)
		assert.Equal(t, 401, w.Code)
	})

	t.Run("provisioner failure maps to 503 instead of leaking 401", func(t *testing.T) {
		provisioner.err = errors.New("db down")
		token := signCFToken(t, secret, validCFClaims(time.Now()), jwt.SigningMethodHS256)
		w, _ := runAuthWithToken(token)
		assert.Equal(t, 503, w.Code)
		provisioner.err = nil
	})

	t.Run("missing provisioner fails closed with 503", func(t *testing.T) {
		InitAuthMode(AuthModeCloudflare, nil)
		token := signCFToken(t, secret, validCFClaims(time.Now()), jwt.SigningMethodHS256)
		w, _ := runAuthWithToken(token)
		assert.Equal(t, 503, w.Code)
		InitAuthMode(AuthModeCloudflare, provisioner)
	})

	t.Run("WSQueryAuth also provisions in cloudflare mode", func(t *testing.T) {
		token := signCFToken(t, secret, validCFClaims(time.Now()), jwt.SigningMethodHS256)
		gin.SetMode(gin.TestMode)
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("GET", "/ws/render/1?token="+token, nil)
		WSQueryAuth()(c)
		assert.Equal(t, 200, w.Code)
		userID, _ := c.Get("user_id")
		assert.Equal(t, uint(77), userID.(uint))
	})

	t.Run("local mode still accepts locally signed tokens and rejects CF tokens without aud/iss match", func(t *testing.T) {
		InitAuthMode(AuthModeLocal, nil)
		localToken, err := GenerateToken(5)
		require.NoError(t, err)
		w, c := runAuthWithToken(localToken)
		assert.Equal(t, 200, w.Code)
		userID, _ := c.Get("user_id")
		assert.Equal(t, uint(5), userID.(uint))

		cfToken := signCFToken(t, secret, validCFClaims(time.Now()), jwt.SigningMethodHS256)
		w, _ = runAuthWithToken(cfToken)
		assert.Equal(t, 401, w.Code, "CF token has no user_id claim and must be rejected in local mode")
	})
}
