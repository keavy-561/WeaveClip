import type { EditingOperation, VideoDSL } from '@/types/timeline';
import { applyOperations } from '@/utils/timelineOps';
import type { ProposalCardData } from '@/stores/editorStore';

export interface MockPlanResult {
  reply: string;
  proposal: ProposalCardData | null;
}

const randomHex = () => Math.floor(Math.random() * 900 + 100).toString();

export function buildMockChatPlan(
  prompt: string,
  dsl: VideoDSL,
  selectedClipId: string | null,
  lang = 'zh'
): MockPlanResult {
  const isZh = lang.toLowerCase().startsWith('zh');
  const q = prompt.toLowerCase();
  const v1 = dsl.tracks.find((t) => t.id === 'v1-main') || dsl.tracks.find((t) => t.type === 'video');
  const v1Clips = v1 ? [...v1.clips].sort((a, b) => a.start - b.start) : [];
  const proposalId = `proposal-${randomHex()}-${Date.now().toString(36)}`;

  const matchesSilence = /静音|停顿|废话|水词|气口|silence|pause|filler/.test(q);
  const matchesCaption = /字幕|片头|标题|caption|subtitle|title/.test(q);
  const matchesSpeed = /提速|加快|倍速|节奏|speed|faster|\d(\.\d+)?x/.test(q);
  const matchesMusic = /配乐|音乐|bgm|换首歌|music/.test(q);
  const matchesVolume = /音量|小声|大声|volume/.test(q);

  const operations: EditingOperation[] = [];
  const items: ProposalCardData['items'] = [];

  if (matchesSilence) {
    let cutTotal = 0;
    v1Clips.slice(0, 3).forEach((c, idx) => {
      const cut = Math.min(1.1, Math.max(0.4, c.duration * 0.22));
      cutTotal += cut;
      operations.push({ operation: 'trim', clipId: c.id, start: c.start, end: c.start + c.duration - cut });
      items.push({
        label: isZh ? `压缩片段 #${idx + 1} 首尾静音冗余` : `Trim silence in clip #${idx + 1}`,
        delta: `-${cut.toFixed(1)}s`,
        tag: isZh ? '紧节奏' : 'Pacing',
      });
    });
  }

  if (matchesSpeed) {
    const m = q.match(/(\d(?:\.\d+)?)\s*(?:x|倍)/i);
    const speed = m ? Math.min(3, Math.max(1.05, parseFloat(m[1]))) : 1.15;
    v1Clips.slice(0, 3).forEach((c, idx) => {
      operations.push({ operation: 'change_speed', clipId: c.id, speed });
      items.push({
        label: isZh ? `片段 #${idx + 1} 变速至 ${speed}x` : `Change clip #${idx + 1} speed to ${speed}x`,
        delta: `${speed}x`,
        tag: isZh ? '变速' : 'Speed',
      });
    });
  }

  if (matchesCaption) {
    const quoted = prompt.match(/[「“"‘']([^「」“”"‘’]{1,24})[」”"’']/);
    const text = quoted?.[1] || (isZh ? '东京的雨夜 · 漫游记录' : 'Tokyo Rainy Night · Vlog');
    operations.push({
      operation: 'add_caption',
      text,
      start: 0,
      end: 3.6,
      style: { font: 'Noto Sans SC', size: 52, color: '#FFFFFF', position: 'center', animation: 'fadeIn' },
    });
    items.push({
      label: isZh ? `片头新增主标题「${text}」` : `Add opening title “${text}”`,
      tag: isZh ? '淡入' : 'Fade in',
    });
  }

  if (matchesMusic) {
    operations.push({ operation: 'change_music', assetId: 'bgm-2' });
    items.push({
      label: isZh ? '替换 BGM 为 City Pop Synth (112 BPM)' : 'Replace BGM with City Pop Synth (112 BPM)',
      tag: isZh ? '卡点' : 'Beat',
    });
  }

  if (matchesVolume) {
    const targetId = selectedClipId || v1Clips[0]?.id;
    if (targetId) {
      operations.push({ operation: 'change_volume', clipId: targetId, volume: 0.55 });
      items.push({
        label: isZh ? '选中片段音量降至 55%（突出人声）' : 'Lower selected clip volume to 55%',
        delta: '-45%',
        tag: isZh ? '混音' : 'Audio',
      });
    }
  }

  if (operations.length === 0) {
    if (/^(hi|hello|hey|你好|您好|在吗|嗨)[!！。. ]*$/i.test(q.trim())) {
      return {
        reply: isZh
          ? '你好，我是 Weave 副驾。选中任意片段后告诉我需求，或点下方快捷指令——我会先给出可预览、可撤销的剪辑修改单。'
          : 'Hi! I am your Weave co-pilot. Select a clip and tell me what you want, or try a quick action below — every AI edit comes as a previewable, reversible proposal.',
        proposal: null,
      };
    }
    // 默认给出一个可落地的“开篇精简”方案
    v1Clips.slice(0, 2).forEach((c, idx) => {
      const cut = Math.min(0.9, c.duration * 0.18);
      operations.push({ operation: 'trim', clipId: c.id, start: c.start, end: c.start + c.duration - cut });
      items.push({
        label: isZh ? `精简开篇片段 #${idx + 1} 前奏冗余` : `Tighten opening clip #${idx + 1}`,
        delta: `-${cut.toFixed(1)}s`,
        tag: isZh ? '建议' : 'Suggested',
      });
    });
  }

  const after = applyOperations(dsl, operations);
  const beforeV1 = v1Clips.reduce((s, c) => s + c.duration, 0);
  const afterTrack = after.tracks.find((t) => t.id === 'v1-main') || after.tracks.find((t) => t.type === 'video');
  const afterV1 = afterTrack ? afterTrack.clips.reduce((s, c) => s + c.duration, 0) : beforeV1;
  const saved = Math.max(0, beforeV1 - afterV1);
  const savedLabel = saved > 0.05 ? `-${saved.toFixed(1)}s` : undefined;

  const title = matchesSilence
    ? isZh ? '去口水词与紧凑节奏方案' : 'Remove Filler & Tighten Pacing'
    : matchesCaption
      ? isZh ? '片头标题与字幕排版方案' : 'Opening Title & Caption Plan'
      : matchesSpeed
        ? isZh ? '前段节奏提速方案' : 'Pacing Speed-up Plan'
        : matchesMusic
          ? isZh ? '氛围配乐替换方案' : 'BGM Replacement Plan'
          : matchesVolume
            ? isZh ? '人声突出音量平衡' : 'Audio Balance Plan'
            : isZh ? '开篇精简优化方案' : 'Opening Tightening Plan';

  return {
    reply: isZh
      ? `已分析当前 ${v1Clips.length} 个主轨片段与节拍点，为你生成一份修改单（共 ${operations.length} 项调整）。你可以在时间轴上预览紫色虚线区间，确认后再应用到时间轴。`
      : `Analyzed ${v1Clips.length} main-track clips and beat markers. Generated a ${operations.length}-operation proposal — preview the purple ghost ranges on the timeline and apply only when ready.`,
    proposal: {
      proposalId,
      title,
      items: items.slice(0, 4),
      operations,
      confidence: 0.96,
      savedLabel,
    },
  };
}
