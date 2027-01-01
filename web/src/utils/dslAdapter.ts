import type { VideoDSL, Track, Clip, CaptionStyle } from '@/types/timeline';

/** 后端 Video DSL（§10：clip 用 start/end）与前端时间轴（clip 用 duration）互转 */

const CAPTION_POSITIONS = new Set(['top', 'center', 'bottom']);
const CAPTION_ANIMS = new Set(['none', 'fadeIn', 'typewriter', 'pop']);

const normalizeCaptionStyle = (raw: Record<string, unknown>): CaptionStyle => ({
  font: typeof raw.font === 'string' && raw.font ? raw.font : 'Noto Sans CJK SC',
  size: typeof raw.size === 'number' && raw.size > 0 ? raw.size : typeof raw.fontSize === 'number' ? Number(raw.fontSize) : 24,
  color: typeof raw.color === 'string' && raw.color ? raw.color : '#FFFFFF',
  position: CAPTION_POSITIONS.has(String(raw.position)) ? (raw.position as CaptionStyle['position']) : 'bottom',
  animation: CAPTION_ANIMS.has(String(raw.animation)) ? (raw.animation as CaptionStyle['animation']) : 'none',
});

type BackendDSL = {
  version?: string;
  fps?: number;
  duration?: number;
  canvas?: { width?: number; height?: number };
  width?: number;
  height?: number;
  tracks?: Array<{
    id?: string;
    type?: string;
    name?: string;
    clips?: Array<Record<string, unknown>>;
  }>;
};

/** 后端 DSL → 前端 VideoDSL（加载） */
export const backendToFront = (dsl: BackendDSL): VideoDSL => ({
  version: dsl.version ?? '1.0',
  fps: dsl.fps ?? 30,
  duration: dsl.duration ?? 0,
  width: dsl.canvas?.width ?? dsl.width ?? 1080,
  height: dsl.canvas?.height ?? dsl.height ?? 1920,
  tracks: (dsl.tracks ?? []).map((t): Track => ({
    id: t.id ?? `t_${Math.random().toString(36).slice(2, 8)}`,
    // 后端字幕轨为 text，前端叫 caption
    type: (t.type === 'text' ? 'caption' : t.type === 'video' || t.type === 'audio' ? t.type : 'effect') as Track['type'],
    clips: (t.clips ?? []).map((c): Clip => {
      const start = Number(c.start ?? 0);
      const end = Number(c.end ?? start);
      return {
        id: String(c.id ?? ''),
        assetId: c.assetId != null ? String(c.assetId) : undefined,
        start,
        duration: Number(c.duration ?? Math.max(end - start, 0)),
        sourceStart: c.trimIn != null ? Number(c.trimIn) : undefined,
        sourceDuration: c.trimOut != null ? Number(Number(c.trimOut) - Number(c.trimIn ?? 0)) : undefined,
        speed: c.speed != null ? Number(c.speed) : undefined,
        volume: c.volume != null ? Number(c.volume) : undefined,
        text: c.text != null ? String(c.text) : undefined,
        transition: c.transition != null ? String(c.transition) : undefined,
        brightness: c.brightness != null ? Number(c.brightness) : undefined,
        contrast: c.contrast != null ? Number(c.contrast) : undefined,
        effectType: c.effectType != null && String(c.effectType) !== '' ? String(c.effectType) : undefined,
        params: c.params && typeof c.params === 'object' && !Array.isArray(c.params)
          ? ({ ...(c.params as Record<string, unknown>) }) : undefined,
        style: c.style && typeof c.style === 'object' && !Array.isArray(c.style)
          ? normalizeCaptionStyle(c.style as Record<string, unknown>) : undefined,
      };
    }),
  })),
});

const CANONICAL_ORDER = ['t1-caption', 'v2-pip', 'v1-main', 'a1-music'] as const;

