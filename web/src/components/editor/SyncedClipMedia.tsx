import { useEffect, useRef, useState, type CSSProperties } from 'react';
import type { Asset } from '@/types/asset';
import type { Clip } from '@/types/timeline';
import { useAssetMediaUrl } from '@/services/assetStreamCache';

export function targetMediaTime(clip: Clip | undefined, playhead: number): number {
  if (!clip) return 0;
  const speed = clip.speed && clip.speed > 0 ? clip.speed : 1;
  return Math.max(0, (clip.sourceStart ?? 0) + (playhead - clip.start) * speed);
}

interface SyncedVideoProps {
  asset?: Asset;
  clip?: Clip;
  playhead: number;
  playing: boolean;
  playbackRate: number;
  muted?: boolean;
  className?: string;
  style?: CSSProperties;
  testId?: string;
}

/** 真实 <video> 逐帧同步预览：播放头 scrub / 播放暂停 / 倍速 / 片段入点与变速全部对齐 */
export function SyncedVideo({ asset, clip, playhead, playing, playbackRate, muted = false, className, style, testId }: SyncedVideoProps) {
  const videoRef = useRef<HTMLVideoElement>(null);
  const { url } = useAssetMediaUrl(asset);
  const [mediaError, setMediaError] = useState(false);

  useEffect(() => { setMediaError(false); }, [url]);

  useEffect(() => {
    const v = videoRef.current;
    if (!v || !url) return;
    try {
      v.muted = muted;
      v.volume = Math.max(0, Math.min(1, clip?.volume ?? 1));
      const rate = (playbackRate || 1) * (clip?.speed && clip.speed > 0 ? clip.speed : 1);
      v.playbackRate = rate;
    } catch { /* ignore */ }
  }, [url, muted, playbackRate, clip?.speed, clip?.volume]);

  useEffect(() => {
    const v = videoRef.current;
    if (!v || !url || !clip) return;
    const target = targetMediaTime(clip, playhead);
    const inWindow = playhead >= clip.start && playhead < clip.start + clip.duration;
    try {
      if (!playing || Math.abs(v.currentTime - target) > 0.15) {
        if (v.readyState >= 1 || !v.paused) v.currentTime = target;
        else {
          const onMeta = () => { try { v.currentTime = target; } catch { /* ignore */ } };
          v.addEventListener('loadedmetadata', onMeta, { once: true });
        }
      }
      if (playing && inWindow) {
        const p = v.play();
        if (p && typeof p.catch === 'function') p.catch(() => {});
      } else {
        v.pause();
      }
    } catch { /* jsdom or headless media restriction */ }
  }, [url, clip, playhead, playing, playbackRate]);

  if (!url || mediaError || !asset || asset.type !== 'video') return null;
  return (
    <video
      ref={videoRef}
      src={url}
      poster={asset.thumbnailUrl || undefined}
      playsInline
      muted={muted}
      preload="auto"
      onError={() => setMediaError(true)}
      className={className}
      style={style}
      data-testid={testId}
    />
  );
}

/** 音频轨同步试听（与主预览 playhead/倍速同步） */
export function SyncedAudio({ asset, clip, playhead, playing, playbackRate }: {
  asset?: Asset; clip?: Clip; playhead: number; playing: boolean; playbackRate: number;
}) {
  const audioRef = useRef<HTMLAudioElement>(null);
  const { url } = useAssetMediaUrl(asset);

  useEffect(() => {
    const a = audioRef.current;
    if (!a || !url || !clip) return;
    const target = targetMediaTime(clip, playhead);
    const inWindow = playhead >= clip.start && playhead < clip.start + clip.duration;
    try {
      a.volume = Math.max(0, Math.min(1, clip.volume ?? 0.3));
      a.playbackRate = (playbackRate || 1) * (clip.speed && clip.speed > 0 ? clip.speed : 1);
      if (!playing || Math.abs(a.currentTime - target) > 0.2) {
        if (a.readyState >= 1 || !a.paused) a.currentTime = target;
      }
      if (playing && inWindow) {
        const p = a.play();
        if (p && typeof p.catch === 'function') p.catch(() => {});
      } else {
        a.pause();
      }
    } catch { /* ignore */ }
  }, [url, clip, playhead, playing, playbackRate]);

  if (!url) return null;
  return <audio ref={audioRef} src={url} preload="auto" className="hidden" aria-hidden="true" />;
}
