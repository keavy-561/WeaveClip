import { renderService } from './generateService';

export interface RenderProgressCallbacks {
  onProgress: (pct: number, status: string) => void;
  onDone: (info: { downloadUrl?: string | null; downloadPath?: string | null; mode?: string; warnings?: string[] }) => void;
  onError: (msg?: string) => void;
}

const unwrap = (raw: unknown): Record<string, unknown> => {
  const obj = (raw ?? {}) as Record<string, unknown>;
  if (obj.data && typeof obj.data === 'object') return obj.data as Record<string, unknown>;
  return obj;
};

/** 引擎能力边界告警（WO17）：WS 终态消息与 HTTP 状态行都带 warnings 数组。 */
export const toStringArray = (raw: unknown): string[] =>
  Array.isArray(raw) ? raw.filter((x): x is string => typeof x === 'string' && x.trim() !== '') : [];

export const normPct = (raw: unknown): number => {
  const p = Number(raw ?? 0);
  return Math.max(0, Math.min(100, Math.round(p > 0 && p <= 1 ? p * 100 : p)));
};

export function buildRenderWsUrl(renderId: string): string {
  const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
  const token = typeof localStorage !== 'undefined' ? localStorage.getItem('weaveclip-token') || '' : '';
  return `${proto}//${window.location.host}/ws/render/${encodeURIComponent(renderId)}?token=${encodeURIComponent(token)}`;
}

/**
 * 渲染进度订阅：WebSocket 实时推送 + 1.2s HTTP 轮询兜底（防 WS 断开/漏消息）。
 * 返回清理函数；终态只触发一次并自动断开 WS 和停止轮询。
 */
export function watchRenderProgress(renderId: string, cb: RenderProgressCallbacks): () => void {
  let stopped = false;
  let ws: WebSocket | null = null;
  let timer: ReturnType<typeof setInterval> | undefined;

  const cleanup = () => {
    stopped = true;
    if (timer) clearInterval(timer);
    if (ws) {
      try { ws.close(); } catch { /* ignore */ }
      ws = null;
    }
  };

  const handleStatusPayload = (st: Record<string, unknown>) => {
    if (stalledOrStopped()) return;
    const status = String(st.status || (st.type === 'completed' ? 'completed' : st.type === 'error' ? 'failed' : '') || '').toLowerCase();
    const pct = normPct(st.progress);
    if (status === 'completed' || status === 'succeeded') {
      cb.onDone({
        downloadUrl: typeof st.downloadUrl === 'string' ? st.downloadUrl : null,
        downloadPath: typeof st.downloadPath === 'string' ? st.downloadPath : null,
        mode: typeof st.mode === 'string' ? st.mode : undefined,
        warnings: toStringArray(st.warnings),
      });
      cleanup();
      return;
    }
    if (status === 'failed' || status === 'error') {
      cb.onError(typeof st.error === 'string' ? st.error : undefined);
      cleanup();
      return;
    }
    if (pct >= 0) cb.onProgress(pct, status || 'rendering');
  };
  const stalledOrStopped = () => stopped;

  timer = setInterval(async () => {
    try {
      const st = unwrap(await renderService.status(renderId));
      handleStatusPayload(st);
    } catch (err) {
      if (!stopped) cb.onError(err instanceof Error ? err.message : undefined);
    }
  }, 1200);

  try {
    ws = new WebSocket(buildRenderWsUrl(renderId));
    ws.onmessage = (ev: MessageEvent) => {
      try {
        const data = JSON.parse(String(ev.data || '{}')) as Record<string, unknown>;
        const kind = String(data.type || '');
        if (kind === 'error') {
          // 握手后 render not found 可能是跨进程落库竞态：交给 HTTP 轮询确认，不轻易终止
          if (String(data.error || '').toLowerCase().includes('not found')) return;
          cb.onError(typeof data.error === 'string' ? data.error : undefined);
          cleanup();
          return;
        }
        handleStatusPayload(data);
      } catch { /* ignore malformed frame */ }
    };
    ws.onerror = () => { /* 3s HTTP 轮询已在跑，无需中断 */ };
  } catch { /* WebSocket 不可用时纯 HTTP 轮询 */ }

  return cleanup;
}
