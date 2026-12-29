import type { CaptionStyle, Clip, VideoDSL } from '@/types/timeline';

/**
 * 网页演示版轻量导出：
 * 不依赖后端 FFmpeg，直接把时间线前 N 秒（默认 12s）的当前画面逐帧画到 Canvas 上，
 * 再用 MediaRecorder 录成 WebM 文件；画面带“WeaveClip 网页演示版”水印，不含音轨。
 */

export const LIGHT_EXPORT_MAX_DURATION = 12;

export interface LightExportDimensions {
  width: number;
  height: number;
}

export interface LightExportFrame {
  time: number;
  imageSrc: string;
  clip: Clip | null;
  localTime: number;
  localDuration: number;
  caption: Clip | null;
}

export interface LightExportOptions {
  /** 素材 id → 截图地址（演示数据里视频素材用静态缩略图代替） */
  resolveThumb: (assetId?: string) => string;
  resolution?: string;
  fps?: number;
  maxDuration?: number;
  /** 画面水印文案，默认「WeaveClip 网页演示版」 */
  watermark?: string;
  onProgress?: (pct: number) => void;
  signal?: { aborted: boolean };
}

export interface LightExportResult {
  url: string;
  blob: Blob;
  duration: number;
  width: number;
  height: number;
  mimeType: string;
}

/** 取时间线导出时长：网页演示版最多 12 秒，且不短于 1 秒。 */
export function clampExportDuration(durationSec: number, maxDuration = LIGHT_EXPORT_MAX_DURATION): number {
  const raw = Number.isFinite(durationSec) && durationSec > 0 ? durationSec : 1;
  return Math.max(1, Math.min(raw, maxDuration));
}

/** 根据 DSL 尺寸与清晰度选项换算轻量导出的画布尺寸（上限 1920×1080 范围内，避免浏览器录制卡顿）。 */
export function resolveLightDimensions(dslWidth: number, dslHeight: number, resolution?: string): LightExportDimensions {
  const safeW = dslWidth > 0 ? dslWidth : 1920;
  const safeH = dslHeight > 0 ? dslHeight : 1080;
  const targetH = resolution === '720p' ? 720 : resolution === '1080p' ? 1080 : resolution === '2160p' ? 1440 : Math.min(safeH, 720);
  const scale = targetH / safeH;
  let width = Math.max(2, Math.round((safeW * scale) / 2) * 2);
  let height = Math.max(2, Math.round(targetH / 2) * 2);
  if (width > 1920) {
    const shrink = 1920 / width;
    width = 1920;
    height = Math.max(2, Math.round((height * shrink) / 2) * 2);
  }
  return { width, height };
}

function isActive(clip: Clip, time: number): boolean {
  return time >= clip.start && time < clip.start + Math.max(clip.duration, 0.001);
}

/**
 * 取某一时刻的当前帧：优先取视频/图片轨最上层可见的片段，
 * 字幕取同一时刻最后一条生效的 caption。
 */
export function pickTimelineFrame(
  dsl: VideoDSL,
  time: number,
  resolveThumb: (assetId?: string) => string,
): LightExportFrame {
  const safeTime = Math.max(0, time);
  let activeClip: Clip | null = null;
  const videoTracks = dsl.tracks.filter((t) => t.type === 'video');
  for (const track of videoTracks) {
    for (const clip of track.clips) {
      if (isActive(clip, safeTime)) activeClip = clip;
    }
  }
  let activeCaption: Clip | null = null;
  const captionTracks = dsl.tracks.filter((t) => t.type === 'caption');
  for (const track of captionTracks) {
    for (const clip of track.clips) {
      if (isActive(clip, safeTime) && clip.text) activeCaption = clip;
    }
  }
  return {
    time: safeTime,
    imageSrc: activeClip ? resolveThumb(activeClip.assetId) : '/samples/tokyo-night.jpg',
    clip: activeClip,
    localTime: activeClip ? safeTime - activeClip.start : 0,
    localDuration: activeClip ? Math.max(activeClip.duration, 0.001) : 1,
    caption: activeCaption,
  };
}

