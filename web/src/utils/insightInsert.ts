import type { Asset } from '@/types/asset';
import type { Clip, VideoDSL } from '@/types/timeline';

let seq = 0;
const uid = (prefix: string) => `${prefix}-insight-${Date.now().toString(36)}-${(seq++).toString(36)}`;

/**
 * 把项目素材的 ASR 转写分段映射到当前时间线片段（考虑 sourceStart/trimIn 与 speed）。
 * 只映射当前在轨道上的片段源区间内的语音（含主轨视频与音频轨旁白片段），跳过空白间隙。
 */
export function mapTranscriptsToTimeline(dsl: VideoDSL, assets: Asset[]): Array<{ start: number; end: number; text: string }> {
  const byId = new Map(assets.map((a) => [String(a.id), a]));
  const out: Array<{ start: number; end: number; text: string }> = [];
  for (const track of dsl.tracks) {
    if (track.type !== 'video' && track.type !== 'audio') continue;
    for (const clip of track.clips) {
      if (!clip.assetId) continue;
      const asset = byId.get(String(clip.assetId));
      const segs = asset?.analysis?.transcript?.segments || [];
      if (!segs.length) continue;
      const speed = clip.speed && clip.speed > 0 ? clip.speed : 1;
      const srcStart = clip.sourceStart ?? 0;
      const srcEnd = srcStart + clip.duration * speed;
      for (const seg of segs) {
        const ovStart = Math.max(srcStart, Number(seg.start) || 0);
        const ovEnd = Math.min(srcEnd, Number(seg.end) || 0);
        if (ovEnd - ovStart < 0.05) continue;
        const text = String(seg.text || '').trim();
        if (!text) continue;
        const tlStart = clip.start + (ovStart - srcStart) / speed;
        const tlEnd = clip.start + (ovEnd - srcStart) / speed;
        out.push({
          start: Number(tlStart.toFixed(3)),
          end: Number(Math.min(dsl.duration || tlEnd + 1, Math.max(tlStart + 0.35, tlEnd)).toFixed(3)),
          text,
        });
      }
    }
  }
  out.sort((a, b) => a.start - b.start);
  return out;
}

/** 在视频轨末尾插入指定源入点的高光片段（避免与同轨现有片段重叠），更新 timeline duration */
export function insertHighlightSegment(
  dsl: VideoDSL,
  opts: { assetId: string; sourceStart: number; duration: number; maxSourceDuration?: number }
): { dsl: VideoDSL; added: boolean } {
  const track = dsl.tracks.find((t) => t.id === 'v1-main') || dsl.tracks.find((t) => t.type === 'video');
  if (!track) return { dsl, added: false };
  const maxDur = opts.maxSourceDuration && opts.maxSourceDuration > 0 ? opts.maxSourceDuration : undefined;
  const minDur = maxDur !== undefined ? Math.min(0.5, maxDur) : 0.5;
  let sourceStart = Math.max(0, opts.sourceStart);
  let duration = Math.max(minDur, opts.duration);
  if (maxDur !== undefined) {
    duration = Math.min(duration, maxDur);
    sourceStart = Math.min(sourceStart, Math.max(0, maxDur - duration));
  }
  sourceStart = Number(sourceStart.toFixed(3));
  duration = Number(duration.toFixed(3));
  const start = track.clips.length
    ? Number(Math.max(...track.clips.map((c) => c.start + c.duration)).toFixed(3))
    : 0;
  const clip: Clip = {
    id: uid('clip'),
    assetId: String(opts.assetId),
    start,
    duration,
    sourceStart,
    speed: 1,
    volume: 1,
  };
  const tracks = dsl.tracks.map((t) =>
    t.id === track.id ? { ...t, clips: [...t.clips, clip].sort((a, b) => a.start - b.start) } : t
  );
  return { dsl: { ...dsl, tracks, duration: Number(Math.max(dsl.duration, start + duration).toFixed(3)) }, added: true };
}

/** 批量把字幕片段写入 caption 轨：过滤与已有字幕重叠或过短的条目，保证后端同轨无重叠校验通过 */
export function insertTranscriptCaptionClips(
  dsl: VideoDSL,
  items: Array<{ start: number; end: number; text: string }>
): { dsl: VideoDSL; addedCount: number } {
  let captionTrack = dsl.tracks.find((t) => t.type === 'caption');
  const tracks = dsl.tracks.map((t) => ({ ...t, clips: [...t.clips] }));
  if (!captionTrack) {
    captionTrack = { id: 't1-caption', type: 'caption', clips: [] };
    tracks.unshift(captionTrack);
  }
  const existing = [...captionTrack.clips].sort((a, b) => a.start - b.start);
  const accepted: Clip[] = [];
  const sorted = [...items].sort((a, b) => a.start - b.start);
  for (const item of sorted) {
    const st = Math.max(0, Number(item.start));
    const en = Number(item.end);
    const text = item.text.trim();
    if (!text || en - st < 0.2) continue;
    // 跳过与已有字幕重叠的段（以已有片段优先，避免覆盖手动排好的字幕）
    const overlapsExisting = existing.some((c) => st < c.start + c.duration - 0.001 && en > c.start + 0.001);
    if (overlapsExisting) continue;
    const overlapsAccepted = accepted.some((c) => st < c.start + c.duration - 0.001 && en > c.start + 0.001);
    if (overlapsAccepted) continue;
    if (en - st < 0.2) continue;
    const clip: Clip = {
      id: uid('cap'),
      text,
      start: Number(st.toFixed(3)),
      duration: Number((en - st).toFixed(3)),
      style: { font: 'Noto Sans CJK SC', size: 48, color: '#FFFFFF', position: 'bottom', animation: 'fadeIn' },
    };
    accepted.push(clip);
    if (dsl.duration && clip.start + clip.duration > dsl.duration) {
      dsl = { ...dsl, duration: Number((clip.start + clip.duration).toFixed(3)) };
    }
  }
  const finalTracks = tracks.map((t) =>
    t.id === captionTrack!.id
      ? { ...t, clips: [...t.clips, ...accepted].sort((a, b) => a.start - b.start) }
      : t
  );
  return { dsl: { ...dsl, tracks: finalTracks }, addedCount: accepted.length };
}
