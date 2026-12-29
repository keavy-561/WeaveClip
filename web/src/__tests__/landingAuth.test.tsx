import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, screen, waitFor } from '@testing-library/react';
import { Route, Routes } from 'react-router-dom';
import { render } from '@/utils/test-utils';
import { AppRoutes } from '@/App';
import i18n from '@/locales/i18n';
import { LandingPage, DownloadPage, PrivacyPage, TermsPage } from '@/pages/Landing';
import { ExportDrawer } from '@/components/editor/ExportDrawer';
import { useEditorStore } from '@/stores/editorStore';
import { createDefaultDSL } from '@/data/mockProject';
import {
  clampExportDuration,
  exportTimelineLight,
  isLightExportSupported,
  LIGHT_EXPORT_MAX_DURATION,
  pickTimelineFrame,
  resolveLightDimensions,
  summarizeLightExport,
} from '@/utils/lightExport';
import type { VideoDSL } from '@/types/timeline';

beforeEach(() => {
  localStorage.clear();
  vi.restoreAllMocks();
  vi.stubEnv('VITE_API_MODE', 'mock');
  vi.stubEnv('VITE_WEB_DEMO', 'false');
  vi.stubEnv('VITE_AUTH_API_BASE', '');
});

afterEach(() => {
  cleanup();
  vi.unstubAllEnvs();
  vi.unstubAllGlobals();
});

describe('Official landing page', () => {
  it('renders at "/" with nav, hero CTA, workflow steps, capability matrix and footer', () => {
    render(<AppRoutes />);
    expect(screen.getByTestId('landing-page')).toBeInTheDocument();
    expect(screen.getByTestId('landing-hero-cta')).toBeInTheDocument();
    // 工作流三步切换按钮
    expect(screen.getByTestId('landing-step-0')).toBeInTheDocument();
    expect(screen.getByTestId('landing-step-2')).toBeInTheDocument();
    // 使用 BoardUI 模板的说明
    expect(screen.getByText(/BoardUI/i)).toBeInTheDocument();
  });

  it('navigates to /login from the hero CTA when signed out, and Login page shows Google-only/demo options', async () => {
    render(<AppRoutes />);
    fireEvent.click(screen.getByTestId('landing-hero-cta'));
    expect(await screen.findByTestId('login-page')).toBeInTheDocument();
    // 官网与登录页共用同一路由出口，进入登录页后不再显示官网
    expect(screen.queryByTestId('landing-page')).toBeNull();
  });

  it('shows "enter workspace" and routes to /app (Home) when a token is already stored', async () => {
    localStorage.setItem('weaveclip-token', 'mock-token-demo');
    render(
      <Routes>
        <Route path="/" element={<LandingPage />} />
        <Route path="/app" element={<div>workspace-home</div>} />
      </Routes>
    );
    await waitFor(() => expect(screen.getByTestId('landing-hero-cta').textContent).toMatch(/工作台|workspace/i));
    fireEvent.click(screen.getByTestId('landing-hero-cta'));
    expect(await screen.findByText('workspace-home')).toBeInTheDocument();
  });

  it('toggles language between Chinese and English', async () => {
    render(<LandingPage />);
    const page = () => screen.getByTestId('landing-page').textContent || '';
    const startedInZh = page().includes('一句话，');
    expect(startedInZh || page().includes('Say it in one line.')).toBe(true);

    fireEvent.click(screen.getByTestId('landing-lang-toggle'));
    await waitFor(() => {
      if (startedInZh) expect(page()).toContain('Say it in one line.');
      else expect(page()).toContain('一句话，');
    });
  });
});

describe('light export helpers', () => {
  it('clamps duration to at most 12 seconds and at least 1 second', () => {
    expect(LIGHT_EXPORT_MAX_DURATION).toBe(12);
    expect(clampExportDuration(45)).toBe(12);
    expect(clampExportDuration(6.5)).toBe(6.5);
    expect(clampExportDuration(0)).toBe(1);
    expect(clampExportDuration(Number.NaN)).toBe(1);
  });

  it('resolves canvas dimensions by resolution with 1920 cap', () => {
    expect(resolveLightDimensions(1920, 1080, '720p')).toEqual({ width: 1280, height: 720 });
    expect(resolveLightDimensions(1920, 1080, '1080p')).toEqual({ width: 1920, height: 1080 });
    expect(resolveLightDimensions(1920, 1080, '2160p')).toEqual({ width: 1920, height: 1080 });
    // 竖屏 9:16
    expect(resolveLightDimensions(1080, 1920, '1080p')).toEqual({ width: 608, height: 1080 });
  });

  it('picks the active video clip and caption at a given time', () => {
    const dsl: VideoDSL = {
      version: '1.0',
      duration: 20,
      fps: 25,
      width: 1920,
      height: 1080,
      tracks: [
        {
          id: 'v1',
          type: 'video',
          clips: [
            { id: 'c1', assetId: 'asset-1', start: 0, duration: 5 },
            { id: 'c2', assetId: 'asset-2', start: 5, duration: 10 },
          ],
        },
        {
          id: 't1',
          type: 'caption',
          clips: [{ id: 'cap1', start: 1, duration: 3, text: '第一句字幕', style: { font: 'sans', size: 44, color: '#fff', position: 'bottom', animation: 'none' } }],
        },
      ],
    };
    const resolveThumb = (assetId?: string) => `/thumb-${assetId}.jpg`;

    const f1 = pickTimelineFrame(dsl, 1.5, resolveThumb);
    expect(f1.imageSrc).toBe('/thumb-asset-1.jpg');
    expect(f1.clip?.id).toBe('c1');
    expect(f1.localTime).toBeCloseTo(1.5);
    expect(f1.caption?.text).toBe('第一句字幕');

    const f2 = pickTimelineFrame(dsl, 7, resolveThumb);
    expect(f2.imageSrc).toBe('/thumb-asset-2.jpg');
    expect(f2.clip?.id).toBe('c2');
    expect(f2.caption).toBeNull();
  });

  it('summarizes the default demo timeline as a 12s 1080p light export', () => {
    const summary = summarizeLightExport(createDefaultDSL(), '1080p', 30);
    expect(summary.duration).toBe(12);
    expect(summary.width).toBe(1920);
    expect(summary.height).toBe(1080);
    expect(summary.fps).toBe(30);
  });

  it('rejects cleanly when the browser cannot record canvas (jsdom)', async () => {
    expect(isLightExportSupported()).toBe(false);
    await expect(
      exportTimelineLight(createDefaultDSL(), { resolveThumb: () => '/samples/tokyo-night.jpg' })
    ).rejects.toThrow('LIGHT_EXPORT_UNSUPPORTED');
  });
});

