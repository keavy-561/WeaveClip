import { describe, it, expect, vi, afterEach } from 'vitest';
import { screen, fireEvent, waitFor } from '@testing-library/react';
import { render } from '@/utils/test-utils';
import { renderService } from '@/services/generateService';
import { timelineService } from '@/services/timelineService';
import { useEditorStore } from '@/stores/editorStore';
import { ExportDrawer } from '@/components/editor/ExportDrawer';

/** 双渲染模式（WO17）：默认快速、特效成本提示、记住上次选择、mode 入参、warnings 逐条展示。 */
describe('render mode selection (WO17)', () => {
  afterEach(() => {
    vi.unstubAllEnvs();
    vi.restoreAllMocks();
    localStorage.clear();
    useEditorStore.getState().setExportOpen(false);
  });

  const setupReal = () => {
    vi.stubEnv('VITE_API_MODE', 'real');
    useEditorStore.getState().resetDemo();
    vi.spyOn(timelineService, 'save').mockResolvedValue({ version: 2 } as never);
  };

  it('defaults to fast mode, shows cost notice only for effects, persists choice and sends mode', async () => {
    setupReal();
    const startSpy = vi.spyOn(renderService, 'start').mockResolvedValue({ renderId: 71, status: 'rendering' } as never);
    vi.spyOn(renderService, 'status').mockResolvedValue({ renderId: 71, status: 'completed', progress: 100, mode: 'effects', warnings: ['clip c1: animation "pop" is a fast-mode ASS effect and is not rendered'] } as never);

    useEditorStore.getState().setExportOpen(true);
    render(<ExportDrawer projectId="66" />);

    // 默认快速模式：无成本提示
    expect(screen.getByTestId('render-mode-fast').className).toContain('border-weave-teal');
    expect(screen.queryByTestId('effects-cost-notice')).toBeNull();

    // 选特效模式：成本提示出现 + localStorage 记忆
    fireEvent.click(screen.getByTestId('render-mode-effects'));
    expect(screen.getByTestId('effects-cost-notice')).toBeTruthy();
    expect(localStorage.getItem('weaveclip-render-mode')).toBe('effects');

    fireEvent.click(screen.getByRole('button', { name: /开始导出|Start export/i }));
    await waitFor(() => expect(startSpy).toHaveBeenCalledTimes(1), { timeout: 4000 });
    expect(startSpy.mock.calls[0][1]).toMatchObject({ mode: 'effects' });

    // 完成后逐条展示引擎告警
    await waitFor(() => expect(screen.getByTestId('export-warnings')).toBeTruthy(), { timeout: 4000 });
    expect(screen.getByTestId('export-warnings').textContent).toContain('animation "pop"');
  });

  it('remembers effects choice across drawer mounts and can switch back to fast', async () => {
    setupReal();
    localStorage.setItem('weaveclip-render-mode', 'effects');
    const startSpy = vi.spyOn(renderService, 'start').mockResolvedValue({ renderId: 72, status: 'rendering' } as never);
    vi.spyOn(renderService, 'status').mockResolvedValue({ renderId: 72, status: 'rendering', progress: 10 } as never);

    useEditorStore.getState().setExportOpen(true);
    render(<ExportDrawer projectId="66" />);
    expect(screen.getByTestId('render-mode-effects').className).toContain('border-weave-teal');
    expect(screen.getByTestId('effects-cost-notice')).toBeTruthy();

    // 切回快速：提示消失、记忆更新、start 带 fast
    fireEvent.click(screen.getByTestId('render-mode-fast'));
    expect(screen.queryByTestId('effects-cost-notice')).toBeNull();
    expect(localStorage.getItem('weaveclip-render-mode')).toBe('fast');
    fireEvent.click(screen.getByRole('button', { name: /开始导出|Start export/i }));
    await waitFor(() => expect(startSpy).toHaveBeenCalledTimes(1), { timeout: 4000 });
    expect(startSpy.mock.calls[0][1]).toMatchObject({ mode: 'fast' });
  });

  it('shows backend 503 message when effects renderer is unavailable', async () => {
    setupReal();
    localStorage.setItem('weaveclip-render-mode', 'effects');
    const err = Object.assign(new Error('Request failed with status code 503'), {
      response: { data: { message: 'effects renderer unavailable: chromium-headless-shell not installed; use fast mode or install the effects-renderer dependencies' } },
    });
    vi.spyOn(renderService, 'start').mockRejectedValue(err);

    useEditorStore.getState().setExportOpen(true);
    render(<ExportDrawer projectId="66" />);
    fireEvent.click(screen.getByRole('button', { name: /开始导出|Start export/i }));
    await waitFor(() => expect(screen.getByTestId('export-status-box').textContent).toContain('chromium-headless-shell'), { timeout: 4000 });
  });
});
