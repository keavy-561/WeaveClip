import { beforeEach, describe, it, expect } from 'vitest';
import { useEditorStore } from '@/stores/editorStore';
import { buildMockChatPlan } from '@/utils/aiMockPlan';

describe('editorStore', () => {
  beforeEach(() => {
    useEditorStore.getState().resetDemo();
  });

  it('supports commit, undo and redo via Immer snapshots', () => {
    const s = useEditorStore.getState();
    const before = s.dsl.tracks.find((t) => t.id === 't1-caption')!.clips.length;
    s.addCaptionAtPlayhead('测试字幕 A');
    expect(useEditorStore.getState().dsl.tracks.find((t) => t.id === 't1-caption')!.clips.length).toBe(before + 1);

    useEditorStore.getState().undo();
    expect(useEditorStore.getState().dsl.tracks.find((t) => t.id === 't1-caption')!.clips.length).toBe(before);
    expect(useEditorStore.getState().future.length).toBe(1);

    useEditorStore.getState().redo();
    expect(useEditorStore.getState().dsl.tracks.find((t) => t.id === 't1-caption')!.clips.length).toBe(before + 1);
  });

  it('splits at playhead and deletes selected clip', () => {
    useEditorStore.getState().selectClip('clip-3');
    useEditorStore.getState().setPlayhead(10);
    const beforeCount = useEditorStore.getState().dsl.tracks.find((t) => t.id === 'v1-main')!.clips.length;
    const ok = useEditorStore.getState().splitAtPlayhead();
    expect(ok).toBe(true);
    expect(useEditorStore.getState().dsl.tracks.find((t) => t.id === 'v1-main')!.clips.length).toBe(beforeCount + 1);

    useEditorStore.getState().selectClip('clip-2');
    useEditorStore.getState().deleteSelectedClip();
    const ids = useEditorStore.getState().dsl.tracks.find((t) => t.id === 'v1-main')!.clips.map((c) => c.id);
    expect(ids).not.toContain('clip-2');
  });

  it('transient drag batches into a single undo entry', () => {
    const s = useEditorStore.getState();
    s.selectClip('clip-1');
    s.beginClipEdit();
    s.moveClipTransient('clip-1', 1.0);
    s.moveClipTransient('clip-1', 2.0);
    s.endClipEdit('拖动片段');
    expect(useEditorStore.getState().past.length).toBe(1);
    expect(useEditorStore.getState().dsl.tracks.find((t) => t.id === 'v1-main')!.clips.find((c) => c.id === 'clip-1')!.start).toBe(2);

    useEditorStore.getState().undo();
    expect(useEditorStore.getState().dsl.tracks.find((t) => t.id === 'v1-main')!.clips.find((c) => c.id === 'clip-1')!.start).toBe(0);
  });

  it('AI proposal lifecycle: register -> preview (no formal mutation) -> apply -> revert', () => {
    const state = useEditorStore.getState();
    const plan = buildMockChatPlan('去掉停顿，加上片头字幕', state.dsl, state.selectedClipId, 'zh');
    expect(plan.proposal).not.toBeNull();
    const proposal = plan.proposal!;

    useEditorStore.getState().registerProposal(proposal);
    const beforeLen = useEditorStore.getState().dsl.tracks.find((t) => t.id === 'v1-main')!.clips[0].duration;

    useEditorStore.getState().previewProposal(proposal.proposalId);
    // Formal dsl untouched while previewing
    expect(useEditorStore.getState().dsl.tracks.find((t) => t.id === 'v1-main')!.clips[0].duration).toBe(beforeLen);
    expect(useEditorStore.getState().proposalPreviewId).toBe(proposal.proposalId);

    useEditorStore.getState().applyProposal(proposal.proposalId);
    expect(useEditorStore.getState().proposalStatus[proposal.proposalId]).toBe('applied');
    expect(useEditorStore.getState().proposalPreviewId).toBeNull();
    const afterLen = useEditorStore.getState().dsl.tracks.find((t) => t.id === 'v1-main')!.clips[0].duration;
    expect(afterLen).toBeLessThan(beforeLen);

    useEditorStore.getState().undoProposal(proposal.proposalId);
    expect(useEditorStore.getState().proposalStatus[proposal.proposalId]).toBe('pending');
    expect(useEditorStore.getState().dsl.tracks.find((t) => t.id === 'v1-main')!.clips[0].duration).toBeCloseTo(beforeLen, 3);
  });
});