export function isLightExportSupported(): boolean {
  return (
    typeof window !== 'undefined' &&
    typeof MediaRecorder !== 'undefined' &&
    typeof document !== 'undefined' &&
    typeof document.createElement === 'function'
  );
}

function pickMimeType(): string {
  if (typeof MediaRecorder === 'undefined' || typeof MediaRecorder.isTypeSupported !== 'function') return 'video/webm';
  for (const mime of ['video/webm;codecs=vp9', 'video/webm;codecs=vp8', 'video/webm']) {
    if (MediaRecorder.isTypeSupported(mime)) return mime;
  }
  return 'video/webm';
}

function drawCoverImage(
  ctx: CanvasRenderingContext2D,
  img: HTMLImageElement,
  width: number,
  height: number,
  zoom: number,
): void {
  const imgW = img.naturalWidth || img.width || width;
  const imgH = img.naturalHeight || img.height || height;
  const scale = Math.max(width / imgW, height / imgH) * zoom;
  const drawW = imgW * scale;
  const drawH = imgH * scale;
  const dx = (width - drawW) / 2;
  const dy = (height - drawH) / 2;
  ctx.drawImage(img, dx, dy, drawW, drawH);
}

function wrapLines(ctx: CanvasRenderingContext2D, text: string, maxWidth: number): string[] {
  const lines: string[] = [];
  const paragraphs = text.split('\n');
  for (const para of paragraphs) {
    if (!para) {
      lines.push('');
      continue;
    }
    // 中文按字符折行，英文优先按空格折行
    const hasSpaces = /\s/.test(para) && /[a-zA-Z]/.test(para);
    const tokens = hasSpaces ? para.split(/(\s+)/).filter((t) => t.length > 0) : Array.from(para);
    let current = '';
    for (const token of tokens) {
      const candidate = current + token;
      if (current && ctx.measureText(candidate).width > maxWidth) {
        lines.push(current.trim());
        current = token.trimStart();
      } else {
        current = candidate;
      }
    }
    if (current) lines.push(current.trim());
  }
  return lines;
}

function drawCaption(
  ctx: CanvasRenderingContext2D,
  text: string,
  style: CaptionStyle | undefined,
  width: number,
  height: number,
): void {
  // 字幕尺寸使用 1080p 基准缩放，保证不同分辨率下比例一致
  const unit = height / 1080;
  const fontSize = Math.max(16, Math.round((style?.size || 44) * unit));
  ctx.save();
  ctx.font = `600 ${fontSize}px "Inter", "PingFang SC", "Microsoft YaHei", sans-serif`;
  ctx.textAlign = 'center';
  ctx.textBaseline = 'middle';
  ctx.lineJoin = 'round';
  ctx.lineWidth = Math.max(3, fontSize * 0.12);
  ctx.strokeStyle = 'rgba(0,0,0,0.55)';
  ctx.fillStyle = style?.color || '#FFFFFF';
  const maxWidth = width * 0.86;
  const lines = wrapLines(ctx, text, maxWidth);
  const lineHeight = fontSize * 1.35;
  const position = style?.position || 'bottom';
  const centerY = position === 'top' ? height * 0.14 : position === 'center' ? height * 0.5 : height * 0.84;
  const startY = centerY - ((lines.length - 1) * lineHeight) / 2;
  lines.forEach((line, idx) => {
    const y = startY + idx * lineHeight;
    ctx.strokeText(line, width / 2, y, maxWidth);
    ctx.fillText(line, width / 2, y, maxWidth);
  });
  ctx.restore();
}

