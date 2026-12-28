export interface VideoMetaProbe {
  thumbnailUrl: string | null;
  duration: number | null;
  width: number | null;
  height: number | null;
}

const EMPTY_PROBE: VideoMetaProbe = { thumbnailUrl: null, duration: null, width: null, height: null };

/**
 * 从本地导入的视频文件中抽取一帧作为封面缩略图。
 * 直接把 video/* 的 Blob URL 放进 <img> 会导致破图，因此用隐藏 <video> 解码后绘制到 canvas。
 */
export function probeVideoThumbnail(file: File, timeoutMs = 5000): Promise<VideoMetaProbe> {
  if (typeof document === 'undefined' || typeof URL === 'undefined' || typeof URL.createObjectURL !== 'function') {
    return Promise.resolve(EMPTY_PROBE);
  }
  return new Promise((resolve) => {
    let settled = false;
    let url: string | null = null;
    const video = document.createElement('video');

    const finish = (result: VideoMetaProbe) => {
      if (settled) return;
      settled = true;
      clearTimeout(timer);
      video.removeAttribute('src');
      if (url) {
        try {
          URL.revokeObjectURL(url);
        } catch {
          // ignore
        }
      }
      resolve(result);
    };

    const timer = setTimeout(() => finish(EMPTY_PROBE), timeoutMs);

    try {
      url = URL.createObjectURL(file);
      video.preload = 'metadata';
      video.muted = true;
      video.playsInline = true;
      video.setAttribute('playsinline', '');

      video.onloadedmetadata = () => {
        const duration = Number.isFinite(video.duration) && video.duration > 0 ? Number(video.duration.toFixed(2)) : null;
        const seekTo = duration !== null ? Math.min(0.5, Math.max(0, duration * 0.1)) : 0.1;
        try {
          video.currentTime = seekTo;
        } catch {
          video.onseeked?.(new Event('seeked'));
        }
      };

      video.onseeked = () => {
        const duration = Number.isFinite(video.duration) && video.duration > 0 ? Number(video.duration.toFixed(2)) : null;
        const width = video.videoWidth || null;
        const height = video.videoHeight || null;
        let thumbnailUrl: string | null = null;
        try {
          if (width && height) {
            const canvas = document.createElement('canvas');
            const scale = Math.min(1, 480 / width);
            canvas.width = Math.round(width * scale);
            canvas.height = Math.round(height * scale);
            const ctx = canvas.getContext('2d');
            if (ctx) {
              ctx.drawImage(video, 0, 0, canvas.width, canvas.height);
              thumbnailUrl = canvas.toDataURL('image/jpeg', 0.82);
            }
          }
        } catch {
          thumbnailUrl = null;
        }
        finish({ thumbnailUrl, duration, width, height });
      };

      video.onerror = () => finish(EMPTY_PROBE);
      video.src = url;
      video.load();
    } catch {
      finish(EMPTY_PROBE);
    }
  });
}
