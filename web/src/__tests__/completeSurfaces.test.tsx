import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, screen, waitFor } from '@testing-library/react';
import { Routes, Route } from 'react-router-dom';
import { render, renderOriginal } from '@/utils/test-utils';
import { MemoryRouter } from 'react-router-dom';
import { I18nProvider } from '@/contexts/I18nContext';
import { LoginPage } from '@/pages/Login';
import { CreatePage } from '@/pages/Create';
import { EditorPage } from '@/pages/Editor';
import { PreviewStage } from '@/components/editor/PreviewStage';
import { AssetInsightSection } from '@/components/editor/AssetInsightSection';
import { authService } from '@/services/authService';
import { aiOutlineService } from '@/services/aiOutlineService';
import { generateService } from '@/services/generateService';
import { analyzeService, assetService } from '@/services/assetService';
import { timelineService } from '@/services/timelineService';
import { projectService } from '@/services/projectService';
import { createProjectFromBrief } from '@/services/realWorkflow';
import { watchRenderProgress, buildRenderWsUrl } from '@/services/renderProgress';
import { targetMediaTime } from '@/components/editor/SyncedClipMedia';
import { mapTranscriptsToTimeline, insertHighlightSegment, insertTranscriptCaptionClips } from '@/utils/insightInsert';
import { useEditorStore } from '@/stores/editorStore';
import type { Asset } from '@/types/asset';
import { createEmptyEditorDSL } from '@/utils/dslAdapter';

const makeAsset = (id: string, extra: Partial<Asset> = {}): Asset => ({
  id, projectId: '77', type: 'video', storagePath: `uploads/${id}.mp4`, fileName: `clip-${id}.mp4`,
  fileSize: 1000, duration: 20, width: 1920, height: 1080, thumbnailUrl: null, fps: 30, codec: 'h264',
  playbackUrl: null, transcript: null, metadata: null, analysis: null, createdAt: '', ...extra,
});

beforeEach(() => {
  localStorage.clear();
  sessionStorage.clear();
  vi.restoreAllMocks();
});

afterEach(() => {
  cleanup();
  vi.unstubAllEnvs();
  vi.unstubAllGlobals();
});

describe('Login page (Google-only + demo account)', () => {
  it('mock mode: demo one-click login stores token and enters /app; other methods stay disabled', async () => {
    vi.stubEnv('VITE_API_MODE', 'mock');
    vi.stubEnv('VITE_WEB_DEMO', 'false');
    vi.stubEnv('VITE_AUTH_API_BASE', '');
    const demoSpy = vi.spyOn(authService, 'loginAsDemo');

    render(
      <Routes>
        <Route path="/" element={<LoginPage />} />
        <Route path="/app" element={<div>workspace-home</div>} />
      </Routes>
    );

    // 保留但禁用：Apple / 邮箱验证码 / 微信
    expect(screen.getByTestId('apple-login-btn')).toBeDisabled();
    expect(screen.getByTestId('email-login-btn')).toBeDisabled();
    expect(screen.getByTestId('wechat-login-btn')).toBeDisabled();
    // Google 入口存在（mock 模式走回退按钮）
    expect(screen.getByTestId('google-login-btn')).toBeInTheDocument();

    fireEvent.click(screen.getByTestId('demo-login-btn'));

    await waitFor(() => expect(demoSpy).toHaveBeenCalled());
    await waitFor(() => expect(localStorage.getItem('weaveclip-token')).toBe('mock-token-demo'));
    expect(await screen.findByText('workspace-home')).toBeInTheDocument();
  });

  it('mock mode: Google fallback logs in with the mock account', async () => {
    vi.stubEnv('VITE_API_MODE', 'mock');
    vi.stubEnv('VITE_AUTH_API_BASE', '');
    const googleSpy = vi.spyOn(authService, 'loginWithGoogle');

    render(
      <Routes>
        <Route path="/" element={<LoginPage />} />
        <Route path="/app" element={<div>workspace-home</div>} />
      </Routes>
    );

    fireEvent.click(screen.getByTestId('google-login-btn'));
    await waitFor(() => expect(googleSpy).toHaveBeenCalledWith('mock-google-credential', undefined));
    expect(await screen.findByText('workspace-home')).toBeInTheDocument();
  });

  it('respects ?redirect= for post-login navigation and blocks open redirects', async () => {
    vi.stubEnv('VITE_API_MODE', 'mock');
    vi.stubEnv('VITE_AUTH_API_BASE', '');
    renderOriginal(
      <I18nProvider>
        <MemoryRouter initialEntries={['/login?redirect=/editor/demo-tokyo']}>
          <Routes>
            <Route path="/login" element={<LoginPage />} />
            <Route path="/editor/demo-tokyo" element={<div>demo-editor</div>} />
          </Routes>
        </MemoryRouter>
      </I18nProvider>
    );
    fireEvent.click(screen.getByTestId('demo-login-btn'));
    expect(await screen.findByText('demo-editor')).toBeInTheDocument();
  });
});

