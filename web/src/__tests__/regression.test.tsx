import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';
import { fireEvent, screen, act } from '@testing-library/react';
import { createDefaultDSL } from '@/data/mockProject';
import { useEditorStore } from '@/stores/editorStore';
import { applyOperations } from '@/utils/timelineOps';
import { normalizeBackendOperations } from '@/utils/chatAdapter';
import type { EditingOperation } from '@/types/timeline';
import { render } from '@/utils/test-utils';
import { LeftLibrary } from '@/components/editor/LeftLibrary';
import { ExportDrawer } from '@/components/editor/ExportDrawer';

const findMainClips = () => useEditorStore.getState().dsl.tracks.find((t) => t.id === 'v1-main')!.clips;

describe('Codex review regression fixes', () => {
  beforeEach(() => {
    useEditorStore.getState().resetDemo();
    useEditorStore.setState({ selectedClipId: 'clip-3', proposalStatus: {}, proposals: {} });
  });

  afterEach(() => {
    vi.unstubAllEnvs();
    vi.restoreAllMocks();
  });

  it('slider drag with repeated beginClipEdit keeps the initial snapshot for one undo', () => {
    const s = useEditorStore.getState();
    const clipBefore = findMainClips().find((c) => c.id === 'clip-3')!;
    const beforeBrightness = clipBefore.brightness ?? 0;
    const pastBefore = useEditorStore.getState().past.length;

    s.beginClipEdit();
    s.updateSelectedClipTransient({ brightness: beforeBrightness + 10 });
    s.beginClipEdit();
    s.updateSelectedClipTransient({ brightness: beforeBrightness + 25 });
    s.beginClipEdit();
    s.updateSelectedClipTransient({ brightness: beforeBrightness + 40 });
    useEditorStore.getState().endClipEdit('亮度调整');

    expect(useEditorStore.getState().past.length).toBe(pastBefore + 1);
    useEditorStore.getState().undo();
    expect(findMainClips().find((c) => c.id === 'clip-3')!.brightness ?? 0).toBe(beforeBrightness);
  });

  it('changing speed from inspector also updates clip duration, and one undo restores both', () => {
    const durBefore = findMainClips().find((c) => c.id === 'clip-3')!.duration;
    const pastBefore = useEditorStore.getState().past.length;

    useEditorStore.getState().beginClipEdit();
    useEditorStore.getState().updateSelectedClipTransient({ speed: 2 });
    useEditorStore.getState().endClipEdit('变速');

    const after = findMainClips().find((c) => c.id === 'clip-3')!;
    expect(after.speed).toBe(2);
    expect(after.duration).toBeCloseTo(durBefore / 2, 2);

    useEditorStore.getState().undo();
    const restored = findMainClips().find((c) => c.id === 'clip-3')!;
    expect(restored.speed).not.toBe(2);
    expect(restored.duration).toBeCloseTo(durBefore, 2);
    expect(useEditorStore.getState().past.length).toBe(pastBefore);
  });

  it('left-trim on a 2x clip advances sourceStart by removed timeline duration times speed', () => {
    // set clip-1 speed to 2x via pure op: clip-1 starts at 0 with sourceStart 0
    let dsl = createDefaultDSL();
    dsl = applyOperations(dsl, [{ operation: 'change_speed', clipId: 'clip-1', speed: 2 }]);
    useEditorStore.setState({ dsl, past: [] });

    useEditorStore.getState().beginClipEdit();
    const before = findMainClips().find((c) => c.id === 'clip-1')!;
    useEditorStore.getState().trimClipTransient('clip-1', before.duration - 1, 'left');
    useEditorStore.getState().endClipEdit('左修剪');

    const after = findMainClips().find((c) => c.id === 'clip-1')!;
    expect(after.duration).toBeCloseTo(before.duration - 1, 2);
    expect(after.sourceStart).toBeCloseTo((before.sourceStart ?? 0) + 2, 2);
  });

  it('undoProposal on latest edit uses standard undo stack (supports redo)', () => {
    const pastBefore = useEditorStore.getState().past.length;
    useEditorStore.getState().registerProposal({
      proposalId: 'p1',
      title: 'delete clip-4',
      items: [],
      confidence: 0.9,
      operations: [{ operation: 'delete', clipId: 'clip-4' } as EditingOperation],
    });
    useEditorStore.getState().applyProposal('p1');
    expect(findMainClips().some((c) => c.id === 'clip-4')).toBe(false);
    expect(useEditorStore.getState().past.length).toBe(pastBefore + 1);

    useEditorStore.getState().undoProposal('p1');
    expect(findMainClips().some((c) => c.id === 'clip-4')).toBe(true);
    expect(useEditorStore.getState().past.length).toBe(pastBefore);
    expect(useEditorStore.getState().future.length).toBe(1);

    useEditorStore.getState().redo();
    expect(findMainClips().some((c) => c.id === 'clip-4')).toBe(false);
  });

  it('undoProposal after later edits preserves later edits and keeps history consistent', () => {
    useEditorStore.getState().registerProposal({
      proposalId: 'p2',
      title: 'delete clip-4',
      items: [],
      confidence: 0.9,
      operations: [{ operation: 'delete', clipId: 'clip-4' } as EditingOperation],
    });
    useEditorStore.getState().applyProposal('p2');
    // later manual edit on a different clip
    useEditorStore.getState().selectClip('clip-1');
    useEditorStore.getState().updateSelectedClip({ volume: 0.33 }, '调音量');
    expect(findMainClips().some((c) => c.id === 'clip-4')).toBe(false);

    useEditorStore.getState().undoProposal('p2');
    // proposal reverted, later edit kept
    expect(findMainClips().some((c) => c.id === 'clip-4')).toBe(true);
    expect(findMainClips().find((c) => c.id === 'clip-1')!.volume).toBeCloseTo(0.33);
  });

  it('normalizeBackendOperations converts Go `type` payload into effective EditingOperations', () => {
    const dsl = createDefaultDSL();
    const raw = [
      { type: 'trim', clipId: 'clip-1', trimIn: 0, trimOut: 2 },
      { type: 'add_caption', clipId: 'clip-1', caption: '来自后端' },
      { type: 'change_music', assetId: 'bgm-2' },
      { type: 'delete', clipId: 'clip-4' },
    ];
    const ops = normalizeBackendOperations(raw, dsl);
    expect(ops.length).toBe(4);
    expect(ops.every((o) => typeof o.operation === 'string')).toBe(true);
    const next = applyOperations(dsl, ops);
    expect(next.tracks.flatMap((t) => t.clips).some((c) => c.text === '来自后端')).toBe(true);
    expect(next.tracks.find((t) => t.type === 'audio')!.clips[0].assetId).toBe('bgm-2');
  });

  it('imported audio appears in audio panel and can replace music', async () => {
    useEditorStore.getState().setActiveLeftTool('audio');
    render(<LeftLibrary />);
    expect(screen.getByTestId('audio-card-bgm-1')).toBeTruthy();

    act(() => {
      useEditorStore.getState().addLocalAssets([
        {
          id: 'local-audio-test',
          projectId: 'local',
          type: 'audio',
          storagePath: '',
          fileName: 'my-voice.mp3',
          fileSize: 1234,
          duration: 12,
          width: null,
          height: null,
          thumbnailUrl: null,
          fps: null,
          codec: 'AAC',
          playbackUrl: 'blob:test',
          transcript: null,
          metadata: { tags: ['本地导入'] },
          analysis: null,
          createdAt: new Date().toISOString(),
        },
      ]);
    });

    expect(screen.getByTestId('audio-card-local-audio-test')).toBeTruthy();
    const card = screen.getByTestId('audio-card-local-audio-test');
    const buttons = Array.from(card.querySelectorAll('button'));
    // 最后一个按钮是“设为背景音乐”，点击后 A1 配乐轨 assetId 变为导入音频 id
    fireEvent.click(buttons[buttons.length - 1]);
    const audioTrack = useEditorStore.getState().dsl.tracks.find((tr) => tr.type === 'audio')!;
    expect(audioTrack.clips[0].assetId).toBe('local-audio-test');
  });

  it('export drawer stops polling on failed status and shows failure message', async () => {
    vi.useFakeTimers();
    vi.stubEnv('VITE_API_MODE', 'real');
    const gen = await import('@/services/generateService');
    const { timelineService } = await import('@/services/timelineService');
    vi.spyOn(timelineService, 'save').mockResolvedValue({ version: 2 } as never);
    vi.spyOn(gen.renderService, 'start').mockResolvedValue({ renderId: 99, status: 'pending' });
    vi.spyOn(gen.renderService, 'status').mockResolvedValue({ status: 'failed', progress: 20, error: 'FFmpeg codec error' });

    useEditorStore.getState().setExportOpen(true);
    render(<ExportDrawer projectId="1" />);
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: /开始导出/ }));
    });
    await act(async () => {
      await vi.advanceTimersByTimeAsync(1500);
    });
    expect(screen.getByTestId('export-status-box').textContent).toContain('FFmpeg codec error');
    expect(gen.renderService.status).toHaveBeenCalledTimes(1);
    vi.useRealTimers();
  });

  it('export drawer downloads real downloadUrl on completion instead of sample image', async () => {
    vi.useFakeTimers();
    vi.stubEnv('VITE_API_MODE', 'real');
    const gen = await import('@/services/generateService');
    const { timelineService } = await import('@/services/timelineService');
    vi.spyOn(timelineService, 'save').mockResolvedValue({ version: 2 } as never);
    vi.spyOn(gen.renderService, 'start').mockResolvedValue({ renderId: 77, status: 'rendering' });
    vi.spyOn(gen.renderService, 'status').mockResolvedValue({ status: 'completed', progress: 100, downloadUrl: 'https://cdn.example.com/renders/77.mp4' });
    const downloadSpy = vi.spyOn(gen.renderService, 'download').mockResolvedValue(new Blob(['mp4'], { type: 'video/mp4' }));
    const origCreateObjectURL = URL.createObjectURL;
    URL.createObjectURL = vi.fn(() => 'blob:mock-mp4');
    URL.revokeObjectURL = vi.fn();
    const openSpy = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {});

    try {
      useEditorStore.getState().setExportOpen(true);
      render(<ExportDrawer projectId="1" />);
      await act(async () => {
        fireEvent.click(screen.getByRole('button', { name: /开始导出/ }));
      });
      await act(async () => {
        await vi.advanceTimersByTimeAsync(1500);
      });
      expect(screen.getByTestId('export-download-btn').textContent).toContain('下载成片视频');
      await act(async () => {
        fireEvent.click(screen.getByTestId('export-download-btn'));
        await Promise.resolve();
        await Promise.resolve();
      });
      expect(downloadSpy).toHaveBeenCalledWith('77');
      expect(openSpy).toHaveBeenCalled();
    } finally {
      URL.createObjectURL = origCreateObjectURL;
      vi.useRealTimers();
    }
  });
});
