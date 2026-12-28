import { useEffect, useRef, useState } from 'react';
import { Sparkles, Loader2, Subtitles, Scissors, AlertCircle } from 'lucide-react';
import { useAppTranslation } from '@/hooks/useAppTranslation';
import { useEditorStore } from '@/stores/editorStore';
import { analyzeService, assetService } from '@/services/assetService';
import { isRealApiMode } from '@/lib/utils';
import { Button } from '@/components/ui/button';
import { mapTranscriptsToTimeline } from '@/utils/insightInsert';

export function AssetInsightSection({ projectId }: { projectId: string }) {
  const { t } = useAppTranslation();
  const assets = useEditorStore((s) => s.assets);
  const dsl = useEditorStore((s) => s.dsl);
  const updateAsset = useEditorStore((s) => s.updateAsset);
  const insertHighlightClip = useEditorStore((s) => s.insertHighlightClip);
  const addTranscriptCaptions = useEditorStore((s) => s.addTranscriptCaptions);

  const [running, setRunning] = useState(false);
  const [progress, setProgress] = useState(0);
  const [statusNote, setStatusNote] = useState<string | null>(null);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const stopRef = useRef<(() => void) | null>(null);

  useEffect(() => () => { if (stopRef.current) stopRef.current(); }, []);

  const real = isRealApiMode() && /^\d+$/.test(String(projectId));

  const startAnalyze = async () => {
    if (!real || running) return;
    if (stopRef.current) stopRef.current();
    setRunning(true);
    setProgress(0);
    setErrorMsg(null);
    setStatusNote(null);
    let cancelled = false;
    const timerRef: { t?: ReturnType<typeof setInterval> } = {};
    let consecutiveErrors = 0;
    const stop = () => {
      cancelled = true;
      if (timerRef.t) clearInterval(timerRef.t);
      stopRef.current = null;
    };
    stopRef.current = stop;

    try {
      const started = await analyzeService.start(projectId);
      const id = String(started.analysisId);
      timerRef.t = setInterval(async () => {
        if (cancelled) return;
        try {
          const st = await analyzeService.status(projectId, id);
          consecutiveErrors = 0;
          setProgress(Math.max(0, Math.min(100, Number(st.progress ?? 0))));
          for (const r of st.results || []) {
            if (r.analysis) updateAsset(String(r.assetId), { analysis: r.analysis });
          }
          const status = String(st.status || '').toLowerCase();
          if (status === 'completed' || status === 'done') {
            stop();
            // 拉一次最新资产库补齐 thumbnail/playback 与全量 analysis
            const fresh = await assetService.list(projectId).catch(() => []);
            for (const a of fresh) updateAsset(a.id, a);
            setProgress(100);
            setRunning(false);
            setStatusNote(t('editor.insight.done'));
          } else if (status === 'failed' || status === 'error') {
            stop();
            setRunning(false);
            setErrorMsg(st.error || t('editor.insight.failed'));
          }
        } catch (err) {
          // 单次网络抖动不终止轮询：连续失败达到 6 次（约 9 秒）才判定异常停止
          consecutiveErrors += 1;
          if (consecutiveErrors < 6) return;
          stop();
          setRunning(false);
          setErrorMsg(err instanceof Error ? err.message : t('editor.insight.failed'));
        }
      }, 1500);
    } catch (err) {
      setRunning(false);
      setErrorMsg(err instanceof Error ? err.message : t('editor.insight.failed'));
    }
  };

  const captionCandidates = mapTranscriptsToTimeline(dsl, assets);
  const assetList = assets.filter((a) => a.type === 'video' || a.type === 'audio');
  const insightCards = assetList
    .map((a) => {
      const an = a.analysis;
      if (!an) return null;
      const moments = an.vision && typeof an.vision === 'object' ? (an.vision.strongMoments || []) : [];
      const scenesCount = an.clipsAnalyzed ?? (Array.isArray(an.scenes) ? an.scenes.length : 0);
      const segs = an.transcript?.segments?.length || 0;
      if (!scenesCount && !moments.length && !segs) return null;
      return { asset: a, scenesCount, moments, segs };
    })
    .filter(Boolean) as Array<{
      asset: (typeof assetList)[number];
      scenesCount: number;
      moments: Array<{ time: number; reason?: string }>;
      segs: number;
    }>;

  const flashToast = (msg: string) => {
    // 复用窗口自定义事件，让 LeftLibrary 顶部的 toast 区域统一展示
    window.dispatchEvent(new CustomEvent('weaveclip:toast', { detail: msg }));
  };

  return (
    <div className="space-y-2.5 rounded-xl border border-weave-ai/25 bg-[#181726] p-2.5" data-testid="asset-insight-panel">
      <div className="flex items-center justify-between">
        <span className="flex items-center gap-1.5 text-[12px] font-semibold text-[#D7D0FF]">
          <Sparkles size={13} className="text-weave-ai" />
          {t('editor.insight.title')}
        </span>
        {captionCandidates.length > 0 && (
          <span className="font-mono text-[10px] text-weave-teal">{t('editor.insight.candidatesShort', { n: captionCandidates.length })}</span>
        )}
      </div>
      <p className="text-[10.5px] leading-relaxed text-weave-txt3">{t('editor.insight.desc')}</p>

      {!real && (
        <p className="rounded-md bg-black/30 px-2 py-1.5 text-[10px] text-weave-txt3">{t('editor.insight.realOnly')}</p>
      )}

      {real && (
        <Button variant="outline" size="sm" className="w-full" disabled={running || assetList.length === 0} onClick={() => void startAnalyze()} data-testid="start-analyze-btn">
          {running ? <Loader2 size={12} className="animate-spin text-weave-ai" /> : <Sparkles size={12} className="text-weave-ai" />}
          {running ? `${t('editor.insight.running')} ${progress}%` : t('editor.insight.startBtn')}
        </Button>
      )}
      {running && (
        <div className="h-1 overflow-hidden rounded-full bg-black/40">
          <div className="h-full rounded-full bg-weave-ai transition-all" style={{ width: `${progress}%` }} />
        </div>
      )}
      {errorMsg && (
        <div className="flex items-start gap-1.5 rounded-md bg-red-500/10 px-2 py-1.5 text-[10.5px] text-red-300" data-testid="analyze-error">
          <AlertCircle size={12} className="mt-0.5 shrink-0" />
          <span>{errorMsg}</span>
        </div>
      )}
      {statusNote && !errorMsg && <p className="text-[10.5px] text-weave-teal">{statusNote}</p>}

      {insightCards.map(({ asset, scenesCount, moments, segs }) => (
        <div key={asset.id} className="space-y-1.5 rounded-lg border border-weave-line bg-[#131318] p-2" data-testid={`insight-card-${asset.id}`}>
          <div className="truncate text-[11px] font-medium text-weave-txt" title={asset.fileName}>{asset.fileName}</div>
          <div className="flex flex-wrap gap-1 text-[10px] text-weave-txt3">
            {scenesCount > 0 && <span className="rounded bg-white/5 px-1.5 py-0.5">{t('editor.insight.scenes', { n: scenesCount })}</span>}
            {segs > 0 && <span className="rounded bg-white/5 px-1.5 py-0.5">{t('editor.insight.segments', { n: segs })}</span>}
          </div>
          {moments.slice(0, 4).map((m, idx) => (
            <button
              key={`${asset.id}-m-${idx}`}
              type="button"
              title={m.reason || `${m.time}s`}
              data-testid={`highlight-btn-${asset.id}-${idx}`}
              onClick={() => {
                const ok = insertHighlightClip(String(asset.id), Math.max(0, m.time - 1), 3);
                flashToast(ok ? t('editor.insight.highlightAdded') : t('editor.insight.highlightFailed'));
              }}
              className="flex w-full items-center justify-between gap-1.5 rounded-md border border-weave-teal/25 bg-weave-teal/8 px-2 py-1 text-left text-[10.5px] text-weave-teal hover:bg-weave-teal/15 cursor-pointer"
            >
              <span className="truncate">
                <Scissors size={10} className="mr-1 inline" />
                {m.time.toFixed(1)}s{m.reason ? ` · ${m.reason}` : ''}
              </span>
              <span className="shrink-0 font-semibold">+ {t('editor.insight.insert')}</span>
            </button>
          ))}
        </div>
      ))}

      {real && (
        <Button
          size="sm"
          variant="outline"
          className="w-full border-weave-teal/40 text-weave-teal"
          disabled={captionCandidates.length === 0}
          data-testid="transcript-caption-btn"
          onClick={() => {
            const fresh = mapTranscriptsToTimeline(useEditorStore.getState().dsl, useEditorStore.getState().assets);
            const added = addTranscriptCaptions(fresh);
            flashToast(added > 0 ? t('editor.insight.captionsAdded', { n: added }) : t('editor.insight.noNewCaptions'));
          }}
        >
          <Subtitles size={12} />
          {captionCandidates.length > 0
            ? t('editor.insight.transcriptBtnWithCount', { n: captionCandidates.length })
            : t('editor.insight.transcriptBtn')}
        </Button>
      )}
    </div>
  );
}