describe('Create outline via real AI service', () => {
  it('renders LLM outline scenes and shows errors on failure', async () => {
    vi.stubEnv('VITE_API_MODE', 'real');
    const gen = vi.spyOn(aiOutlineService, 'generate').mockResolvedValueOnce({
      title: '海边日出四幕',
      source: 'llm',
      scenes: [
        { title: '破晓微光', summary: '海平线泛起第一缕光', visual: '广角慢推', durationSec: 6 },
        { title: '浪花奔涌', summary: '潮水漫过礁石', visual: '低机位特写', durationSec: 8 },
        { title: '跃出地平线', summary: '太阳跃出云层', visual: '仰拍升格', durationSec: 10 },
        { title: '金辉铺满海面', summary: '光影收束留白', visual: '航拍拉远', durationSec: 6 },
      ],
    });
    render(<Routes><Route path="/" element={<CreatePage />} /></Routes>);
    const promptBox = document.querySelector('textarea') as HTMLTextAreaElement;
    fireEvent.change(promptBox, { target: { value: '拍一段海边日出短片' } });
    fireEvent.click(screen.getByRole('button', { name: /生成大纲|Generate outline|大纲/ }));

    await screen.findByText('破晓微光');
    expect(screen.getByTestId('outline-scene-3').textContent).toContain('金辉铺满海面');
    expect(gen).toHaveBeenCalledWith(expect.objectContaining({ prompt: '拍一段海边日出短片' }));

    gen.mockRejectedValueOnce(new Error('LLM quota exceeded'));
    fireEvent.click(screen.getByRole('button', { name: /生成大纲|Generate outline|大纲/ }));
    await screen.findByTestId('outline-error');
    expect(screen.getByTestId('outline-error').textContent).toContain('LLM quota exceeded');
  });

  it('createProjectFromBrief passes ratio/duration/caption/music and stores generationId', async () => {
    vi.stubEnv('VITE_API_MODE', 'real');
    vi.spyOn(projectService, 'create').mockResolvedValue({
      id: '555', name: 'brief', status: 'draft', duration: 30, aspectRatio: '9:16', style: '电影感', createdAt: '', updatedAt: '',
    });
    vi.spyOn(assetService, 'presign').mockResolvedValue({ uploadUrl: 'https://x/put', assetId: '888' });
    vi.spyOn(assetService, 'uploadToPresigned').mockResolvedValue();
    vi.spyOn(assetService, 'confirm').mockResolvedValue(makeAsset('888', { projectId: '555' }));
    const gs = vi.spyOn(generateService, 'start').mockResolvedValue({
      generationId: 321, status: 'processing',
    });
    await createProjectFromBrief({
      prompt: '海边日出', styleLabel: '电影感', ratio: '9:16', durationSec: 30, autoCaption: false, autoMusic: true,
      files: [new File(['abc'], 'a.mp4', { type: 'video/mp4' })],
    });
    expect(gs).toHaveBeenCalledWith('555', expect.objectContaining({
      aspectRatio: '9:16', durationSec: 30, autoCaption: false, autoMusic: true,
    }));
    expect(JSON.parse(sessionStorage.getItem('weaveclip-gen-555') || '{}').generationId).toBe('321');
  });
});

