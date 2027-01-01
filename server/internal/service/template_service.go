package service

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/weaveclip/server/internal/model"
	"github.com/weaveclip/server/internal/repository"
)

var (
	// ErrTemplateNotFound 模板不存在或不属于当前用户。
	ErrTemplateNotFound = errors.New("template not found")
	// ErrTemplateInvalid 模板入参不合法（错误信息含具体原因）。
	ErrTemplateInvalid = errors.New("invalid template")
)

// CreateTemplateInput 创建自定义模板入参。
type CreateTemplateInput struct {
	Title       string
	Description string
	Prompt      string
	Category    string
	AspectRatio string
	DurationSec float64
	CoverURL    string
}

// TemplateService 云端模板业务逻辑：内置模板 + 用户自建模板。
type TemplateService struct {
	repo repository.TemplateRepository
}

// NewTemplateService 创建模板服务。
func NewTemplateService(repo repository.TemplateRepository) *TemplateService {
	return &TemplateService{repo: repo}
}

// List 返回当前用户可见的模板：内置模板在前，用户自建模板在后。
func (s *TemplateService) List(userID uint) ([]model.Template, error) {
	list, err := s.repo.List(userID)
	if err != nil {
		return nil, err
	}
	if list == nil {
		list = []model.Template{}
	}
	return list, nil
}

func templateRuneLen(s string) int { return utf8.RuneCountInString(strings.TrimSpace(s)) }

// Create 校验并创建用户自定义模板。
func (s *TemplateService) Create(userID uint, in CreateTemplateInput) (*model.Template, error) {
	title := strings.TrimSpace(in.Title)
	prompt := strings.TrimSpace(in.Prompt)
	desc := strings.TrimSpace(in.Description)
	category := strings.TrimSpace(in.Category)
	ratio := strings.TrimSpace(in.AspectRatio)
	cover := strings.TrimSpace(in.CoverURL)
	if title == "" {
		return nil, fmt.Errorf("%w: title is required", ErrTemplateInvalid)
	}
	if utf8.RuneCountInString(title) > 120 {
		return nil, fmt.Errorf("%w: title is too long (max 120)", ErrTemplateInvalid)
	}
	if prompt == "" {
		return nil, fmt.Errorf("%w: prompt is required", ErrTemplateInvalid)
	}
	if utf8.RuneCountInString(prompt) > 2000 {
		return nil, fmt.Errorf("%w: prompt is too long (max 2000)", ErrTemplateInvalid)
	}
	if utf8.RuneCountInString(desc) > 500 {
		return nil, fmt.Errorf("%w: description is too long (max 500)", ErrTemplateInvalid)
	}
	if category == "" {
		category = "custom"
	}
	if utf8.RuneCountInString(category) > 32 {
		return nil, fmt.Errorf("%w: category is too long (max 32)", ErrTemplateInvalid)
	}
	if ratio == "" {
		ratio = "16:9"
	}
	if ratio != "16:9" && ratio != "9:16" && ratio != "1:1" {
		return nil, fmt.Errorf("%w: aspectRatio must be 16:9, 9:16 or 1:1", ErrTemplateInvalid)
	}
	duration := in.DurationSec
	if duration == 0 {
		duration = 15
	}
	if duration < 3 || duration > 600 {
		return nil, fmt.Errorf("%w: durationSec must be within [3, 600]", ErrTemplateInvalid)
	}
	if cover != "" && utf8.RuneCountInString(cover) > 512 {
		return nil, fmt.Errorf("%w: coverUrl is too long (max 512)", ErrTemplateInvalid)
	}
	if cover != "" && !strings.HasPrefix(cover, "/") && !strings.HasPrefix(cover, "https://") && !strings.HasPrefix(cover, "http://") {
		return nil, fmt.Errorf("%w: coverUrl must be a relative path or http(s) URL", ErrTemplateInvalid)
	}

	tpl := &model.Template{
		Title:       title,
		Description: desc,
		Prompt:      prompt,
		Category:    category,
		AspectRatio: ratio,
		DurationSec: duration,
		CoverURL:    cover,
		Builtin:     false,
		UserID:      &userID,
	}
	if err := s.repo.Create(tpl); err != nil {
		return nil, err
	}
	return tpl, nil
}

