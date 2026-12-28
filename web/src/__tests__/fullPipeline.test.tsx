import { describe, it, expect, vi, afterEach } from 'vitest';
import { screen, fireEvent, waitFor } from '@testing-library/react';
import { render } from '@/utils/test-utils';
import { frontToBackend, backendToFront } from '@/utils/dslAdapter';
import { normalizeBackendOperations } from '@/utils/chatAdapter';
import { applyOperations, revertOperations } from '@/utils/timelineOps';
import { renderService } from '@/services/generateService';
import { timelineService } from '@/services/timelineService';
import { useEditorStore } from '@/stores/editorStore';
import { InspectorPanel } from '@/components/editor/InspectorPanel';
import { ExportDrawer } from '@/components/editor/ExportDrawer';
import { PreviewStage } from '@/components/editor/PreviewStage';

const getClip = (id: string) => {
  for (const tr of useEditorStore.getState().dsl.tracks) {
    const c = tr.clips.find((x) => x.id === id);
    if (c) return c;
  }
  return undefined;
};

describe('full real pipeline: params roundtrip, inspector switches, multi-format export, preview parity', () => {
  afterEach(() => {
    vi.unstubAllEnvs();
    vi.restoreAllMocks();
    useEditorStore.getState().setExportOpen(false);
  });

  it('frontToBackend <-> backendToFront roundtrips params, caption style, and speed-aware trimOut', () => {
    const front = {
      version: '1.0',
      fps: 30,
      duration: 10,
      width: 1920,
      height: 1080,
      tracks: [
        {
          id: 'v1-main',
          type: 'video' as const,
          clips: [{
            id: 'c1', assetId: '1', start: 0, duration: 3, sourceStart: 2, speed: 2,
            params: { scale: 120, posX: 30, rotate: -8, opacity: 85, denoise: true, interp: true, pitch: false, cutout: true, cutoutColor: 'FF00FF' },
          }],
        },
        {
          id: 't1-caption',
          type: 'caption' as const,
          clips: [{
            id: 'cap1', start: 0, duration: 3, text: '你好字幕',
            style: { font: 'Noto Sans CJK SC', size: 28, color: '#2DD4BF', position: 'top' as const, animation: 'none' as const },
          }],
        },
      ],
    };
    const backend = frontToBackend(front) as { tracks: Array<{ type: string; clips: Array<Record<string, unknown>> }> };
    const bc = backend.tracks[0].clips[0];
    expect(bc.trimIn).toBe(2);
    expect(bc.trimOut).toBe(8); // 2 + 3s * 2x speed
    expect(bc.end).toBe(3); // 时间线播放时长仍为 3s
    expect(bc.params).toMatchObject({ denoise: true, pitch: false, cutout: true });

    const restored = backendToFront(backend);
    const rc = restored.tracks[0].clips[0];
    expect(rc.params).toMatchObject({ scale: 120, posX: 30, denoise: true, interp: true, pitch: false, cutoutColor: 'FF00FF' });
    expect(restored.tracks[1].clips[0].style).toMatchObject({ size: 28, color: '#2DD4BF', position: 'top' });
  });

  it('InspectorPanel denoise / interp / pitch switches persist into clip.params (not local useState)', () => {
    useEditorStore.getState().resetDemo();
    const mainTrack = useEditorStore.getState().dsl.tracks.find((t) => t.id === 'v1-main')!;
    const clipId = mainTrack.clips[0].id;
    useEditorStore.getState().selectClip(clipId);
    render(<InspectorPanel />);

    // Audio tab -> denoise
    fireEvent.click(screen.getByRole('button', { name: /^(音频|Audio)$/ }));
    const denoiseSwitch = screen.getByRole('switch', { name: /人声降噪|Voice denoise/i });
    const initial = denoiseSwitch.getAttribute('aria-checked') === 'true' || denoiseSwitch.getAttribute('data-state') === 'checked';
    fireEvent.click(denoiseSwitch);
    expect(Boolean(getClip(clipId)?.params?.denoise)).toBe(!initial);

    // Speed tab -> interp & pitch
    fireEvent.click(screen.getByRole('button', { name: /^(变速|Speed)$/ }));
    const interpSwitch = screen.getByRole('switch', { name: /智能补帧|Optical flow/i });
    fireEvent.click(interpSwitch);
    expect(getClip(clipId)?.params?.interp).toBe(true);

    const pitchSwitch = screen.getByRole('switch', { name: /保持音调|Keep pitch/i });
    fireEvent.click(pitchSwitch);
    expect(getClip(clipId)?.params?.pitch).toBe(false);
  });

  it('ExportDrawer submits user-chosen webm format and quality to real render API', async () => {
    vi.stubEnv('VITE_API_MODE', 'real');
    vi.spyOn(timelineService, 'save').mockResolvedValue({ version: 2 } as never);
    const startSpy = vi.spyOn(renderService, 'start').mockImplementation(async () => ({ renderId: 77, status: 'rendering' }) as never);
    vi.spyOn(renderService, 'status').mockResolvedValue({ renderId: 77, status: 'completed', progress: 100, downloadPath: '/api/renders/77/download' } as never);

    useEditorStore.getState().resetDemo();
    useEditorStore.setState({ dsl: { ...useEditorStore.getState().dsl, width: 1920, height: 1080 } });
    useEditorStore.getState().setExportOpen(true);
    render(<ExportDrawer projectId="66" />);

    // webm 按钮在 real 模式下不再被禁用
    const webmBtn = screen.getByRole('button', { name: /^webm$/i });
    expect(webmBtn).not.toBeDisabled();
    fireEvent.click(webmBtn);
    fireEvent.click(screen.getByRole('button', { name: /^(开始导出|Start export)$/i }));

    await waitFor(() => expect(startSpy).toHaveBeenCalledTimes(1), { timeout: 4000 });
    expect(startSpy.mock.calls[0][1]).toMatchObject({ format: 'webm', resolution: '1920x1080', quality: 'high' });
  });

  it('normalizeBackendOperations + applyOperations + revertOperations handle adjust_color and set_transition', () => {
    useEditorStore.getState().resetDemo();
    const base = useEditorStore.getState().dsl;
    const targetId = base.tracks.find((t) => t.id === 'v1-main')!.clips[0].id;
    const ops = normalizeBackendOperations([
      { type: 'adjust_color', clipId: targetId, brightness: 14, contrast: 20 },
      { type: 'set_transition', clipId: targetId, transition: 'wipeleft' },
      { type: 'change_volume', clipId: targetId, volume: 0.5 },
    ], base);
    expect(ops).toHaveLength(3);

    const modified = applyOperations(base, ops);
    const modifiedClip = modified.tracks.flatMap((t) => t.clips).find((c) => c.id === targetId)!;
    expect(modifiedClip.brightness).toBe(14);
    expect(modifiedClip.contrast).toBe(20);
    expect(modifiedClip.transition).toBe('wipeleft');
    expect(modifiedClip.volume).toBe(0.5);

    const reverted = revertOperations(modified, base, ops, modified);
    const revertedClip = reverted.tracks.flatMap((t) => t.clips).find((c) => c.id === targetId)!;
    expect(revertedClip.brightness).toBe(base.tracks.flatMap((t) => t.clips).find((c) => c.id === targetId)!.brightness);
    expect(revertedClip.transition).toBeUndefined();
  });

  it('PreviewStage positions and sizes PiP from params.scale / posX to match backend overlay', () => {
    useEditorStore.getState().resetDemo();
    const dsl = useEditorStore.getState().dsl;
    useEditorStore.setState({
      playhead: 1,
      dsl: {
        ...dsl,
        tracks: dsl.tracks.map((tr) => {
          if (tr.id === 'v2-pip') {
            return { ...tr, clips: [{ id: 'pip1', assetId: tr.clips[0]?.assetId || '1', start: 0, duration: 5, params: { scale: 50, posX: 192, posY: 0, opacity: 80 } }] };
          }
          return tr;
        }),
      },
    });
    render(<PreviewStage />);
    const pip = screen.getByTestId('pip-overlay');
    // scale=50% -> 24% * 0.5 = 12% 宽；itemIndex 偶数 -> 右上 left = 100 - 12 - 6 + 192/1920*100 = 92%
    expect(pip.style.width).toBe('12%');
    expect(pip.style.left).toBe('92%');
    expect(pip.style.opacity).toBe('0.8');
  });
});
