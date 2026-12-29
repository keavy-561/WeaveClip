import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';
import { fireEvent, screen, waitFor, act } from '@testing-library/react';
import { renderOriginal } from '@/utils/test-utils';
import { MemoryRouter, Routes, Route } from 'react-router-dom';
import { LoginPage } from '@/pages/Login';
import { EditorPage } from '@/pages/Editor';
import { createProjectFromBrief } from '@/services/realWorkflow';
import { authService } from '@/services/authService';
import { projectService } from '@/services/projectService';
import { timelineService } from '@/services/timelineService';
import { assetService } from '@/services/assetService';
import { generateService } from '@/services/generateService';
import { useEditorStore } from '@/stores/editorStore';
import { createWeaveChatAdapter } from '@/utils/chatAdapter';
import { I18nProvider } from '@/contexts/I18nContext';

vi.mock('@/utils/mediaImport', () => ({
  probeVideoThumbnail: vi.fn().mockResolvedValue({ thumbnailUrl: 'data:image/jpeg;base64,mock', duration: 5, width: 640, height: 360 }),
}));

vi.mock('@/services/authWorker', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/services/authWorker')>();
  return {
    ...actual,
    fetchAuthConfig: vi.fn().mockResolvedValue({ googleClientId: '', turnstileSiteKey: '', emailOtpEnabled: false }),
  };
});

const renderWithRouter = (ui: React.ReactNode, initialEntry = '/login') =>
  renderOriginal(
    <I18nProvider>
      <MemoryRouter initialEntries={[initialEntry]}>{ui}</MemoryRouter>
    </I18nProvider>
  );

