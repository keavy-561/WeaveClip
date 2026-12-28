import type { Clip, EditingOperation, Track, VideoDSL } from '@/types/timeline';

const clone = <T,>(v: T): T => JSON.parse(JSON.stringify(v)) as T;

export const recalcDuration = (dsl: VideoDSL): void => {
  const maxEnd = dsl.tracks.reduce(
    (m, tr) => tr.clips.reduce((cm, c) => Math.max(cm, c.start + c.duration), m),
    0
  );
  dsl.duration = Number(Math.max(1, maxEnd).toFixed(3));
};

/** 压实轨道空隙（默认只针对主视频轨） */
export const compactTrack = (track: Track): void => {
  const sorted = [...track.clips].sort((a, b) => a.start - b.start);
  let cursor = 0;
  for (const clip of sorted) {
    clip.start = Number(cursor.toFixed(3));
    cursor += clip.duration;
  }
  track.clips = sorted;
};

const findClip = (tracks: Track[], clipId: string): { track: Track; index: number; clip: Clip } | null => {
  for (const track of tracks) {
    const index = track.clips.findIndex((c) => c.id === clipId);
    if (index !== -1) return { track, index, clip: track.clips[index] };
  }
  return null;
};

let seqCounter = 0;
export const nextId = (prefix: string): string => {
  seqCounter += 1;
  return `${prefix}-${Date.now().toString(36)}-${seqCounter}`;
};

/** 执行原生 EditingOperation（与后端 EditingOperation 契约保持一致） */
export function applyOperations(dsl: VideoDSL, operations: EditingOperation[]): VideoDSL {
  const out = clone(dsl);
  for (const op of operations) {
    switch (op.operation) {
      case 'trim': {
        const found = findClip(out.tracks, op.clipId);
        if (found && op.end > op.start) {
          const maxDur = found.clip.sourceDuration ?? op.end - op.start;
          const newDur = Math.min(maxDur, Math.max(0.3, op.end - op.start));
          if (op.sourceStart !== undefined) {
            found.clip.sourceStart = Number(Math.max(0, op.sourceStart).toFixed(3));
          } else {
            const delta = found.clip.duration - newDur;
            found.clip.sourceStart = (found.clip.sourceStart ?? 0) + delta * (found.clip.speed || 1);
          }
          found.clip.duration = Number(newDur.toFixed(3));
        }
        break;
      }
      case 'delete': {
        const found = findClip(out.tracks, op.clipId);
        if (found) {
          found.track.clips.splice(found.index, 1);
          if (found.track.id === 'v1-main') compactTrack(found.track);
        }
        break;
      }
      case 'replace': {
        const found = findClip(out.tracks, op.clipId);
        if (found) found.clip.assetId = op.assetId;
        break;
      }
      case 'reorder': {
        const v1 = out.tracks.find((t) => t.id === 'v1-main') || out.tracks.find((t) => t.type === 'video');
        if (v1) {
          const ordered = op.clipIds
            .map((id) => v1.clips.find((c) => c.id === id))
            .filter((c): c is Clip => Boolean(c));
          if (ordered.length === v1.clips.length) {
            v1.clips = ordered;
            compactTrack(v1);
          }
        }
        break;
      }
      case 'split': {
        const found = findClip(out.tracks, op.clipId);
        if (found) {
          const local = op.splitPoint - found.clip.start;
          if (local > 0.05 && local < found.clip.duration - 0.05) {
            const right: Clip = {
              ...clone(found.clip),
              id: nextId('clip'),
              start: Number(op.splitPoint.toFixed(3)),
              duration: Number((found.clip.duration - local).toFixed(3)),
              sourceStart: Number(((found.clip.sourceStart ?? 0) + local * (found.clip.speed || 1)).toFixed(3)),
            };
            found.clip.duration = Number(local.toFixed(3));
            found.track.clips.splice(found.index + 1, 0, right);
          }
        }
        break;
      }
      case 'add_clip': {
        const track = out.tracks.find((t) => t.id === op.trackId) || out.tracks.find((t) => t.type === 'video');
        if (track) {
          track.clips.push({
            id: nextId('clip'),
            assetId: op.assetId,
            start: op.start,
            duration: Math.max(0.5, op.duration),
            sourceStart: 0,
            speed: 1,
            volume: 1,
          });
          track.clips.sort((a, b) => a.start - b.start);
        }
        break;
      }
      case 'add_caption': {
        const track = out.tracks.find((t) => t.type === 'caption');
        if (track) {
          track.clips.push({
            id: nextId('cap'),
            text: op.text,
            start: Math.max(0, op.start),
            duration: Math.max(0.5, op.end - op.start),
            style: op.style,
          });
          track.clips.sort((a, b) => a.start - b.start);
        }
        break;
      }
      case 'change_music': {
        const track = out.tracks.find((t) => t.type === 'audio');
        if (track && track.clips.length > 0) track.clips[0].assetId = op.assetId;
        break;
      }
      case 'change_speed': {
        const found = findClip(out.tracks, op.clipId);
        if (found && op.speed > 0) {
          const factor = (found.clip.speed || 1) / op.speed;
          found.clip.duration = Number(Math.max(0.3, found.clip.duration * factor).toFixed(3));
          found.clip.speed = op.speed;
        }
        break;
      }
      case 'change_volume': {
        const found = findClip(out.tracks, op.clipId);
        if (found) found.clip.volume = Math.max(0, op.volume);
        break;
      }
      case 'adjust_color': {
        const found = findClip(out.tracks, op.clipId);
        if (found) {
          if (op.brightness !== undefined) found.clip.brightness = op.brightness;
          if (op.contrast !== undefined) found.clip.contrast = op.contrast;
        }
        break;
      }
      case 'set_transition': {
        const found = findClip(out.tracks, op.clipId);
        if (found) found.clip.transition = op.transition;
        break;
      }
      case 'batch': {
        const inner = applyOperations(out, op.operations);
        out.tracks = inner.tracks;
        break;
      }
    }
  }
  recalcDuration(out);
  return out;
}