export function drawLightExportFrame(
  ctx: CanvasRenderingContext2D,
  frame: LightExportFrame,
  img: HTMLImageElement | undefined,
  width: number,
  height: number,
  duration: number,
  watermark: string,
): void {
  ctx.save();
  ctx.fillStyle = '#0b0d12';
  ctx.fillRect(0, 0, width, height);

  const clip = frame.clip;
  const brightness = clip?.brightness ?? 0;
  const contrast = clip?.contrast ?? 0;
  const filterSupported = typeof ctx.filter === 'string';
  if (filterSupported && (brightness !== 0 || contrast !== 0)) {
    ctx.filter = `brightness(${Math.max(0.2, 1 + brightness / 100)}) contrast(${Math.max(0.2, 1 + contrast / 100)})`;
  }

  if (img && img.width > 0) {
    const zoom = 1.03 + 0.05 * Math.min(1, frame.localTime / frame.localDuration);
    drawCoverImage(ctx, img, width, height, zoom);
  }
  if (filterSupported) ctx.filter = 'none';

  // 片头/转场淡入 + 每段开头轻微淡入
  const introFade = Math.min(1, frame.time / 0.35);
  const clipFadeIn = Math.min(1, frame.localTime / 0.25);
  const fade = Math.min(introFade, clipFadeIn);
  if (fade < 1) {
    ctx.fillStyle = `rgba(11,13,18,${(1 - fade).toFixed(3)})`;
    ctx.fillRect(0, 0, width, height);
  }

  // 底部渐变压暗，保证字幕可读
  const scrim = ctx.createLinearGradient(0, height * 0.68, 0, height);
  scrim.addColorStop(0, 'rgba(0,0,0,0)');
  scrim.addColorStop(1, 'rgba(0,0,0,0.55)');
  ctx.fillStyle = scrim;
  ctx.fillRect(0, height * 0.68, width, height * 0.32);

  if (frame.caption?.text) {
    drawCaption(ctx, frame.caption.text, frame.caption.style, width, height);
  }

  // 水印：右上角胶囊
  const unit = height / 1080;
  const wmFont = Math.max(13, Math.round(24 * unit));
  ctx.font = `600 ${wmFont}px "Inter", "PingFang SC", "Microsoft YaHei", sans-serif`;
  ctx.textAlign = 'left';
  ctx.textBaseline = 'middle';
  const padX = wmFont * 0.7;
  const wmW = ctx.measureText(watermark).width + padX * 2;
  const wmH = wmFont * 1.9;
  const wmX = width - wmW - width * 0.025;
  const wmY = height * 0.035;
  const radius = wmH / 2;
  ctx.fillStyle = 'rgba(7,9,13,0.55)';
  ctx.beginPath();
  if (typeof ctx.roundRect === 'function') {
    ctx.roundRect(wmX, wmY, wmW, wmH, radius);
  } else {
    ctx.rect(wmX, wmY, wmW, wmH);
  }
  ctx.fill();
  ctx.fillStyle = 'rgba(255,255,255,0.92)';
  ctx.fillText(watermark, wmX + padX, wmY + wmH / 2 + 1);

  // 底部进度条
  const barH = Math.max(3, Math.round(5 * unit));
  const ratio = Math.max(0, Math.min(1, frame.time / duration));
  ctx.fillStyle = 'rgba(255,255,255,0.18)';
  ctx.fillRect(0, height - barH, width, barH);
  ctx.fillStyle = '#2dd4bf';
  ctx.fillRect(0, height - barH, width * ratio, barH);

  ctx.restore();
}

