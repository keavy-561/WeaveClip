import { useEffect, useMemo, useRef } from 'react';
import { Play, Pause, SkipBack, SkipForward, Maximize, Minimize2, Sparkles, Volume2 } from 'lucide-react';
import { useAppTranslation } from '@/hooks/useAppTranslation';
import { useEditorStore, selectDisplayedDsl } from '@/stores/editorStore';
import { getAssetThumb, getAssetName } from '@/data/mockProject';
import { formatTimecode } from '@/lib/utils';
import { cn } from '@/lib/utils';
import { SyncedAudio, SyncedVideo } from './SyncedClipMedia';

export function PreviewStage() {
  const { t } = useAppTranslation();
  const containerRef = useRef<HTMLDivElement>(null);

  const playhead = useEditorStore((s) => s.playhead);
  const playing = useEditorStore((s) => s.playing);
  const playbackRate = useEditorStore((s) => s.playbackRate);
  const aspectRatio = useEditorStore((s) => s.aspectRatio);
  const setAspectRatio = useEditorStore((s) => s.setAspectRatio);
  const togglePlay = useEditorStore((s) => s.togglePlay);
  const setPlayhead = useEditorStore((s) => s.setPlayhead);
  const setPlaybackRate = useEditorStore((s) => s.setPlaybackRate);
  const proposalPreviewId = useEditorStore((s) => s.proposalPreviewId);

  // Subscribe to dsl + proposal preview so preview reflects both formal & preview timeline
  useEditorStore((s) => s.version);
  const displayedDsl = useEditorStore(selectDisplayedDsl);
  const assets = useEditorStore((s) => s.assets);

  useEffect(() => {
    if (!playing) return;
    let raf = 0;
    let last = performance.now();
    const loop = (now: number) => {
      const dt = (now - last) / 1000;
      last = now;
      useEditorStore.getState().tick(dt);
      raf = requestAnimationFrame(loop);
    };
    raf = requestAnimationFrame(loop);
    return () => cancelAnimationFrame(raf);
  }, [playing]);

  const activeMainClip = useMemo(() => {
    const v1 = displayedDsl.tracks.find((tr) => tr.id === 'v1-main') || displayedDsl.tracks.find((tr) => tr.type === 'video');
    return v1?.clips.find((c) => playhead >= c.start && playhead < c.start + c.duration) || v1?.clips[0];
  }, [displayedDsl, playhead]);

  const activeCaptions = useMemo(() => {
    const tr = displayedDsl.tracks.find((t) => t.type === 'caption');
    return tr?.clips.filter((c) => playhead >= c.start && playhead < c.start + c.duration) || [];
  }, [displayedDsl, playhead]);

  const activePip = useMemo(() => {
    const tr = displayedDsl.tracks.find((t) => t.id === 'v2-pip');
    return tr?.clips.filter((c) => playhead >= c.start && playhead < c.start + c.duration) || [];
  }, [displayedDsl, playhead]);

  const pScale = Number(activeMainClip?.params?.scale ?? 100);
  const pRotate = Number(activeMainClip?.params?.rotate ?? 0);
  const pOpacity = Number(activeMainClip?.params?.opacity ?? 100);
  const pPosX = Number(activeMainClip?.params?.posX ?? 0);
  const pPosY = Number(activeMainClip?.params?.posY ?? 0);
  const brightness = activeMainClip?.brightness ?? 0;
  const contrast = activeMainClip?.contrast ?? 0;
  // 氛围特效预览（与后端 FFmpeg 渲染保持同义：vivid 提饱和 / mono 去色 / vintage 棕褐）
  const effectCss =
    activeMainClip?.effectType === 'vivid' ? ' saturate(1.4)'
      : activeMainClip?.effectType === 'mono' ? ' grayscale(1)'
        : activeMainClip?.effectType === 'vintage' ? ' sepia(0.45) contrast(0.95)'
          : '';

  const toggleFullscreen = () => {
    try {
      if (!document.fullscreenElement) containerRef.current?.requestFullscreen?.().catch(() => {});
      else document.exitFullscreen?.().catch(() => {});
    } catch {
      // ignore in environments without fullscreen support
    }
  };

  return (
    <div ref={containerRef} className="flex h-full min-w-0 flex-col bg-[#101114]" data-testid="preview-stage">
      {/* Preview toolbar */}
      <div className="flex h-10 shrink-0 items-center justify-between border-b border-weave-line bg-weave-bg px-3">
        <div className="flex items-center gap-1 rounded-lg bg-weave-panel p-0.5">
          {(['16:9', '9:16', '1:1'] as const).map((r) => (
            <button
              key={r}
              type="button"
              onClick={() => setAspectRatio(r)}
              className={cn(
                'rounded-md px-2 py-0.5 font-mono text-[11px] transition-colors cursor-pointer',
                aspectRatio === r ? 'bg-weave-elev text-weave-txt shadow-sm' : 'text-weave-txt3 hover:text-weave-txt'
              )}
            >
              {r}
            </button>
          ))}
        </div>
        <div className="flex items-center gap-2 text-[11px] text-weave-txt3">
          <span className="rounded bg-weave-panel px-1.5 py-0.5 font-mono">1080P</span>
          <button type="button" onClick={() => setAspectRatio('16:9')} className="flex items-center gap-1 hover:text-weave-txt cursor-pointer">
            <Minimize2 size={12} />{t('editor.fit')}
          </button>
          <button type="button" onClick={toggleFullscreen} className="flex items-center gap-1 hover:text-weave-txt cursor-pointer">
            <Maximize size={12} />{t('editor.fullscreen')}
          </button>
        </div>
      </div>

      {/* Canvas stage */}
      <div className="relative flex min-h-0 flex-1 items-center justify-center overflow-hidden p-5">
        {proposalPreviewId && (
          <div className="absolute left-3 top-3 z-10 flex items-center gap-1.5 rounded-full border border-weave-ai/45 bg-[#221E38]/95 px-3 py-1 text-[11px] text-[#D7D0FF] shadow-lg">
            <Sparkles size={12} className="text-weave-ai" />
            {t('editor.proposal.previewing')}
          </div>
        )}
        <div
          className={cn(
            'relative max-h-full max-w-full overflow-hidden rounded-md bg-black shadow-[0_20px_60px_rgba(0,0,0,0.55)] ring-1 ring-white/10 transition-all duration-200',
            aspectRatio === '16:9' && 'aspect-video w-full max-w-[760px]',
            aspectRatio === '1:1' && 'aspect-square h-full',
            aspectRatio === '9:16' && 'aspect-[9/16] h-full'
          )}
          data-testid="preview-canvas"
        >
          <img
            src={getAssetThumb(assets, activeMainClip?.assetId)}
            alt="preview frame"
            className="h-full w-full object-cover"
            style={{
              filter: `brightness(${1 + brightness / 100}) contrast(${1 + contrast / 100})${effectCss}`,
              transform: `translate(${pPosX / 19.2}%, ${pPosY / 10.8}%) scale(${pScale / 100}) rotate(${pRotate}deg)`,
              opacity: pOpacity / 100,
            }}
          />
          {activeMainClip && (assets.find((a) => String(a.id) === String(activeMainClip.assetId))?.type ?? 'video') === 'video' && (
            <SyncedVideo
              asset={assets.find((a) => String(a.id) === String(activeMainClip.assetId))}
              clip={activeMainClip}
              playhead={playhead}
              playing={playing}
              playbackRate={playbackRate}
              testId="preview-video"
              className="pointer-events-none absolute inset-0 h-full w-full object-cover"
              style={{
                filter: `brightness(${1 + brightness / 100}) contrast(${1 + contrast / 100})${effectCss}`,
                transform: `translate(${pPosX / 19.2}%, ${pPosY / 10.8}%) scale(${pScale / 100}) rotate(${pRotate}deg)`,
                opacity: pOpacity / 100,
              }}
            />
          )}
          {displayedDsl.tracks.filter((tr) => tr.type === 'audio').flatMap((tr) =>
            tr.clips.filter((c) => playhead >= c.start && playhead < c.start + c.duration).map((c) => (
              <SyncedAudio
                key={`audio-${c.id}`}
                asset={assets.find((a) => String(a.id) === String(c.assetId))}
                clip={c}
                playhead={playhead}
                playing={playing}
                playbackRate={playbackRate}
              />
            ))
          )}
          {/* Vignette */}
          <div className="pointer-events-none absolute inset-0 bg-gradient-to-t from-black/55 via-transparent to-black/15" />

          {/* Top overlay info */}
          <div className="absolute left-4 top-3.5 flex items-center gap-2 text-[11px] font-medium text-white/85">
            <span className="rounded bg-black/55 px-2 py-0.5 backdrop-blur-sm">{getAssetName(assets, activeMainClip?.assetId)}</span>
            <span className="rounded bg-weave-ai/80 px-1.5 py-0.5 text-[10px] font-semibold text-white">AI 剪辑</span>
          </div>

          {/* PiP overlays（与 FFmpeg overlay 默认几何公式一致：24% 基准宽 + scale，默认右上/左上交替，posX/posY 像素偏移） */}
          {activePip.map((pip, idx) => {
            const pipScale = Number(pip.params?.scale ?? 100);
            const widthPct = Math.max(4, 24 * (pipScale / 100));
            const leftPct = (idx % 2 === 0 ? 100 - widthPct - 6 : 6) + (Number(pip.params?.posX ?? 0) / 1920) * 100;
            const topPct = (idx % 2 === 0 ? 12 : 14) + (Number(pip.params?.posY ?? 0) / 1080) * 100;
            return (
              <div
                key={pip.id}
                className="pointer-events-none absolute overflow-hidden rounded-lg border-2 border-white/85 shadow-xl"
                style={{
                  left: `${leftPct}%`,
                  top: `${topPct}%`,
                  width: `${widthPct}%`,
                  transform: `rotate(${Number(pip.params?.rotate ?? 0)}deg)`,
                  opacity: Number(pip.params?.opacity ?? 100) / 100,
                }}
                data-testid="pip-overlay"
              >
                <div className="relative aspect-video w-full bg-black">
                  <img src={getAssetThumb(assets, pip.assetId)} alt="PiP" className="h-full w-full object-cover" />
                  {assets.find((a) => String(a.id) === String(pip.assetId))?.type === 'video' && (
                    <SyncedVideo
                      asset={assets.find((a) => String(a.id) === String(pip.assetId))}
                      clip={pip}
                      playhead={playhead}
                      playing={playing}
                      playbackRate={playbackRate}
                      muted
                      className="pointer-events-none absolute inset-0 h-full w-full object-cover"
                    />
                  )}
                </div>
              </div>
            );
          })}

          {/* Subtitles（读取字幕样式：颜色、字号、位置） */}
          {activeCaptions.length > 0 && (
            <div
              className={cn(
                'absolute inset-x-4 flex flex-col items-center gap-1',
                activeCaptions[0].style?.position === 'top' && 'top-10',
                activeCaptions[0].style?.position === 'center' && 'top-1/2 -translate-y-1/2',
                (!activeCaptions[0].style?.position || activeCaptions[0].style?.position === 'bottom') && 'bottom-8'
              )}
            >
              {activeCaptions.map((cap) => (
                <div
                  key={cap.id}
                  className="rounded-md bg-black/45 px-3.5 py-1 text-center font-bold tracking-wider drop-shadow-[0_2px_8px_rgba(0,0,0,0.9)]"
                  style={{
                    color: cap.style?.color || '#FFFFFF',
                    fontSize: `${Math.max(12, Math.min(56, (cap.style?.size ?? 24) * 0.85))}px`,
                    fontFamily: cap.style?.font || undefined,
                  }}
                >
                  {cap.text}
                </div>
              ))}
            </div>
          )}

          {/* Watermark */}
          <div className="absolute bottom-3 left-3.5 text-[10px] font-semibold tracking-widest text-white/55">WEAVECLIP · 织影</div>
          <div className="absolute bottom-3 right-3.5 flex items-center gap-1 text-[10px] text-white/65">
            <Volume2 size={11} />
            <span className="font-mono">25 FPS</span>
          </div>
        </div>
      </div>

      {/* Transport bar */}
      <div className="flex h-11 shrink-0 items-center justify-between border-t border-weave-line bg-weave-bg px-3.5">
        <div className="flex items-center gap-2">
          <button type="button" onClick={() => setPlayhead(Math.max(0, playhead - 5))} className="rounded p-1 text-weave-txt3 hover:bg-weave-elev hover:text-weave-txt cursor-pointer" aria-label="back 5s">
            <SkipBack size={15} />
          </button>
          <button
            type="button"
            onClick={togglePlay}
            aria-label={playing ? 'pause' : 'play'}
            data-testid="play-toggle"
            className="flex h-8 w-8 items-center justify-center rounded-full bg-weave-teal text-[#062825] shadow-[0_0_16px_rgba(45,212,191,0.3)] hover:brightness-105 cursor-pointer"
          >
            {playing ? <Pause size={15} fill="currentColor" /> : <Play size={15} fill="currentColor" className="ml-0.5" />}
          </button>
          <button type="button" onClick={() => setPlayhead(playhead + 5)} className="rounded p-1 text-weave-txt3 hover:bg-weave-elev hover:text-weave-txt cursor-pointer" aria-label="forward 5s">
            <SkipForward size={15} />
          </button>
          <div className="ml-2 font-mono text-[12px] tabular-nums">
            <span className="font-semibold text-weave-teal">{formatTimecode(playhead)}</span>
            <span className="mx-1.5 text-weave-txt3">/</span>
            <span className="text-weave-txt2">{formatTimecode(displayedDsl.duration)}</span>
          </div>
        </div>
        <div className="flex items-center gap-1.5 text-[11px] text-weave-txt3">
          <span>{t('editor.playbackRate')}</span>
          {[1, 1.5, 2].map((r) => (
            <button
              key={r}
              type="button"
              onClick={() => setPlaybackRate(r)}
              className={cn('rounded px-1.5 py-0.5 font-mono cursor-pointer', playbackRate === r ? 'bg-weave-elev text-weave-teal' : 'hover:text-weave-txt')}
            >
              {r}x
            </button>
          ))}
        </div>
      </div>
    </div>
  );
}
