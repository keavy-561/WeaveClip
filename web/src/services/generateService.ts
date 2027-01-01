import api from './api';
import type { GenerateRequest, GenerateResponse, ChatRequest, ChatResponse, ChatStreamEvent } from '@/types/ai';

export const generateService = {
  /** POST /api/projects/:id/generate */
  start: async (projectId: string, payload: GenerateRequest): Promise<GenerateResponse> => {
    const { data } = await api.post<GenerateResponse>(`/projects/${projectId}/generate`, payload);
    return data;
  },

  /** GET /api/generations/:id */
  status: async (generationId: string): Promise<GenerateResponse> => {
    const { data } = await api.get<GenerateResponse>(`/generations/${generationId}`);
    return data;
  },
};

export const chatService = {
  /** POST /api/projects/:id/chat */
  send: async (projectId: string, payload: ChatRequest): Promise<ChatResponse> => {
    const { data } = await api.post<ChatResponse>(`/projects/${projectId}/chat`, payload);
    return data;
  },

  /**
   * SSE 流式对话：以原生 fetch 消费 text/event-stream 增量分片；
   * 若服务端/代理未返回 SSE（非 2xx 或非 event-stream），自动回退为普通 JSON send。
   */
  streamChat: async function* (
    projectId: string,
    payload: ChatRequest,
    signal?: AbortSignal
  ): AsyncGenerator<ChatStreamEvent> {
    const base = String(api.defaults.baseURL || '/api').replace(/\/+$/, '');
    const token = localStorage.getItem('weaveclip-token');
    const fallbackSend = async function* (): AsyncGenerator<ChatStreamEvent> {
      const raw = await chatService.send(projectId, payload);
      yield {
        type: 'result',
        reply: String(raw?.message || ''),
        rawOperations: Array.isArray(raw?.operations) ? (raw.operations as unknown[]) : [],
      };
    };

    let res: Response;
    try {
      res = await fetch(`${base}/projects/${projectId}/chat`, {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          Accept: 'text/event-stream',
          ...(token ? { Authorization: `Bearer ${token}` } : {}),
        },
        body: JSON.stringify({ ...payload, stream: true }),
        signal,
      });
    } catch {
      if (signal?.aborted) return;
      yield* fallbackSend();
      return;
    }

    const contentType = res.headers.get('content-type') || '';
    if (!res.ok || !contentType.includes('text/event-stream') || !res.body) {
      yield* fallbackSend();
      return;
    }

    const reader = res.body.getReader();
    const decoder = new TextDecoder();
    let buffer = '';
    let accText = '';
    let finalReply = '';
    let finalOps: unknown[] = [];
    let gotAnyDelta = false;

    const handleBlock = (block: string): { stop?: boolean; delta?: string } => {
      const lines = block.replace(/\r/g, '').split('\n');
      const dataLines: string[] = [];
      for (const line of lines) {
        if (line.startsWith('data:')) dataLines.push(line.slice(5).trimStart());
      }
      if (dataLines.length === 0) return {};
      let data: Record<string, unknown>;
      try {
        data = JSON.parse(dataLines.join('\n')) as Record<string, unknown>;
      } catch {
        return {};
      }
      const kind = String(data.type || '');
      if (kind === 'done') return { stop: true };
      if (kind === 'delta' && typeof data.content === 'string') {
        return { delta: data.content };
      }
      if (kind === 'result') {
        finalReply = typeof data.message === 'string' ? data.message : '';
        finalOps = Array.isArray(data.operations) ? data.operations : [];
        return {};
      }
      if (kind === 'error') {
        throw new Error(typeof data.message === 'string' ? data.message : 'stream error');
      }
      return {};
    };

    try {
      let doneSignal = false;
      while (!doneSignal) {
        const { value, done } = await reader.read();
        if (done) break;
        buffer += decoder.decode(value, { stream: true });
        const parts = buffer.split(/\n\n|\r\n\r\n/);
        buffer = parts.pop() || '';
        for (const part of parts) {
          const r = handleBlock(part);
          if (r.stop) {
            doneSignal = true;
            break;
          }
          if (r.delta) {
            gotAnyDelta = true;
            accText += r.delta;
            yield { type: 'delta', text: r.delta };
          }
        }
      }
      if (buffer.trim()) {
        const r = handleBlock(buffer);
        if (r.delta) {
          gotAnyDelta = true;
          accText += r.delta;
          yield { type: 'delta', text: r.delta };
        }
      }
    } catch (_err) {
      if (signal?.aborted) return;
      if (!gotAnyDelta) {
        yield* fallbackSend();
        return;
      }
      // 流中途断开：保留已收到的文本，尝试用 JSON 接口补齐操作建议
      try {
        const raw = await chatService.send(projectId, payload);
        yield {
          type: 'result',
          reply: String(raw?.message || accText),
          rawOperations: Array.isArray(raw?.operations) ? (raw.operations as unknown[]) : finalOps,
        };
      } catch {
        yield { type: 'result', reply: accText, rawOperations: finalOps };
      }
      return;
    } finally {
      reader.releaseLock();
    }

    yield { type: 'result', reply: finalReply || accText, rawOperations: finalOps };
  },
};

export const renderService = {
  /** POST /api/projects/:id/render */
  start: async (projectId: string, payload: { format: string; resolution: string; fps: number; quality?: string; mode?: 'fast' | 'effects' }) => {
    const { data } = await api.post(`/projects/${projectId}/render`, payload);
    return data;
  },

  /** GET /api/renders/:id */
  status: async (renderId: string) => {
    const { data } = await api.get(`/renders/${renderId}`);
    return data;
  },

  /** GET /api/renders/:id/download —— 携带 JWT 从后端代理下载成片 Blob */
  download: async (renderId: string): Promise<Blob> => {
    const { data } = await api.get(`/renders/${renderId}/download`, { responseType: 'blob', timeout: 120000 });
    return data as Blob;
  },
};
