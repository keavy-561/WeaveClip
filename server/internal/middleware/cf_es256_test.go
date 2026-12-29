package middleware

import (
	"context"
	"crypto/ecdsa"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// 夹具由 auth-worker 生成（node scripts/gen-keys.mjs + signToken），验证 Go 端与 Worker 的 ES256 互操作。
const (
	fixtureTokenPath = "testdata/es256_token.txt"
	fixturePubPath   = "testdata/es256_public.pem"
	fixtureJWKSPath  = "testdata/es256_jwks.json"
)

func fixture(t *testing.T) (string, string) {
	t.Helper()
	tok, err := os.ReadFile(fixtureTokenPath)
	if err != nil {
		t.Fatalf("read token fixture: %v", err)
	}
	pub, err := os.ReadFile(fixturePubPath)
	if err != nil {
		t.Fatalf("read public key fixture: %v", err)
	}
	return strings.TrimSpace(string(tok)), string(pub)
}

func resetCFKeys(t *testing.T) {
	t.Helper()
	prevPub, prevURL, prevNoHS := cfPublicKey, cfJWKSURL, cfNoHSFallback.Load()
	cfPublicKey, cfJWKSURL = nil, ""
	cfNoHSFallback.Store(false)
	cfJWKSKeys.Store(map[string]*ecdsa.PublicKey{})
	t.Cleanup(func() { cfPublicKey, cfJWKSURL = prevPub, prevURL; cfNoHSFallback.Store(prevNoHS) })
}

func TestParseCFToken_ES256_StaticPublicKey(t *testing.T) {
	tok, pub := fixture(t)
	resetCFKeys(t)
	if err := InitCFAuth(pub, "", true); err != nil {
		t.Fatalf("InitCFAuth: %v", err)
	}
	claims, err := ParseCFTokenContext(context.Background(), tok)
	if err != nil {
		t.Fatalf("ParseCFTokenContext: %v", err)
	}
	if claims.Subject != "usr_fixture" || claims.Role != "demo" || claims.Provider != "demo" {
		t.Fatalf("unexpected claims: %+v", claims)
	}
	if CFTokenSigningAlg(tok) != "ES256" {
		t.Fatalf("expected ES256 alg")
	}
}

func TestParseCFToken_ES256_RejectsHS256WhenFallbackForbidden(t *testing.T) {
	_, pub := fixture(t)
	resetCFKeys(t)
	if err := InitCFAuth(pub, "", true); err != nil {
		t.Fatal(err)
	}
	InitJWT("a-secret-at-least-32-characters-long!!", time.Hour)
	hs := jwt.NewWithClaims(jwt.SigningMethodHS256, &CFClaims{Role: "user", Email: "a@b.c", RegisteredClaims: jwt.RegisteredClaims{
		Issuer: CFIssuer, Audience: jwt.ClaimStrings{CFAudience}, Subject: "usr_1", ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	}})
	hsToken, _ := hs.SignedString(jwtSecret)
	if _, err := ParseCFTokenContext(context.Background(), hsToken); err == nil {
		t.Fatal("expected HS256 token to be rejected when fallback is forbidden")
	}
}

func TestParseCFToken_ES256_JWKS(t *testing.T) {
	tok, _ := fixture(t)
	resetCFKeys(t)
	jwksBytes, err := os.ReadFile(fixtureJWKSPath)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	_ = json.Unmarshal(jwksBytes, &doc)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/auth/keys" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(jwksBytes)
	}))
	defer srv.Close()
	if err := InitCFAuth("", srv.URL+"/v1/auth/keys", true); err != nil {
		t.Fatal(err)
	}
	if _, err := ParseCFTokenContext(context.Background(), tok); err != nil {
		t.Fatalf("JWKS verification failed: %v", err)
	}
}

func TestParseCFToken_ES256_TamperedFails(t *testing.T) {
	tok, pub := fixture(t)
	resetCFKeys(t)
	if err := InitCFAuth(pub, "", true); err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(tok, ".")
	payload, _ := base64.RawURLEncoding.DecodeString(parts[1])
	var m map[string]any
	_ = json.Unmarshal(payload, &m)
	m["sub"] = "usr_evil"
	payload2, _ := json.Marshal(m)
	forged := parts[0] + "." + base64.RawURLEncoding.EncodeToString(payload2) + "." + parts[2]
	if _, err := ParseCFTokenContext(context.Background(), forged); err == nil {
		t.Fatal("expected tampered token to fail")
	}
	_ = big.NewInt(0)
}
