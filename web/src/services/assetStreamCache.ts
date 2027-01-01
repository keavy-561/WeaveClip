import { useEffect, useState } from 'react';
import type { Asset } from '@/types/asset';
import { assetService } from './assetService';
import { isRealApiMode } from '@/lib/utils';

// 按字节预算淘汰（而非仅按条目数），避免 20 个接近 500MB 的视频占满内存
const MAX_CACHE_BYTES = 256 * 1024 * 1024;
interface CachedEntry { url: string; size: number }
const urlCache = new Map<string, CachedEntry>();
let cachedBytes = 0;
const inflight = new Map<string, Promise<string>>();

function evictEntry(key: string) {
  const entry = urlCache.get(key);
  if (!entry) return;
  urlCache.delete(key);
  cachedBytes = Math.max(0, cachedBytes - entry.size);
  if (entry.url.startsWith('blob:')) {
    try { URL.revokeObjectURL(entry.url); } catch { /* ignore */ }
  }
}

/** 仅供测试清理缓存状态 */
export function clearAssetStreamCache(): void {
  for (const k of Array.from(urlCache.keys())) evictEntry(k);
  cachedBytes = 0;
  inflight.clear();
}

/** 通过后端鉴权代理 /assets/:id/stream 获取素材 Blob URL（规避 Docker 内网 MinIO 地址不可达问题） */
export function loadAssetStreamBlobUrl(assetId: string): Promise<string> {
  const cached = urlCache.get(assetId);
  if (cached) {
    // LRU 命中移到末尾
    urlCache.delete(assetId);
    urlCache.set(assetId, cached);
    return Promise.resolve(cached.url);
  }
  const pending = inflight.get(assetId);
  if (pending) return pending;

  const p = assetService.fetchStreamBlob(assetId)
    .then((blob) => {
      const url = URL.createObjectURL(blob);
      if (urlCache.has(assetId)) evictEntry(assetId);
      urlCache.set(assetId, { url, size: blob.size });
      cachedBytes += blob.size;
      // 淘汰最久未使用项直到总字节不超预算（至少保留刚加载的当前素材）
      for (const k of Array.from(urlCache.keys())) {
        if (cachedBytes <= MAX_CACHE_BYTES || urlCache.size <= 1) break;
        if (k !== assetId) evictEntry(k);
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
  return cached ? cached.url : null;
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
      return () => { cancelled = true; };
    }
    const immediate = resolveImmediateMediaUrl(asset);
    if (immediate) {
      setState({ url: immediate, failed: false });
      return () => { cancelled = true; };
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
      return () => { cancelled = true; };
    }
    setState({ url: asset.playbackUrl || null, failed: false });
    return () => { cancelled = true; };
    // 依赖刻意取字段而非整个 asset 对象：store 每次更新都会换对象引用，
    // 按 id/playbackUrl/storagePath 变化才重新拉流，避免重复请求。
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [asset?.id, asset?.playbackUrl, asset?.storagePath]);

  return state;
}