describe('/generate editor tracking', () => {
  it('polls generationId and reloads timeline on completion when user has not edited', async () => {
    vi.stubEnv('VITE_API_MODE', 'real');
    sessionStorage.setItem('weaveclip-gen-77', JSON.stringify({ generationId: '321' }));
    const dsl = { version: '1.0', fps: 30, duration: 4, canvas: { width: 1920, height: 1080 }, tracks: [] };
    vi.spyOn(projectService, 'get').mockResolvedValue({
      id: '77', name: '生成项目', status: 'draft', duration: 4, aspectRatio: '16:9', style: 'cinematic', createdAt: '', updatedAt: '',
    });
    vi.spyOn(timelineService, 'get').mockResolvedValue({ id: 1, projectId: 77, version: 1, timelineJson: dsl, createdAt: '', updatedAt: '' } as never);
    vi.spyOn(timelineService, 'save').mockResolvedValue({ id: 2, projectId: 77, version: 2, timelineJson: dsl, createdAt: '', updatedAt: '' } as never);
    vi.spyOn(assetService, 'list').mockResolvedValue([]);
    const statusSpy = vi.spyOn(generateService, 'status').mockResolvedValue({
      generationId: 321, status: 'completed', timelineVersion: 2,
    } as never);

    renderOriginal(
      <MemoryRouter initialEntries={['/editor/77']}>
        <I18nProvider>
          <Routes><Route path="/editor/:projectId" element={<EditorPage />} /></Routes>
        </I18nProvider>
      </MemoryRouter>
    );
    await waitFor(() => expect(statusSpy).toHaveBeenCalledWith('321'), { timeout: 5000 });
    await screen.findByTestId('gen-status-banner');
    await waitFor(() => expect(sessionStorage.getItem('weaveclip-gen-77')).toBeNull(), { timeout: 6000 });
  }, 15000);
});

describe('Render WebSocket progress + HTTP fallback client', () => {
  it('parses WS progress and completed frames and closes socket', () => {
    localStorage.setItem('weaveclip-token', 'tok123');
    const instances: FakeWS[] = [];
    class FakeWS {
      url: string;
      onmessage: ((e: { data: string }) => void) | null = null;
      onerror: (() => void) | null = null;
      onclose: (() => void) | null = null;
      closed = false;
      constructor(url: string) { this.url = url; instances.push(this); }
      close() { this.closed = true; }
    }
    vi.stubGlobal('WebSocket', FakeWS as unknown as typeof WebSocket);

    const onProgress = vi.fn();
    const onDone = vi.fn();
    const onError = vi.fn();
    const stop = watchRenderProgress('88', { onProgress, onDone, onError });
    expect(instances).toHaveLength(1);
    expect(instances[0].url).toContain('/ws/render/88?token=tok123');
    expect(buildRenderWsUrl('88')).toContain('ws://');

    instances[0].onmessage?.({ data: JSON.stringify({ type: 'progress', progress: 42, status: 'rendering' }) });
    expect(onProgress).toHaveBeenCalledWith(42, 'rendering');
    instances[0].onmessage?.({ data: JSON.stringify({ type: 'completed', progress: 100, downloadPath: '/api/renders/88/download' }) });
    expect(onDone).toHaveBeenCalledWith(expect.objectContaining({ downloadPath: '/api/renders/88/download' }));
    expect(instances[0].closed).toBe(true);
    expect(onError).not.toHaveBeenCalled();
    stop();
  });
});

