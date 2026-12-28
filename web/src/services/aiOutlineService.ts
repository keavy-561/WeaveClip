import api from './api';
import { isRealApiMode } from '@/lib/utils';

export interface OutlineSceneItem {
  title: string;
  summary: string;
  visual: string;
  durationSec: number;
}

export interface OutlineResult {
  title: string;
  scenes: OutlineSceneItem[];
  source: 'llm' | 'heuristic';
}

const round1 = (v: number) => Math.round(v * 10) / 10;

/** Mock 模式或无 LLM 时的确定性四幕兜底：由用户 prompt 与总时长推导，不伪造网络请求 */
export function buildLocalOutline(
  prompt: string,
  ratio: string,
  durationSec: number,
  style: string,
  language = 'zh'
): OutlineResult {
  const total = durationSec > 0 ? durationSec : 30;
  const weights = [0.22, 0.28, 0.3, 0.2];
  const english = language.toLowerCase().startsWith('en');
  const brief = (prompt.trim() || (english ? 'AI Short Film' : 'AI 创作短片')).slice(0, 36);
  const acts = english
    ? [
        { title: 'Act 1 · Hook', focus: 'Establish a strong visual and emotional hook in the first 3 seconds' },
        { title: 'Act 2 · Build', focus: 'Expand the core scene and details to set the narrative context' },
        { title: 'Act 3 · Climax', focus: 'Raise the pacing and land the highlight moment' },
        { title: 'Act 4 · Resolve', focus: 'Ease the rhythm and close on a memorable image' },
      ]
    : [
        { title: '第一幕 · 开场钩子', focus: '黄金前 3 秒建立视觉与情绪锚点' },
        { title: '第二幕 · 氛围铺陈', focus: '展开主体场景与细节，交代叙事背景' },
        { title: '第三幕 · 情绪高潮', focus: '强化节奏与高光瞬间，释放核心看点' },
        { title: '第四幕 · 收束留白', focus: '回落节奏并留下记忆点收尾' },
      ];
  return {
    title: brief,
    source: 'heuristic',
    scenes: acts.map((a, i) => ({
      title: a.title,
      summary: english
        ? `For “${brief}”: ${a.focus}. Style: ${style || 'natural and fluid'}, keeping a coherent narrative arc.`
        : `围绕「${brief}」${a.focus}。整体贴合${style || '自然流畅'}风格，保持画面叙事连贯。`,
      visual: english
        ? `Aspect ${ratio} · ${round1(total * weights[i])} sec for this act`
        : `画幅 ${ratio} · 本幕时长 ${round1(total * weights[i])} 秒`,
      durationSec: round1(total * weights[i]),
    })),
  };
}

export const aiOutlineService = {
  async generate(payload: { prompt: string; ratio: string; durationSec: number; style: string; language: string }): Promise<OutlineResult> {
    if (!isRealApiMode()) {
      return buildLocalOutline(payload.prompt, payload.ratio, payload.durationSec, payload.style, payload.language);
    }
    const { data } = await api.post<OutlineResult>('/ai/outline', payload);
    return data;
  },
};
