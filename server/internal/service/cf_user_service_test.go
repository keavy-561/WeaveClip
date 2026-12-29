package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/weaveclip/server/internal/middleware"
)

func cfClaims(sub, email, name, role string) *middleware.CFClaims {
	return &middleware.CFClaims{
		Role: role, Email: email, Name: name, Avatar: "https://example.com/a.png", Provider: "google",
	}
}

func TestCFUserService(t *testing.T) {
	ctx := context.Background()

	t.Run("creates a local user on first login and reuses it afterwards", func(t *testing.T) {
		repo := NewMockUserRepo()
		svc := NewCFUserService(repo)
		claims := cfClaims("usr_a", "new@weaveclip.dev", "New User", "user")
		claims.Subject = "usr_a"

		id1, err := svc.EnsureCFUser(ctx, claims)
		require.NoError(t, err)
		assert.NotZero(t, id1)

		id2, err := svc.EnsureCFUser(ctx, claims)
		require.NoError(t, err)
		assert.Equal(t, id1, id2)

		created, err := repo.GetByCFSub("usr_a")
		require.NoError(t, err)
		require.NotNil(t, created)
		assert.Equal(t, "new@weaveclip.dev", created.Email)
		assert.Equal(t, "New User", created.Name)
		assert.Equal(t, "user", created.Role)
		assert.Equal(t, "", created.PasswordHash)
	})

	t.Run("links to existing email account instead of creating a duplicate", func(t *testing.T) {
		repo := NewMockUserRepo()
		svc := NewCFUserService(repo)
		// 预置的演示账号 demo@weaveclip.dev 走邮箱关联
		claims := cfClaims("usr_demo", DemoUserEmail, "Demo", "demo")
		claims.Subject = "usr_demo"
		id, err := svc.EnsureCFUser(ctx, claims)
		require.NoError(t, err)
		assert.Equal(t, uint(1), id)

		linked, err := repo.GetByCFSub("usr_demo")
		require.NoError(t, err)
		require.NotNil(t, linked)
		assert.Equal(t, DemoUserEmail, linked.Email)
		assert.Equal(t, "demo", linked.Role)
		// 原有 bcrypt 密码保持不变（本地开发仍可用）
		assert.NotEmpty(t, linked.PasswordHash)
	})

	t.Run("non-demo roles are normalised to user", func(t *testing.T) {
		repo := NewMockUserRepo()
		svc := NewCFUserService(repo)
		claims := cfClaims("usr_b", "b@weaveclip.dev", "", "admin")
		claims.Subject = "usr_b"
		id, err := svc.EnsureCFUser(ctx, claims)
		require.NoError(t, err)
		u, err := repo.GetByID(id)
		require.NoError(t, err)
		require.NotNil(t, u)
		assert.Equal(t, "user", u.Role)
		assert.Equal(t, "b", u.Name, "empty name falls back to email local part")
	})

	t.Run("rejects claims without subject or email", func(t *testing.T) {
		svc := NewCFUserService(NewMockUserRepo())
		_, err := svc.EnsureCFUser(ctx, &middleware.CFClaims{Email: "x@y.dev"})
		assert.Error(t, err)
		noEmail := cfClaims("s", "", "N", "user")
		noEmail.Subject = "s"
		_, err = svc.EnsureCFUser(ctx, noEmail)
		assert.Error(t, err)
	})
}
