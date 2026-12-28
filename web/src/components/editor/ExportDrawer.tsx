import { useEffect, useState } from 'react';
import { X, Film, CheckCircle2, Download, Loader2 } from 'lucide-react';
import { useAppTranslation } from '@/hooks/useAppTranslation';
import { useEditorStore } from '@/stores/editorStore';
import { renderService } from '@/services/generateService';
import { isRealApiMode } from '@/lib/utils';
import { Button } from '@/components/ui/button';
import { cn } from '@/lib/utils';

export function ExportDrawer({ projectId = 'demo-tokyo' }: { projectId?: string }) {
  const { t } = useAppTranslation();
  const open = useEditorStore((s) => s.exportOpen);
  const setOpen = useEditorStore((s) => s.setExportOpen);
  const dsl = useEditorStore((s) => s.dsl);

  const [format, setFormat] = useState('mp4');
  const [resolution, setResolution] = useState('1080p');
  const [fps, setFps] = useState(30);
  const [quality, setQuality] = useState<'high' | 'mid'>('high');
  const [progress, setProgress] = useState(0);
  const [state, setState] = useState<'idle' | 'running' | 'done'>('idle');

  useEffect(() => {
    if (!open) {
      setProgress(0);
      setState('idle');
    }
  }, [open]);

  useEffect(() => {
    if (state !== 'running') return;
    if (isRealApiMode()) {
      let timer: ReturnType<typeof setInterval>;
      renderService
        .start(projectId, { format, resolution, fps })
        .then((res: unknown) => {
          const r = res as { renderId?: string; id?: string };
          const renderId = r?.renderId || r?.id || '';
          timer = setInterval(async () => {
            try {
              const st = (await renderService.status(renderId)) as { progress?: number; status?: string };
              const p = Math.round((st.progress || 0) * (st.progress && st.progress <= 1 ? 100 : 1));
              setProgress(Math.min(100, p || 50));
              if (st.status === 'completed' || st.status === 'succeeded') {
                setProgress(100);
                setState('done');
                clearInterval(timer);
              }
            } catch {
              clearInterval(timer);
            }
          }, 1200);
        })
        .catch(() => setState('idle'));
      return () => clearInterval(timer);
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
  }, [state, format, resolution, fps, projectId]);

  if (!open) return null;

  const handleDownloadFrame = () => {
    const link = document.createElement('a');
    link.href = '/samples/tokyo-night.jpg';
    link.download = `WeaveClip-${projectId}-preview.jpg`;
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
              {['mp4', 'mov', 'webm'].map((f) => (
                <button key={f} type="button" onClick={() => setFormat(f)} className={cn('rounded-lg border py-2 font-mono text-xs uppercase cursor-pointer', format === f ? 'border-weave-teal bg-weave-teal/10 text-weave-teal' : 'border-weave-line bg-weave-elev text-weave-txt2')}>
                  {f}
                </button>
              ))}
            </div>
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
            <div className="rounded-xl border border-weave-teal/30 bg-weave-teal/8 p-3.5">
              <div className="flex items-center justify-between text-xs">
                <span className="flex items-center gap-1.5 text-weave-teal">
                  {state === 'done' ? <CheckCircle2 size={14} /> : <Loader2 size={14} className="animate-spin" />}
                  {state === 'done' ? t('editor.export.done') : t('editor.export.exporting')}
                </span>
                <span className="font-mono font-semibold text-weave-txt">{progress}%</span>
              </div>
              <div className="mt-2.5 h-1.5 overflow-hidden rounded-full bg-black/40">
                <div className="h-full rounded-full bg-weave-teal transition-all" style={{ width: `${progress}%` }} />
              </div>
            </div>
          )}

          <p className="text-[11px] leading-relaxed text-weave-txt3">{t('editor.export.mockNotice')}</p>
        </div>

        <div className="space-y-2 border-t border-weave-line p-5">
          {state === 'done' ? (
            <Button variant="default" className="w-full h-10" onClick={handleDownloadFrame}>
              <Download size={15} />
              {t('editor.export.download')}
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