/**
 * 回退一份已应用的修改单，但尽量保留其之后发生的其它剪辑。
 * 若 proposal 之后没有任何编辑，调用方应直接走标准撤销栈；
 * 这里用于“修改单之后又手动改过别的片段”时，只撤销该修改单影响的对象。
 */
export function revertOperations(currentDsl: VideoDSL, beforeDsl: VideoDSL, operations: EditingOperation[], afterDsl?: VideoDSL): VideoDSL {
  const out = clone(currentDsl);

  const restoreClipById = (clipId: string) => {
    const before = findClip(beforeDsl.tracks, clipId);
    const now = findClip(out.tracks, clipId);
    if (before && now) {
      const idx = now.track.clips.findIndex((c) => c.id === clipId);
      if (!afterDsl) {
        now.track.clips[idx] = clone(before.clip);
      } else {
        // 三路合并：仅回滚“由修改单改动、且用户在应用后未再手动改过”的字段，保留后续同片段编辑
        const afterFound = findClip(afterDsl.tracks, clipId);
        const afterClip = afterFound?.clip;
        const merged = clone(now.clip) as unknown as Record<string, unknown>;
        const bMap = before.clip as unknown as Record<string, unknown>;
        const aMap = (afterClip ?? {}) as unknown as Record<string, unknown>;
        // 合并 before 与 after 的全部键：原片段未设置而修改单新增的字段（transition/brightness/params 等）也能正确回滚
        const allKeys = new Set([...Object.keys(bMap), ...Object.keys(aMap)]);
        for (const key of allKeys) {
          if (key === 'id') continue;
          const bVal = bMap[key];
          const aVal = aMap[key];
          if (JSON.stringify(bVal) === JSON.stringify(aVal)) continue; // 修改单未改该字段
          if (afterClip && JSON.stringify(merged[key]) === JSON.stringify(aVal)) {
            if (key in bMap) merged[key] = clone(bVal); else delete merged[key];
          }
        }
        now.track.clips[idx] = merged as unknown as Clip;
      }
    } else if (before && !now) {
      const targetTrack = out.tracks.find((t) => t.id === before.track.id) || out.tracks.find((t) => t.type === before.track.type);
      targetTrack?.clips.push(clone(before.clip));
    }
  };

  const removeAddedClips = (predicate: (c: Clip) => boolean, trackId?: string) => {
    const beforeIds = new Set(beforeDsl.tracks.flatMap((t) => t.clips.map((c) => c.id)));
    for (const tr of out.tracks) {
      if (trackId && tr.id !== trackId) continue;
      tr.clips = tr.clips.filter((c) => beforeIds.has(c.id) || !predicate(c));
    }
  };

  for (const op of [...operations].reverse()) {
    switch (op.operation) {
      case 'trim':
      case 'replace':
      case 'change_speed':
      case 'change_volume':
      case 'adjust_color':
      case 'set_transition':
        restoreClipById(op.clipId);
        break;
      case 'delete':
      case 'split':
        // split 产生的右侧新片段不在 beforeDsl 中：删掉非 before 片段并还原原片段
        if (op.operation === 'split') {
          const beforeTrack = beforeDsl.tracks.find((t) => t.clips.some((c) => c.id === op.clipId));
          removeAddedClips(() => true, beforeTrack?.id);
        }
        restoreClipById(op.clipId);
        break;
      case 'reorder': {
        for (const beforeTrack of beforeDsl.tracks) {
          const nowTrack = out.tracks.find((t) => t.id === beforeTrack.id);
          if (!nowTrack) continue;
          const beforeOrder = new Map(beforeTrack.clips.map((c, i) => [c.id, i]));
          nowTrack.clips.sort((a, b) => (beforeOrder.get(a.id) ?? Number.MAX_SAFE_INTEGER) - (beforeOrder.get(b.id) ?? Number.MAX_SAFE_INTEGER));
        }
        break;
      }
      case 'add_clip':
        removeAddedClips((c) => c.assetId === op.assetId && Math.abs(c.start - op.start) < 0.5);
        break;
      case 'add_caption':
        removeAddedClips((c) => c.text === op.text);
        break;
      case 'change_music': {
        const beforeAudio = beforeDsl.tracks.find((t) => t.type === 'audio');
        const nowAudio = out.tracks.find((t) => t.type === 'audio');
        if (beforeAudio && nowAudio && beforeAudio.clips[0]) {
          nowAudio.clips[0] = clone(beforeAudio.clips[0]);
        }
        break;
      }
      case 'batch':
        out.tracks = revertOperations({ ...out, tracks: out.tracks }, { ...beforeDsl, tracks: beforeDsl.tracks }, op.operations, afterDsl).tracks;
        break;
    }
  }

  // 主轨因删除被压实过时，恢复其片段顺序与紧凑排布
  for (const beforeTrack of beforeDsl.tracks) {
    const nowTrack = out.tracks.find((t) => t.id === beforeTrack.id);
    if (!nowTrack || beforeTrack.id !== 'v1-main') continue;
    const hadDelete = operations.some((o) => o.operation === 'delete');
    if (hadDelete) compactTrack(nowTrack);
  }
  recalcDuration(out);
  return out;
}

