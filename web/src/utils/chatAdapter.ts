import type { ChatModelAdapter, ThreadMessage } from '@assistant-ui/react';
import { chatService } from '@/services/generateService';
import { isRealApiMode } from '@/lib/utils';
import { buildMockChatPlan } from '@/utils/aiMockPlan';
import { useEditorStore, type ProposalCardData } from '@/stores/editorStore';
import type { EditingOperation, VideoDSL } from '@/types/timeline';

export const TIMELINE_PROPOSAL_PART = 'timeline-proposal';

function extractUserText(messages: readonly ThreadMessage[]): string {
  for (let i = messages.length - 1; i >= 0; i--) {
    const m = messages[i];
    if (m.role !== 'user') continue;
    return m.content
      .map((part) => (part.type === 'text' ? part.text : ''))
      .join('\n')
      .trim();
  }
  return '';
}

function sleep(ms: number, signal: AbortSignal): Promise<void> {
  return new Promise((resolve) => {
    if (signal.aborted) return resolve();
    const t = setTimeout(resolve, ms);
    signal.addEventListener('abort', () => {
      clearTimeout(t);
      resolve();
    }, { once: true });
  });
}


const num = (v: unknown): number | undefined => (typeof v === 'number' && Number.isFinite(v) ? v : undefined);
const str = (v: unknown): string | undefined => (typeof v === 'string' && v ? v : undefined);

/**
 * 把后端返回的操作归一化为前端 EditingOperation。
 * Go 侧 ai.Operation 用 `type` + `trimIn/trimOut/newIndex/caption` 序列化，
 * 前端契约用 `operation` 联合类型（如 trim 使用 start/end）。
 */