// Delete 删除当前用户的自定义模板；内置模板或他人模板不可删除。
func (s *TemplateService) Delete(userID, id uint) error {
	tpl, err := s.repo.Get(id)
	if err != nil {
		return ErrTemplateNotFound
	}
	if tpl.Builtin || tpl.UserID == nil || *tpl.UserID != userID {
		return ErrTemplateNotFound
	}
	return s.repo.Delete(id)
}

// SeedBuiltin 幂等写入内置模板（服务启动时调用）。
func (s *TemplateService) SeedBuiltin() error {
	return s.repo.EnsureBuiltin(BuiltinTemplates())
}

func strPtr(v string) *string { return &v }

// BuiltinTemplates 内置云端模板目录（预置一句话描述与画幅/时长建议）。
func BuiltinTemplates() []model.Template {
	return []model.Template{
		{
			Key: strPtr("food-beat"), Title: "爆款美食卡点模板",
			Description: "食材特写 + 出餐瞬间踩鼓点，暖色调，字幕突出菜名与价格",
			Prompt:      "把素材剪成美食探店卡点混剪：特写食材和出餐瞬间，节奏跟随鼓点，暖色调，字幕标注菜名和价格",
			Category:    "food", AspectRatio: "16:9", DurationSec: 15, CoverURL: "/samples/food.jpg", UsesCount: 124000, SortOrder: 1,
		},
		{
			Key: strPtr("cyber-city-night"), Title: "赛博都市夜景转场",
			Description: "霓虹夜景 + 快速转场，青橙对比色调，节奏感强",
			Prompt:      "把夜景素材剪成赛博都市风格：霓虹灯光和车流快速转场，青橙对比色调，节奏紧凑",
			Category:    "city", AspectRatio: "16:9", DurationSec: 20, CoverURL: "/samples/city.jpg", UsesCount: 89000, SortOrder: 2,
		},
		{
			Key: strPtr("tech-unboxing"), Title: "数码开箱高级感片头",
			Description: "产品细节环绕特写，胶片质感开场，字幕卡点出现",
			Prompt:      "把开箱素材剪成高级感数码片头：产品细节特写开场，胶片质感，关键卖点字幕卡点出现",
			Category:    "tech", AspectRatio: "16:9", DurationSec: 18, CoverURL: "/samples/camera.jpg", UsesCount: 52000, SortOrder: 3,
		},
		{
			Key: strPtr("travel-cinematic"), Title: "旅行 Vlog 电影感开场",
			Description: "航拍大全景 + 慢推近景，电影宽银幕感，配乐舒展",
			Prompt:      "把旅行素材剪成电影感 Vlog 开场：航拍大全景交给慢推近景，电影宽银幕质感，节奏舒展",
			Category:    "travel", AspectRatio: "16:9", DurationSec: 30, CoverURL: "/samples/snow.jpg", UsesCount: 43000, SortOrder: 4,
		},
		{
			Key: strPtr("knowledge-vertical"), Title: "口播知识分享竖屏",
			Description: "竖屏口播配关键词大字幕，重点句自动高亮",
			Prompt:      "把口播素材剪成竖屏知识分享：保留完整观点，去掉口头禅和停顿，关键词大字幕高亮",
			Category:    "knowledge", AspectRatio: "9:16", DurationSec: 45, CoverURL: "/samples/cafe.jpg", UsesCount: 37000, SortOrder: 5,
		},
		{
			Key: strPtr("pet-daily"), Title: "宠物日常碎片",
			Description: "方图构图快剪，可爱贴纸点缀，轻快节奏",
			Prompt:      "把宠物日常素材剪成轻松快剪：保留可爱瞬间，方图构图，加上轻快节奏和贴纸点缀",
			Category:    "life", AspectRatio: "1:1", DurationSec: 12, CoverURL: "/samples/cat.jpg", UsesCount: 29000, SortOrder: 6,
		},
	}
}
