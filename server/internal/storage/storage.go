package storage

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// ErrNotFound 对象不存在。
var ErrNotFound = errors.New("storage: object not found")

// Storage 对象存储抽象：presign 直传 / 存在性校验 / 受控读写。
// S3/MinIO 由 minioStorage 实现，本地磁盘由 localDiskStorage 实现
// （MOCK_MODE 与单测用，同时提供 /api/mock-storage 回环端点）。
type Storage interface {
	// PresignPut 生成直传 PUT URL（有效期 expiry）。
	PresignPut(ctx context.Context, key string, expiry time.Duration) (string, error)
	// PresignGet 生成读取 GET URL（有效期 expiry），用于缩略图/渲染产物下载。
	PresignGet(ctx context.Context, key string, expiry time.Duration) (string, error)
	// Exists 返回对象是否存在及其大小（字节）。
	Exists(ctx context.Context, key string) (bool, int64, error)
	// Get 打开对象读取流（服务端代理下载用；调用方负责 Close）。
	Get(ctx context.Context, key string) (io.ReadCloser, error)
	// Put 写入对象（缩略图、渲染产物等服务端产物）。
	Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) error
	// Delete 删除对象（素材删除时清理）。
	Delete(ctx context.Context, key string) error
	// Ping 存储健康检查（deep health 用）。
	Ping(ctx context.Context) error
}

// ---- 本地磁盘实现 ----

// LocalDiskStorage 把对象写入本地根目录（key 即相对路径）。
type LocalDiskStorage struct {
	root       string
	publicBase string // 回环端点对外的基地址，如 http://localhost:8080
	signKey    string // 非空时预签名 URL 带 HMAC，回环端点拒绝无签名访问
}

// NewLocalDiskStorage 创建本地磁盘存储；root 目录不存在会自动创建。
func NewLocalDiskStorage(root, publicBase string) (*LocalDiskStorage, error) {
	if err := os.MkdirAll(root, 0o755); err != nil {
		return nil, fmt.Errorf("create storage root: %w", err)
	}
	if publicBase == "" {
		publicBase = "http://localhost:8080"
	}
	return &LocalDiskStorage{root: root, publicBase: publicBase}, nil
}

// SetSignKey 启用 mock-storage 预签名。空字符串关闭签名（仅单测）。
func (s *LocalDiskStorage) SetSignKey(key string) {
	if s != nil {
		s.signKey = key
	}
}

// SignKey 返回当前签名密钥。
func (s *LocalDiskStorage) SignKey() string {
	if s == nil {
		return ""
	}
	return s.signKey
}

// path 校验 key 并返回绝对路径；禁止越出根目录。
func (s *LocalDiskStorage) path(key string) (string, error) {
	clean := filepath.Clean("/" + key) // 以 / 开头再 Clean，去掉 ../ 穿越
	rel := strings.TrimPrefix(clean, "/")
	if rel == "" || rel == "." {
		return "", errors.New("storage: invalid key")
	}
	return filepath.Join(s.root, filepath.FromSlash(rel)), nil
}

func (s *LocalDiskStorage) mockURL(method, key string, expiry time.Duration) string {
	base := fmt.Sprintf("%s/api/mock-storage/%s", s.publicBase, key)
	if s.signKey == "" {
		return base
	}
	if expiry <= 0 {
		expiry = 15 * time.Minute
	}
	exp := time.Now().Add(expiry).Unix()
	sig := MockStorageSignature(s.signKey, method, key, exp)
	q := url.Values{}
	q.Set("exp", strconv.FormatInt(exp, 10))
	q.Set("sig", sig)
	return base + "?" + q.Encode()
}

func (s *LocalDiskStorage) PresignPut(_ context.Context, key string, expiry time.Duration) (string, error) {
	if _, err := s.path(key); err != nil {
		return "", err
	}
	return s.mockURL("PUT", key, expiry), nil
}

func (s *LocalDiskStorage) PresignGet(_ context.Context, key string, expiry time.Duration) (string, error) {
	if _, err := s.path(key); err != nil {
		return "", err
	}
	return s.mockURL("GET", key, expiry), nil
}

// MockStorageSignature 计算 mock-storage 回环 URL 的 HMAC-SHA256 签名。
func MockStorageSignature(secret, method, key string, exp int64) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = fmt.Fprintf(mac, "%s\n%s\n%d", strings.ToUpper(method), strings.TrimPrefix(key, "/"), exp)
	return hex.EncodeToString(mac.Sum(nil))
}

// VerifyMockStorageSignature 校验签名与过期时间。
func VerifyMockStorageSignature(secret, method, key, expRaw, sig string, now time.Time) bool {
	if secret == "" || sig == "" || expRaw == "" {
		return false
	}
	exp, err := strconv.ParseInt(expRaw, 10, 64)
	if err != nil || now.Unix() > exp {
		return false
	}
	want := MockStorageSignature(secret, method, key, exp)
	return hmac.Equal([]byte(want), []byte(sig))
}

func (s *LocalDiskStorage) Exists(_ context.Context, key string) (bool, int64, error) {
	p, err := s.path(key)
	if err != nil {
		return false, 0, err
	}
	info, err := os.Stat(p)
	if err != nil {
		if os.IsNotExist(err) {
			return false, 0, nil
		}
		return false, 0, err
	}
	return true, info.Size(), nil
}

func (s *LocalDiskStorage) Put(_ context.Context, key string, r io.Reader, _ int64, _ string) error {
	p, err := s.path(key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return fmt.Errorf("create object dir: %w", err)
	}
	f, err := os.Create(p)
	if err != nil {
		return fmt.Errorf("create object file: %w", err)
	}
	defer f.Close()
	if _, err := io.Copy(f, r); err != nil {
		return fmt.Errorf("write object: %w", err)
	}
	return nil
}

func (s *LocalDiskStorage) Delete(_ context.Context, key string) error {
	p, err := s.path(key)
	if err != nil {
		return err
	}
	if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func (s *LocalDiskStorage) Ping(_ context.Context) error {
	probe := filepath.Join(s.root, ".ping-probe")
	if err := os.WriteFile(probe, []byte("ok"), 0o644); err != nil {
		return fmt.Errorf("storage not writable: %w", err)
	}
	_ = os.Remove(probe)
	return nil
}

// Get 打开本地磁盘对象读取流。
func (s *LocalDiskStorage) Get(_ context.Context, key string) (io.ReadCloser, error) {
	p, err := s.path(key)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(p)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return f, nil
}

// Root 暴露根目录（mock 存储回环端点使用）。
func (s *LocalDiskStorage) Root() string {
	return s.root
}
