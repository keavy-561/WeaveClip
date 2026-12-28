import { useEffect, useState } from 'react';
import type { Asset } from '@/types/asset';
import { assetService } from './assetService';
import { isRealApiMode } from '@/lib/utils';

const MAX_CACHED_BLOBS = 20;
const urlCache = new Map<string, string>();
const inflight = new Map<string, Promise<string>>();

/** 通过后端鉴权代理 /assets/:id/stream 获取素材 Blob URL（规避 Docker 内网 MinIO 地址不可达问题） */
export function loadAssetStreamBlobUrl(assetId: string): Promise<string> {
  const cached = urlCache.get(assetId);
  if (cached) {
    // LRU 命中移到末尾
    urlCache.delete(assetId);
    urlCache.set(assetId, cached);
    return Promise.resolve(cached);
  }
  const pending = inflight.get(assetId);
  if (pending) return pending;

  const p = assetService.fetchStreamBlob(assetId)
    .then((blob) => {
      const url = URL.createObjectURL(blob);
      urlCache.set(assetId, url);
      while (urlCache.size > MAX_CACHED_BLOBS) {
        const oldestKey = urlCache.keys().next().value;
        if (!oldestKey) break;
        const oldUrl = urlCache.get(oldestKey);
        urlCache.delete(oldestKey);
        if (oldUrl && oldUrl.startsWith('blob:')) {
          try { URL.revokeObjectURL(oldUrl); } catch { /* ignore */ }
        }
      }
      return url;
    })
    .finally(() => { inflight.delete(assetId); });
  inflight.set(assetId, p);
  return p;
}

/**
 * 同步解析立即可用的媒体地址（本地 blob:、同源相对路径），
 * 其余远程素材返回 null，由 useAssetMediaUrl 异步走代理流加载。
 */
export function resolveImmediateMediaUrl(asset: Asset | undefined): string | null {
  if (!asset) return null;
  const pb = asset.playbackUrl || '';
  if (pb.startsWith('blob:') || pb.startsWith('/')) return pb;
  const cached = urlCache.get(asset.id);
  return cached || null;
}

/** 获取素材可播放 URL：本地导入直接用 blob URL，后端素材经鉴权代理拉流缓存 */
export function useAssetMediaUrl(asset: Asset | undefined): { url: string | null; failed: boolean } {
  const [state, setState] = useState<{ url: string | null; failed: boolean }>(() => ({
    url: resolveImmediateMediaUrl(asset),
    failed: false,
  }));

  useEffect(() => {
    let cancelled = false;
    if (!asset) {
      setState({ url: null, failed: false });
      return;
    }
    const immediate = resolveImmediateMediaUrl(asset);
    if (immediate) {
      setState({ url: immediate, failed: false });
      return;
    }
    if (isRealApiMode() && /^\d+$/.test(String(asset.id))) {
      setState({ url: null, failed: false });
      loadAssetStreamBlobUrl(String(asset.id))
        .then((u) => { if (!cancelled) setState({ url: u, failed: false }); })
        .catch(() => {
          // 代理流失败时回退到后端下发的预签名 playbackUrl（如果浏览器可达）
          if (!cancelled) {
            setState({ url: asset.playbackUrl || null, failed: !asset.playbackUrl });
          }
        });
      return;
    }
    setState({ url: asset.playbackUrl || null, failed: false });
    return () => { cancelled = true; };
  }, [asset?.id, asset?.playbackUrl, asset?.storagePath]);

  return state;
}