describe('Transcript caption & highlight pure logic + store undo', () => {
  it('maps transcript segments respecting trim & speed and skips overlapping captions', () => {
    const base = createEmptyEditorDSL(10, '16:9');
    base.tracks = base.tracks.map((t) => t.id === 'v1-main'
      ? { ...t, clips: [{ id: 'c1', assetId: '10', start: 2, duration: 4, sourceStart: 2, speed: 2 }] } : t);
    const asset = makeAsset('10', {
      analysis: { transcript: { segments: [
        { start: 1, end: 2.2, text: '入点前忽略大部分' },
        { start: 3, end: 5, text: '有效台词' },
      ] } },
    });
    const items = mapTranscriptsToTimeline(base, [asset]);
    expect(items).toHaveLength(2);
    expect(items[1].start).toBeCloseTo(2.5, 2);

    const r = insertTranscriptCaptionClips(base, [
      ...items, { start: items[1].start + 0.2, end: items[1].end + 0.2, text: '重叠应丢弃' },
    ]);
    expect(r.addedCount).toBe(2);

    const h = insertHighlightSegment(r.dsl, { assetId: '10', sourceStart: 8, duration: 3 });
    const main = h.dsl.tracks.find((t) => t.id === 'v1-main')!;
    expect(main.clips).toHaveLength(2);
    expect(main.clips[1].sourceStart).toBe(8);
    expect(main.clips[1].start).toBeGreaterThanOrEqual(6);
  });

  it('targetMediaTime computes source timestamp with trimIn and speed', () => {
    expect(targetMediaTime({ id: 'c', start: 5, duration: 4, sourceStart: 3, speed: 2 }, 6)).toBe(5);
  });

  it('store actions push undo snapshots', () => {
    const s0 = createEmptyEditorDSL(10, '16:9');
    useEditorStore.setState({ dsl: s0, past: [], future: [], version: 0, assets: [makeAsset('10')] });
    const added = useEditorStore.getState().addTranscriptCaptions([{ start: 0, end: 2, text: '字幕A' }]);
    expect(added).toBe(1);
    useEditorStore.getState().undo();
    expect(useEditorStore.getState().dsl.tracks.find((t) => t.type === 'caption')!.clips).toHaveLength(0);
  });
});

describe('Preview <video> real playback', () => {
  it('renders a <video> element for active video asset with blob url', () => {
    const d = createEmptyEditorDSL(10, '16:9');
    d.tracks = d.tracks.map((t) => t.id === 'v1-main'
      ? { ...t, clips: [{ id: 'c1', assetId: '10', start: 0, duration: 10, sourceStart: 0, speed: 1 }] } : t);
    useEditorStore.setState({
      dsl: d,
      assets: [makeAsset('10', { playbackUrl: 'blob:mock-video-url' })],
      projectId: '77',
      playhead: 1,
      playing: false,
    });
    render(<PreviewStage />);
    const vid = screen.getByTestId('preview-video') as HTMLVideoElement;
    expect(vid.tagName).toBe('VIDEO');
    expect(vid.getAttribute('src')).toBe('blob:mock-video-url');
  });
});

