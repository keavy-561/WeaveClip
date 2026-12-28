import { describe, it, expect } from 'vitest';
import { applyOperations, compactTrack, snapPosition, findClipAtPlayhead } from '@/utils/timelineOps';
import { createDefaultDSL } from '@/data/mockProject';

describe('timelineOps', () => {
  it('applies speed, trim, caption, music operations without mutating input', () => {
    const base = createDefaultDSL();
    const snapshot = JSON.stringify(base);
    const v1 = base.tracks.find((t) => t.id === 'v1-main')!;
    const target = v1.clips[0];

    const next = applyOperations(base, [
      { operation: 'change_speed', clipId: target.id, speed: 2 },
      { operation: 'add_caption', text: '片头标题', start: 0, end: 3 },
      { operation: 'change_music', assetId: 'bgm-2' },
    ]);

    expect(JSON.stringify(base)).toBe(snapshot);
    const nextV1 = next.tracks.find((t) => t.id === 'v1-main')!;
    expect(nextV1.clips[0].duration).toBeCloseTo(target.duration / 2, 2);
    expect(nextV1.clips[0].speed).toBe(2);
    const capTrack = next.tracks.find((t) => t.type === 'caption')!;
    expect(capTrack.clips.some((c) => c.text === '片头标题')).toBe(true);
    const a1 = next.tracks.find((t) => t.type === 'audio')!;
    expect(a1.clips[0].assetId).toBe('bgm-2');
  });

  it('splits a clip at playhead into two contiguous parts', () => {
    const base = createDefaultDSL();
    const v1 = base.tracks.find((t) => t.id === 'v1-main')!;
    const clip = v1.clips[2];
    const splitPoint = clip.start + clip.duration / 2;

    const next = applyOperations(base, [{ operation: 'split', clipId: clip.id, splitPoint }]);
    const nextV1 = next.tracks.find((t) => t.id === 'v1-main')!;
    const parts = nextV1.clips.filter((c) => c.sourceStart !== undefined && c.start >= clip.start && c.start <= splitPoint + 0.01);
    const atLeft = nextV1.clips.find((c) => c.id === clip.id)!;
    const right = nextV1.clips.find((c) => Math.abs(c.start - splitPoint) < 0.01)!;
    expect(atLeft.duration).toBeCloseTo(clip.duration / 2, 2);
    expect(right.duration).toBeCloseTo(clip.duration / 2, 2);
    expect(right.id).not.toBe(clip.id);
    expect(parts.length).toBeGreaterThanOrEqual(2);
  });

  it('deletes and compacts the main track without gaps', () => {
    const base = createDefaultDSL();
    const v1 = base.tracks.find((t) => t.id === 'v1-main')!;
    const delId = v1.clips[1].id;

    const next = applyOperations(base, [{ operation: 'delete', clipId: delId }]);
    const nextV1 = next.tracks.find((t) => t.id === 'v1-main')!;
    expect(nextV1.clips.find((c) => c.id === delId)).toBeUndefined();
    for (let i = 1; i < nextV1.clips.length; i++) {
      expect(nextV1.clips[i].start).toBeCloseTo(nextV1.clips[i - 1].start + nextV1.clips[i - 1].duration, 2);
    }
  });

  it('snaps candidate position to adjacent clip edges within threshold', () => {
    const clips = [
      { id: 'a', start: 0, duration: 4 },
      { id: 'b', start: 5, duration: 4 },
    ];
    // moving clip 'a' near 4.9 should snap its start to 5? start of 'a' near end of 'b' (9) etc.
    const snapped = snapPosition(4.8, 'a', clips, 0.5);
    expect(snapped).toBeCloseTo(5, 3);
    expect(snapPosition(1.5, 'a', clips, 0.3)).toBeCloseTo(1.5, 3);
  });

  it('findClipAtPlayhead prefers clip containing playhead', () => {
    const dsl = createDefaultDSL();
    const hit = findClipAtPlayhead(dsl, 9.0, 'clip-1');
    expect(hit?.id).not.toBe('clip-1');
    expect(hit?.start).toBeLessThanOrEqual(9);
  });

  it('compactTrack packs unsorted clips sequentially from zero', () => {
    const tr = { id: 'x', type: 'video' as const, clips: [{ id: 'c1', start: 10, duration: 2 }, { id: 'c2', start: 0, duration: 3 }] };
    compactTrack(tr);
    expect(tr.clips.map((c) => [c.id, c.start])).toEqual([['c2', 0], ['c1', 3]]);
  });
});
