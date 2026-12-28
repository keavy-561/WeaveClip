import { useRef, useState } from 'react';
import { Scissors, Trash2, Magnet, ZoomIn, ZoomOut, Type, Film, Music2, Layers, Sparkles } from 'lucide-react';
import { useAppTranslation } from '@/hooks/useAppTranslation';
import { useEditorStore, computeSnappedStart, selectDisplayedDsl } from '@/stores/editorStore';
import type { Clip, Track } from '@/types/timeline';
import { getAssetName, getAssetThumb } from '@/data/mockProject';
import { cn } from '@/lib/utils';

const HEADER_W = 126;
const RULER_H = 28;

const LANE_ORDER: Array<{ id: string; labelKey: string; short: string; height: number; icon: typeof Film }> = [
  { id: 't1-caption', labelKey: 'editor.track.caption', short: 'T1', height: 40, icon: Type },
  { id: 'v2-pip', labelKey: 'editor.track.pip', short: 'V2', height: 44, icon: Layers },
  { id: 'v1-main', labelKey: 'editor.track.main', short: 'V1', height: 62, icon: Film },
  { id: 'a1-music', labelKey: 'editor.track.music', short: 'A1', height: 48, icon: Music2 },
];

type DragMode = 'move' | 'left' | 'right';

export function TimelinePanel() {
  const { t } = useAppTranslation();
  const [pxPerSec, setPxPerSec] = useState(30);
  const scrollRef = useRef<HTMLDivElement>(null);
  const contentRef = useRef<HTMLDivElement>(null);

  const playhead = useEditorStore((s) => s.playhead);
  const selectedClipId = useEditorStore((s) => s.selectedClipId);
  const magnetEnabled = useEditorStore((s) => s.magnetEnabled);
  const proposalPreviewId = useEditorStore((s) => s.proposalPreviewId);

  useEditorStore((s) => s.version);
  const dsl = useEditorStore((s) => s.dsl);
  const displayedDsl = useEditorStore(selectDisplayedDsl);
  const assets = useEditorStore((s) => s.assets);

  const setPlayhead = useEditorStore((s) => s.setPlayhead);
  const selectClip = useEditorStore((s) => s.selectClip);
  const splitAtPlayhead = useEditorStore((s) => s.splitAtPlayhead);
  const deleteSelectedClip = useEditorStore((s) => s.deleteSelectedClip);
  const setMagnetEnabled = useEditorStore((s) => s.setMagnetEnabled);
  const beginClipEdit = useEditorStore((s) => s.beginClipEdit);
  const endClipEdit = useEditorStore((s) => s.endClipEdit);
  const moveClipTransient = useEditorStore((s) => s.moveClipTransient);
  const trimClipTransient = useEditorStore((s) => s.trimClipTransient);
  const previewProposal = useEditorStore((s) => s.previewProposal);
  const applyProposal = useEditorStore((s) => s.applyProposal);

  const totalWidth = Math.max(1600, (displayedDsl.duration + 8) * pxPerSec);

  const startScrub = (e: React.PointerEvent) => {
    e.preventDefault();
    const updateFromClientX = (clientX: number) => {
      const el = contentRef.current;
      if (!el) return;
      const rect = el.getBoundingClientRect();
      const sec = (clientX - rect.left) / pxPerSec;
      setPlayhead(sec);
    };
    updateFromClientX(e.clientX);
    const onMove = (ev: PointerEvent) => updateFromClientX(ev.clientX);
    const onUp = () => {
      window.removeEventListener('pointermove', onMove);
      window.removeEventListener('pointerup', onUp);
    };
    window.addEventListener('pointermove', onMove);
    window.addEventListener('pointerup', onUp);
  };

  const startClipDrag = (e: React.PointerEvent, clip: Clip, mode: DragMode) => {
    e.stopPropagation();
    e.preventDefault();
    selectClip(clip.id);
    beginClipEdit();
    const startX = e.clientX;
    const origStart = clip.start;
    const origDur = clip.duration;
    let moved = false;

    const onMove = (ev: PointerEvent) => {
      const deltaSec = (ev.clientX - startX) / pxPerSec;
      if (Math.abs(deltaSec) > 0.01) moved = true;
      if (mode === 'move') {
        const desired = Math.max(0, origStart + deltaSec);
        const snapped = computeSnappedStart(useEditorStore.getState(), clip.id, desired);
        moveClipTransient(clip.id, snapped);
      } else if (mode === 'right') {
        trimClipTransient(clip.id, origDur + deltaSec, 'right');
      } else {
        trimClipTransient(clip.id, origDur - deltaSec, 'left');
      }
    };
    const onUp = () => {
      if (moved) endClipEdit(mode === 'move' ? '移动片段' : '修剪片段');
      else useEditorStore.setState({ txSnapshot: null });
      window.removeEventListener('pointermove', onMove);
      window.removeEventListener('pointerup', onUp);
    };
    window.addEventListener('pointermove', onMove);
    window.addEventListener('pointerup', onUp);
  };

  const findOrigClip = (trackId: string, clipId: string): Clip | undefined =>
    dsl.tracks.find((tr) => tr.id === trackId)?.clips.find((c) => c.id === clipId);

  const isClipChangedByProposal = (track: Track, clip: Clip): boolean => {
    if (!proposalPreviewId) return false;
    const orig = findOrigClip(track.id, clip.id);
    if (!orig) return true;
    return (
      Math.abs(orig.start - clip.start) > 0.01 ||
      Math.abs(orig.duration - clip.duration) > 0.01 ||
      orig.assetId !== clip.assetId ||
      orig.text !== clip.text ||
      orig.speed !== clip.speed
    );
  };

  const rulerMarks: number[] = [];
  const step = pxPerSec >= 26 ? 5 : 10;
  for (let s = 0; s <= Math.ceil(totalWidth / pxPerSec); s += step) rulerMarks.push(s);

  return (
    <section className="flex flex-col border-t border-weave-line bg-weave-bg" style={{ height: 284 }} data-testid="timeline-panel">
      {/* Toolbar */}
      <div className="flex h-10 shrink-0 items-center justify-between border-b border-weave-line bg-weave-panel px-3">
        <div className="flex items-center gap-1.5">
          <button
            type="button"
            onClick={() => splitAtPlayhead()}
            className="flex items-center gap-1 rounded-md bg-weave-elev px-2.5 py-1 text-xs text-weave-txt hover:bg-weave-elev2 cursor-pointer"
            data-testid="tl-split"
          >
            <Scissors size={13} className="text-weave-teal" />{t('editor.tl.split')}
          </button>
          <button
            type="button"
            onClick={() => deleteSelectedClip()}
            className="flex items-center gap-1 rounded-md bg-weave-elev px-2.5 py-1 text-xs text-weave-txt hover:bg-weave-elev2 cursor-pointer"
            data-testid="tl-delete"
          >
            <Trash2 size={13} className="text-weave-txt2" />{t('editor.tl.delete')}
          </button>
          <button
            type="button"
            onClick={() => setMagnetEnabled(!magnetEnabled)}
            className={cn('ml-1 flex items-center gap-1 rounded-md px-2 py-1 text-xs cursor-pointer', magnetEnabled ? 'bg-weave-teal/12 text-weave-teal' : 'bg-weave-elev text-weave-txt3')}
          >
            <Magnet size={13} />{t('editor.magnet')}
          </button>
          <span className="ml-2 hidden text-[11px] text-weave-txt3 xl:inline">{t('editor.tl.dragHint')}</span>
        </div>

        <div className="flex items-center gap-2">
          {proposalPreviewId && (
            <div className="mr-3 flex items-center gap-2 rounded-lg border border-weave-ai/40 bg-weave-ai/12 px-2.5 py-1 text-[11px] text-[#D7D0FF]">
              <Sparkles size={11} />
              <span className="max-w-[240px] truncate">{t('editor.proposal.banner')}</span>
              <button type="button" onClick={() => applyProposal(proposalPreviewId)} className="font-semibold text-white hover:underline cursor-pointer">{t('editor.proposal.apply')}</button>
              <button type="button" onClick={() => previewProposal(proposalPreviewId)} className="text-weave-txt3 hover:text-white cursor-pointer">{t('common.close')}</button>
            </div>
          )}
          <button type="button" onClick={() => setPxPerSec((v) => Math.max(12, v - 6))} className="rounded p-1 text-weave-txt3 hover:bg-weave-elev hover:text-weave-txt cursor-pointer" aria-label={t('editor.tl.zoomOut')}>
            <ZoomOut size={14} />
          </button>
          <input
            type="range"
            min={12}
            max={72}
            value={pxPerSec}
            onChange={(e) => setPxPerSec(Number(e.target.value))}
            className="h-1 w-24 accent-teal-400"
            aria-label={t('editor.tl.zoomIn')}
          />
          <button type="button" onClick={() => setPxPerSec((v) => Math.min(72, v + 6))} className="rounded p-1 text-weave-txt3 hover:bg-weave-elev hover:text-weave-txt cursor-pointer" aria-label={t('editor.tl.zoomIn')}>
            <ZoomIn size={14} />
          </button>
        </div>
      </div>

      {/* Tracks body */}
      <div className="flex min-h-0 flex-1 overflow-hidden">
        {/* Fixed left headers */}
        <div className="shrink-0 border-r border-weave-line bg-weave-panel" style={{ width: HEADER_W }}>
          <div className="border-b border-weave-line bg-[#17181C] px-3 text-[10.5px] leading-[28px] text-weave-txt3">
            {t('editor.track.main')} · {displayedDsl.fps}fps
          </div>
          {LANE_ORDER.map((lane) => {
            const Icon = lane.icon;
            return (
              <div
                key={lane.id}
                style={{ height: lane.height }}
                className={cn(
                  'flex items-center justify-between border-b border-weave-line/80 px-2.5',
                  lane.id === 'v1-main' && 'bg-[#1D2224]'
                )}
              >
                <div className="flex items-center gap-1.5 text-xs text-weave-txt2">
                  <Icon size={13} className={lane.id === 't1-caption' ? 'text-weave-ai' : 'text-weave-txt3'} />
                  <div>
                    <div className="font-mono text-[10px] leading-tight text-weave-txt3">{lane.short}</div>
                    <div className="leading-tight">{t(lane.labelKey)}</div>
                  </div>
                </div>
              </div>
            );
          })}
        </div>

        {/* Scrollable timeline */}
        <div ref={scrollRef} className="weave-scroll relative flex-1 overflow-x-auto overflow-y-hidden">
          <div ref={contentRef} style={{ width: totalWidth }} className="relative h-full select-none">
            {/* Ruler */}
            <div
              style={{ height: RULER_H }}
              onPointerDown={startScrub}
              className="relative cursor-ew-resize border-b border-weave-line bg-[#17181C]"
              data-testid="timeline-ruler"
            >
              {rulerMarks.map((s) => (
                <div key={s} className="absolute top-0 bottom-0 border-l border-weave-line2/70 pl-1 pt-1 font-mono text-[10px] text-weave-txt3 tabular-nums" style={{ left: s * pxPerSec }}>
                  00:{String(s).padStart(2, '0')}
                </div>
              ))}
            </div>

            {/* Lanes */}
            {LANE_ORDER.map((lane) => {
              const track = displayedDsl.tracks.find((tr) => tr.id === lane.id);
              const origTrack = dsl.tracks.find((tr) => tr.id === lane.id);
              const deletedByPreview = proposalPreviewId && origTrack ? origTrack.clips.filter((c) => !track?.clips.some((cc) => cc.id === c.id)) : [];
              return (
                <div
                  key={lane.id}
                  style={{ height: lane.height }}
                  className="relative border-b border-weave-line/70 bg-[#141519]"
                  onPointerDown={(e) => {
                    if (e.target === e.currentTarget) {
                      const rect = e.currentTarget.getBoundingClientRect();
                      setPlayhead((e.clientX - rect.left) / pxPerSec);
                    }
                  }}
                >
                  {/* Track center hairline */}
                  <div className="pointer-events-none absolute inset-x-0 top-1/2 border-t border-white/[0.025]" />

                  {/* Preview-deleted ghost */}
                  {deletedByPreview?.map((dc) => (
                    <div
                      key={`ghost-${dc.id}`}
                      style={{ left: dc.start * pxPerSec, width: Math.max(8, dc.duration * pxPerSec - 3) }}
                      className="pointer-events-none absolute top-1.5 bottom-1.5 rounded-md border border-dashed border-weave-ai/50 bg-weave-ai/10"
                    />
                  ))}

                  {track?.clips.map((clip) => {
                    const selected = selectedClipId === clip.id;
                    const changed = isClipChangedByProposal(track, clip);
                    const left = clip.start * pxPerSec;
                    const width = Math.max(12, clip.duration * pxPerSec - 2);

                    if (track.type === 'caption') {
                      return (
                        <div
                          key={clip.id}
                          data-testid={`clip-${clip.id}`}
                          onPointerDown={(e) => startClipDrag(e, clip, 'move')}
                          style={{ left, width }}
                          className={cn(
                            'group absolute top-1.5 bottom-1.5 cursor-grab overflow-hidden rounded-md border px-2 active:cursor-grabbing',
                            selected ? 'border-weave-teal bg-[#2B2448] text-white' : 'border-weave-ai/35 bg-[#241F3A] text-[#D7D0FF]',
                            changed && 'ring-2 ring-weave-ai bg-weave-ai/35'
                          )}
                        >
                          <div className="truncate pt-1 text-[11px] font-medium leading-none">{clip.text}</div>
                          <div className="mt-1 font-mono text-[9.5px] text-white/40 tabular-nums">{clip.duration.toFixed(1)}s</div>
                        </div>
                      );
                    }

                    if (track.type === 'audio') {
                      return (
                        <div
                          key={clip.id}
                          data-testid={`clip-${clip.id}`}
                          onPointerDown={(e) => startClipDrag(e, clip, 'move')}
                          style={{ left, width }}
                          className={cn(
                            'group absolute top-1 bottom-1 cursor-grab overflow-hidden rounded-md border bg-[#13322E] active:cursor-grabbing',
                            selected ? 'border-weave-teal ring-1 ring-weave-teal' : 'border-weave-teal/40',
                            changed && 'ring-2 ring-weave-ai border-weave-ai'
                          )}
                        >
                          <div className="truncate px-2 pt-1 text-[10px] font-medium text-weave-teal">{getAssetName(assets, clip.assetId)}</div>
                          <svg viewBox="0 0 400 28" preserveAspectRatio="none" className="h-[22px] w-full">
                            {Array.from({ length: 120 }).map((_, i) => {
                              const h = 4 + ((i * 29 + i * i * 7) % 20);
                              return <rect key={i} x={i * 3.33} y={(28 - h) / 2} width={1.8} height={h} fill="#2DD4BF" opacity={0.65} />;
                            })}
                          </svg>
                        </div>
                      );
                    }

                    // Video clip
                    return (
                      <div
                        key={clip.id}
                        data-testid={`clip-${clip.id}`}
                        onPointerDown={(e) => startClipDrag(e, clip, 'move')}
                        style={{ left, width }}
                        className={cn(
                          'group absolute top-1 bottom-1 cursor-grab overflow-hidden rounded-[5px] border bg-[#23252B] active:cursor-grabbing',
                          selected ? 'border-weave-teal ring-2 ring-weave-teal/80 z-10' : 'border-white/10 hover:border-white/30',
                          changed && 'ring-2 ring-weave-ai border-weave-ai z-10'
                        )}
                      >
                        <div className="flex h-full w-full overflow-hidden">
                          {Array.from({ length: Math.max(1, Math.ceil(width / 88)) }).map((_, i) => (
                            <img
                              key={i}
                              src={getAssetThumb(assets, clip.assetId)}
                              alt=""
                              draggable={false}
                              className="h-full shrink-0 object-cover"
                              style={{ width: Math.min(88, width / Math.max(1, Math.ceil(width / 88))) }}
                            />
                          ))}
                        </div>
                        <div className="absolute inset-x-0 bottom-0 flex items-center justify-between bg-gradient-to-t from-black/85 to-transparent px-1.5 pb-0.5 pt-3 text-[9.5px] text-white">
                          <span className="truncate font-medium">{track.id === 'v2-pip' ? 'PIP' : getAssetName(assets, clip.assetId)}</span>
                          <span className="ml-1 font-mono text-weave-teal tabular-nums">{clip.speed && clip.speed !== 1 ? `${clip.speed}x` : `${clip.duration.toFixed(1)}s`}</span>
                        </div>

                        {/* Trim handles */}
                        <div
                          onPointerDown={(e) => startClipDrag(e, clip, 'left')}
                          className={cn('absolute inset-y-0 left-0 z-20 w-1.5 cursor-ew-resize bg-transparent hover:bg-weave-teal/70', selected && 'bg-weave-teal/60')}
                          data-testid={`trim-left-${clip.id}`}
                        />
                        <div
                          onPointerDown={(e) => startClipDrag(e, clip, 'right')}
                          className={cn('absolute inset-y-0 right-0 z-20 w-1.5 cursor-ew-resize bg-transparent hover:bg-weave-teal/70', selected && 'bg-weave-teal/60')}
                          data-testid={`trim-right-${clip.id}`}
                        />
                      </div>
                    );
                  })}
                </div>
              );
            })}

            {/* Playhead */}
            <div className="pointer-events-none absolute bottom-0 top-0 z-30 w-[2px] bg-weave-teal shadow-[0_0_8px_rgba(45,212,191,0.8)]" style={{ left: playhead * pxPerSec }} data-testid="playhead-line">
              <div className="h-3.5 w-3 -translate-x-[5px] rounded-b-sm rounded-t-[2px] bg-weave-teal" />
            </div>
          </div>
        </div>
      </div>
    </section>
  );
}