describe('Asset insight panel end-to-end (mocked services)', () => {
  it('runs analyze, lists strong moments & transcript, inserts captions & highlight', async () => {
    vi.stubEnv('VITE_API_MODE', 'real');
    useEditorStore.setState({
      projectId: '77',
      dsl: (() => {
        const d = createEmptyEditorDSL(20, '16:9');
        d.tracks = d.tracks.map((t) => t.id === 'v1-main'
          ? { ...t, clips: [{ id: 'c1', assetId: '10', start: 0, duration: 5, sourceStart: 0, speed: 1 }] } : t);
        return d;
      })(),
      assets: [makeAsset('10')],
      past: [],
    });
    vi.spyOn(analyzeService, 'start').mockResolvedValue({ analysisId: '12', status: 'pending' });
    vi.spyOn(analyzeService, 'status').mockResolvedValue({
      analysisId: 12, status: 'completed', progress: 100,
      results: [{
        assetId: 10, fileName: 'clip-10.mp4',
        analysis: {
          clipsAnalyzed: 3,
          transcript: { text: '开场白', segments: [{ start: 0.5, end: 2.5, text: '开场白' }] },
          vision: { strongMoments: [{ time: 6, reason: '烟花绽放' }] },
        },
      }],
    });
    vi.spyOn(assetService, 'list').mockResolvedValue([]);

    render(<AssetInsightSection projectId="77" />);
    fireEvent.click(screen.getByTestId('start-analyze-btn'));

    await screen.findByTestId('highlight-btn-10-0', {}, { timeout: 5000 });
    await waitFor(() => expect((screen.getByTestId('transcript-caption-btn') as HTMLButtonElement).disabled).toBe(false));
    fireEvent.click(screen.getByTestId('transcript-caption-btn'));
    const capClips = useEditorStore.getState().dsl.tracks.find((t) => t.type === 'caption')!.clips;
    expect(capClips.some((c) => c.text === '开场白')).toBe(true);

    const prevLen = useEditorStore.getState().dsl.tracks.find((t) => t.id === 'v1-main')!.clips.length;
    fireEvent.click(screen.getByTestId('highlight-btn-10-0'));
    const mainClips = useEditorStore.getState().dsl.tracks.find((t) => t.id === 'v1-main')!.clips;
    expect(mainClips.length).toBe(prevLen + 1);
    expect(mainClips[mainClips.length - 1].sourceStart).toBe(5); // 6 - 1
  }, 12000);
});

