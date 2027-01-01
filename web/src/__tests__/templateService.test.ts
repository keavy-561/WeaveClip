import { describe, expect, it } from 'vitest';
import { FALLBACK_TEMPLATES, formatUsesCount, mapTemplateDTO } from '@/services/templateService';

describe('templateService mapping helpers', () => {
  it('maps backend DTO to UI template with fallbacks', () => {
    const tpl = mapTemplateDTO({ id: 7, title: '  我的片头 ', prompt: ' 片头 prompt ', coverUrl: '', usesCount: 12.9 });
    expect(tpl.id).toBe('7');
    expect(tpl.title).toBe('我的片头');
    expect(tpl.prompt).toBe('片头 prompt');
    expect(tpl.coverUrl).toBe('/samples/food.jpg');
    expect(tpl.usesCount).toBe(12);
    expect(tpl.builtin).toBe(false);
  });

  it('falls back to title when prompt is missing and never returns empty title', () => {
    const tpl = mapTemplateDTO({ id: 1, title: '美食卡点', prompt: '' });
    expect(tpl.prompt).toBe('美食卡点');
    expect(mapTemplateDTO({ id: 2, title: '', prompt: '' }).title).toBe('未命名模板');
  });

  it('formats usage counts in w units', () => {
    expect(formatUsesCount(124000)).toBe('12.4w');
    expect(formatUsesCount(10000)).toBe('1w');
    expect(formatUsesCount(520)).toBe('520');
    expect(formatUsesCount(-5)).toBe('0');
    expect(formatUsesCount(Number.NaN)).toBe('0');
  });

  it('fallback catalog has covers, prompts and usage counts', () => {
    expect(FALLBACK_TEMPLATES.length).toBe(3);
    for (const tp of FALLBACK_TEMPLATES) {
      expect(tp.coverUrl.startsWith('/samples/')).toBe(true);
      expect(tp.prompt.length).toBeGreaterThan(5);
      expect(tp.usesCount).toBeGreaterThan(0);
    }
  });
});
