package service

import (
	"errors"
	"strings"
	"testing"

	"github.com/weaveclip/server/internal/repository"
)

func TestTemplateService_SeedBuiltinIdempotentAndList(t *testing.T) {
	repository.ResetMockTemplateStore()
	repo := repository.NewMockTemplateRepo()
	svc := NewTemplateService(repo)

	if err := svc.SeedBuiltin(); err != nil {
		t.Fatalf("seed: %v", err)
	}
	builtinCount := len(BuiltinTemplates())
	if builtinCount < 3 {
		t.Fatalf("expected at least 3 builtin templates, got %d", builtinCount)
	}
	// 第二次 seed 不产生重复行
	if err := svc.SeedBuiltin(); err != nil {
		t.Fatalf("re-seed: %v", err)
	}
	list, err := svc.List(1001)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != builtinCount {
		t.Fatalf("expected %d builtin templates, got %d", builtinCount, len(list))
	}
	for _, tpl := range list {
		if !tpl.Builtin || tpl.Key == nil || tpl.Prompt == "" || tpl.AspectRatio == "" {
			t.Fatalf("invalid builtin template: %+v", tpl)
		}
	}

	// 用户自建模板只在本人列表出现，排在内置模板之后
	created, err := svc.Create(1001, CreateTemplateInput{Title: "我的片头", Prompt: "做一个赛博片头"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if created.Builtin || created.UserID == nil || *created.UserID != 1001 {
		t.Fatalf("unexpected created template: %+v", created)
	}
	if created.AspectRatio != "16:9" || created.DurationSec != 15 || created.Category != "custom" {
		t.Fatalf("defaults not applied: %+v", created)
	}
	mine, _ := svc.List(1001)
	if len(mine) != builtinCount+1 {
		t.Fatalf("expected %d templates for owner, got %d", builtinCount+1, len(mine))
	}
	if !mine[len(mine)-1].Builtin && mine[len(mine)-1].ID != created.ID {
		t.Fatalf("custom template should be last, got %+v", mine[len(mine)-1])
	}
	others, _ := svc.List(2002)
	if len(others) != builtinCount {
		t.Fatalf("custom template leaked to another user: %d", len(others))
	}
}

func TestTemplateService_CreateValidation(t *testing.T) {
	repository.ResetMockTemplateStore()
	svc := NewTemplateService(repository.NewMockTemplateRepo())

	cases := []struct {
		name    string
		in      CreateTemplateInput
		wantErr string
	}{
		{"empty title", CreateTemplateInput{Prompt: "x"}, "title"},
		{"empty prompt", CreateTemplateInput{Title: "x"}, "prompt"},
		{"long title", CreateTemplateInput{Title: strings.Repeat("长", 121), Prompt: "x"}, "title"},
		{"long prompt", CreateTemplateInput{Title: "x", Prompt: strings.Repeat("p", 2001)}, "prompt"},
		{"long desc", CreateTemplateInput{Title: "x", Prompt: "p", Description: strings.Repeat("d", 501)}, "description"},
		{"long category", CreateTemplateInput{Title: "x", Prompt: "p", Category: strings.Repeat("c", 33)}, "category"},
		{"bad ratio", CreateTemplateInput{Title: "x", Prompt: "p", AspectRatio: "4:3"}, "aspectRatio"},
		{"bad duration low", CreateTemplateInput{Title: "x", Prompt: "p", DurationSec: 1}, "durationSec"},
		{"bad duration high", CreateTemplateInput{Title: "x", Prompt: "p", DurationSec: 601}, "durationSec"},
		{"bad cover scheme", CreateTemplateInput{Title: "x", Prompt: "p", CoverURL: "javascript:alert(1)"}, "coverUrl"},
		{"long cover", CreateTemplateInput{Title: "x", Prompt: "p", CoverURL: "/" + strings.Repeat("a", 512)}, "coverUrl"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.Create(1, tc.in)
			if err == nil || !errors.Is(err, ErrTemplateInvalid) {
				t.Fatalf("expected ErrTemplateInvalid, got %v", err)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("expected error mention %q, got %q", tc.wantErr, err.Error())
			}
		})
	}

	// 合法边界值可通过
	if _, err := svc.Create(1, CreateTemplateInput{
		Title: "  竖屏口播  ", Prompt: "  保留观点  ", AspectRatio: "9:16", DurationSec: 600, CoverURL: "https://cdn.example.com/a.jpg", Category: "talk",
	}); err != nil {
		t.Fatalf("valid input rejected: %v", err)
	}
}

func TestTemplateService_DeleteOwnershipAndBuiltinProtection(t *testing.T) {
	repository.ResetMockTemplateStore()
	svc := NewTemplateService(repository.NewMockTemplateRepo())
	if err := svc.SeedBuiltin(); err != nil {
		t.Fatal(err)
	}
	builtin := BuiltinTemplates()[0]
	list, _ := svc.List(1)
	var builtinID uint
	for _, tpl := range list {
		if tpl.Key != nil && *tpl.Key == *builtin.Key {
			builtinID = tpl.ID
		}
	}
	if builtinID == 0 {
		t.Fatal("builtin template not found")
	}
	// 内置模板不可删
	if err := svc.Delete(1, builtinID); !errors.Is(err, ErrTemplateNotFound) {
		t.Fatalf("builtin delete should be rejected, got %v", err)
	}
	// 他人模板不可删
	created, err := svc.Create(1, CreateTemplateInput{Title: "t", Prompt: "p"})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Delete(2, created.ID); !errors.Is(err, ErrTemplateNotFound) {
		t.Fatalf("foreign delete should be rejected, got %v", err)
	}
	// 本人模板可删
	if err := svc.Delete(1, created.ID); err != nil {
		t.Fatalf("own delete failed: %v", err)
	}
	if err := svc.Delete(1, created.ID); !errors.Is(err, ErrTemplateNotFound) {
		t.Fatalf("double delete should be not found, got %v", err)
	}
	if err := svc.Delete(1, 999999); !errors.Is(err, ErrTemplateNotFound) {
		t.Fatalf("missing delete should be not found, got %v", err)
	}
}