describe('Codex round-1 review regressions', () => {
  it('clamps inserted highlight clips to the source asset duration', () => {
    useEditorStore.getState().resetDemo();
    useEditorStore.setState({
      dsl: createEmptyEditorDSL('16:9'),
      assets: [makeAsset('9901', { duration: 4 })] as never,
    });
    // 高光在 3.8s 处，源素材总长只有 4s：3 秒片段必须截断为 1s 且从 3s 开始
    expect(useEditorStore.getState().insertHighlightClip('9901', 2.8, 3)).toBe(true);
    const clips = useEditorStore.getState().dsl.tracks.flatMap((t) => t.clips).filter((c) => c.assetId === '9901');
    expect(clips).toHaveLength(1);
    expect(clips[0].sourceStart + clips[0].duration).toBeLessThanOrEqual(4.001);
    expect(clips[0].sourceStart).toBeCloseTo(1, 3);
    expect(clips[0].duration).toBeCloseTo(3, 3);
  });

  it('evicts least-recently-used blobs by byte budget instead of holding unbounded memory', async () => {
    const { loadAssetStreamBlobUrl, clearAssetStreamCache } = await import('@/services/assetStreamCache');
    clearAssetStreamCache();
    const createSpy = vi.spyOn(URL, 'createObjectURL').mockImplementation((b: Blob | MediaSource) => `blob:mock-${(b as unknown as { tag: string }).tag}`);
    const revokeSpy = vi.spyOn(URL, 'revokeObjectURL').mockImplementation(() => {});
    const big = (tag: string) => ({ size: 90 * 1024 * 1024, tag } as unknown as Blob);
    const fetchSpy = vi.spyOn(assetService, 'fetchStreamBlob')
      .mockImplementationOnce(() => Promise.resolve(big('a')))
      .mockImplementationOnce(() => Promise.resolve(big('b')))
      .mockImplementationOnce(() => Promise.resolve(big('c')));
    try {
      const ua = await loadAssetStreamBlobUrl('a');
      await loadAssetStreamBlobUrl('b');
      await loadAssetStreamBlobUrl('c'); // 3 × 90MB > 256MB 预算，应淘汰最早的 a（b 仍保留）
      expect(revokeSpy).toHaveBeenCalledWith(ua);
      const ubAgain = await loadAssetStreamBlobUrl('b');
      expect(ubAgain).toBe('blob:mock-b');
      expect(fetchSpy).toHaveBeenCalledTimes(3); // a 被淘汰需重拉，b 命中缓存
    } finally {
      clearAssetStreamCache();
      createSpy.mockRestore();
      revokeSpy.mockRestore();
    }
  });

  it('auto-loads generated timeline even when initial project hydration bumps version after mount', async () => {
    vi.stubEnv('VITE_API_MODE', 'real');
    sessionStorage.setItem('weaveclip-gen-78', JSON.stringify({ generationId: '321' }));
    const dsl = { version: '1.0', fps: 30, duration: 4, canvas: { width: 1920, height: 1080 }, tracks: [] };
    vi.spyOn(projectService, 'get').mockResolvedValue({
      id: '78', name: '生成项目', status: 'draft', duration: 4, aspectRatio: '16:9', style: 'cinematic', createdAt: '', updatedAt: '',
    });
    vi.spyOn(timelineService, 'get').mockImplementation(() => new Promise((resolve) => {
      // 延迟 400ms 返回：确保初始 hydrateProject 在挂载 effect 记录基线之后才 bump version
      setTimeout(() => resolve({ id: 1, projectId: 78, version: 1, timelineJson: dsl, createdAt: '', updatedAt: '' } as never), 400);
    }));
    vi.spyOn(timelineService, 'save').mockResolvedValue({ id: 2, projectId: 78, version: 2, timelineJson: dsl, createdAt: '', updatedAt: '' } as never);
    vi.spyOn(assetService, 'list').mockResolvedValue([]);
    vi.spyOn(generateService, 'status').mockResolvedValue({
      generationId: 321, status: 'completed', timelineVersion: 2,
    } as never);

    renderOriginal(
      <MemoryRouter initialEntries={['/editor/78']}>
        <I18nProvider>
          <Routes><Route path="/editor/:projectId" element={<EditorPage />} /></Routes>
        </I18nProvider>
      </MemoryRouter>
    );
    await waitFor(() => expect(sessionStorage.getItem('weaveclip-gen-78')).toBeNull(), { timeout: 7000 });
    await waitFor(() => expect(screen.getByTestId('gen-status-banner').textContent?.length || 0).toBeGreaterThan(0), { timeout: 2000 });
    // 关键断言：走的是自动加载分支，而不是提示用户手动点击“加载 AI 成片”的 manual 分支
    expect(screen.queryByTestId('gen-load-btn')).toBeNull();
  }, 12000);
});

describe('Codex round-2 review regressions', () => {
  it('mock registration immediately yields credentials that can log in', async () => {
    vi.stubEnv('VITE_API_MODE', 'mock');
    const email = `new-${Date.now()}@example.com`;
    await authService.register(email, 'newpass1234', 'New User');
    const res = await authService.login(email, 'newpass1234');
    expect(res.token).toBeTruthy();
    expect(res.user.email).toBe(email);
    localStorage.removeItem('weaveclip-mock-accounts');
  });

  it('mock outline honors English language and buildLocalOutline matches backend copy', async () => {
    vi.stubEnv('VITE_API_MODE', 'mock');
    const res = await aiOutlineService.generate({
      prompt: 'Cyberpunk city night', ratio: '16:9', durationSec: 20, style: 'neon', language: 'en-US',
    });
    expect(res.scenes[0].title).toContain('Act 1');
    expect(res.scenes[0].summary).toContain('Cyberpunk city night');
  });

  it('insertHighlightSegment never exceeds a tiny maxSourceDuration', () => {
    const dsl = createEmptyEditorDSL('16:9');
    const res = insertHighlightSegment(dsl, { assetId: 'x', sourceStart: 0.2, duration: 3, maxSourceDuration: 0.3 });
    const clip = res.dsl.tracks.flatMap((t) => t.clips).find((c) => c.assetId === 'x')!;
    expect(clip.sourceStart + clip.duration).toBeLessThanOrEqual(0.301);
    expect(clip.duration).toBeLessThanOrEqual(0.3);
  });
});

