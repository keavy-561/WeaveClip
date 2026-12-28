import { describe, it, expect } from 'vitest';
import { buildMockChatPlan } from '@/utils/aiMockPlan';
import { createDefaultDSL } from '@/data/mockProject';

describe('aiMockPlan', () => {
  const dsl = createDefaultDSL();

  it('parses Chinese silence removal prompt into trim operations', () => {
    const res = buildMockChatPlan('帮我去掉开头停顿', dsl, 'clip-3', 'zh');
    expect(res.proposal).not.toBeNull();
    expect(res.proposal!.operations.every((o) => o.operation === 'trim')).toBe(true);
    expect(res.proposal!.savedLabel).toMatch(/^-/);
  });

  it('parses English speed prompt with explicit 1.15x multiplier', () => {
    const res = buildMockChatPlan('Speed up intro 1.15x please', dsl, null, 'en');
    expect(res.proposal).not.toBeNull();
    const speedOps = res.proposal!.operations.filter((o) => o.operation === 'change_speed');
    expect(speedOps.length).toBeGreaterThan(0);
    expect(speedOps[0].operation === 'change_speed' && speedOps[0].speed).toBe(1.15);
  });

  it('parses quoted title caption text', () => {
    const res = buildMockChatPlan('片头加字幕「夏末旅行」', dsl, null, 'zh');
    const cap = res.proposal!.operations.find((o) => o.operation === 'add_caption');
    expect(cap && cap.operation === 'add_caption' && cap.text).toBe('夏末旅行');
  });

  it('greets without proposing edits', () => {
    const res = buildMockChatPlan('你好', dsl, null, 'zh');
    expect(res.proposal).toBeNull();
    expect(res.reply.length).toBeGreaterThan(10);
  });
});
