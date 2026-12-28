import type { ChatModelAdapter, ThreadMessage } from '@assistant-ui/react';
import { chatService } from '@/services/generateService';
import { isRealApiMode } from '@/lib/utils';
import { buildMockChatPlan } from '@/utils/aiMockPlan';
import { useEditorStore, type ProposalCardData } from '@/stores/editorStore';
import type { EditingOperation } from '@/types/timeline';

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

function toOperationsSummary(ops: EditingOperation[], isZh: boolean): ProposalCardData['items'] {
  return ops.slice(0, 4).map((op, idx) => {
    switch (op.operation) {
      case 'trim': return { label: isZh ? `裁切片段 ${op.clipId} 至 ${op.end - op.start}s` : `Trim clip ${op.clipId}`, tag: isZh ? '修剪' : 'Trim' };
      case 'delete': return { label: isZh ? `删除片段 ${op.clipId}` : `Delete clip ${op.clipId}`, tag: isZh ? '删除' : 'Delete' };
      case 'change_speed': return { label: isZh ? `片段 ${op.clipId} 变速 ${op.speed}x` : `Speed ${op.clipId} to ${op.speed}x`, tag: isZh ? '变速' : 'Speed' };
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
        const raw = (await chatService.send(projectId, {
          message: prompt,
          selectedClipId: store.selectedClipId,
        })) as unknown as Record<string, unknown>;
        const envelope = (raw?.data as Record<string, unknown> | undefined) || raw;
        const reply = String(envelope?.message || (isZh ? '已完成时间线分析。' : 'Timeline analyzed.'));
        const ops = (Array.isArray(envelope?.operations) ? envelope.operations : []) as EditingOperation[];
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
