import { Check, Eye, EyeOff, RotateCcw, Sparkles, X } from 'lucide-react';
import { makeAssistantDataUI, type DataMessagePartComponent } from '@assistant-ui/react';
import { useAppTranslation } from '@/hooks/useAppTranslation';
import { useEditorStore, type ProposalCardData } from '@/stores/editorStore';
import { TIMELINE_PROPOSAL_PART } from '@/utils/chatAdapter';
import { Button } from '@/components/ui/button';
import { cn } from '@/lib/utils';

export const ProposalCardView = ({ proposalId }: { proposalId: string }) => {
  const { t } = useAppTranslation();
  const proposal = useEditorStore((s) => s.proposals[proposalId]);
  const status = useEditorStore((s) => s.proposalStatus[proposalId] || 'pending');
  const previewing = useEditorStore((s) => s.proposalPreviewId === proposalId);
  const applyProposal = useEditorStore((s) => s.applyProposal);
  const undoProposal = useEditorStore((s) => s.undoProposal);
  const previewProposal = useEditorStore((s) => s.previewProposal);
  const discardProposal = useEditorStore((s) => s.discardProposal);
  const restoreProposal = useEditorStore((s) => s.restoreProposal);

  if (!proposal) return null;

  return (
    <div
      className={cn(
        'mt-2.5 w-full rounded-xl border bg-[#1D1B2B]/95 p-3 shadow-[0_6px_24px_rgba(0,0,0,0.25)] transition-colors',
        previewing ? 'border-weave-ai shadow-[0_0_0_1px_rgba(139,124,255,0.3)]' : 'border-weave-ai/35',
        status === 'applied' && 'border-weave-teal/35 bg-[#152322]',
        status === 'dismissed' && 'opacity-65'
      )}
      data-testid={`proposal-card-${proposalId}`}
    >
      <div className="flex items-center justify-between gap-2">
        <div className="flex items-center gap-1.5 text-[11px] font-semibold tracking-wider text-[#C7BFFF]">
          <Sparkles size={13} className="text-weave-ai" />
          {t('editor.proposal.badge')}
        </div>
        <span className="text-[10.5px] text-weave-txt3">
          {t('editor.proposal.confidence')} {Math.round(proposal.confidence * 100)}%
        </span>
      </div>

      <div className="mt-2 flex items-center justify-between gap-2">
        <h4 className="text-[13.5px] font-semibold text-weave-txt">{proposal.title}</h4>
        {proposal.savedLabel && (
          <span className="rounded bg-weave-teal/15 px-1.5 py-0.5 font-mono text-[11px] font-semibold text-weave-teal tabular-nums">
            {proposal.savedLabel}
          </span>
        )}
      </div>

      <ul className="mt-2.5 space-y-1.5">
        {proposal.items.map((item, idx) => (
          <li key={`${proposalId}-item-${idx}`} className="flex items-center justify-between gap-2 text-[12px] text-weave-txt2">
            <span className="flex min-w-0 items-center gap-1.5">
              <span className="h-1.5 w-1.5 shrink-0 rounded-full bg-weave-ai" />
              <span className="truncate">{item.label}</span>
            </span>
            <span className="flex shrink-0 items-center gap-1.5">
              {item.delta && <span className="font-mono text-[11px] text-weave-teal tabular-nums">{item.delta}</span>}
              {item.tag && <span className="rounded bg-white/5 px-1.5 py-0.5 text-[10px] text-weave-txt3">{item.tag}</span>}
            </span>
          </li>
        ))}
      </ul>

      {status === 'pending' && (
        <div className="mt-3 flex items-center gap-2">
          <Button
            size="sm"
            variant="outline"
            className={cn('flex-1 border-weave-ai/30 bg-weave-ai/10 text-[#D7D0FF] hover:bg-weave-ai/20', previewing && 'border-weave-ai bg-weave-ai/25 text-white')}
            onClick={() => previewProposal(proposalId)}
            data-testid={`preview-proposal-${proposalId}`}
          >
            {previewing ? <EyeOff size={13} /> : <Eye size={13} />}
            {previewing ? t('editor.proposal.previewing') : t('editor.proposal.preview')}
          </Button>
          <Button
            size="sm"
            variant="ai"
            className="flex-1"
            disabled={!previewing}
            title={previewing ? undefined : t('editor.proposal.previewFirstHint')}
            onClick={() => { if (previewing) applyProposal(proposalId); }}
            data-testid={`apply-proposal-${proposalId}`}
          >
            <Check size={13} />
            {t('editor.proposal.apply')}
          </Button>
        </div>
      )}

      {status === 'applied' && (
        <div className="mt-3 space-y-2">
          <div className="flex items-center justify-between rounded-md border border-weave-teal/30 bg-weave-teal/10 px-2.5 py-1.5 text-[11.5px] text-weave-teal">
            <span className="flex items-center gap-1.5"><Check size={13} />{t('editor.proposal.applied')}</span>
            <button type="button" onClick={() => undoProposal(proposalId)} className="flex items-center gap-1 font-medium hover:underline cursor-pointer">
              <RotateCcw size={11} />
              {t('editor.proposal.undoApply')}
            </button>
          </div>
        </div>
      )}

      {status === 'dismissed' && (
        <div className="mt-3 flex items-center justify-between text-[11.5px] text-weave-txt3">
          <span className="flex items-center gap-1"><X size={12} />{t('editor.proposal.dismissed')}</span>
          <button type="button" onClick={() => restoreProposal(proposalId)} className="text-weave-ai hover:underline cursor-pointer">{t('editor.proposal.restore')}</button>
        </div>
      )}

      {status === 'pending' && (
        <div className="mt-2 flex items-center justify-between gap-2">
          <p className="text-[10.5px] leading-relaxed text-weave-txt3">{t('editor.proposal.footnote')}</p>
          <button
            type="button"
            onClick={() => discardProposal(proposalId)}
            className="shrink-0 text-[10.5px] text-weave-txt3 hover:text-weave-txt2 cursor-pointer"
          >
            {t('editor.proposal.dismiss')}
          </button>
        </div>
      )}
    </div>
  );
};

export const ProposalDataRenderer: DataMessagePartComponent<ProposalCardData> = ({ data }) => {
  if (!data?.proposalId) return null;
  return <ProposalCardView proposalId={data.proposalId} />;
};

export const ProposalDataUI = makeAssistantDataUI<ProposalCardData>({
  name: TIMELINE_PROPOSAL_PART,
  render: ProposalDataRenderer,
});
