import { useEffect, useRef, useState } from 'react';
import { X, Film, CheckCircle2, Download, Loader2, AlertCircle, FileArchive } from 'lucide-react';
import { useAppTranslation } from '@/hooks/useAppTranslation';
import { useEditorStore } from '@/stores/editorStore';
import { renderService } from '@/services/generateService';
import { watchRenderProgress } from '@/services/renderProgress';
import { saveEditorTimeline } from '@/services/realWorkflow';
import { interchangeService } from '@/services/interchangeService';
import { resolveExportDimensions } from '@/utils/renderExport';
import { isRealApiMode, isWebDemoMode } from '@/lib/utils';
import { MOCK_ASSETS, getAssetThumb } from '@/data/mockProject';
import {
  LIGHT_EXPORT_MAX_DURATION,
  exportTimelineLight,
  isLightExportSupported,
  resolveLightDimensions,
  type LightExportResult,
} from '@/utils/lightExport';
import { Button } from '@/components/ui/button';
import { cn } from '@/lib/utils';

export function ExportDrawer({ projectId = 'demo-tokyo' }: { projectId?: string }) {
  const { t } = useAppTranslation();
  const open = useEditorStore((s) => s.exportOpen);
  const setOpen = useEditorStore((s) => s.setExportOpen);
  const dsl = useEditorStore((s) => s.dsl);
  const dslRef = useRef(dsl);
  dslRef.current = dsl;

  const [format, setFormat] = useState('mp4');
  const [resolution, setResolution] = useState('1080p');
  const [fps, setFps] = useState(30);
  const [quality, setQuality] = useState<'high' | 'mid' | 'low'>('high');
  const [progress, setProgress] = useState(0);
  const [state, setState] = useState<'idle' | 'running' | 'done' | 'error'>('idle');
  const [downloadUrl, setDownloadUrl] = useState<string | null>(null);
  const [renderId, setRenderId] = useState<string | null>(null);
  const [downloadPath, setDownloadPath] = useState<string | null>(null);
  const [savingFirst, setSavingFirst] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [lightResult, setLightResult] = useState<LightExportResult | null>(null);
  // 双渲染模式（WO17）：fast=Go+FFmpeg（默认）；effects=OpenFilm 浏览器逐帧。记住上次选择。
  const [mode, setMode] = useState<'fast' | 'effects'>(() => {
    try {
      return localStorage.getItem('weaveclip-render-mode') === 'effects' ? 'effects' : 'fast';
    } catch {
      return 'fast';
    }
  });
  const [renderWarnings, setRenderWarnings] = useState<string[]>([]);
  const selectMode = (m: 'fast' | 'effects') => {
    setMode(m);
    try {
      localStorage.setItem('weaveclip-render-mode', m);
    } catch { /* 隐私模式等场景忽略 */ }
  };
  const [openFilmBusy, setOpenFilmBusy] = useState(false);
  const [openFilmMsg, setOpenFilmMsg] = useState<string | null>(null);
  const demoMode = isWebDemoMode();
  const lightAbortRef = useRef<{ aborted: boolean } | null>(null);

  useEffect(() => {
    if (!open) {
      if (lightAbortRef.current) lightAbortRef.current.aborted = true;
      setProgress(0);
      setState('idle');
      setDownloadUrl(null);
      setRenderId(null);
      setDownloadPath(null);
      setSavingFirst(false);
      setErrorMsg(null);
      setLightResult(null);
      setRenderWarnings([]);
    }
  }, [open]);

  // OpenFilm Protocol 0.1 互通导出：时间线 → film.html + 字幕 + 媒体 zip（WO16）
  const handleExportOpenFilm = async () => {
    if (openFilmBusy) return;
    setOpenFilmBusy(true);
    setOpenFilmMsg(null);
    try {
      // 先落当前编辑为新版本，导出始终基于最新时间线
      await saveEditorTimeline(projectId, dslRef.current, 'openfilm-export');
      const result = await interchangeService.exportOpenFilm(projectId);
      const url = URL.createObjectURL(result.blob);
      const link = document.createElement('a');
      link.href = url;
      link.download = `WeaveClip-${projectId}-openfilm.zip`;
      document.body.appendChild(link);
      link.click();
      link.remove();
      URL.revokeObjectURL(url);
      setOpenFilmMsg(result.warnings > 0 ? t('editor.openFilm.exportedWithNotes', { n: result.warnings }) : t('editor.openFilm.exported'));
    } catch {
      setOpenFilmMsg(t('editor.openFilm.exportFailed'));
    } finally {
      setOpenFilmBusy(false);
    }
  };

  // 网页演示版仅提供 Canvas + MediaRecorder 的轻量 WebM 导出
  useEffect(() => {
    if (open && demoMode) setFormat('webm');
  }, [open, demoMode]);

  useEffect(() => {
    if (state !== 'running') return;
    if (demoMode) return; // 轻量导出由 handleStartLight 单独驱动
    if (isRealApiMode()) {
      let stopWatch: (() => void) | undefined;
      let cancelled = false;
      const unwrap = (raw: unknown): Record<string, unknown> => {
        const obj = (raw ?? {}) as Record<string, unknown>;
        if (obj.data && typeof obj.data === 'object') return obj.data as Record<string, unknown>;
        return obj;
      };
      const fail = (msg?: unknown) => {
        if (cancelled) return;
        setErrorMsg(typeof msg === 'string' && msg ? msg : t('editor.export.failed'));
        setState('error');
      };
      const snapshotDsl = dslRef.current;
      const backendResolution = resolveExportDimensions(resolution, snapshotDsl.width, snapshotDsl.height);
      (async () => {
        setSavingFirst(true);
        try {
          // 先把当前未落库编辑保存为最新时间线版本，避免渲染到 1.5s 防抖前的旧快照
          await saveEditorTimeline(projectId, snapshotDsl, '导出前自动保存');
        } catch (saveErr) {
          fail(saveErr instanceof Error ? `${t('editor.export.timelineSaveFailed')}: ${saveErr.message}` : t('editor.export.timelineSaveFailed'));
          setSavingFirst(false);
          return;
        }
        setSavingFirst(false);
        if (cancelled) return;
        renderService
        .start(projectId, { format, resolution: backendResolution, fps, quality, mode })
        .then((res: unknown) => {
          if (cancelled) return;
          const r = unwrap(res);
          const idStr = String(r.renderId ?? r.id ?? '');
          if (!idStr) {
            fail();
            return;
          }
          stopWatch = watchRenderProgress(idStr, {
            onProgress: (pct) => { if (!cancelled) setProgress(pct); },
            onDone: (info) => {
              if (cancelled) return;
              setProgress(100);
              setDownloadUrl(info.downloadUrl || null);
              setDownloadPath(info.downloadPath || `/api/renders/${idStr}/download`);
              setRenderId(idStr);
              setRenderWarnings(info.warnings ?? []);
              setState('done');
            },
            onError: (msg) => fail(msg),
          });
        })
        .catch((err: unknown) => {
          const backendMsg = (err as { response?: { data?: { message?: string } } })?.response?.data?.message;
          fail(backendMsg || (err instanceof Error ? err.message : undefined));
        });
      })();
      return () => {
        cancelled = true;
        if (stopWatch) stopWatch();
      };
    }
    const timer = setInterval(() => {
      setProgress((prev) => {
        const next = prev + 7;
        if (next >= 100) {
          clearInterval(timer);
          setState('done');
          return 100;
        }
        return next;
      });
    }, 110);
    return () => clearInterval(timer);
  }, [state, format, resolution, fps, quality, mode, projectId, t, demoMode]);

  if (!open) return null;

  const openExternal = (url: string) => {
    const link = document.createElement('a');
    link.href = url;
    link.target = '_blank';
    link.rel = 'noopener';
    link.click();
  };

  const handleStartLight = async () => {
    if (!isLightExportSupported()) {
      setErrorMsg(t('editor.export.lightUnsupported'));
      setState('error');
      return;
    }
    setProgress(0);
    setErrorMsg(null);
    setDownloadUrl(null);
    setLightResult(null);
    setState('running');
    const abort = { aborted: false };
    lightAbortRef.current = abort;
    try {
      const res = await exportTimelineLight(dslRef.current, {
        resolveThumb: (assetId) => getAssetThumb(MOCK_ASSETS, assetId),
        resolution,
        fps: Math.min(fps, 30),
        maxDuration: LIGHT_EXPORT_MAX_DURATION,
        watermark: t('editor.export.lightWatermark'),
        onProgress: (p) => setProgress(p),
        signal: abort,
      });
      if (abort.aborted) return;
      setLightResult(res);
      setDownloadUrl(res.url);
      setProgress(100);
      setState('done');
    } catch (err) {
      if (err instanceof Error && err.message === 'LIGHT_EXPORT_ABORTED') {
        setState('idle');
        return;
      }
      setErrorMsg(t('editor.export.lightFailed'));
      setState('error');
    }
  };

  const handleDownload = () => {
    if (demoMode && lightResult) {
      const link = document.createElement('a');
      link.href = lightResult.url;
      link.download = `WeaveClip-web-demo-${projectId}.webm`;
      document.body.appendChild(link);
      link.click();
      link.remove();
      return;
    }
    // 新后端返回同源代理下载路径：走携带 JWT 的 axios Blob 下载，避免内网 MinIO 地址不可达或鉴权丢失
    if (isRealApiMode() && downloadPath && renderId) {
      renderService
        .download(renderId)
        .then((blob) => {
          const url = URL.createObjectURL(blob);
          const link = document.createElement('a');
          link.href = url;
          link.download = `WeaveClip-${projectId}-${renderId}.${format}`;
          document.body.appendChild(link);
          link.click();
          link.remove();
          setTimeout(() => URL.revokeObjectURL(url), 30000);
        })
        .catch(() => {
          if (downloadUrl) openExternal(downloadUrl);
        });
      return;
    }
    const link = document.createElement('a');
    if (downloadUrl) {
      link.href = downloadUrl;
      link.target = '_blank';
      link.rel = 'noopener';
    } else {
      link.href = '/samples/tokyo-night.jpg';
      link.download = `WeaveClip-${projectId}-preview.jpg`;
    }
    link.click();
  };

  return (
    <div className="fixed inset-0 z-50 flex justify-end bg-black/45" onClick={() => setOpen(false)}>
      <div
        className="flex h-full w-[380px] flex-col border-l border-weave-line2 bg-weave-panel shadow-2xl animate-fade-up"
        onClick={(e) => e.stopPropagation()}
        data-testid="export-drawer"
      >
        <div className="flex items-center justify-between border-b border-weave-line px-5 py-4">
          <div>
            <h3 className="flex items-center gap-2 text-[15px] font-bold text-weave-txt">
              <Film size={17} className="text-weave-teal" />
              {t('editor.export.title')}
            </h3>
            <p className="mt-0.5 text-[11px] text-weave-txt3">{t('editor.export.sub')}</p>
          </div>
          <button type="button" onClick={() => setOpen(false)} className="rounded-md p-1.5 text-weave-txt3 hover:bg-weave-elev hover:text-weave-txt cursor-pointer" aria-label={t('common.close')}>
            <X size={17} />
          </button>
        </div>

        <div className="weave-scroll flex-1 space-y-5 overflow-y-auto p-5">
          <div className="overflow-hidden rounded-xl border border-weave-line bg-black">
            <img src="/samples/tokyo-night.jpg" alt="export cover" className="aspect-video w-full object-cover" />
            <div className="flex items-center justify-between bg-[#151619] px-3 py-2 text-[11px] text-weave-txt3">
              <span>{t('editor.export.duration')}</span>
              <span className="font-mono text-weave-txt">{dsl.duration.toFixed(1)}s</span>
            </div>
          </div>

          {isRealApiMode() && !demoMode && (
            <div data-testid="render-mode-section">
              <label className="mb-2 block text-xs font-medium text-weave-txt2">{t('editor.export.mode')}</label>
              <div className="grid grid-cols-2 gap-2">
                <button
                  type="button"
                  onClick={() => selectMode('fast')}
                  data-testid="render-mode-fast"
                  className={cn(
                    'rounded-lg border px-2 py-2 text-left cursor-pointer',
                    mode === 'fast' ? 'border-weave-teal bg-weave-teal/10' : 'border-weave-line bg-weave-elev',
                  )}
                >
                  <span className={cn('block text-xs font-medium', mode === 'fast' ? 'text-weave-teal' : 'text-weave-txt')}>{t('editor.export.modeFast')}</span>
                  <span className="mt-0.5 block text-[10px] leading-snug text-weave-txt3">{t('editor.export.modeFastDesc')}</span>
                </button>
                <button
                  type="button"
                  onClick={() => selectMode('effects')}
                  data-testid="render-mode-effects"
                  className={cn(
                    'rounded-lg border px-2 py-2 text-left cursor-pointer',
                    mode === 'effects' ? 'border-weave-teal bg-weave-teal/10' : 'border-weave-line bg-weave-elev',
                  )}
                >
                  <span className={cn('block text-xs font-medium', mode === 'effects' ? 'text-weave-teal' : 'text-weave-txt')}>{t('editor.export.modeEffects')}</span>
                  <span className="mt-0.5 block text-[10px] leading-snug text-weave-txt3">{t('editor.export.modeEffectsDesc')}</span>
                </button>
              </div>
              {mode === 'effects' && (
                <p className="mt-1.5 flex items-start gap-1 text-[10.5px] leading-relaxed text-amber-400" data-testid="effects-cost-notice">
                  <AlertCircle size={12} className="mt-0.5 shrink-0" />
                  {t('editor.export.effectsCostNotice')}
                </p>
              )}
            </div>
          )}

          <div>
            <label className="mb-2 block text-xs font-medium text-weave-txt2">{t('editor.export.format')}</label>
            <div className="grid grid-cols-3 gap-2">
              {['mp4', 'mov', 'webm'].map((f) => (
                <button
                  key={f}
                  type="button"
                  disabled={demoMode && f !== 'webm'}
                  onClick={() => setFormat(f)}
                  className={cn(
                    'rounded-lg border py-2 font-mono text-xs uppercase',
                    format === f ? 'border-weave-teal bg-weave-teal/10 text-weave-teal cursor-pointer' : 'border-weave-line bg-weave-elev text-weave-txt2',
                    demoMode && f !== 'webm' ? 'cursor-not-allowed opacity-40' : 'cursor-pointer',
                  )}
                >
                  {f}
                </button>
              ))}
            </div>
            {demoMode ? (
              <p className="mt-1.5 text-[10.5px] text-weave-txt3">{t('editor.export.lightFormatHint')}</p>
            ) : (
              isRealApiMode() && <p className="mt-1.5 text-[10.5px] text-weave-txt3">{t('editor.export.formatHint')}</p>
            )}
          </div>

          <div>
            <label className="mb-2 block text-xs font-medium text-weave-txt2">{t('editor.export.resolution')}</label>
            <div className="grid grid-cols-3 gap-2">
              {['720p', '1080p', '2160p'].map((r) => (
                <button key={r} type="button" onClick={() => setResolution(r)} className={cn('rounded-lg border py-2 text-xs cursor-pointer', resolution === r ? 'border-weave-teal bg-weave-teal/10 text-weave-teal' : 'border-weave-line bg-weave-elev text-weave-txt2')}>
                  {r === '2160p' ? '4K UHD' : r}
                </button>
              ))}
            </div>
          </div>

          <div>
            <label className="mb-2 block text-xs font-medium text-weave-txt2">{t('editor.export.fps')}</label>
            <div className="grid grid-cols-3 gap-2">
              {[24, 30, 60].map((f) => (
                <button key={f} type="button" onClick={() => setFps(f)} className={cn('rounded-lg border py-2 font-mono text-xs cursor-pointer', fps === f ? 'border-weave-teal bg-weave-teal/10 text-weave-teal' : 'border-weave-line bg-weave-elev text-weave-txt2')}>
                  {f} fps
                </button>
              ))}
            </div>
          </div>

          <div>
            <label className="mb-2 block text-xs font-medium text-weave-txt2">{t('editor.export.quality')}</label>
            <div className="grid grid-cols-3 gap-2">
              {(['high', 'mid', 'low'] as const).map((q) => (
                <button key={q} type="button" onClick={() => setQuality(q)} className={cn('rounded-lg border py-2 text-xs cursor-pointer', quality === q ? 'border-weave-teal bg-weave-teal/10 text-weave-teal' : 'border-weave-line bg-weave-elev text-weave-txt2')}>
                  {q === 'high' ? t('editor.export.qHigh') : q === 'mid' ? t('editor.export.qMid') : t('editor.export.qLow')}
                </button>
              ))}
            </div>
          </div>

          <div className="flex items-center justify-between rounded-xl border border-weave-line bg-weave-elev px-3.5 py-3 text-xs">
            <span className="text-weave-txt3">{t('editor.export.summary')}</span>
            <span className="font-mono font-semibold text-weave-txt" data-testid="export-summary-size">
              {demoMode
                ? `~ ${(() => {
                    const dims = resolveLightDimensions(dsl.width, dsl.height, resolution);
                    const dur = Math.min(dsl.duration, LIGHT_EXPORT_MAX_DURATION);
                    return ((3.5 * dur) / 8 * (dims.height / 720)).toFixed(1);
                  })()} MB · ≤${LIGHT_EXPORT_MAX_DURATION}s`
                : `~ ${(dsl.duration * (resolution === '2160p' ? 3.2 : resolution === '1080p' ? 1.4 : 0.7) * (quality === 'high' ? 1.3 : 1)).toFixed(1)} MB`}
            </span>
          </div>

          {state !== 'idle' && (
            <div className={cn('rounded-xl border p-3.5', state === 'error' ? 'border-red-500/40 bg-red-500/10' : 'border-weave-teal/30 bg-weave-teal/8')} data-testid="export-status-box">
              <div className="flex items-center justify-between text-xs">
                <span className={cn('flex items-center gap-1.5', state === 'error' ? 'text-red-300' : 'text-weave-teal')}>
                  {state === 'error' ? <AlertCircle size={14} /> : state === 'done' ? <CheckCircle2 size={14} /> : <Loader2 size={14} className="animate-spin" />}
                  {state === 'error'
                    ? errorMsg || t('editor.export.failed')
                    : state === 'done'
                      ? t('editor.export.done')
                      : savingFirst
                        ? t('editor.export.savingTimeline')
                        : demoMode
                          ? t('editor.export.lightRendering')
                          : t('editor.export.exporting')}
                </span>
  {state !== 'error' && !savingFirst && <span className="font-mono font-semibold text-weave-txt">{progress}%</span>}
              </div>
              {state !== 'error' && (
                <div className="mt-2.5 h-1.5 overflow-hidden rounded-full bg-black/40">
                  <div className="h-full rounded-full bg-weave-teal transition-all" style={{ width: `${progress}%` }} />
                </div>
              )}
            </div>
          )}

          {demoMode && (
            <div className="rounded-xl border border-weave-ai/30 bg-weave-ai/10 px-3.5 py-3 text-[11px] leading-relaxed text-weave-txt2" data-testid="light-export-notice">
              {t('editor.export.lightNotice')}
            </div>
          )}
          <p className="text-[11px] leading-relaxed text-weave-txt3">{isRealApiMode() ? `${t('editor.export.realNotice')}${state === 'running' ? ` · ${t('editor.export.wsMode')}` : ''}` : t('editor.export.mockNotice')}</p>
        </div>

        {state === 'done' && renderWarnings.length > 0 && (
          <div className="border-t border-weave-line p-5" data-testid="export-warnings">
            <label className="mb-1.5 flex items-center gap-1 text-xs font-medium text-amber-400">
              <AlertCircle size={13} />
              {t('editor.export.warningsTitle', { n: renderWarnings.length })}
            </label>
            <ul className="weave-scroll max-h-36 space-y-1 overflow-y-auto text-[10.5px] leading-relaxed text-weave-txt2">
              {renderWarnings.map((w, i) => (
                <li key={i} className="flex gap-1.5">
                  <span className="text-amber-400">·</span>
                  <span>{w}</span>
                </li>
              ))}
            </ul>
          </div>
        )}

        {isRealApiMode() && !demoMode && (
          <div className="border-t border-weave-line p-5" data-testid="openfilm-export-section">
            <label className="mb-1.5 block text-xs font-medium text-weave-txt2">{t('editor.openFilm.export')}</label>
            <p className="mb-2.5 text-[10.5px] leading-relaxed text-weave-txt3">{t('editor.openFilm.hint')}</p>
            <Button variant="outline" className="w-full" disabled={openFilmBusy} onClick={handleExportOpenFilm} data-testid="openfilm-export-btn">
              {openFilmBusy ? <Loader2 size={13} className="animate-spin" /> : <FileArchive size={13} />}
              {openFilmBusy ? t('editor.openFilm.exporting') : t('editor.openFilm.export')}
            </Button>
            {openFilmMsg && (
              <p className="mt-2 text-[11px] text-weave-txt2" data-testid="openfilm-export-msg">{openFilmMsg}</p>
            )}
          </div>
        )}

        <div className="space-y-2 border-t border-weave-line p-5">
          {state === 'done' ? (
            <Button variant="default" className="w-full h-10" onClick={handleDownload} data-testid="export-download-btn">
              <Download size={15} />
              {demoMode ? t('editor.export.lightDownload') : downloadUrl || downloadPath ? t('editor.export.downloadVideo') : t('editor.export.download')}
            </Button>
          ) : (
            <Button
              variant="default"
              className="w-full h-10 text-sm"
              disabled={state === 'running'}
              data-testid="export-start-btn"
              onClick={() => {
                if (demoMode) void handleStartLight();
                else setState('running');
              }}
            >
              {state === 'running' ? <Loader2 size={15} className="animate-spin" /> : <Film size={15} />}
              {state === 'running' ? t('editor.export.exporting') : demoMode ? t('editor.export.lightStart') : t('editor.export.start')}
            </Button>
          )}
        </div>
      </div>
    </div>
  );
}