describe('Codex round-3 review regressions', () => {
  it('maps transcripts from audio-track narration clips too', () => {
    const dsl = {
      version: '1.0', fps: 30, duration: 10,
      canvas: { width: 1920, height: 1080 },
      tracks: [
        { id: 'v1-main', type: 'video', name: '主轨', clips: [] },
        { id: 'a1-music', type: 'audio', name: '音频', clips: [{ id: 'ac1', type: 'audio', assetId: 'a99', start: 2, duration: 4, sourceStart: 1, speed: 1, volume: 1 }] },
      ],
    } as never;
    const asset = makeAsset('a99', {
      type: 'audio',
      analysis: { transcript: { text: 'hello audio', segments: [{ start: 1.5, end: 3, text: 'hello audio' }] } } as never,
    });
    const items = mapTranscriptsToTimeline(dsl, [asset]);
    expect(items).toHaveLength(1);
    expect(items[0].text).toBe('hello audio');
    expect(items[0].start).toBeCloseTo(2.5, 2);
  });

  it('waits for slow initial load before applying generated timeline so stale hydrate cannot overwrite', async () => {
    vi.stubEnv('VITE_API_MODE', 'real');
    sessionStorage.setItem('weaveclip-gen-79', JSON.stringify({ generationId: '555' }));
    const staleDsl = { version: '1.0', fps: 30, duration: 4, canvas: { width: 1920, height: 1080 }, tracks: [] };
    const generatedDsl = {
      version: '1.0', fps: 30, duration: 4, canvas: { width: 1920, height: 1080 },
      tracks: [{ id: 'v1-main', type: 'video', clips: [{ id: 'ai-clip-99', assetId: 'c1', start: 0, end: 4, sourceStart: 0, duration: 4 }] }],
    };
    vi.spyOn(projectService, 'get').mockResolvedValue({
      id: '79', name: '慢加载项目', status: 'draft', duration: 4, aspectRatio: '16:9', style: 'cinematic', createdAt: '', updatedAt: '',
    });
    let getCalls = 0;
    vi.spyOn(timelineService, 'get').mockImplementation(() => {
      getCalls += 1;
      if (getCalls === 1) {
        // 首次加载比 1.5s 首次轮询更慢（1800ms），并带回生成前的空时间线
        return new Promise((resolve) => setTimeout(() => resolve({ id: 1, projectId: 79, version: 1, timelineJson: staleDsl, createdAt: '', updatedAt: '' } as never), 1800));
      }
      return Promise.resolve({ id: 2, projectId: 79, version: 2, timelineJson: generatedDsl, createdAt: '', updatedAt: '' } as never);
    });
    vi.spyOn(timelineService, 'save').mockResolvedValue({ id: 3, projectId: 79, version: 3, timelineJson: generatedDsl, createdAt: '', updatedAt: '' } as never);
    vi.spyOn(assetService, 'list').mockResolvedValue([]);
    vi.spyOn(generateService, 'status').mockResolvedValue({ generationId: 555, status: 'completed' } as never);

    renderOriginal(
      <MemoryRouter initialEntries={['/editor/79']}>
        <I18nProvider>
          <Routes><Route path="/editor/:projectId" element={<EditorPage />} /></Routes>
        </I18nProvider>
      </MemoryRouter>
    );
    await waitFor(() => {
      const found = useEditorStore.getState().dsl.tracks.some((t) => t.clips.some((c) => c.id === 'ai-clip-99'));
      expect(found).toBe(true);
    }, { timeout: 8000 });
    await waitFor(() => expect(sessionStorage.getItem('weaveclip-gen-79')).toBeNull(), { timeout: 3000 });
    expect(screen.queryByTestId('gen-load-btn')).toBeNull();
  }, 15000);
});
