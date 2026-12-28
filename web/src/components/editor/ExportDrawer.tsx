import { useEffect, useRef, useState } from 'react';
import { X, Film, CheckCircle2, Download, Loader2, AlertCircle } from 'lucide-react';
import { useAppTranslation } from '@/hooks/useAppTranslation';
import { useEditorStore } from '@/stores/editorStore';
import { renderService } from '@/services/generateService';
import { saveEditorTimeline } from '@/services/realWorkflow';
import { resolveExportDimensions } from '@/utils/renderExport';
import { isRealApiMode } from '@/lib/utils';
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
  const [quality, setQuality] = useState<'high' | 'mid'>('high');
  const [progress, setProgress] = useState(0);
  const [state, setState] = useState<'idle' | 'running' | 'done' | 'error'>('idle');
  const [downloadUrl, setDownloadUrl] = useState<string | null>(null);
  const [renderId, setRenderId] = useState<string | null>(null);
  const [downloadPath, setDownloadPath] = useState<string | null>(null);
  const [savingFirst, setSavingFirst] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  useEffect(() => {
    if (!open) {
      setProgress(0);
      setState('idle');
      setDownloadUrl(null);
      setRenderId(null);
      setDownloadPath(null);
      setSavingFirst(false);
      setErrorMsg(null);
    }
  }, [open]);

  useEffect(() => {
    if (state !== 'running') return;
    if (isRealApiMode()) {
      let timer: ReturnType<typeof setInterval> | undefined;
      let cancelled = false;
      const unwrap = (raw: unknown): Record<string, unknown> => {
        const obj = (raw ?? {}) as Record<string, unknown>;
        if (obj.data && typeof obj.data === 'object') return obj.data as Record<string, unknown>;
        return obj;
      };
      const fail = (msg?: unknown) => {
        if (cancelled) return;
        if (timer) clearInterval(timer);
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
        .start(projectId, { format: 'mp4', resolution: backendResolution, fps })
        .then((res: unknown) => {
          if (cancelled) return;
          const r = unwrap(res);
          const renderId = String(r.renderId ?? r.id ?? '');
          if (!renderId) {
            fail();
            return;
          }
          timer = setInterval(async () => {
            try {
              const st = unwrap(await renderService.status(renderId));
              const rawProg = Number(st.progress ?? 0);
              const pct = Math.round(rawProg > 0 && rawProg <= 1 ? rawProg * 100 : rawProg);
              setProgress(Math.max(0, Math.min(100, pct)));
              const status = String(st.status || '').toLowerCase();
              if (status === 'completed' || status === 'succeeded') {
                setProgress(100);
                setDownloadUrl(typeof st.downloadUrl === 'string' && st.downloadUrl ? st.downloadUrl : null);
                if (typeof st.downloadPath === 'string' && st.downloadPath) setDownloadPath(st.downloadPath);
                setRenderId(renderId);
                setState('done');
                if (timer) clearInterval(timer);
              } else if (status === 'failed' || status === 'error') {
                fail(st.error);
              }
            } catch (err) {
              fail(err instanceof Error ? err.message : undefined);
            }
          }, 1200);
        })
        .catch((err: unknown) => fail(err instanceof Error ? err.message : undefined));
      })();
      return () => {
        cancelled = true;
        if (timer) clearInterval(timer);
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
  }, [state, format, resolution, fps, projectId, t]);

  if (!open) return null;

  const openExternal = (url: string) => {
    const link = document.createElement('a');
    link.href = url;
    link.target = '_blank';
    link.rel = 'noopener';
    link.click();
  };

  const handleDownload = () => {
    // 新后端返回同源代理下载路径：走携带 JWT 的 axios Blob 下载，避免内网 MinIO 地址不可达或鉴权丢失
    if (isRealApiMode() && downloadPath && renderId) {
      renderService
        .download(renderId)
        .then((blob) => {
          const url = URL.createObjectURL(blob);
          const link = document.createElement('a');
          link.href = url;
          link.download = `WeaveClip-${projectId}-${renderId}.mp4`;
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

          <div>
            <label className="mb-2 block text-xs font-medium text-weave-txt2">{t('editor.export.format')}</label>
            <div className="grid grid-cols-3 gap-2">
              {['mp4', 'mov', 'webm'].map((f) => {
                const unsupported = isRealApiMode() && f !== 'mp4';
                return (
                  <button
                    key={f}
                    type="button"
                    disabled={unsupported}
                    onClick={() => !unsupported && setFormat(f)}
                    className={cn(
                      'rounded-lg border py-2 font-mono text-xs uppercase cursor-pointer',
                      format === f ? 'border-weave-teal bg-weave-teal/10 text-weave-teal' : 'border-weave-line bg-weave-elev text-weave-txt2',
                      unsupported && 'cursor-not-allowed opacity-40'
                    )}
                  >
                    {f}
                  </button>
                );
              })}
            </div>
            {isRealApiMode() && <p className="mt-1.5 text-[10.5px] text-weave-txt3">{t('editor.export.mp4Only')}</p>}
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
            <div className="grid grid-cols-2 gap-2">
              <button type="button" onClick={() => setQuality('high')} className={cn('rounded-lg border py-2 text-xs cursor-pointer', quality === 'high' ? 'border-weave-teal bg-weave-teal/10 text-weave-teal' : 'border-weave-line bg-weave-elev text-weave-txt2')}>
                {t('editor.export.qHigh')}
              </button>
              <button type="button" onClick={() => setQuality('mid')} className={cn('rounded-lg border py-2 text-xs cursor-pointer', quality === 'mid' ? 'border-weave-teal bg-weave-teal/10 text-weave-teal' : 'border-weave-line bg-weave-elev text-weave-txt2')}>
                {t('editor.export.qMid')}
              </button>
            </div>
          </div>

          <div className="flex items-center justify-between rounded-xl border border-weave-line bg-weave-elev px-3.5 py-3 text-xs">
            <span className="text-weave-txt3">{t('editor.export.summary')}</span>
            <span className="font-mono font-semibold text-weave-txt">~ {(dsl.duration * (resolution === '2160p' ? 3.2 : resolution === '1080p' ? 1.4 : 0.7) * (quality === 'high' ? 1.3 : 1)).toFixed(1)} MB</span>
          </div>

          {state !== 'idle' && (
            <div className={cn('rounded-xl border p-3.5', state === 'error' ? 'border-red-500/40 bg-red-500/10' : 'border-weave-teal/30 bg-weave-teal/8')} data-testid="export-status-box">
              <div className="flex items-center justify-between text-xs">
                <span className={cn('flex items-center gap-1.5', state === 'error' ? 'text-red-300' : 'text-weave-teal')}>
                  {state === 'error' ? <AlertCircle size={14} /> : state === 'done' ? <CheckCircle2 size={14} /> : <Loader2 size={14} className="animate-spin" />}
                  {state === 'error' ? errorMsg || t('editor.export.failed') : state === 'done' ? t('editor.export.done') : savingFirst ? t('editor.export.savingTimeline') : t('editor.export.exporting')}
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

          <p className="text-[11px] leading-relaxed text-weave-txt3">{isRealApiMode() ? t('editor.export.realNotice') : t('editor.export.mockNotice')}</p>
        </div>

        <div className="space-y-2 border-t border-weave-line p-5">
          {state === 'done' ? (
            <Button variant="default" className="w-full h-10" onClick={handleDownload} data-testid="export-download-btn">
              <Download size={15} />
              {downloadUrl || downloadPath ? t('editor.export.downloadVideo') : t('editor.export.download')}
            </Button>
          ) : (
            <Button variant="default" className="w-full h-10 text-sm" disabled={state === 'running'} onClick={() => setState('running')}>
              {state === 'running' ? <Loader2 size={15} className="animate-spin" /> : <Film size={15} />}
              {state === 'running' ? t('editor.export.exporting') : t('editor.export.start')}
            </Button>
          )}
        </div>
      </div>
    </div>
  );
}
