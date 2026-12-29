import { useEffect, useMemo, useRef } from 'react';
import {
  AssistantRuntimeProvider,
  ComposerPrimitive,
  MessagePrimitive,
  ThreadPrimitive,
  useLocalRuntime,
  useAui,
  type TextMessagePartComponent,
} from '@assistant-ui/react';
import { ArrowUp, AudioLines, Bot, Link2, Sparkles, Wand2 } from 'lucide-react';
import { useI18n } from '@/contexts/I18nContext';
import { useAppTranslation } from '@/hooks/useAppTranslation';
import { useEditorStore } from '@/stores/editorStore';
import { createWeaveChatAdapter } from '@/utils/chatAdapter';
import { getAssetName, getAssetThumb } from '@/data/mockProject';
import { AI_PROMPT_EVENT } from '@/lib/events';
import { cn } from '@/lib/utils';
import { ProposalCardView, ProposalDataRenderer, ProposalDataUI } from './ProposalCard';
import { TIMELINE_PROPOSAL_PART } from '@/utils/chatAdapter';

const TextPart: TextMessagePartComponent = ({ text }) => (
  <p className="whitespace-pre-wrap text-[12.5px] leading-[1.68] text-[#D8DBE3]">{text}</p>
);

const UserMessage = () => (
  <MessagePrimitive.Root className="mb-3 flex flex-col items-end animate-fade-up">
    <div className="max-w-[92%] rounded-2xl rounded-br-md border border-weave-ai/30 bg-weave-ai/16 px-3 py-2 text-[12.5px] leading-relaxed text-weave-txt">
      <MessagePrimitive.Content components={{ Text: TextPart }} />
    </div>
  </MessagePrimitive.Root>
);

const AssistantMessage = () => (
  <MessagePrimitive.Root className="mb-4 flex flex-col items-start animate-fade-up">
    <div className="flex items-center gap-1.5 pl-0.5 text-[11px] font-medium text-[#C7BFFF]">
      <Bot size={12} className="text-weave-ai" />
      Weave AI
    </div>
    <div className="mt-1.5 w-full max-w-[96%]">
      <MessagePrimitive.Content
        components={{
          Text: TextPart,
          data: {
            by_name: {
              [TIMELINE_PROPOSAL_PART]: ProposalDataRenderer,
            },
          },
        }}
      />
    </div>
  </MessagePrimitive.Root>
);

