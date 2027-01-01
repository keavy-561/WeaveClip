package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/weaveclip/server/internal/media"
	"github.com/weaveclip/server/internal/model"
	"github.com/weaveclip/server/internal/repository"
	"github.com/weaveclip/server/internal/storage"
)

// 上传链路错误（handler 映射为 400/404/409）。
var (
	ErrAssetNotFound  = errors.New("asset not found")
	ErrInvalidUpload  = errors.New("invalid upload request")
	ErrObjectMissing  = errors.New("uploaded object not found")
	ErrInvalidState   = errors.New("asset not in uploading state")
	ErrStorageMissing = errors.New("storage unavailable")
)

const (
	// MaxUploadSize 单文件上限 500MB（与前端校验一致）。
	MaxUploadSize int64 = 500 << 20
	// presign 有效期：短时效直传 URL，压缩"确认前对象被改写"的窗口（工单 WO8-14）。
	presignExpiry = 15 * time.Minute
)

var allowedAssetTypes = map[string]bool{"video": true, "audio": true, "image": true}

// UploadService 素材直传（presign/confirm）与上传后处理管线（工单 B06/B07）。
type UploadService struct {
	assets  repository.AssetRepository
	proj    ProjectFinder
	store   storage.Storage
	tools   media.Tools
	toolsOK bool
	// streamAllowedHosts 允许访问内网/环回地址的受信任主机名（如自建 MinIO endpoint 主机）
	streamAllowedHosts map[string]bool
}

// NewUploadService 创建上传服务；工具缺失时管线自动降级为 skipped。
func NewUploadService(assets repository.AssetRepository, proj ProjectFinder, store storage.Storage,
	ffprobePath, ffmpegPath string) *UploadService {
	tools, ok := media.LookupTools(ffprobePath, ffmpegPath)
	return &UploadService{
		assets: assets, proj: proj, store: store, tools: tools, toolsOK: ok,
		streamAllowedHosts: map[string]bool{},
	}
}

// WithStreamAllowedHosts 允许指定主机名（用于受信任的内网对象存储地址）走流式代理。
func (s *UploadService) WithStreamAllowedHosts(hosts ...string) *UploadService {
	if s.streamAllowedHosts == nil {
		s.streamAllowedHosts = map[string]bool{}
	}
	for _, h := range hosts {
		h = strings.ToLower(strings.TrimSpace(h))
		if hostOnly, _, err := net.SplitHostPort(h); err == nil {
			h = hostOnly
		}
		if h != "" {
			s.streamAllowedHosts[h] = true
		}
	}
	return s
}

