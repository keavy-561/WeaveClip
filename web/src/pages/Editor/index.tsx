import { useEffect, useState } from 'react';
import { useParams, Link } from 'react-router-dom';
import { ArrowLeft, Undo2, Redo2, Magnet, Palette, Download, CheckCircle2 } from 'lucide-react';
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

export function EditorPage() {
  const { t } = useAppTranslation();
  const { projectId = 'demo-tokyo' } = useParams<{ projectId?: string }>();
  const [brandOpen, setBrandOpen] = useState(false);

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
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, []);

  return (
    <div
      className="flex h-screen w-screen flex-col overflow-hidden bg-weave-bg text-weave-txt"
      style={{ '--color-weave-teal': brandColor } as CSSProperties}
      data-testid="editor-page"
    >
      {/* Top bar */}
      <header className="flex h-12 shrink-0 items-center justify-between border-b border-weave-line bg-[#17181C] px-3">
        <div className="flex min-w-0 items-center gap-2.5">
          <Link to="/" title={t('editor.backHome')} className="rounded-md p-1.5 text-weave-txt3 hover:bg-weave-elev hover:text-weave-txt">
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
            <span className="hidden items-center gap-1 text-[11px] text-weave-txt3 sm:flex">
              <CheckCircle2 size={12} className="text-weave-teal" />
              {t('editor.saved')}
            </span>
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