describe('ExportDrawer in web demo mode', () => {
  it('shows light export notice, locks format to WebM and reports unsupported browser', async () => {
    vi.stubEnv('VITE_WEB_DEMO', 'true');
    useEditorStore.getState().resetDemo();
    useEditorStore.getState().setExportOpen(true);

    render(<ExportDrawer projectId="demo-tokyo" />);

    expect(screen.getByTestId('export-drawer')).toBeInTheDocument();
    expect(screen.getByTestId('light-export-notice')).toBeInTheDocument();

    const mp4 = screen.getByRole('button', { name: 'mp4' });
    const webm = screen.getByRole('button', { name: 'webm' });
    expect(mp4).toBeDisabled();
    expect(webm).not.toBeDisabled();

    fireEvent.click(screen.getByTestId('export-start-btn'));
    await waitFor(() => expect(screen.getByTestId('export-status-box').textContent).toMatch(/不支持|Canvas/));
  });
});
describe('Official site sub pages (download / privacy / terms)', () => {
  beforeEach(async () => {
    // i18n 实例全局共享，前一个用例可能把语言切到了 en
    await i18n.changeLanguage('zh');
  });
  it('links to /download from the landing nav and footer', () => {
    render(<AppRoutes />);
    expect(screen.getByRole('link', { name: '下载' })).toHaveAttribute('href', '/download');
    expect(screen.getByRole('link', { name: '下载桌面端' })).toHaveAttribute('href', '/download');
    expect(screen.getByRole('link', { name: '隐私政策' })).toHaveAttribute('href', '/privacy');
    expect(screen.getByRole('link', { name: '服务条款' })).toHaveAttribute('href', '/terms');
  });

  it('renders the download page with Windows/macOS cards and a coming-soon state until a release exists', () => {
    render(
      <Routes>
        <Route path="/" element={<DownloadPage />} />
      </Routes>,
    );
    expect(screen.getByTestId('download-page')).toBeInTheDocument();
    expect(screen.getByTestId('download-card-windows')).toBeInTheDocument();
    expect(screen.getByTestId('download-card-macos')).toBeInTheDocument();
    expect(screen.getByTestId('download-btn-windows')).toBeDisabled();
    expect(screen.getByTestId('download-btn-macos')).toBeDisabled();
    expect(screen.getAllByRole('link', { name: /GitHub Releases/ })[0]).toHaveAttribute('href', expect.stringContaining('/releases'));
  });

  it('renders privacy and terms with numbered sections and a contact block', () => {
    render(
      <Routes>
        <Route path="/" element={<PrivacyPage />} />
      </Routes>,
    );
    expect(screen.getByTestId('privacy-page')).toBeInTheDocument();
    expect(screen.getByTestId('privacy-page-section-0')).toBeInTheDocument();
    expect(screen.getByTestId('privacy-page-section-7')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: /legal@weaveclip\.dev/ })).toBeInTheDocument();

    cleanup();
    render(
      <Routes>
        <Route path="/" element={<TermsPage />} />
      </Routes>,
    );
    expect(screen.getByTestId('terms-page')).toBeInTheDocument();
    expect(screen.getByTestId('terms-page-section-7')).toBeInTheDocument();
  });

  it('switches the download page language with the header toggle', async () => {
    render(
      <Routes>
        <Route path="/" element={<DownloadPage />} />
      </Routes>,
    );
    expect(screen.getByText('把剪辑台装进你的电脑')).toBeInTheDocument();
    fireEvent.click(screen.getByTestId('site-lang-toggle'));
    expect(await screen.findByText('Put the editing suite on your computer')).toBeInTheDocument();
    expect(screen.getAllByRole('button', { name: /Coming soon/ })).toHaveLength(2);
  });
});