function ThreadInner() {
  const { t } = useAppTranslation();
  const aui = useAui();
  const selectedClipId = useEditorStore((s) => s.selectedClipId);
  const assets = useEditorStore((s) => s.assets);
  const selectedAssetId = useEditorStore((s) => {
    for (const t of s.dsl.tracks) {
      const c = t.clips.find((cl) => cl.id === s.selectedClipId);
      if (c?.assetId) return c.assetId;
    }
    return undefined;
  });
  const proposalPreviewId = useEditorStore((s) => s.proposalPreviewId);
  const proposals = useEditorStore((s) => s.proposals);
  const applyProposal = useEditorStore((s) => s.applyProposal);
  const setProposalPreview = useEditorStore((s) => s.previewProposal);

  useEffect(() => {
    const handler = (e: Event) => {
      const detail = (e as CustomEvent<string>).detail;
      if (detail) aui.thread.append({ content: [{ type: 'text', text: detail }] });
    };
    window.addEventListener(AI_PROMPT_EVENT, handler);
    return () => window.removeEventListener(AI_PROMPT_EVENT, handler);
  }, [aui]);

  const chips = [
    t('editor.proposal.chip1'),
    t('editor.proposal.chip2'),
    t('editor.proposal.chip3'),
    t('editor.proposal.chip4'),
  ];

  return (
    <div className="relative flex h-full flex-col bg-weave-panel" data-testid="weave-assistant-panel">
      <ProposalDataUI />
      <div className="ai-panel-glow absolute inset-x-0 top-0" />
      {/* Header */}
      <div className="flex items-center justify-between border-b border-weave-line px-3.5 pb-2.5 pt-3.5">
        <div className="flex items-center gap-2">
          <span className="flex h-6 w-6 items-center justify-center rounded-lg bg-gradient-to-br from-weave-ai to-[#6352E8] text-white shadow-[0_0_14px_rgba(139,124,255,0.35)]">
            <Wand2 size={13} />
          </span>
          <div>
            <div className="flex items-center gap-1.5 text-[13px] font-semibold text-weave-txt">
              {t('editor.proposal.header')}
              <span className="rounded bg-weave-ai/15 px-1 py-px text-[9.5px] font-semibold text-[#C7BFFF]">assistant-ui</span>
            </div>
            <div className="flex items-center gap-1 text-[10.5px] text-weave-txt3">
              <span className="h-1.5 w-1.5 rounded-full bg-weave-teal" />
              {t('editor.proposal.status')}
            </div>
          </div>
        </div>
        <AudioLines size={15} className="text-weave-txt3" />
      </div>

      {/* Context chip */}
      <div className="border-b border-weave-line/70 px-3.5 py-2">
        {selectedClipId ? (
          <div className="flex items-center gap-2 rounded-lg border border-weave-line bg-weave-elev px-2 py-1.5">
            <img src={getAssetThumb(assets, 'asset-7')} alt="" className="h-7 w-10 rounded object-cover" />
            <div className="min-w-0 flex-1">
              <div className="flex items-center gap-1 text-[10px] text-weave-txt3">
                <Link2 size={10} />
                {t('editor.proposal.linked')}
              </div>
              <div className="truncate font-mono text-[11px] text-weave-txt">{getAssetName(assets, selectedAssetId)}</div>
            </div>
            <span className="font-mono text-[10px] text-weave-teal">V1</span>
          </div>
        ) : (
          <div className="text-[11px] text-weave-txt3">{t('editor.inspector.noSelection')}</div>
        )}
      </div>

      {/* Messages viewport */}
      <ThreadPrimitive.Root className="flex min-h-0 flex-1 flex-col">
        <ThreadPrimitive.Viewport className="weave-scroll flex-1 overflow-y-auto px-3.5 py-3">
          {/* Static welcome bubble */}
          <div className="mb-4 flex flex-col items-start">
            <div className="flex items-center gap-1.5 text-[11px] font-medium text-[#C7BFFF]">
              <Bot size={12} className="text-weave-ai" />
              Weave AI
            </div>
            <p className="mt-1.5 rounded-2xl rounded-tl-sm border border-weave-line bg-weave-elev px-3 py-2.5 text-[12.5px] leading-[1.68] text-[#D8DBE3]">
              {t('editor.proposal.welcome')}
            </p>
          </div>

          <ThreadPrimitive.Messages components={{ UserMessage, AssistantMessage }} />

          {proposalPreviewId && proposals[proposalPreviewId] && (
            <div className="mt-2 rounded-lg border border-weave-ai/40 bg-weave-ai/10 p-2.5 text-[11.5px] text-[#D7D0FF]">
              <div className="mb-2 flex items-center gap-1.5 font-medium"><Sparkles size={12} />{t('editor.proposal.banner')}</div>
              <button
                type="button"
                onClick={() => {
                  applyProposal(proposalPreviewId);
                }}
                className="w-full rounded bg-weave-ai px-2 py-1 text-center text-[11.5px] font-semibold text-white hover:brightness-110 cursor-pointer"
              >
                {t('editor.proposal.apply')}
              </button>
              <button
                type="button"
                onClick={() => setProposalPreview(proposalPreviewId)}
                className="mt-1.5 w-full rounded border border-weave-line bg-weave-elev py-1 text-[11px] text-weave-txt2 cursor-pointer"
              >
                {t('editor.proposal.previewing')}
              </button>
            </div>
          )}
        </ThreadPrimitive.Viewport>

        {/* Quick chips */}
        <div className="flex flex-wrap gap-1.5 px-3 pb-2 pt-1">
          {chips.map((label) => (
            <ThreadPrimitive.Suggestion
              key={label}
              prompt={label}
              send
              clearComposer
              className="shrink-0 rounded-full border border-weave-ai/25 bg-weave-ai/10 px-2.5 py-1 text-[11px] text-[#D7D0FF] transition-colors hover:border-weave-ai/50 hover:bg-weave-ai/20 cursor-pointer"
            >
              {label}
            </ThreadPrimitive.Suggestion>
          ))}
        </div>

        {/* Composer */}
        <div className="px-3 pb-3">
          <ComposerPrimitive.Root
            className={cn(
              'rounded-xl border border-weave-line2 bg-[#15161A] p-2.5 transition-colors',
              'focus-within:border-weave-ai/70 focus-within:shadow-[0_0_0_3px_rgba(139,124,255,0.12)]'
            )}
          >
            <ComposerPrimitive.Input
              placeholder={t('editor.proposal.placeholder')}
              rows={2}
              className="max-h-28 w-full resize-none bg-transparent text-[12.5px] leading-relaxed text-weave-txt placeholder:text-weave-txt3 focus:outline-none"
            />
            <div className="mt-1.5 flex items-center justify-between">
              <span className="text-[10px] text-weave-txt3">Enter ↵ · Ctrl/⌘Z 可撤销</span>
              <ComposerPrimitive.Send
                aria-label={t('editor.proposal.send')}
                className="flex h-7 items-center gap-1 rounded-lg bg-gradient-to-br from-weave-ai to-[#6D5BF5] px-2.5 text-xs font-semibold text-white transition-all hover:brightness-110 disabled:opacity-40 cursor-pointer"
              >
                <ArrowUp size={14} />
              </ComposerPrimitive.Send>
            </div>
          </ComposerPrimitive.Root>
        </div>
      </ThreadPrimitive.Root>
    </div>
  );
}

export function WeaveAssistant({ projectId }: { projectId?: string }) {
  const { language } = useI18n();
  const langRef = useRef(language);
  langRef.current = language;
  const adapter = useMemo(() => createWeaveChatAdapter(() => ({ projectId, language: langRef.current })), [projectId]);
  const runtime = useLocalRuntime(adapter);

  return (
    <AssistantRuntimeProvider runtime={runtime}>
      <ThreadInner />
    </AssistantRuntimeProvider>
  );
}

export { ProposalCardView };