export function normalizeBackendOperations(rawOps: unknown[], dsl: VideoDSL): EditingOperation[] {
  if (!Array.isArray(rawOps)) return [];
  const out: EditingOperation[] = [];

  const findClipInfo = (clipId?: string) => {
    if (!clipId) return undefined;
    for (const t of dsl.tracks) {
      const idx = t.clips.findIndex((c) => c.id === clipId);
      if (idx !== -1) return { track: t, index: idx, clip: t.clips[idx] };
    }
    return undefined;
  };

  for (const item of rawOps) {
    if (!item || typeof item !== 'object') continue;
    const raw = item as Record<string, unknown>;
    const kind = str(raw.operation) || str(raw.type);
    const clipId = str(raw.clipId);
    const assetId = str(raw.assetId);
    const clipInfo = findClipInfo(clipId);

    switch (kind) {
      case 'replace':
        if (clipId && assetId) out.push({ operation: 'replace', clipId, assetId });
        break;
      case 'trim': {
        if (!clipId) break;
        let start = num(raw.start);
        let end = num(raw.end);
        let sourceStart: number | undefined;
        if (start === undefined || end === undefined) {
          const trimIn = num(raw.trimIn);
          const trimOut = num(raw.trimOut);
          const baseStart = clipInfo ? clipInfo.clip.start : 0;
          const baseDur = clipInfo ? clipInfo.clip.duration : 3;
          if (trimIn !== undefined || trimOut !== undefined) {
            // 后端 trimIn/trimOut 是源素材偏移（秒），显式保留 sourceStart
            const resolvedIn = trimIn ?? 0;
            const len = Math.max(0.3, (trimOut ?? resolvedIn + baseDur) - resolvedIn);
            start = baseStart;
            end = baseStart + len;
            sourceStart = resolvedIn;
          } else if (start === undefined && end !== undefined) {
            start = baseStart;
          } else {
            start = start ?? baseStart;
            end = end ?? start + baseDur;
          }
        }
        if (end > start) out.push({ operation: 'trim', clipId, start, end, ...(sourceStart !== undefined ? { sourceStart } : {}) });
        break;
      }
      case 'delete':
        if (clipId) out.push({ operation: 'delete', clipId });
        break;
      case 'split': {
        const point = num(raw.splitPoint) ?? num(raw.time);
        if (clipId && point !== undefined) out.push({ operation: 'split', clipId, splitPoint: point });
        break;
      }
      case 'reorder': {
        if (Array.isArray(raw.clipIds)) {
          out.push({ operation: 'reorder', clipIds: raw.clipIds.map(String) });
          break;
        }
        const newIndex = num(raw.newIndex);
        const targetId = clipId || (clipInfo ? clipInfo.clip.id : undefined);
        const anchor = clipInfo || (targetId ? findClipInfo(targetId) : undefined);
        if (!anchor || (newIndex === undefined && !str(raw.targetClipID) && !str(raw.targetClipId))) break;
        const ids = anchor.track.clips.map((c) => c.id).filter((id) => id !== anchor.clip.id);
        const beforeId = str(raw.targetClipId);
        let insertAt = newIndex !== undefined ? Math.max(0, Math.min(ids.length, newIndex)) : 0;
        if (beforeId) {
          const ti = ids.indexOf(beforeId);
          if (ti !== -1) insertAt = ti;
        }
        ids.splice(insertAt, 0, anchor.clip.id);
        out.push({ operation: 'reorder', clipIds: ids });
        break;
      }
      case 'add_caption': {
        const text = str(raw.text) ?? str(raw.caption);
        if (!text) break;
        const start = num(raw.start) ?? clipInfo?.clip.start ?? 0;
        const end = num(raw.end) ?? start + (clipInfo?.clip.duration ?? 3);
        out.push({ operation: 'add_caption', text, start, end });
        break;
      }
      case 'change_music':
        if (assetId) out.push({ operation: 'change_music', assetId });
        break;
      case 'change_speed': {
        const speed = num(raw.speed);
        if (clipId && speed && speed > 0) out.push({ operation: 'change_speed', clipId, speed });
        break;
      }
      case 'change_volume': {
        const volume = num(raw.volume);
        if (clipId && volume !== undefined) out.push({ operation: 'change_volume', clipId, volume });
        break;
      }
      case 'adjust_color': {
        if (!clipId) break;
        const brightness = num(raw.brightness);
        const contrast = num(raw.contrast);
        if (brightness !== undefined || contrast !== undefined) {
          out.push({ operation: 'adjust_color', clipId, brightness, contrast });
        }
        break;
      }
      case 'set_transition': {
        if (clipId) out.push({ operation: 'set_transition', clipId, transition: str(raw.transition) ?? '' });
        break;
      }
      case 'add_clip': {
        if (!assetId) break;
        const trackId = str(raw.trackId) || dsl.tracks.find((t) => t.type === 'video')?.id || 'v1-main';
        const start = num(raw.start) ?? 0;
        const duration = num(raw.duration) ?? 5;
        out.push({ operation: 'add_clip', trackId, assetId, start, duration });
        break;
      }
      case 'batch':
        out.push({ operation: 'batch', operations: normalizeBackendOperations(Array.isArray(raw.operations) ? raw.operations : [], dsl) });
        break;
      default:
        break;
    }
  }
  return out;
}

function toOperationsSummary(ops: EditingOperation[], isZh: boolean): ProposalCardData['items'] {
  return ops.slice(0, 4).map((op, idx) => {
    switch (op.operation) {
      case 'trim': return { label: isZh ? `裁切片段 ${op.clipId} 至 ${op.end - op.start}s` : `Trim clip ${op.clipId}`, tag: isZh ? '修剪' : 'Trim' };
      case 'delete': return { label: isZh ? `删除片段 ${op.clipId}` : `Delete clip ${op.clipId}`, tag: isZh ? '删除' : 'Delete' };
      case 'change_speed': return { label: isZh ? `片段 ${op.clipId} 变速 ${op.speed}x` : `Speed ${op.clipId} to ${op.speed}x`, tag: isZh ? '变速' : 'Speed' };
      case 'change_volume': return { label: isZh ? `片段 ${op.clipId} 音量调至 ${Math.round(op.volume * 100)}%` : `Volume ${op.clipId} to ${Math.round(op.volume * 100)}%`, tag: isZh ? '音量' : 'Volume' };
      case 'adjust_color': return { label: isZh ? `片段 ${op.clipId} 调色（亮度 ${op.brightness ?? 0} / 对比度 ${op.contrast ?? 0}）` : `Color adjust ${op.clipId}`, tag: isZh ? '调色' : 'Color' };
      case 'set_transition': return { label: isZh ? `片段 ${op.clipId} 转场：${op.transition || '无'}` : `Transition ${op.clipId}: ${op.transition || 'none'}`, tag: isZh ? '转场' : 'Transition' };
      case 'add_caption': return { label: isZh ? `新增字幕「${op.text}」` : `Add caption "${op.text}"`, tag: isZh ? '字幕' : 'Caption' };
      case 'change_music': return { label: isZh ? `替换配乐 ${op.assetId}` : `Change music ${op.assetId}`, tag: isZh ? '音乐' : 'Music' };
      default: return { label: `${isZh ? '剪辑操作' : 'Operation'} #${idx + 1} · ${op.operation}`, tag: op.operation };
    }
  });
}

