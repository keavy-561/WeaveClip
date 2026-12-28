import { beforeEach, afterEach, describe, it, expect } from 'vitest';
import { fireEvent, screen, waitFor } from '@testing-library/react';
import { render } from '@/utils/test-utils';
import { WeaveAssistant } from '@/components/assistant/WeaveAssistant';
import { useEditorStore } from '@/stores/editorStore';
import i18n from '@/locales/i18n';

describe('WeaveAssistant (assistant-ui integration)', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('zh');
    useEditorStore.getState().resetDemo();
  });

  afterEach(async () => {
    await i18n.changeLanguage('zh');
  });

  it('streams AI proposal via custom adapter, renders proposal card and applies it to timeline', async () => {
    render(<WeaveAssistant projectId="demo-tokyo" />);
    expect(screen.getByTestId('weave-assistant-panel')).toBeTruthy();

    const beforePast = useEditorStore.getState().past.length;
    const beforeFirstDur = useEditorStore.getState().dsl.tracks.find((t) => t.id === 'v1-main')!.clips[0].duration;

    // Click built-in ThreadPrimitive.Suggestion chip
    const chip = screen.getByRole('button', { name: '去掉开头停顿' });
    fireEvent.click(chip);

    // Wait for assistant-ui data part + registered ProposalDataUI to render our card
    const proposalId = await waitFor(() => {
      const ids = Object.keys(useEditorStore.getState().proposals);
      const appliedDom = document.querySelector('[data-testid^="proposal-card-"]');
      expect(appliedDom).toBeTruthy();
      return ids[0];
    }, { timeout: 6000 });

    expect(useEditorStore.getState().proposalStatus[proposalId]).toBe('pending');

    // Click preview -> previewProposalId set without touching formal dsl
    const previewBtn = await screen.findByTestId(`preview-proposal-${proposalId}`);
    fireEvent.click(previewBtn);
    expect(useEditorStore.getState().proposalPreviewId).toBe(proposalId);
    expect(useEditorStore.getState().dsl.tracks.find((t) => t.id === 'v1-main')!.clips[0].duration).toBe(beforeFirstDur);

    // Click apply -> writes timeline via native EditingOperation and records undo history
    fireEvent.click(screen.getByTestId(`apply-proposal-${proposalId}`));
    await waitFor(() => {
      expect(useEditorStore.getState().proposalStatus[proposalId]).toBe('applied');
    });
    expect(useEditorStore.getState().proposalPreviewId).toBeNull();
    expect(useEditorStore.getState().past.length).toBe(beforePast + 1);
    expect(useEditorStore.getState().dsl.tracks.find((t) => t.id === 'v1-main')!.clips[0].duration).toBeLessThan(beforeFirstDur);
  }, 12000);
});
