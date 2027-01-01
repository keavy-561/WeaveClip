import { create } from 'zustand';
import { produce } from 'immer';
import type { Clip, EditingOperation, VideoDSL } from '@/types/timeline';
import type { Asset } from '@/types/asset';
import { createDefaultDSL, MOCK_ASSETS } from '@/data/mockProject';
import { applyOperations, findClipAtPlayhead, recalcDuration, revertOperations, snapPosition } from '@/utils/timelineOps';
import { insertHighlightSegment, insertTranscriptCaptionClips } from '@/utils/insightInsert';

const BRAND_COLOR_KEY = 'weave:brandColor';
const DEFAULT_BRAND_COLOR = '#2DD4BF';

function loadBrandColor(): string {
  try {
    const v = localStorage.getItem(BRAND_COLOR_KEY);
    return v && /^#[0-9a-fA-F]{6}$/.test(v) ? v : DEFAULT_BRAND_COLOR;
  } catch {
    return DEFAULT_BRAND_COLOR;
  }
}

function saveBrandColor(color: string): void {
  try {
    if (/^#[0-9a-fA-F]{6}$/.test(color)) localStorage.setItem(BRAND_COLOR_KEY, color);
  } catch {
    // 无 localStorage（SSR / 隐私模式）时仅本次会话生效
  }
}

export interface ProposalLine {
  label: string;
  delta?: string;
  tag?: string;
}

export interface ProposalCardData {
  proposalId: string;
  title: string;
  items: ProposalLine[];
  operations: EditingOperation[];
  confidence: number;
  savedLabel?: string;
}

export type ProposalStatus = 'pending' | 'applied' | 'dismissed';
export type LeftTool = 'media' | 'audio' | 'text' | 'sticker' | 'effects' | 'transition' | 'filter' | 'adjust' | 'ai';

interface EditorState {
  projectId: string;
  dsl: VideoDSL;
  assets: typeof MOCK_ASSETS;
  selectedClipId: string | null;
  playhead: number;
  playing: boolean;
  playbackRate: number;
  version: number;
  projectTitle: string;
  past: VideoDSL[];
  future: VideoDSL[];
  txSnapshot: VideoDSL | null;
  proposalPreviewId: string | null;
  proposals: Record<string, ProposalCardData>;
  proposalStatus: Record<string, ProposalStatus>;
  activeLeftTool: LeftTool;
  aspectRatio: '16:9' | '9:16' | '1:1';
  magnetEnabled: boolean;
  exportOpen: boolean;
  lastEditLabel: string;
  brandColor: string;

  setPlayhead: (sec: number) => void;
  setPlaying: (playing: boolean) => void;
  togglePlay: () => void;
  tick: (deltaSec: number) => void;
  setPlaybackRate: (rate: number) => void;
  selectClip: (clipId: string | null) => void;
  setActiveLeftTool: (tool: LeftTool) => void;
  setAspectRatio: (ratio: '16:9' | '9:16' | '1:1') => void;
  setMagnetEnabled: (enabled: boolean) => void;
  setExportOpen: (open: boolean) => void;
  setProjectTitle: (title: string) => void;
  setBrandColor: (color: string) => void;

  undo: () => void;
  redo: () => void;

  splitAtPlayhead: () => boolean;
  deleteSelectedClip: () => void;
  beginClipEdit: () => void;
  moveClipTransient: (clipId: string, start: number) => void;
  trimClipTransient: (clipId: string, newDuration: number, side: 'left' | 'right') => void;
  endClipEdit: (label: string) => void;
  updateSelectedClip: (patch: Partial<Clip>, label: string) => void;
  updateSelectedClipTransient: (patch: Partial<Clip>) => void;
  changeMusic: (assetId: string) => void;
  addLocalAssets: (assets: typeof MOCK_ASSETS) => void;
  hydrateProject: (payload: { projectId: string; title?: string; dsl: VideoDSL; assets?: Asset[]; aspectRatio?: '16:9' | '9:16' | '1:1' }) => void;
  updateAsset: (assetId: string, patch: Partial<Asset>) => void;
  addStickerOverlay: (assetId: string) => void;
  addAssetToTimeline: (assetId: string, trackId?: string) => void;
  addCaptionAtPlayhead: (text: string) => void;
  insertHighlightClip: (assetId: string, sourceStart: number, duration: number) => boolean;
  addTranscriptCaptions: (items: Array<{ start: number; end: number; text: string }>) => number;

  registerProposal: (proposal: ProposalCardData) => void;
  previewProposal: (proposalId: string) => void;
  applyProposal: (proposalId: string) => void;
  undoProposal: (proposalId: string) => void;
  discardProposal: (proposalId: string) => void;
  restoreProposal: (proposalId: string) => void;
  resetDemo: () => void;
}

const LIMIT = 60;

/** 检查器片段补丁：当修改 speed 而未显式指定 duration 时，按旧/新倍速比同步缩放时间轴时长 */
function applyClipPatch(clip: Clip, patch: Partial<Clip>): void {
  if (patch.speed !== undefined && patch.speed > 0 && patch.duration === undefined) {
    const factor = (clip.speed || 1) / patch.speed;
    clip.duration = Number(Math.max(0.3, clip.duration * factor).toFixed(3));
  }
  Object.assign(clip, patch);
}

export const useEditorStore = create<EditorState>((set, get) => {
  const pushSnapshot = (label: string) => {
    const s = get();
    set({
      past: [...s.past.slice(-(LIMIT - 1)), s.dsl],
      future: [],
      lastEditLabel: label,
      proposalPreviewId: null,
    });
  };

  return {
    projectId: 'demo-tokyo',
    dsl: createDefaultDSL(),
    assets: MOCK_ASSETS,
    selectedClipId: 'clip-3',
    playhead: 8.72,
    playing: false,
    playbackRate: 1,
    version: 1,
    projectTitle: '东京旅行 Vlog · 草稿 03',
    past: [],
    future: [],
    txSnapshot: null,
    proposalPreviewId: null,
    proposals: {},
    proposalStatus: {},
    activeLeftTool: 'media',
    aspectRatio: '16:9',
    magnetEnabled: true,
    exportOpen: false,
    lastEditLabel: '初始化',
    brandColor: loadBrandColor(),

    setPlayhead: (sec) =>
      set((s) => ({ playhead: Math.max(0, Math.min(s.dsl.duration, sec)) })),
    setPlaying: (playing) => set({ playing }),
    togglePlay: () => set((s) => ({ playing: !s.playing })),
    tick: (deltaSec) =>
      set((s) => {
        if (!s.playing) return s;
        const next = s.playhead + deltaSec * s.playbackRate;
        if (next >= s.dsl.duration) return { playhead: 0, playing: false };
        return { playhead: next };
      }),
    setPlaybackRate: (rate) => set({ playbackRate: rate }),
    selectClip: (clipId) => set({ selectedClipId: clipId }),
    setActiveLeftTool: (tool) => set({ activeLeftTool: tool }),
    setAspectRatio: (ratio) => set({ aspectRatio: ratio }),
    setMagnetEnabled: (enabled) => set({ magnetEnabled: enabled }),
    setExportOpen: (open) => set({ exportOpen: open }),
    setProjectTitle: (title) => set({ projectTitle: title }),
    setBrandColor: (color) => {
      saveBrandColor(color);
      set({ brandColor: color });
    },

    undo: () =>
      set((s) => {
        if (s.past.length === 0) return s;
        const prev = s.past[s.past.length - 1];
        return {
          dsl: prev,
          past: s.past.slice(0, -1),
          future: [s.dsl, ...s.future],
          version: s.version + 1,
          proposalPreviewId: null,
          lastEditLabel: '撤销',
        };
      }),

    redo: () =>
      set((s) => {
        if (s.future.length === 0) return s;
        const next = s.future[0];
        return {
          dsl: next,
          past: [...s.past, s.dsl],
          future: s.future.slice(1),
          version: s.version + 1,
          proposalPreviewId: null,
          lastEditLabel: '重做',
        };
      }),

    splitAtPlayhead: () => {
      const s = get();
      const target = findClipAtPlayhead(s.dsl, s.playhead, s.selectedClipId);
      if (!target) return false;
      const next = applyOperations(s.dsl, [{ operation: 'split', clipId: target.id, splitPoint: s.playhead }]);
      pushSnapshot('分割片段');
      set((st) => ({ dsl: next, version: st.version + 1, selectedClipId: target.id }));
      return true;
    },

    deleteSelectedClip: () => {
      const s = get();
      if (!s.selectedClipId) return;
      pushSnapshot('删除片段');
      const next = applyOperations(s.dsl, [{ operation: 'delete', clipId: s.selectedClipId }]);
      set((st) => ({ dsl: next, version: st.version + 1, selectedClipId: null }));
    },

    // 事务未结束时保留最初快照，保证整次滑杆拖动只产生一条“回到拖动前”的撤销记录
    beginClipEdit: () => set((s) => (s.txSnapshot ? s : { txSnapshot: s.dsl })),

    moveClipTransient: (clipId, start) => {
      const s = get();
      const next = produce(s.dsl, (draft) => {
        const track = draft.tracks.find((t) => t.clips.some((c) => c.id === clipId));
        if (!track) return;
        const clip = track.clips.find((c) => c.id === clipId);
        if (!clip) return;
        clip.start = Math.max(0, Number(start.toFixed(3)));
      });
      set({ dsl: next });
    },

    trimClipTransient: (clipId, newDuration, side) => {
      set((s) => ({
        dsl: produce(s.dsl, (draft) => {
          for (const track of draft.tracks) {
            const clip = track.clips.find((c) => c.id === clipId);
            if (!clip) continue;
            const speed = clip.speed || 1;
            // 时长是时间轴秒数，源素材区间换算成时间轴时长需除以倍速
            const remainingSource = Math.max(0.5, (clip.sourceDuration ?? 60) - (clip.sourceStart ?? 0));
            const maxTimelineDur = Math.max(0.5, remainingSource / speed);
            const dur = Math.max(0.5, Math.min(maxTimelineDur, newDuration));
            if (side === 'left') {
              const delta = clip.duration - dur;
              clip.sourceStart = Math.max(0, Number(((clip.sourceStart ?? 0) + delta * speed).toFixed(3)));
              clip.start = Math.max(0, Number((clip.start + delta).toFixed(3)));
            }
            clip.duration = Number(dur.toFixed(3));
            recalcDuration(draft);
          }
        }),
      }));
    },

    endClipEdit: (label) => {
      const s = get();
      if (!s.txSnapshot) return;
      const changed = JSON.stringify(s.txSnapshot) !== JSON.stringify(s.dsl);
      if (changed) {
        const nextDsl = applyOperations(s.dsl, []);
        set((st) => ({
          past: [...st.past.slice(-(LIMIT - 1)), s.txSnapshot!],
          future: [],
          txSnapshot: null,
          dsl: nextDsl,
          version: st.version + 1,
          lastEditLabel: label,
        }));
      } else {
        set({ txSnapshot: null });
      }
    },

    updateSelectedClip: (patch, label) => {
      const s = get();
      if (!s.selectedClipId) return;
      pushSnapshot(label);
      set((st) => ({
        dsl: produce(st.dsl, (draft) => {
          for (const track of draft.tracks) {
            const clip = track.clips.find((c) => c.id === st.selectedClipId);
            if (clip) {
              applyClipPatch(clip, patch);
              recalcDuration(draft);
            }
          }
        }),
        version: st.version + 1,
      }));
    },

    updateSelectedClipTransient: (patch) => {
      const s = get();
      if (!s.selectedClipId) return;
      const snap = s.txSnapshot || s.dsl;
      set({
        txSnapshot: snap,
        dsl: produce(s.dsl, (draft) => {
          for (const track of draft.tracks) {
            const clip = track.clips.find((c) => c.id === s.selectedClipId);
            if (clip) {
              applyClipPatch(clip, patch);
              recalcDuration(draft);
            }
          }
        }),
      });
    },

    changeMusic: (assetId) => {
      const s = get();
      pushSnapshot('更换配乐');
      const next = applyOperations(s.dsl, [{ operation: 'change_music', assetId }]);
      set((st) => ({ dsl: next, version: st.version + 1 }));
    },

    addLocalAssets: (assets) => set((s) => ({ assets: [...assets, ...s.assets] })),

    hydrateProject: ({ projectId, title, dsl, assets, aspectRatio }) =>
      set((s) => ({
        projectId,
        projectTitle: title ?? s.projectTitle,
        dsl,
        assets: assets ?? s.assets,
        aspectRatio: aspectRatio ?? s.aspectRatio,
        selectedClipId: dsl.tracks.find((t) => t.id === 'v1-main')?.clips[0]?.id ?? null,
        playhead: 0,
        playing: false,
        past: [],
        future: [],
        txSnapshot: null,
        proposals: {},
        proposalStatus: {},
        proposalPreviewId: null,
        version: s.version + 1,
        lastEditLabel: '加载项目',
      })),

    updateAsset: (assetId, patch) =>
      set((s) => ({
        assets: s.assets.map((a) => (a.id === assetId ? { ...a, ...patch } : a)),
      })),

    addStickerOverlay: (assetId) => {
      const s = get();
      pushSnapshot('添加贴纸角标');
      const next = applyOperations(s.dsl, [
        { operation: 'add_clip', trackId: 'v2-pip', assetId, start: s.playhead, duration: 3 },
      ]);
      set((st) => ({ dsl: next, version: st.version + 1 }));
    },

    addAssetToTimeline: (assetId, trackId) => {
      const s = get();
      pushSnapshot('添加素材');
      const asset = s.assets.find((a) => a.id === assetId);
      const defaultType = asset?.type === 'audio' ? 'audio' : 'video';
      const track =
        (trackId ? s.dsl.tracks.find((t) => t.id === trackId) : undefined) ||
        s.dsl.tracks.find((t) => t.type === defaultType) ||
        s.dsl.tracks.find((t) => t.type === 'video');
      const start = track && track.clips.length ? Math.max(...track.clips.map((c) => c.start + c.duration)) : 0;
      const next = applyOperations(s.dsl, [
        { operation: 'add_clip', trackId: track?.id || 'v1-main', assetId, start, duration: Math.min(6, asset?.duration || 5) },
      ]);
      set((st) => ({ dsl: next, version: st.version + 1 }));
    },

    addCaptionAtPlayhead: (text) => {
      const s = get();
      pushSnapshot('添加字幕');
      const start = s.playhead;
      const next = applyOperations(s.dsl, [
        { operation: 'add_caption', text, start, end: start + 3, style: { font: 'Noto Sans SC', size: 48, color: '#FFFFFF', position: 'bottom', animation: 'fadeIn' } },
      ]);
      set((st) => ({ dsl: next, version: st.version + 1 }));
    },

    insertHighlightClip: (assetId, sourceStart, duration) => {
      // 按源素材时长截断片段，避免高光靠近片尾时超出素材可用长度
      const asset = get().assets.find((a) => a.id === assetId);
      const srcDur = Number(asset?.duration) || 0;
      const res = insertHighlightSegment(get().dsl, {
        assetId,
        sourceStart,
        duration,
        maxSourceDuration: srcDur > 0 ? srcDur : undefined,
      });
      if (!res.added) return false;
      pushSnapshot('插入 AI 高光片段');
      set((st) => ({ dsl: res.dsl, version: st.version + 1 }));
      return true;
    },

    addTranscriptCaptions: (items) => {
      const res = insertTranscriptCaptionClips(get().dsl, items);
      if (res.addedCount === 0) return 0;
      pushSnapshot('转写生成字幕');
      set((st) => ({ dsl: res.dsl, version: st.version + 1 }));
      return res.addedCount;
    },

    registerProposal: (proposal) =>
      set((s) => ({
        proposals: { ...s.proposals, [proposal.proposalId]: proposal },
        proposalStatus: { ...s.proposalStatus, [proposal.proposalId]: s.proposalStatus[proposal.proposalId] || 'pending' },
      })),

    previewProposal: (proposalId) =>
      set((s) => ({
        proposalPreviewId: s.proposalPreviewId === proposalId ? null : proposalId,
      })),

    applyProposal: (proposalId) => {
      const s = get();
      const p = s.proposals[proposalId];
      if (!p || s.proposalStatus[proposalId] === 'applied') return;
      const next = applyOperations(s.dsl, p.operations);
      appliedSnapshots[proposalId] = { before: s.dsl, after: next, proposal: p };
      pushSnapshot(p.title);
      set((st) => ({
        dsl: next,
        version: st.version + 1,
        proposalPreviewId: null,
        proposalStatus: { ...st.proposalStatus, [proposalId]: 'applied' },
      }));
    },

    undoProposal: (proposalId) => {
      const entry = appliedSnapshots[proposalId];
      if (!entry) return;
      const s = get();
      if (s.dsl === entry.after) {
        // 修改单仍是最近一次编辑：走标准撤销栈，历史栈与 redo 保持一致
        const prev = s.past.length > 0 ? s.past[s.past.length - 1] : entry.before;
        set((st) => ({
          dsl: prev,
          past: st.past.slice(0, -1),
          future: [st.dsl, ...st.future],
          version: st.version + 1,
          proposalStatus: { ...st.proposalStatus, [proposalId]: 'pending' },
          proposalPreviewId: null,
          lastEditLabel: '撤销修改单',
        }));
      } else {
        // 修改单之后又有其它编辑：只回退该修改单影响的对象，保留后续编辑，并把这次回退也记入历史栈
        const reverted = revertOperations(s.dsl, entry.before, entry.proposal.operations, entry.after);
        set((st) => ({
          dsl: reverted,
          past: [...st.past.slice(-(LIMIT - 1)), st.dsl],
          future: [],
          version: st.version + 1,
          proposalStatus: { ...st.proposalStatus, [proposalId]: 'pending' },
          proposalPreviewId: null,
          lastEditLabel: '撤销修改单（保留后续编辑）',
        }));
      }
      delete appliedSnapshots[proposalId];
    },

    restoreProposal: (proposalId) =>
      set((s) => ({
        proposalStatus: { ...s.proposalStatus, [proposalId]: 'pending' },
      })),

    discardProposal: (proposalId) =>
      set((s) => ({
        proposalStatus: { ...s.proposalStatus, [proposalId]: 'dismissed' },
        proposalPreviewId: s.proposalPreviewId === proposalId ? null : s.proposalPreviewId,
      })),

    resetDemo: () => set({ dsl: createDefaultDSL(), past: [], future: [], version: 1, playhead: 8.72, proposalPreviewId: null, proposalStatus: {} }),
  };
});

const appliedSnapshots: Record<string, { before: VideoDSL; after: VideoDSL; proposal: ProposalCardData }> = {};
const baseProposalPreview = new Map<string, { baseDsl: VideoDSL; previewDsl: VideoDSL }>();

/** 计算当前时间轴（含正在预览的 AI 修改单临时覆盖） */
export const selectDisplayedDsl = (state: Pick<EditorState, 'dsl' | 'proposalPreviewId' | 'proposals'>): VideoDSL => {
  if (!state.proposalPreviewId) return state.dsl;
  const prop = state.proposals[state.proposalPreviewId];
  if (!prop) return state.dsl;
  const cached = baseProposalPreview.get(prop.proposalId);
  if (cached && cached.baseDsl === state.dsl) return cached.previewDsl;
  const previewDsl = applyOperations(state.dsl, prop.operations);
  baseProposalPreview.set(prop.proposalId, { baseDsl: state.dsl, previewDsl });
  return previewDsl;
};

/** 磁吸辅助：返回给定新起点在磁吸开启时的对齐结果 */
export function computeSnappedStart(state: EditorState, clipId: string, desiredStart: number): number {
  const track = state.dsl.tracks.find((t) => t.clips.some((c) => c.id === clipId));
  if (!track || !state.magnetEnabled) return Math.max(0, desiredStart);
  return snapPosition(desiredStart, clipId, track.clips, 0.45);
}
