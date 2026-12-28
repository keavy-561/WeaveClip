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
export function buildLocalOutline(prompt: string, ratio: string, durationSec: number, style: string): OutlineResult {
  const total = durationSec > 0 ? durationSec : 30;
  const weights = [0.22, 0.28, 0.3, 0.2];
  const brief = (prompt.trim() || 'AI 创作短片').slice(0, 36);
  const acts = [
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
      summary: `围绕「${brief}」${a.focus}。整体贴合${style || '自然流畅'}风格，保持画面叙事连贯。`,
      visual: `画幅 ${ratio} · 本幕时长 ${round1(total * weights[i])} 秒`,
      durationSec: round1(total * weights[i]),
    })),
  };
}

export const aiOutlineService = {
  async generate(payload: { prompt: string; ratio: string; durationSec: number; style: string; language: string }): Promise<OutlineResult> {
    if (!isRealApiMode()) {
      return buildLocalOutline(payload.prompt, payload.ratio, payload.durationSec, payload.style);
    }
    const { data } = await api.post<OutlineResult>('/ai/outline', payload);
    return data;
  },
};