/** 磁吸：在阈值（秒）内吸附相邻片段边界 */
export function snapPosition(
  candidateStart: number,
  movingClipId: string,
  trackClips: Clip[],
  thresholdSec: number
): number {
  const moving = trackClips.find((c) => c.id === movingClipId);
  const dur = moving?.duration ?? 0;
  const edges: number[] = [0];
  for (const c of trackClips) {
    if (c.id === movingClipId) continue;
    edges.push(c.start, c.start + c.duration);
  }
  const candidates = [candidateStart, candidateStart + dur];
  let best: number | null = null;
  let bestDist = thresholdSec;
  for (const edge of edges) {
    for (const c of candidates) {
      const dist = Math.abs(edge - c);
      if (dist <= bestDist) {
        bestDist = dist;
        best = edge;
      }
    }
  }
  if (best === null) return Math.max(0, candidateStart);
  // best 对应的是 candidateStart 还是 candidateStart + dur
  const leftDist = Math.abs(best - candidateStart);
  const rightDist = Math.abs(best - (candidateStart + dur));
  return Math.max(0, leftDist <= rightDist ? best : best - dur);
}

/** 在全局时间轴位置分割选中片段（若播放头不在选中片段内则找主轨片段） */
export function findClipAtPlayhead(dsl: VideoDSL, playhead: number, preferredId?: string | null): Clip | undefined {
  const v1 = dsl.tracks.find((t) => t.id === 'v1-main') || dsl.tracks.find((t) => t.type === 'video');
  const selected = preferredId ? findClip(dsl.tracks, preferredId)?.clip : undefined;
  if (selected && playhead > selected.start + 0.05 && playhead < selected.start + selected.duration - 0.05) {
    return selected;
  }
  return v1?.clips.find((c) => playhead > c.start + 0.05 && playhead < c.start + c.duration - 0.05);
}