function loadImage(src: string): Promise<HTMLImageElement | undefined> {
  return new Promise((resolve) => {
    if (typeof Image === 'undefined') {
      resolve(undefined);
      return;
    }
    const img = new Image();
    img.decoding = 'async';
    try {
      // 同源图片无需跨域；若配置了 CDN 则尽量允许 CORS
      if (/^https?:\/\//i.test(src)) img.crossOrigin = 'anonymous';
    } catch {
      /* ignore */
    }
    img.onload = () => resolve(img);
    img.onerror = () => resolve(undefined);
    img.src = src;
  });
}

export async function exportTimelineLight(dsl: VideoDSL, options: LightExportOptions): Promise<LightExportResult> {
  if (!isLightExportSupported()) {
    throw new Error('LIGHT_EXPORT_UNSUPPORTED');
  }
  const fps = Math.max(12, Math.min(options.fps || 24, 30));
  const duration = clampExportDuration(dsl.duration, options.maxDuration ?? LIGHT_EXPORT_MAX_DURATION);
  const { width, height } = resolveLightDimensions(dsl.width, dsl.height, options.resolution);
  const watermark = options.watermark || 'WeaveClip 网页演示版';

  // 预加载导出时长内用到的所有素材图
  const srcs = new Set<string>();
  for (let t = 0; t <= duration; t += 0.25) {
    srcs.add(pickTimelineFrame(dsl, t, options.resolveThumb).imageSrc);
  }
  const loaded = await Promise.all(Array.from(srcs).map(async (src) => [src, await loadImage(src)] as const));
  const imageMap = new Map<string, HTMLImageElement | undefined>(loaded);

  const canvas = document.createElement('canvas');
  canvas.width = width;
  canvas.height = height;
  const ctx = canvas.getContext('2d');
  if (!ctx) throw new Error('CANVAS_CONTEXT_UNAVAILABLE');

  const draw = (time: number) => {
    const frame = pickTimelineFrame(dsl, time, options.resolveThumb);
    drawLightExportFrame(ctx, frame, imageMap.get(frame.imageSrc), width, height, duration, watermark);
  };
  draw(0);

  const capture = (canvas as HTMLCanvasElement & { captureStream?: (fps?: number) => MediaStream }).captureStream;
  const stream: MediaStream | undefined = capture ? capture.call(canvas, fps) : undefined;
  if (!stream) throw new Error('CAPTURE_STREAM_UNAVAILABLE');

  const mimeType = pickMimeType();
  let recorder: MediaRecorder;
  try {
    recorder = new MediaRecorder(stream, { mimeType, videoBitsPerSecond: 3_500_000 });
  } catch {
    recorder = new MediaRecorder(stream);
  }

  const chunks: Blob[] = [];
  recorder.ondataavailable = (ev) => {
    if (ev.data && ev.data.size > 0) chunks.push(ev.data);
  };
  const stopped = new Promise<void>((resolve, reject) => {
    recorder.onstop = () => resolve();
    recorder.onerror = () => reject(new Error('LIGHT_EXPORT_RECORDER_ERROR'));
  });

  return new Promise<LightExportResult>((resolve, reject) => {
    let settled = false;
    const cleanup = () => {
      try {
        stream.getTracks().forEach((t) => t.stop());
      } catch {
        /* ignore */
      }
    };
    const fail = (err: unknown) => {
      if (settled) return;
      settled = true;
      cleanup();
      reject(err);
    };

    recorder.start(250);
    const nowFn = () => (typeof performance !== 'undefined' ? performance.now() : Date.now());
    const startAt = nowFn();

    const tick = () => {
      if (settled) return;
      if (options.signal?.aborted) {
        try {
          if (recorder.state !== 'inactive') recorder.stop();
        } catch {
          /* ignore */
        }
        fail(new Error('LIGHT_EXPORT_ABORTED'));
        return;
      }
      const elapsed = (nowFn() - startAt) / 1000;
      const current = Math.min(elapsed, duration);
      draw(current);
      options.onProgress?.(Math.min(99, Math.round((current / duration) * 100)));
      if (elapsed >= duration) {
        try {
          if (recorder.state !== 'inactive') recorder.stop();
        } catch {
          /* ignore */
        }
        stopped
          .then(() => {
            if (settled) return;
            settled = true;
            cleanup();
            const blob = new Blob(chunks, { type: mimeType || 'video/webm' });
            options.onProgress?.(100);
            resolve({ url: URL.createObjectURL(blob), blob, duration, width, height, mimeType });
          })
          .catch(fail);
        return;
      }
      if (typeof requestAnimationFrame === 'function') {
        requestAnimationFrame(tick);
      } else {
        setTimeout(tick, 1000 / fps);
      }
    };
    tick();
  });
}

export interface LightExportSummary {
  duration: number;
  width: number;
  height: number;
  fps: number;
  watermark: string;
}

/** 导出前在 UI 上展示的摘要（纯函数，方便测试）。 */
export function summarizeLightExport(dsl: VideoDSL, resolution?: string, fps = 24): LightExportSummary {
  const duration = clampExportDuration(dsl.duration);
  const dims = resolveLightDimensions(dsl.width, dsl.height, resolution);
  return {
    duration,
    width: dims.width,
    height: dims.height,
    fps: Math.max(12, Math.min(fps, 30)),
    watermark: 'WeaveClip 网页演示版',
  };
}