/** 将后端任意轨道 ID 收敛到编辑器四轨规范 ID（确保 TimelinePanel 固定 lane 可命中），保持片段不变 */
export const normalizeEditorLanes = (dsl: VideoDSL, targetDuration?: number): VideoDSL => {
  const usedIds = new Set<string>();
  let mappedMain = false;
  let mappedPip = false;
  let mappedCap = false;
  let mappedAudio = false;

  const takeId = (want: string): string => {
    if (!usedIds.has(want)) { usedIds.add(want); return want; }
    let i = 2;
    while (usedIds.has(`${want}-${i}`)) i++;
    const id = `${want}-${i}`;
    usedIds.add(id);
    return id;
  };

  const tracks = dsl.tracks.map((t) => {
    if (t.type === 'caption' || t.type === ('text' as Track['type'])) {
      const id = mappedCap ? takeId('t1-extra') : (mappedCap = true, takeId('t1-caption'));
      return { ...t, id, type: 'caption' as const };
    }
    if (t.type === 'audio') {
      const id = mappedAudio ? takeId('a-extra') : (mappedAudio = true, takeId('a1-music'));
      return { ...t, id, type: 'audio' as const };
    }
    // video / effect 轨道
    const isPip = t.id === 'v2-pip' || t.id === 'v2' || /pip/i.test(t.id);
    if (isPip && !mappedPip) {
      mappedPip = true;
      return { ...t, id: takeId('v2-pip'), type: 'video' as const };
    }
    if (!mappedMain && !isPip) {
      mappedMain = true;
      return { ...t, id: takeId('v1-main'), type: 'video' as const };
    }
    if (!mappedPip) {
      mappedPip = true;
      return { ...t, id: takeId('v2-pip'), type: 'video' as const };
    }
    return { ...t, id: takeId(t.id || 'v-extra'), type: 'video' as const };
  });

  for (const id of CANONICAL_ORDER) {
    if (usedIds.has(id)) continue;
    const type: Track['type'] = id === 't1-caption' ? 'caption' : id === 'a1-music' ? 'audio' : 'video';
    tracks.push({ id, type, clips: [] });
    usedIds.add(id);
  }

  const maxEnd = tracks.reduce((m, tr) => tr.clips.reduce((cm, c) => Math.max(cm, c.start + Math.max(0.1, c.duration)), m), 0);
  return { ...dsl, duration: Number(Math.max(1, targetDuration ?? 0, maxEnd).toFixed(3)), tracks };
};

export const createEmptyEditorDSL = (duration = 30, aspectRatio: '16:9' | '9:16' | '1:1' = '16:9'): VideoDSL => {
  const size = aspectRatio === '16:9' ? { width: 1920, height: 1080 } : aspectRatio === '9:16' ? { width: 1080, height: 1920 } : { width: 1080, height: 1080 };
  return {
    version: '1.0',
    fps: 30,
    duration: Math.max(1, duration),
    ...size,
    tracks: [
      { id: 't1-caption', type: 'caption', clips: [] },
      { id: 'v2-pip', type: 'video', clips: [] },
      { id: 'v1-main', type: 'video', clips: [] },
      { id: 'a1-music', type: 'audio', clips: [] },
    ],
  };
};

/** 前端 VideoDSL → 后端 DSL（保存） */
export const frontToBackend = (dsl: VideoDSL): Record<string, unknown> => {
  // 后端仅接受 video / text / audio 三种轨道类型，且 clip end <= duration
  const validTracks = (dsl.tracks ?? []).filter((t) => t.type !== 'effect');
  const maxEnd = validTracks.reduce(
    (m, tr) => tr.clips.reduce((cm, c) => Math.max(cm, c.start + Math.max(0.1, c.duration || 0)), m),
    0
  );
  const totalDuration = Number(Math.max(1, dsl.duration || 0, maxEnd).toFixed(3));
  return {
    version: dsl.version || '1.0',
    fps: dsl.fps || 30,
    duration: totalDuration,
    canvas: { width: dsl.width || 1920, height: dsl.height || 1080 },
    tracks: validTracks.map((t) => {
      const bType = t.type === 'caption' ? 'text' : t.type === 'audio' ? 'audio' : 'video';
      return {
        id: t.id,
        type: bType,
        clips: (t.clips ?? [])
          .filter((c) => c.duration > 0)
          .map((c) => {
            const start = Number(Math.max(0, c.start).toFixed(3));
            const dur = Number(Math.max(0.1, c.duration).toFixed(3));
            const speed = c.speed != null && Number(c.speed) > 0 ? Number(c.speed) : 1;
            const trimIn = Number((c.sourceStart ?? 0).toFixed(3));
            // 与编译器一致：源素材消耗时长 = 时间线播放时长 dur × speed，播放时长保持 dur
            const trimOut = Number((trimIn + dur * speed).toFixed(3));
            const clip: Record<string, unknown> = {
              id: c.id,
              type: bType,
              start,
              end: Number((start + dur).toFixed(3)),
              trimIn,
              trimOut,
              speed,
              volume: c.volume ?? 1,
            };
            if (c.assetId !== undefined && c.assetId !== '') clip.assetId = c.assetId;
            if (c.text !== undefined) clip.text = c.text;
            if (c.brightness !== undefined) clip.brightness = c.brightness;
            if (c.contrast !== undefined) clip.contrast = c.contrast;
            if (c.effectType !== undefined && c.effectType !== 'none') clip.effectType = c.effectType;
            if (c.transition !== undefined) clip.transition = c.transition;
            if (c.params && Object.keys(c.params).length > 0) clip.params = c.params;
            if (c.style) clip.style = c.style;
            return clip;
          }),
      };
    }),
  };
};
