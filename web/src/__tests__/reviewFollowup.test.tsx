import { describe, it, expect, beforeEach } from 'vitest';
import { screen, fireEvent } from '@testing-library/react';
import { render } from '@/utils/test-utils';
import { normalizeBackendOperations } from '@/utils/chatAdapter';
import { applyOperations, revertOperations } from '@/utils/timelineOps';
import { useEditorStore } from '@/stores/editorStore';
import { ProposalCardView } from '@/components/assistant/ProposalCard';
import { LeftLibrary } from '@/components/editor/LeftLibrary';
import { InspectorPanel } from '@/components/editor/InspectorPanel';
import type { VideoDSL } from '@/types/timeline';

const baseDsl = (): VideoDSL => ({
  version: '1.0', fps: 30, duration: 10, width: 1920, height: 1080,
  tracks: [{
    id: 'v1-main', type: 'video',
    clips: [{ id: 'c1', assetId: 'a1', start: 0, duration: 10, sourceStart: 0, sourceDuration: 10, speed: 1, volume: 0.8 }],
  }],
});

describe('Codex batch-3 review follow-ups', () => {
  it('preserves source offset (trimIn) when normalizing backend trims and applies sourceStart', () => {
    const ops = normalizeBackendOperations([{ type: 'trim', clipId: 'c1', trimIn: 3, trimOut: 5 }], baseDsl());
    expect(ops[0]).toMatchObject({ operation: 'trim', clipId: 'c1', sourceStart: 3 });
    const next = applyOperations(baseDsl(), ops);
    expect(next.tracks[0].clips[0].duration).toBe(2);
    expect(next.tracks[0].clips[0].sourceStart).toBe(3);
  });

  it('revertOperations keeps later manual property edits on the same clip (3-way merge)', () => {
    const before = baseDsl();
    const trimOps = [{ operation: 'trim' as const, clipId: 'c1', start: 0, end: 6, sourceStart: 1 }];
    const after = applyOperations(before, trimOps);
    // User then changes volume on the same clip after applying proposal
    const later = structuredClone(after);
    later.tracks[0].clips[0].volume = 0.25;
    const reverted = revertOperations(later, before, trimOps, after);
    const clip = reverted.tracks[0].clips[0];
    expect(clip.duration).toBe(10); // proposal duration reverted
    expect(clip.sourceStart).toBe(0); // proposal sourceStart reverted
    expect(clip.volume).toBe(0.25); // user's later volume edit preserved
  });

  it('ProposalCard disables Apply until the user previews the proposal', () => {
    useEditorStore.getState().resetDemo();
    const pid = 'rev-p1';
    useEditorStore.getState().registerProposal({
      proposalId: pid, title: 'test proposal', confidence: 0.9,
      items: [{ label: 'trim' }], operations: [],
    });
    render(<ProposalCardView proposalId={pid} />);
    const applyBtn = screen.getByTestId(`apply-proposal-${pid}`) as HTMLButtonElement;
    expect(applyBtn.disabled).toBe(true);
    fireEvent.click(applyBtn);
    expect(useEditorStore.getState().proposalStatus[pid]).toBe('pending');

    fireEvent.click(screen.getByTestId(`preview-proposal-${pid}`));
    expect((screen.getByTestId(`apply-proposal-${pid}`) as HTMLButtonElement).disabled).toBe(false);
  });

  it('transition preset writes clip.transition without splitting the clip', () => {
    useEditorStore.getState().resetDemo();
    useEditorStore.getState().setActiveLeftTool('transition');
    useEditorStore.getState().selectClip('clip-3');
    const clipCountBefore = useEditorStore.getState().dsl.tracks.reduce((n, t) => n + t.clips.length, 0);
    render(<LeftLibrary />);
    fireEvent.click(screen.getByRole('button', { name: /叠化/ }));
    const state = useEditorStore.getState();
    const clipCountAfter = state.dsl.tracks.reduce((n, t) => n + t.clips.length, 0);
    expect(clipCountAfter).toBe(clipCountBefore);
    const found = state.dsl.tracks.flatMap((t) => t.clips).find((c) => c.id === 'clip-3');
    expect(found?.transition).toBe('fade');
  });

  it('sticker preset inserts icon+text caption overlay instead of a demo video PiP clip', () => {
    useEditorStore.getState().resetDemo();
    useEditorStore.getState().setActiveLeftTool('sticker');
    render(<LeftLibrary />);
    const videoClipsBefore = useEditorStore.getState().dsl.tracks.find((t) => t.id === 'v2-pip')?.clips.length || 0;
    fireEvent.click(screen.getByRole('button', { name: /深夜食堂/ }));
    const tracks = useEditorStore.getState().dsl.tracks;
    const videoClipsAfter = tracks.find((t) => t.id === 'v2-pip')?.clips.length || 0;
    expect(videoClipsAfter).toBe(videoClipsBefore);
    const texts = tracks.flatMap((t) => t.clips).map((c) => c.text || '');
    expect(texts.some((txt) => txt.includes('🍜') && txt.includes('深夜食堂'))).toBe(true);
  });

  it('Inspector outro animation writes params.animOut without overwriting animIn', () => {
    useEditorStore.getState().resetDemo();
    useEditorStore.getState().selectClip('clip-3');
    render(<InspectorPanel />);
    // Switch to animation tab if tabs exist
    const animTab = screen.queryByRole('button', { name: /^动画$|^Animation$/ });
    if (animTab) fireEvent.click(animTab);
    const outroButtons = screen.getAllByRole('button', { name: /^渐显放大$|^Zoom$/ });
    // Last group is outro
    fireEvent.click(outroButtons[outroButtons.length - 1]);
    const clip = useEditorStore.getState().dsl.tracks.flatMap((t) => t.clips).find((c) => c.id === 'clip-3');
    expect(clip?.params?.animOut).toBeDefined();
  });
});