// Presign 创建素材记录并返回直传 URL。
func (s *UploadService) Presign(projectID, userID uint, fileName string, fileSize int64, typ string) (*model.Asset, string, error) {
	if _, err := s.proj.GetProject(projectID, userID); err != nil {
		return nil, "", ErrProjectNotFound
	}
	if !allowedAssetTypes[typ] {
		return nil, "", fmt.Errorf("%w: unsupported type %q", ErrInvalidUpload, typ)
	}
	if fileSize <= 0 || fileSize > MaxUploadSize {
		return nil, "", fmt.Errorf("%w: file size %d out of range", ErrInvalidUpload, fileSize)
	}
	// 只取文件名部分，防路径穿越
	fileName = filepath.Base(fileName)
	if fileName == "" || fileName == "." || fileName == "/" {
		return nil, "", fmt.Errorf("%w: invalid file name", ErrInvalidUpload)
	}

	asset := &model.Asset{ProjectID: projectID, Type: typ, FileName: fileName, Status: "uploading"}
	if err := s.assets.Create(asset); err != nil {
		return nil, "", err
	}
	asset.StoragePath = fmt.Sprintf("projects/%d/%d/%s", projectID, asset.ID, fileName)
	if err := s.assets.Update(asset); err != nil {
		// 孤儿清理：storagePath 都没落上的记录无人认领（工单 WO8-14）
		if delErr := s.assets.Delete(asset.ID); delErr != nil {
			slog.Error("cleanup orphan asset failed", "assetId", asset.ID, "error", delErr)
		}
		return nil, "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	uploadURL, err := s.store.PresignPut(ctx, asset.StoragePath, presignExpiry)
	if err != nil {
		// 孤儿清理：presign 失败的 uploading 记录无人认领（工单 WO8-14）
		if delErr := s.assets.Delete(asset.ID); delErr != nil {
			slog.Error("cleanup orphan asset failed", "assetId", asset.ID, "error", delErr)
		}
		return nil, "", fmt.Errorf("presign failed: %w", err)
	}
	return asset, uploadURL, nil
}

// Confirm 校验对象已上传、落库为 ready，并异步触发元数据/缩略图处理。
func (s *UploadService) Confirm(projectID, assetID, userID uint) (*model.Asset, error) {
	asset, err := s.assets.Get(assetID)
	if err != nil {
		return nil, ErrAssetNotFound
	}
	if projectID != 0 && asset.ProjectID != projectID {
		return nil, ErrAssetNotFound
	}
	if _, err := s.proj.GetProject(asset.ProjectID, userID); err != nil {
		return nil, ErrAssetNotFound
	}
	if asset.Status == "ready" {
		// 幂等：网络重试的 confirm 直接返回现有资产，而不是 409 卡死重试方（工单 WO8-14）
		return asset, nil
	}
	if asset.Status != "uploading" {
		return nil, ErrInvalidState
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	exists, size, err := s.store.Exists(ctx, asset.StoragePath)
	if err != nil {
		return nil, fmt.Errorf("check object: %w", err)
	}
	if !exists {
		return nil, ErrObjectMissing
	}
	if size > MaxUploadSize {
		return nil, fmt.Errorf("%w: object size %d exceeds limit", ErrInvalidUpload, size)
	}
	// 局部回写确认字段：不整行覆盖并发流程（分析等）刚写入的列（工单 WO8-10）
	if err := s.assets.UpdateMediaInfo(asset.ID, repository.AssetMediaInfo{
		Status:   "ready",
		FileSize: size,
	}); err != nil {
		return nil, err
	}
	asset.FileSize = size
	asset.Status = "ready"

	// 异步处理：失败只记 metadata，不影响上传结果
	go s.processAsset(*asset)
	return asset, nil
}

// processAsset 上传后处理：视频提取元数据 + 缩略图；图片自身即缩略图；工具缺失降级。
func (s *UploadService) processAsset(asset model.Asset) {
	defer func() {
		if r := recover(); r != nil {
			slog.Error("asset processing panic", "assetId", asset.ID, "panic", r)
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	switch asset.Type {
	case "image":
		asset.ThumbnailURL = asset.StoragePath
		asset.Metadata = marshalProcessingMeta("succeeded", "")
	case "video":
		if !s.toolsOK {
			asset.Metadata = marshalProcessingMeta("skipped", "ffmpeg/ffprobe not available")
			s.persistMediaInfo(asset)
			return
		}
		if err := s.processVideo(ctx, &asset); err != nil {
			slog.Warn("asset processing failed", "assetId", asset.ID, "error", err)
			asset.Metadata = marshalProcessingMeta("failed", err.Error())
		}
	default:
		asset.Metadata = marshalProcessingMeta("skipped", "no processing for type "+asset.Type)
	}
	s.persistMediaInfo(asset)
}

func (s *UploadService) processVideo(ctx context.Context, asset *model.Asset) error {
	tmp, err := os.CreateTemp("", "weaveclip-src-*"+filepath.Ext(asset.FileName))
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	// 经预签名 URL 下载对象到本地临时文件（限流 500MB）
	getURL, err := s.store.PresignGet(ctx, asset.StoragePath, presignExpiry)
	if err != nil {
		tmp.Close()
		return err
	}
	resp, err := http.Get(getURL)
	if err != nil {
		tmp.Close()
		return fmt.Errorf("fetch object: %w", err)
	}
	// 非响应错误（403/404 的错误体）不能当视频落盘，否则 probe 失败信息误导排查（工单 WO8-20）
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		resp.Body.Close()
		tmp.Close()
		return fmt.Errorf("fetch object: unexpected status %d", resp.StatusCode)
	}
	_, copyErr := io.Copy(tmp, io.LimitReader(resp.Body, MaxUploadSize+1))
	closeErr := resp.Body.Close()
	closeFileErr := tmp.Close()
	if copyErr != nil {
		return fmt.Errorf("download object: %w", copyErr)
	}
	if closeErr != nil {
		return closeErr
	}
	if closeFileErr != nil {
		return closeFileErr
	}

	probe, err := media.Probe(ctx, s.tools, tmpName)
	if err != nil {
		return err
	}
	asset.Duration = probe.Duration
	asset.Width = probe.Width
	asset.Height = probe.Height
	asset.FPS = probe.FPS
	asset.Codec = probe.Codec

	thumbKey := fmt.Sprintf("thumbnails/%d.jpg", asset.ID)
	thumbStored, err := media.Thumbnail(ctx, s.tools, tmpName, s.store, thumbKey)
	if err != nil {
		// 缩略图失败不阻塞元数据入库
		asset.Metadata = marshalProcessingMeta("partial", err.Error())
		return nil
	}
	asset.ThumbnailURL = thumbStored
	asset.Metadata = marshalProcessingMeta("succeeded", "")
	return nil
}

// persistMediaInfo 局部回写处理产物列：不整行覆盖，避免清空并发流程（分析 worker）
// 刚写入的 analysis/transcript 列（工单 WO8-10）。
func (s *UploadService) persistMediaInfo(asset model.Asset) {
	if err := s.assets.UpdateMediaInfo(asset.ID, repository.AssetMediaInfo{
		Status:       asset.Status,
		FileSize:     asset.FileSize,
		Duration:     asset.Duration,
		Width:        asset.Width,
		Height:       asset.Height,
		FPS:          asset.FPS,
		Codec:        asset.Codec,
		ThumbnailURL: asset.ThumbnailURL,
		Metadata:     asset.Metadata,
	}); err != nil {
		slog.Error("save processed asset failed", "assetId", asset.ID, "error", err)
	}
}

func marshalProcessingMeta(status, msg string) []byte {
	meta := map[string]string{"processing": status, "detail": msg}
	b, err := json.Marshal(meta)
	if err != nil {
		return []byte(`{"processing":"unknown"}`)
	}
	return b
}

// DecoratePlayback 为音视频素材生成可播放的预签名 URL（展示层关注点）。
func (s *UploadService) DecoratePlayback(asset *model.Asset) {
	if s == nil || asset == nil || asset.StoragePath == "" || s.store == nil {
		return
	}
	if strings.HasPrefix(asset.StoragePath, "http://") || strings.HasPrefix(asset.StoragePath, "https://") {
		asset.PlaybackURL = asset.StoragePath
		return
	}
	// mock 本地磁盘存储：通过 mock-storage 回环端点提供可访问地址
	if strings.HasPrefix(asset.StoragePath, "/mock/") || strings.HasPrefix(asset.StoragePath, "mock/") {
		key := strings.TrimPrefix(asset.StoragePath, "/")
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if u, err := s.store.PresignGet(ctx, key, 24*time.Hour); err == nil {
			asset.PlaybackURL = u
		}
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if u, err := s.store.PresignGet(ctx, asset.StoragePath, 24*time.Hour); err == nil {
		asset.PlaybackURL = u
	}
}

// DecorateThumbnail 把缩略图存储 key 换成可访问的预签名 URL（展示层关注点）。
func (s *UploadService) DecorateThumbnail(asset *model.Asset) {
	if s == nil || asset == nil || asset.ThumbnailURL == "" || s.store == nil {
		return
	}
	if strings.HasPrefix(asset.ThumbnailURL, "http://") || strings.HasPrefix(asset.ThumbnailURL, "https://") {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if u, err := s.store.PresignGet(ctx, asset.ThumbnailURL, 24*time.Hour); err == nil {
		asset.ThumbnailURL = u
	}
}

// ErrUnsafeStreamTarget 远程素材地址指向非公网/内网地址，禁止服务端代理拉取（防 SSRF）。
var ErrUnsafeStreamTarget = errors.New("asset stream target is not allowed")

// isNonPublicIP 判断 IP 是否属于环回、私网、链路本地、组播、未指定或 CGNAT 段。
func isNonPublicIP(ip net.IP) bool {
	if ip == nil || ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
		return true
	}
	if ip4 := ip.To4(); ip4 != nil && ip4[0] == 100 && ip4[1]&0xc0 == 64 { // 100.64.0.0/10
		return true
	}
	return false
}

func (s *UploadService) isAllowedStreamHost(host string) bool {
	h := strings.ToLower(strings.TrimSuffix(host, "."))
	return s.streamAllowedHosts[h]
}

// OpenStream 打开素材底层对象读取流（用于编辑器鉴权代理播放/预览）。
// 对 http(s) 外部源严格限制为公网地址（受信任主机白名单除外），校验 DNS 与每次重定向/连接 IP，防止 SSRF。
func (s *UploadService) OpenStream(ctx context.Context, storagePath string) (io.ReadCloser, error) {
	if storagePath == "" {
		return nil, ErrAssetNotFound
	}
	if strings.HasPrefix(storagePath, "http://") || strings.HasPrefix(storagePath, "https://") {
		u, err := url.Parse(storagePath)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.Hostname() == "" {
			return nil, ErrUnsafeStreamTarget
		}
		hostname := u.Hostname()
		ips, err := net.DefaultResolver.LookupIP(ctx, "ip", hostname)
		if err != nil || len(ips) == 0 {
			return nil, ErrUnsafeStreamTarget
		}
		hostTrusted := s.isAllowedStreamHost(hostname)
		for _, ip := range ips {
			if isNonPublicIP(ip) && !hostTrusted {
				return nil, ErrUnsafeStreamTarget
			}
		}
		dialer := &net.Dialer{Timeout: 10 * time.Second}
		transport := &http.Transport{
			ResponseHeaderTimeout: 15 * time.Second,
			DialContext: func(dctx context.Context, network, addr string) (net.Conn, error) {
				h, port, err := net.SplitHostPort(addr)
				if err != nil {
					return nil, err
				}
				resolved, err := net.DefaultResolver.LookupIP(dctx, "ip", h)
				if err != nil || len(resolved) == 0 {
					return nil, ErrUnsafeStreamTarget
				}
				trusted := s.isAllowedStreamHost(h)
				var lastErr error
				for _, ip := range resolved {
					if isNonPublicIP(ip) && !trusted {
						lastErr = ErrUnsafeStreamTarget
						continue
					}
					conn, derr := dialer.DialContext(dctx, network, net.JoinHostPort(ip.String(), port))
					if derr == nil {
						return conn, nil
					}
					lastErr = derr
				}
				if lastErr == nil {
					lastErr = ErrUnsafeStreamTarget
				}
				return nil, lastErr
			},
		}
		client := &http.Client{
			Transport: transport,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 5 {
					return errors.New("too many redirects")
				}
				if (req.URL.Scheme != "http" && req.URL.Scheme != "https") || req.URL.User != nil {
					return ErrUnsafeStreamTarget
				}
				return nil
			},
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
		if err != nil {
			return nil, err
		}
		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			resp.Body.Close()
			return nil, ErrAssetNotFound
		}
		return resp.Body, nil
	}
	if s.store == nil {
		return nil, ErrAssetNotFound
	}
	key := storagePath
	if strings.HasPrefix(storagePath, "/mock/") {
		key = strings.TrimPrefix(storagePath, "/")
	}
	rc, err := s.store.Get(ctx, key)
	if err != nil {
		return nil, err
	}
	return rc, nil
}

// GuessAssetType 按内容类型/扩展名推断素材类型（video|audio|image）；无法识别返回空串。
func GuessAssetType(contentType, name string) string {
	ct := strings.ToLower(strings.TrimSpace(contentType))
	if i := strings.Index(ct, ";"); i >= 0 {
		ct = strings.TrimSpace(ct[:i])
	}
	switch {
	case strings.HasPrefix(ct, "video/"):
		return "video"
	case strings.HasPrefix(ct, "audio/"):
		return "audio"
	case strings.HasPrefix(ct, "image/"):
		return "image"
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".mp4", ".mov", ".mkv", ".webm", ".avi", ".m4v":
		return "video"
	case ".mp3", ".wav", ".m4a", ".aac", ".ogg", ".flac":
		return "audio"
	case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".bmp":
		return "image"
	}
	return ""
}

// ImportBytes 服务端直接入库一段媒体字节（OpenFilm zip 导入等 interchange 场景）：
// 与直传链路同一存储布局，落库为 ready 并同步执行元数据/缩略图后处理，返回带探针信息的素材。
func (s *UploadService) ImportBytes(projectID uint, name, contentType string, data []byte) (*model.Asset, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("%w: empty file", ErrInvalidUpload)
	}
	if int64(len(data)) > MaxUploadSize {
		return nil, fmt.Errorf("%w: file size %d exceeds limit", ErrInvalidUpload, len(data))
	}
	typ := GuessAssetType(contentType, name)
	if typ == "" {
		return nil, fmt.Errorf("%w: unsupported media type %q", ErrInvalidUpload, name)
	}
	// 只取文件名部分，防路径穿越
	fileName := filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	if fileName == "" || fileName == "." || fileName == "/" {
		return nil, fmt.Errorf("%w: invalid file name", ErrInvalidUpload)
	}
	asset := &model.Asset{ProjectID: projectID, Type: typ, FileName: fileName, Status: "uploading"}
	if err := s.assets.Create(asset); err != nil {
		return nil, err
	}
	asset.StoragePath = fmt.Sprintf("projects/%d/%d/%s", projectID, asset.ID, fileName)
	if err := s.assets.Update(asset); err != nil {
		_ = s.assets.Delete(asset.ID)
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err := s.store.Put(ctx, asset.StoragePath, bytes.NewReader(data), int64(len(data)), contentType); err != nil {
		_ = s.assets.Delete(asset.ID)
		return nil, fmt.Errorf("%w: %v", ErrStorageMissing, err)
	}
	if err := s.assets.UpdateMediaInfo(asset.ID, repository.AssetMediaInfo{Status: "ready", FileSize: int64(len(data))}); err != nil {
		return nil, err
	}
	asset.FileSize = int64(len(data))
	asset.Status = "ready"
	// 同步后处理：导入方需要时长/尺寸来换算时间线，不能像直传那样异步
	s.processAsset(*asset)
	fresh, err := s.assets.Get(asset.ID)
	if err != nil {
		return asset, nil
	}
	return fresh, nil
}