describe('Real API mode end-to-end wiring (batch 2)', () => {
  beforeEach(() => {
    localStorage.clear();
    useEditorStore.getState().resetDemo();
  });

  afterEach(() => {
    vi.unstubAllEnvs();
    vi.restoreAllMocks();
  });

  it('LoginPage in remote auth mode only opens demo login and stores the issued JWT', async () => {
    vi.stubEnv('VITE_API_MODE', 'real');
    vi.stubEnv('VITE_AUTH_API_BASE', 'https://auth.weaveclip.test');
    const spy = vi.spyOn(authService, 'loginAsDemo').mockResolvedValue({
      token: 'jwt-issued-by-server',
      user: { id: '7', email: 'demo@weaveclip.dev', role: 'demo', createdAt: '', updatedAt: '' },
    });

    renderWithRouter(
      <Routes>
        <Route path="/login" element={<LoginPage />} />
        <Route path="/app" element={<div>workspace-home</div>} />
      </Routes>
    );

    // Google Client ID 未配置时 Google 按钮禁用；其他登录方式保留但禁用
    const googleBtn = await screen.findByTestId('google-login-btn');
    expect(googleBtn).toBeDisabled();
    expect(screen.getByTestId('apple-login-btn')).toBeDisabled();
    expect(screen.getByTestId('email-login-btn')).toBeDisabled();
    expect(screen.getByTestId('wechat-login-btn')).toBeDisabled();

    fireEvent.click(screen.getByTestId('demo-login-btn'));

    await waitFor(() => expect(spy).toHaveBeenCalledWith(undefined));
    await waitFor(() => expect(localStorage.getItem('weaveclip-token')).toBe('jwt-issued-by-server'));
    expect(await screen.findByText('workspace-home')).toBeInTheDocument();
  });

  it('LoginPage surfaces auth microservice errors instead of writing a fake token', async () => {
    vi.stubEnv('VITE_API_MODE', 'real');
    vi.stubEnv('VITE_AUTH_API_BASE', 'https://auth.weaveclip.test');
    vi.spyOn(authService, 'loginAsDemo').mockRejectedValue(new Error('invalid credentials'));

    renderWithRouter(<LoginPage />);
    const demoBtn = await screen.findByTestId('demo-login-btn');
    fireEvent.click(demoBtn);

    await screen.findByTestId('login-error');
    expect(screen.getByTestId('login-error').textContent).toContain('invalid credentials');
    expect(localStorage.getItem('weaveclip-token')).toBeNull();
  });

  it('EditorPage in real mode loads the project from route projectId (never Tokyo mock clips)', async () => {
    vi.stubEnv('VITE_API_MODE', 'real');
    vi.spyOn(projectService, 'get').mockResolvedValue({
      id: '42', name: '真实项目 Alpha', status: 'ready', duration: 20, aspectRatio: '9:16', style: 'vlog', createdAt: '', updatedAt: '',
    });
    vi.spyOn(assetService, 'list').mockResolvedValue([
      {
        id: '101', projectId: '42', type: 'video', storagePath: 'x', fileName: 'clip-real.mp4', fileSize: 10,
        duration: 5, width: 1080, height: 1920, thumbnailUrl: null, fps: 30, codec: 'H.264', playbackUrl: null,
        transcript: null, metadata: null, analysis: null, createdAt: '',
      },
    ]);
    vi.spyOn(timelineService, 'get').mockResolvedValue({
      id: 1, projectId: 42, version: 3, createdAt: '', updatedAt: '',
      timelineJson: {
        version: '1.0', fps: 30, duration: 5, canvas: { width: 1080, height: 1920 },
        tracks: [{ id: 'v1', type: 'video', clips: [{ id: 'srv-clip-1', assetId: '101', type: 'video', start: 0, end: 5 }] }],
      },
    });
    const saveSpy = vi.spyOn(timelineService, 'save').mockResolvedValue({
      id: 2, projectId: 42, version: 4, timelineJson: {}, createdAt: '', updatedAt: '',
    });

    renderWithRouter(
      <Routes>
        <Route path="/editor/:projectId" element={<EditorPage />} />
      </Routes>,
      '/editor/42'
    );

    await waitFor(() => expect(useEditorStore.getState().projectTitle).toBe('真实项目 Alpha'));
    const dsl = useEditorStore.getState().dsl;
    expect(dsl.width).toBe(1080);
    expect(dsl.tracks.find((t) => t.id === 'v1-main')!.clips[0].id).toBe('srv-clip-1');
    expect(useEditorStore.getState().assets.some((a) => a.fileName === 'clip-real.mp4')).toBe(true);

    // Trigger local edit -> debounce autosave (1.5s) persists to backend
    act(() => { useEditorStore.getState().addCaptionAtPlayhead('新字幕'); });
    await waitFor(() => expect(saveSpy).toHaveBeenCalled(), { timeout: 4000 });
    const firstCallArgs = saveSpy.mock.calls[0];
    expect(firstCallArgs[0]).toBe('42');
    const body = firstCallArgs[1] as { canvas: { width: number }; tracks: Array<{ type: string }> };
    expect(body.canvas.width).toBe(1080);
    expect(body.tracks.every((t) => ['video', 'text', 'audio'].includes(t.type))).toBe(true);
  }, 10000);

  it('loadEditorProject on a brand-new project without timeline creates an empty skeleton (no demo clips)', async () => {
    vi.stubEnv('VITE_API_MODE', 'real');
    vi.spyOn(projectService, 'get').mockResolvedValue({
      id: '77', name: '空白新项目', status: 'draft', duration: 15, aspectRatio: '16:9', style: 'clean', createdAt: '', updatedAt: '',
    });
    vi.spyOn(assetService, 'list').mockResolvedValue([]);
    vi.spyOn(timelineService, 'get').mockResolvedValue(null);
    const saveSpy = vi.spyOn(timelineService, 'save').mockResolvedValue({
      id: 3, projectId: 77, version: 1, timelineJson: {}, createdAt: '', updatedAt: '',
    });

    renderWithRouter(
      <Routes>
        <Route path="/editor/:projectId" element={<EditorPage />} />
      </Routes>,
      '/editor/77'
    );

    await waitFor(() => expect(useEditorStore.getState().projectTitle).toBe('空白新项目'));
    expect(useEditorStore.getState().projectId).toBe('77');
    expect(useEditorStore.getState().dsl.tracks.find((t) => t.id === 'v1-main')!.clips).toHaveLength(0);
    // Hydration alone must not mark project dirty / trigger an unnecessary PUT
    await act(async () => { await new Promise((r) => setTimeout(r, 1700)); });
    expect(saveSpy).not.toHaveBeenCalled();
  }, 10000);

  it('createProjectFromBrief creates project, uploads files (presign->put->confirm), starts generation and returns real id', async () => {
    vi.stubEnv('VITE_API_MODE', 'real');
    vi.spyOn(projectService, 'create').mockResolvedValue({
      id: '555', name: '东京夜游', status: 'draft', duration: 30, aspectRatio: '9:16', style: 'vlog', createdAt: '', updatedAt: '',
    });
    const presignSpy = vi.spyOn(assetService, 'presign').mockResolvedValue({ uploadUrl: 'https://minio/put', assetId: '888' });
    const uploadSpy = vi.spyOn(assetService, 'uploadToPresigned').mockResolvedValue();
    const confirmSpy = vi.spyOn(assetService, 'confirm').mockResolvedValue({
      id: '888', projectId: '555', type: 'video', storagePath: '', fileName: 'a.mp4', fileSize: 100, duration: 5,
      width: 1920, height: 1080, thumbnailUrl: null, fps: 30, codec: 'H.264', playbackUrl: null, transcript: null, metadata: null, analysis: null, createdAt: '',
    });
    const genSpy = vi.spyOn(generateService, 'start').mockResolvedValue({
      generationId: 'g1', projectId: 555, status: 'processing',
    });

    const fakeFile = new File(['abc'], 'a.mp4', { type: 'video/mp4' });
    const res = await createProjectFromBrief({
      prompt: '东京夜游', styleLabel: '电影感', ratio: '9:16', durationSec: 30, files: [fakeFile],
    });

    expect(res.projectId).toBe('555');
    expect(presignSpy).toHaveBeenCalledWith('555', expect.objectContaining({ fileName: 'a.mp4', type: 'video' }));
    expect(uploadSpy).toHaveBeenCalled();
    expect(confirmSpy).toHaveBeenCalledWith('555', '888');
    expect(genSpy).toHaveBeenCalledWith('555', { prompt: '东京夜游', aspectRatio: '9:16', durationSec: 30, autoCaption: true, autoMusic: true });
  });

  it('chatAdapter real mode sends dryRun:true and normalizes returned Go operations', async () => {
    vi.stubEnv('VITE_API_MODE', 'real');
    useEditorStore.setState({ projectId: '42' });
    const { chatService } = await import('@/services/generateService');
    vi.spyOn(chatService, 'send').mockResolvedValue({
      message: '建议修剪片段',
      operations: [{ type: 'trim', clipId: 'clip-1', trimIn: 0, trimOut: 2 } as never],
    });

    const adapter = createWeaveChatAdapter(() => ({ projectId: '42', language: 'zh' }));
    const chunks: unknown[] = [];
    for await (const part of adapter.run({ messages: [{ role: 'user', content: [{ type: 'text', text: '剪掉停顿' }] }], abortSignal: new AbortController().signal } as never)) {
      chunks.push(part);
    }
    expect(chatService.send).toHaveBeenCalledWith('42', expect.objectContaining({ dryRun: true, message: '剪掉停顿' }));
    expect(chunks.length).toBeGreaterThan(0);
    // 正式 dsl 尚未被改动（仅在提案中）
    const proposal = Object.values(useEditorStore.getState().proposals).pop();
    expect(proposal).toBeTruthy();
    expect(proposal!.operations[0].operation).toBe('trim');
  });
});
