import { describe, it, expect, vi, afterEach } from 'vitest';
import { screen, fireEvent, waitFor } from '@testing-library/react';
import { render } from '@/utils/test-utils';
import { resolveExportDimensions } from '@/utils/renderExport';
import { createWeaveChatAdapter } from '@/utils/chatAdapter';
import { chatService, renderService } from '@/services/generateService';
import { timelineService } from '@/services/timelineService';
import { projectService } from '@/services/projectService';
import { useEditorStore } from '@/stores/editorStore';
import { ExportDrawer } from '@/components/editor/ExportDrawer';
import { HomePage } from '@/pages/Home';

const sseResponse = (body: string): Response =>
  new Response(body, { status: 200, headers: { 'Content-Type': 'text/event-stream; charset=utf-8' } });

describe('real export, SSE chat stream, and home drafts', () => {
  afterEach(() => {
    vi.unstubAllEnvs();
    vi.restoreAllMocks();
    localStorage.clear();
  });

  it('resolveExportDimensions computes even WxH from canvas aspect ratio', () => {
    expect(resolveExportDimensions('1080p', 1920, 1080)).toBe('1920x1080');
    expect(resolveExportDimensions('1080p', 1080, 1920)).toBe('1080x1920');
    expect(resolveExportDimensions('720p', 1920, 1080)).toBe('1280x720');
    expect(resolveExportDimensions('1080p', 1080, 1080)).toBe('1080x1080');
  });

  it('chatAdapter consumes SSE deltas progressively and emits a proposal with dryRun:true stream:true', async () => {
    vi.stubEnv('VITE_API_MODE', 'real');
    localStorage.setItem('weaveclip-token', 'jwt-test');
    useEditorStore.getState().resetDemo();
    useEditorStore.setState({ projectId: '88' });
    const sseBody = [
      'event: status\ndata: {"type":"status","stage":"analyzing"}\n\n',
      'event: delta\ndata: {"type":"delta","content":"建议修剪"}\n\n',
      'event: delta\ndata: {"type":"delta","content":"前段停顿"}\n\n',
      'event: result\ndata: {"type":"result","message":"建议修剪前段停顿","operations":[{"type":"trim","clipId":"clip-3","trimIn":1,"trimOut":4}]}\n\n',
      'event: done\ndata: {"type":"done"}\n\n',
    ].join('');
    const fetchSpy = vi.fn().mockResolvedValue(sseResponse(sseBody));
    vi.stubGlobal('fetch', fetchSpy);
    const sendSpy = vi.spyOn(chatService, 'send');

    const adapter = createWeaveChatAdapter(() => ({ projectId: '88', language: 'zh' }));
    const texts: string[] = [];
    for await (const part of adapter.run({
      messages: [{ role: 'user', content: [{ type: 'text', text: '修剪停顿' }] }],
      abortSignal: new AbortController().signal,
    } as never)) {
      const t = part.content.find((p) => p.type === 'text');
      if (t && t.type === 'text') texts.push(t.text);
    }
    expect(fetchSpy).toHaveBeenCalledTimes(1);
    const body = JSON.parse(String(fetchSpy.mock.calls[0][1]?.body));
    expect(body).toMatchObject({ dryRun: true, stream: true, message: '修剪停顿' });
    expect(String((fetchSpy.mock.calls[0][1]?.headers as Record<string, string>).Authorization)).toContain('jwt-test');
    expect(texts).toContain('建议修剪');
    expect(texts[texts.length - 1]).toBe('建议修剪前段停顿');
    expect(sendSpy).not.toHaveBeenCalled();
    const proposal = Object.values(useEditorStore.getState().proposals).pop();
    expect(proposal?.operations[0]).toMatchObject({ operation: 'trim', sourceStart: 1 });
  });

  it('streamChat falls back to JSON send when server returns JSON instead of SSE', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response('{"message":"ok","operations":[]}', { status: 200, headers: { 'Content-Type': 'application/json' } })));
    const sendSpy = vi.spyOn(chatService, 'send').mockResolvedValue({ message: 'json fallback', operations: [] } as never);
    const events: unknown[] = [];
    for await (const ev of chatService.streamChat('42', { message: 'hi', dryRun: true })) events.push(ev);
    expect(sendSpy).toHaveBeenCalledWith('42', { message: 'hi', dryRun: true });
    expect(events).toEqual([{ type: 'result', reply: 'json fallback', rawOperations: [] }]);
  });

  it('ExportDrawer saves latest timeline before starting real render with WxH and mp4 format', async () => {
    vi.stubEnv('VITE_API_MODE', 'real');
    const callOrder: string[] = [];
    const saveSpy = vi.spyOn(timelineService, 'save').mockImplementation(async () => {
      callOrder.push('save');
      return { version: 2 } as never;
    });
    const startSpy = vi.spyOn(renderService, 'start').mockImplementation(async (_pid, body) => {
      callOrder.push(`start:${body.resolution}:${body.format}`);
      return { renderId: 55, status: 'rendering' } as never;
    });
    vi.spyOn(renderService, 'status').mockResolvedValue({ renderId: 55, status: 'completed', progress: 100, downloadPath: '/api/renders/55/download' } as never);

    useEditorStore.getState().resetDemo();
    useEditorStore.setState({ dsl: { ...useEditorStore.getState().dsl, width: 1920, height: 1080 } });
    useEditorStore.getState().setExportOpen(true);
    render(<ExportDrawer projectId="66" />);
    fireEvent.click(screen.getByRole('button', { name: /开始导出|Start export/i }));
    await waitFor(() => expect(screen.getByTestId('export-status-box').textContent).toContain('导出') || expect(renderService.status).toBeDefined(), { timeout: 4000 }).catch(() => {});
    await waitFor(() => expect(startSpy).toHaveBeenCalledTimes(1), { timeout: 4000 });
    expect(saveSpy).toHaveBeenCalledTimes(1);
    expect(startSpy.mock.calls[0][1]).toMatchObject({ format: 'mp4', resolution: '1920x1080', fps: 30 });
    expect(callOrder[0]).toBe('save');
    expect(callOrder[1]).toBe('start:1920x1080:mp4');
    await waitFor(() => expect(screen.getByTestId('export-download-btn')).toBeTruthy(), { timeout: 3000 });
    const downloadSpy = vi.spyOn(renderService, 'download').mockResolvedValue(new Blob(['mp4'], { type: 'video/mp4' }));
    URL.createObjectURL = vi.fn(() => 'blob:mock-mp4');
    URL.revokeObjectURL = vi.fn();
    fireEvent.click(screen.getByTestId('export-download-btn'));
    await waitFor(() => expect(downloadSpy).toHaveBeenCalledWith('55'));
    useEditorStore.getState().setExportOpen(false);
  });

  it('HomePage in real mode lists real projects from backend and routes to real projectId', async () => {
    vi.stubEnv('VITE_API_MODE', 'real');
    const listSpy = vi.spyOn(projectService, 'list').mockResolvedValue([
      { id: '102', name: '真实城市航拍', status: 'ready', duration: 65, aspectRatio: '16:9', style: 'cinematic', createdAt: '2026-12-28T10:00:00Z', updatedAt: '2026-12-28T11:00:00Z' },
      { id: '205', name: '产品开箱短片', status: 'draft', duration: 30, aspectRatio: '9:16', style: 'fast', createdAt: '2026-12-27T10:00:00Z', updatedAt: '2026-12-27T10:00:00Z' },
    ] as never);

    render(<HomePage />);
    await waitFor(() => expect(screen.getByText('真实城市航拍')).toBeTruthy());
    expect(listSpy).toHaveBeenCalled();
    expect(screen.getByText('产品开箱短片')).toBeTruthy();
    expect(screen.getByTestId('home-draft-count').textContent).toBe('2');
    expect(screen.getByTestId('draft-102')).toBeTruthy();
    // Hardcoded Tokyo demo card must not be in real mode
    expect(screen.queryByText('东京旅行 Vlog · 草稿 03')).toBeNull();
  });
});
