import { useCallback, useEffect, useRef, useState } from 'react';
import { useParams, Link } from 'react-router-dom';
import { ArrowLeft, Undo2, Redo2, Magnet, Palette, Download, CheckCircle2, Loader2, AlertCircle } from 'lucide-react';
import type { CSSProperties } from 'react';
import { useAppTranslation } from '@/hooks/useAppTranslation';
import { useEditorStore } from '@/stores/editorStore';
import { LeftLibrary } from '@/components/editor/LeftLibrary';
import { PreviewStage } from '@/components/editor/PreviewStage';
import { InspectorPanel } from '@/components/editor/InspectorPanel';
import { ExportDrawer } from '@/components/editor/ExportDrawer';
import { BrandKitModal } from '@/components/editor/BrandKitModal';
import { TimelinePanel } from '@/components/timeline/TimelinePanel';
import { WeaveAssistant } from '@/components/assistant/WeaveAssistant';
import { BrandMark } from '@/components/BrandLogo';
import { Button } from '@/components/ui/button';
import { isRealApiMode } from '@/lib/utils';
import { loadEditorProject, saveEditorTimeline } from '@/services/realWorkflow';
import { generateService } from '@/services/generateService';
import { Sparkles } from 'lucide-react';

export function EditorPage() {
  const { t } = useAppTranslation();
  const { projectId = 'demo-tokyo' } = useParams<{ projectId?: string }>();
  const [brandOpen, setBrandOpen] = useState(false);
  const [loadingProject, setLoadingProject] = useState(isRealApiMode());
  const [loadError, setLoadError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [genBanner, setGenBanner] = useState<{
    kind: 'processing' | 'done' | 'manual' | 'error' | 'need_input';
    message: string;
  } | null>(null);
  const genReloadRef = useRef<(() => Promise<void>) | null>(null);
  const [saveState, setSaveState] = useState<'saved' | 'dirty' | 'saving' | 'error'>('saved');
  const savedVersionRef = useRef<number>(useEditorStore.getState().version);
  const baselineVersionRef = useRef<number | null>(null);
  const initialLoadRef = useRef<Promise<void> | null>(null);
  const dslVersion = useEditorStore((s) => s.version);

  const projectTitle = useEditorStore((s) => s.projectTitle);
  const setProjectTitle = useEditorStore((s) => s.setProjectTitle);
  const undo = useEditorStore((s) => s.undo);
  const redo = useEditorStore((s) => s.redo);
  const pastLen = useEditorStore((s) => s.past.length);
  const futureLen = useEditorStore((s) => s.future.length);
  const magnetEnabled = useEditorStore((s) => s.magnetEnabled);
  const setMagnetEnabled = useEditorStore((s) => s.setMagnetEnabled);
  const setExportOpen = useEditorStore((s) => s.setExportOpen);
  const brandColor = useEditorStore((s) => s.brandColor);

  // 真实模式：按路由 projectId 加载后端项目/时间线/素材
  useEffect(() => {
    if (!isRealApiMode()) return;
    let cancelled = false;
    setLoadingProject(true);
    setLoadError(null);
    try {
      const n = sessionStorage.getItem(`weaveclip-notice-${projectId}`);
      if (n) {
        setNotice(n);
        sessionStorage.removeItem(`weaveclip-notice-${projectId}`);
      }
    } catch { /* ignore */ }

    baselineVersionRef.current = null;
    initialLoadRef.current = loadEditorProject(projectId)
      .then(() => {
        if (cancelled) return;
        savedVersionRef.current = useEditorStore.getState().version;
        baselineVersionRef.current = useEditorStore.getState().version;
        setSaveState('saved');
      })
      .catch((err: unknown) => {
        baselineVersionRef.current = useEditorStore.getState().version;
        if (!cancelled) setLoadError(err instanceof Error ? err.message : t('editor.loadFailed'));
      })
      .finally(() => {
        if (!cancelled) setLoadingProject(false);
      });
    return () => { cancelled = true; };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [projectId]);

  // 追踪从创作页发起的 /generate 异步任务：展示进度并在未发生手动改动时自动加载成片
  useEffect(() => {
    if (!isRealApiMode()) return;
    let raw: string | null = null;
    try { raw = sessionStorage.getItem(`weaveclip-gen-${projectId}`); } catch { /* ignore */ }
    if (!raw) return;
    let generationId = '';
    try { generationId = String((JSON.parse(raw) as { generationId?: string }).generationId || ''); } catch { /* ignore */ }
    if (!generationId) return;

    let cancelled = false;
    let timer: ReturnType<typeof setInterval> | undefined;
    setGenBanner({ kind: 'processing', message: t('editor.genRunning') });

    const loadGenerated = async () => {
      // 先等待初始项目加载结束，避免较慢的旧快照 hydrate 覆盖随后拉到的 AI 成片
      const pendingInitial = initialLoadRef.current;
      if (pendingInitial) await pendingInitial.catch(() => {});
      if (cancelled) return;
      await loadEditorProject(projectId);
      savedVersionRef.current = useEditorStore.getState().version;
      setSaveState('saved');
      try { sessionStorage.removeItem(`weaveclip-gen-${projectId}`); } catch { /* ignore */ }
      if (!cancelled) setGenBanner({ kind: 'done', message: t('editor.genLoaded') });
    };
    genReloadRef.current = loadGenerated;

    const stop = () => { if (timer) clearInterval(timer); };
    timer = setInterval(async () => {
      if (cancelled) return;
      try {
        const st = await generateService.status(generationId);
        if (cancelled) return;
        if (st.status === 'completed') {
          stop();
          const baseVersion = baselineVersionRef.current;
          const editedInBetween = baseVersion !== null && useEditorStore.getState().version !== baseVersion;
          if (editedInBetween) {
            try { sessionStorage.removeItem(`weaveclip-gen-${projectId}`); } catch { /* ignore */ }
            setGenBanner({ kind: 'manual', message: t('editor.genDoneManual') });
          } else {
            await loadGenerated();
          }
        } else if (st.status === 'failed') {
          stop();
          try { sessionStorage.removeItem(`weaveclip-gen-${projectId}`); } catch { /* ignore */ }
          setGenBanner({ kind: 'error', message: `${t('editor.genFailed')}: ${st.error || ''}` });
        } else if (st.status === 'need_input') {
          stop();
          try { sessionStorage.removeItem(`weaveclip-gen-${projectId}`); } catch { /* ignore */ }
          setGenBanner({ kind: 'need_input', message: `${t('editor.genNeedInput')}: ${(st.questions || []).join(' / ')}` });
        }
      } catch {
        // 单次查询失败继续轮询（最长由浏览器会话自然结束或用户关闭页面）
      }
    }, 1500);

    return () => { cancelled = true; stop(); };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [projectId]);

  const saveNow = useCallback(async () => {
    if (!isRealApiMode() || loadingProject) return;
    const v = useEditorStore.getState().version;
    const currentDsl = useEditorStore.getState().dsl;
    setSaveState('saving');
    try {
      await saveEditorTimeline(projectId, currentDsl, 'Editor save');
      savedVersionRef.current = v;
      setSaveState(useEditorStore.getState().version === v ? 'saved' : 'dirty');
    } catch {
      setSaveState('error');
    }
  }, [projectId, loadingProject]);

  // 防抖自动保存（1.5s）：本地编辑或应用修改单产生的新 version 落库为后端新版本
  useEffect(() => {
    if (!isRealApiMode() || loadingProject) return;
    if (dslVersion === savedVersionRef.current) {
      if (saveState !== 'saving') setSaveState('saved');
      return;
    }
    setSaveState('dirty');
    const timer = setTimeout(() => { void saveNow(); }, 1500);
    return () => clearTimeout(timer);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [dslVersion, loadingProject, saveNow]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const target = e.target as HTMLElement | null;
      if (target && (target.tagName === 'INPUT' || target.tagName === 'TEXTAREA' || target.isContentEditable)) return;
      const mod = e.metaKey || e.ctrlKey;
      if (e.code === 'Space') {
        e.preventDefault();
        useEditorStore.getState().togglePlay();
      } else if (mod && e.key.toLowerCase() === 'z') {
        e.preventDefault();
        if (e.shiftKey) useEditorStore.getState().redo();
        else useEditorStore.getState().undo();
      } else if (mod && e.key.toLowerCase() === 'y') {
        e.preventDefault();
        useEditorStore.getState().redo();
      } else if (e.key === 'Delete' || e.key === 'Backspace') {
        e.preventDefault();
        useEditorStore.getState().deleteSelectedClip();
      } else if (mod && e.key.toLowerCase() === 'b') {
        e.preventDefault();
        useEditorStore.getState().splitAtPlayhead();
      } else if (mod && e.key.toLowerCase() === 's') {
        e.preventDefault();
        void saveNow();
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [saveNow]);

  return (
    <div
      className="flex h-screen w-screen flex-col overflow-hidden bg-weave-bg text-weave-txt"
      style={{ '--color-weave-teal': brandColor } as CSSProperties}
      data-testid="editor-page"
    >
      {/* Top bar */}
      <header className="flex h-12 shrink-0 items-center justify-between border-b border-weave-line bg-[#17181C] px-3">
        <div className="flex min-w-0 items-center gap-2.5">
          <Link to="/app" title={t('editor.backHome')} className="rounded-md p-1.5 text-weave-txt3 hover:bg-weave-elev hover:text-weave-txt">
            <ArrowLeft size={16} />
          </Link>
          <BrandMark size={26} />
          <div className="ml-1 flex items-center gap-3 border-l border-weave-line pl-3">
            <input
              value={projectTitle}
              onChange={(e) => setProjectTitle(e.target.value)}
              aria-label="project title"
              className="w-48 rounded bg-transparent px-1.5 py-0.5 text-[13px] font-medium text-weave-txt hover:bg-weave-elev focus:bg-weave-elev focus:outline-none"
            />
            {isRealApiMode() ? (
              <button
                type="button"
                onClick={() => void saveNow()}
                className="hidden items-center gap-1 rounded px-1.5 py-0.5 text-[11px] text-weave-txt3 hover:bg-weave-elev sm:flex cursor-pointer"
                data-testid="save-status"
                title={t('editor.saveNow')}
              >
                {saveState === 'saving' ? <Loader2 size={12} className="animate-spin text-weave-teal" /> :
                  saveState === 'error' ? <AlertCircle size={12} className="text-red-400" /> :
                  <CheckCircle2 size={12} className={saveState === 'saved' ? 'text-weave-teal' : 'text-amber-400'} />}
                {saveState === 'saving' ? t('editor.saving') :
                  saveState === 'error' ? t('editor.saveFailed') :
                  saveState === 'dirty' ? t('editor.unsaved') : t('editor.saved')}
              </button>
            ) : (
              <span className="hidden items-center gap-1 text-[11px] text-weave-txt3 sm:flex">
                <CheckCircle2 size={12} className="text-weave-teal" />
                {t('editor.saved')}
              </span>
            )}
          </div>
        </div>

        <div className="flex items-center gap-1.5">
          <button
            type="button"
            onClick={undo}
            disabled={pastLen === 0}
            title={t('editor.undo')}
            data-testid="top-undo"
            className="rounded-md p-1.5 text-weave-txt2 hover:bg-weave-elev disabled:opacity-35 cursor-pointer"
          >
            <Undo2 size={16} />
          </button>
          <button
            type="button"
            onClick={redo}
            disabled={futureLen === 0}
            title={t('editor.redo')}
            className="rounded-md p-1.5 text-weave-txt2 hover:bg-weave-elev disabled:opacity-35 cursor-pointer"
          >
            <Redo2 size={16} />
          </button>
          <div className="mx-1.5 h-4 w-px bg-weave-line" />
          <button
            type="button"
            onClick={() => setMagnetEnabled(!magnetEnabled)}
            className={`flex items-center gap-1 rounded-md px-2 py-1.5 text-xs cursor-pointer ${magnetEnabled ? 'text-weave-teal' : 'text-weave-txt3'}`}
          >
            <Magnet size={14} />
            <span className="hidden lg:inline">{t('editor.magnet')}</span>
          </button>
        </div>

        <div className="flex items-center gap-2">
          <Button variant="ghost" size="sm" onClick={() => setBrandOpen(true)}>
            <Palette size={14} className="text-weave-ai" />
            <span className="hidden md:inline">{t('editor.brandLib')}</span>
          </Button>
          <Button variant="default" size="sm" className="h-8 px-3.5" onClick={() => setExportOpen(true)} data-testid="open-export">
            <Download size={14} />
            {t('editor.exportBtn')}
          </Button>
        </div>
      </header>

      {genBanner && (
        <div
          className="flex items-center justify-between gap-3 border-b border-weave-ai/25 bg-[#1D1B2B] px-4 py-1.5 text-xs"
          data-testid="gen-status-banner"
        >
          <span className={genBanner.kind === 'error' ? 'text-red-300' : 'flex items-center gap-1.5 text-[#D7D0FF]'}>
            {genBanner.kind === 'processing' && <Loader2 size={12} className="animate-spin text-weave-ai" />}
            {genBanner.kind !== 'error' && genBanner.kind !== 'processing' && <Sparkles size={12} className="text-weave-ai" />}
            {genBanner.message}
          </span>
          <span className="flex items-center gap-2">
            {genBanner.kind === 'manual' && (
              <button
                type="button"
                data-testid="gen-load-btn"
                onClick={() => { void genReloadRef.current?.(); }}
                className="rounded bg-weave-ai px-2 py-0.5 text-[11px] font-medium text-white hover:brightness-110 cursor-pointer"
              >
                {t('editor.genLoadBtn')}
              </button>
            )}
            <button type="button" onClick={() => setGenBanner(null)} className="text-weave-txt3 hover:text-weave-txt cursor-pointer">✕</button>
          </span>
        </div>
      )}

      {(loadError || notice) && (
        <div className="flex items-center justify-between border-b border-weave-line bg-weave-elev px-4 py-1.5 text-xs" data-testid="editor-banner">
          <span className={loadError ? 'text-red-300' : 'text-amber-200'}>{loadError || notice}</span>
          <button type="button" onClick={() => { setLoadError(null); setNotice(null); }} className="text-weave-txt3 hover:text-weave-txt cursor-pointer">✕</button>
        </div>
      )}

      {/* Main 4-column workspace row */}
      <div className="flex min-h-0 flex-1 overflow-hidden">
        <div className="h-full w-[318px] shrink-0">
          <LeftLibrary />
        </div>
        <div className="h-full min-w-0 flex-1">
          <PreviewStage />
        </div>
        <div className="h-full w-[356px] shrink-0 border-l border-weave-line">
          <WeaveAssistant projectId={projectId} />
        </div>
        <div className="h-full w-[286px] shrink-0">
          <InspectorPanel />
        </div>
      </div>

      {/* Full-width timeline */}
      <TimelinePanel />

      <ExportDrawer projectId={projectId} />
      <BrandKitModal open={brandOpen} onClose={() => setBrandOpen(false)} />
    </div>
  );
}
export default EditorPage;