export function createWeaveChatAdapter(getContext: () => { projectId?: string; language?: string }): ChatModelAdapter {
  return {
    async *run({ messages, abortSignal }) {
      const prompt = extractUserText(messages) || 'auto edit';
      const { projectId = 'demo-tokyo', language = 'zh' } = getContext();
      const isZh = language.toLowerCase().startsWith('zh');
      const store = useEditorStore.getState();

      if (!isRealApiMode()) {
        const plan = buildMockChatPlan(prompt, store.dsl, store.selectedClipId, language);
        if (plan.proposal) store.registerProposal(plan.proposal);
        const chunks = plan.reply.match(/.{1,16}/g) || [plan.reply];
        let acc = '';
        for (let i = 0; i < chunks.length; i++) {
          if (abortSignal.aborted) return;
          acc += chunks[i];
          await sleep(28, abortSignal);
          yield { content: [{ type: 'text' as const, text: acc }] };
        }
        if (abortSignal.aborted) return;
        yield {
          content: [
            { type: 'text' as const, text: plan.reply },
            ...(plan.proposal
              ? [{ type: 'data' as const, name: TIMELINE_PROPOSAL_PART, data: plan.proposal }]
              : []),
          ],
        };
        return;
      }

      try {
        // dryRun: true —— 后端只返回修改建议不提前落库，由用户点击“应用到时间轴”后才写正式时间线
        // 传输上消费 SSE 增量分片，让回复逐字实时显示；无操作则只输出文本
        let replyAcc = '';
        let finalReply = '';
        let finalOps: unknown[] = [];
        for await (const ev of chatService.streamChat(
          projectId,
          { message: prompt, selectedClipId: store.selectedClipId, dryRun: true },
          abortSignal
        )) {
          if (abortSignal.aborted) return;
          if (ev.type === 'delta') {
            replyAcc += ev.text;
            yield { content: [{ type: 'text' as const, text: replyAcc }] };
          } else {
            finalReply = ev.reply;
            finalOps = ev.rawOperations;
          }
        }
        const reply = finalReply || replyAcc || (isZh ? '已完成时间线分析。' : 'Timeline analyzed.');
        const ops = normalizeBackendOperations(finalOps, store.dsl);
        let proposal: ProposalCardData | null = null;
        if (ops.length > 0) {
          proposal = {
            proposalId: `proposal-api-${Date.now()}`,
            title: isZh ? 'AI 剪辑修改单' : 'AI Edit Proposal',
            items: toOperationsSummary(ops, isZh),
            operations: ops,
            confidence: 0.9,
          };
          store.registerProposal(proposal);
        }
        yield {
          content: [
            // 以最终完整回复为准：SSE 断流回退 JSON 时直接替换已收到的半截文本，避免重复拼接
            { type: 'text' as const, text: reply },
            ...(proposal ? [{ type: 'data' as const, name: TIMELINE_PROPOSAL_PART, data: proposal }] : []),
          ],
        };
      } catch {
        yield {
          content: [
            {
              type: 'text' as const,
              text: isZh
                ? '暂时无法连接后端剪辑服务。请确认后端已在 localhost:8080 启动并设置了 VITE_API_MODE=real，或切回 Mock 模式体验完整交互。'
                : 'Unable to reach the backend editing service. Check localhost:8080 with VITE_API_MODE=real, or switch back to Mock mode.',
            },
          ],
        };
      }
    },
  };
}
