package service

import (
	"context"
	"errors"
	"strings"
	"sync"

	"github.com/weaveclip/server/internal/middleware"
	"github.com/weaveclip/server/internal/model"
)

// CFUserService 把 Cloudflare 认证微服务的 JWT claims 桥接为本地 users 记录，
// 使既有项目/素材/时间线的 user_id 外键保持稳定（ID 始终为本地 uint 自增主键）。
type CFUserService struct {
	users UserRepository
	mu    sync.Mutex
}

// NewCFUserService 构造桥接服务。
func NewCFUserService(users UserRepository) *CFUserService {
	return &CFUserService{users: users}
}

// EnsureCFUser 按 claims.sub 查找本地用户；不存在则按邮箱关联或新建。
// 返回本地 users.id（uint），供鉴权中间件写入 gin context 的 user_id。
func (s *CFUserService) EnsureCFUser(ctx context.Context, claims *middleware.CFClaims) (uint, error) {
	if claims == nil || strings.TrimSpace(claims.Subject) == "" {
		return 0, errors.New("missing token subject")
	}
	sub := strings.TrimSpace(claims.Subject)
	email := strings.ToLower(strings.TrimSpace(claims.Email))
	if email == "" {
		return 0, errors.New("missing email claim")
	}

	// 单进程内串行化首次创建，避免并发首登插入两条 users 记录
	s.mu.Lock()
	defer s.mu.Unlock()

	if existing, err := s.users.GetByCFSub(sub); err != nil {
		return 0, err
	} else if existing != nil {
		return existing.ID, nil
	}

	name := strings.TrimSpace(claims.Name)
	if name == "" {
		name = strings.Split(email, "@")[0]
	}
	role := claims.Role
	if role != "demo" {
		role = "user"
	}

	if byEmail, err := s.users.GetByEmail(email); err != nil {
		return 0, err
	} else if byEmail != nil {
		subCopy := sub
		byEmail.CFSub = &subCopy
		if byEmail.Name == "" {
			byEmail.Name = name
		}
		if claims.Avatar != "" {
			byEmail.Avatar = claims.Avatar
		}
		if role == "demo" {
			byEmail.Role = role
		}
		if err := s.users.Update(byEmail); err != nil {
			return 0, err
		}
		return byEmail.ID, nil
	}

	subCopy := sub
	user := &model.User{
		Email:        email,
		PasswordHash: "", // 外部账号不设本地密码，/auth/login 在 cloudflare 模式下已关闭
		Name:         name,
		Avatar:       claims.Avatar,
		CFSub:        &subCopy,
		Role:         role,
	}
	if err := s.users.Create(user); err != nil {
		// 多实例并发首次登录：唯一索引冲突后回读
		if raced, getErr := s.users.GetByCFSub(sub); getErr == nil && raced != nil {
			return raced.ID, nil
		}
		return 0, err
	}
	return user.ID, nil
}
