import type { VideoDSL, EditingOperation } from './timeline';

export interface ChatMessage {
  id: string;
  role: 'user' | 'assistant';
  content: string;
  operations?: EditingOperation[];
  timestamp: string;
}

export type QuickAction =
  | 'make_shorter'
  | 'change_style'
  | 'add_captions'
  | 'improve_hook'
  | 'change_music';

export interface GenerateAnswer {
  question: string;
  answer: string;
}

export interface GenerateRequest {
  prompt: string;
  answers?: GenerateAnswer[];
  aspectRatio?: '16:9' | '9:16' | '1:1' | string;
  durationSec?: number;
  autoCaption?: boolean;
  autoMusic?: boolean;
}

/** 对齐后端 GET /api/generations/:id 响应（工单 B12 契约） */
export interface GenerateResponse {
  generationId: string | number;
  projectId?: number;
  status: 'pending' | 'processing' | 'need_input' | 'completed' | 'failed';
  prompt?: string;
  timeline?: VideoDSL;
  timelineVersion?: number;
  questions?: string[];
  error?: string;
}

export interface ChatRequest {
  message: string;
  selectedClipId?: string | null;
  /** 为 true 时后端只生成并校验操作，不落库，待用户确认修改单后再 PUT 保存 */
  dryRun?: boolean;
  /** 为 true 时后端以 SSE 流式返回回复分片与修改操作 */
  stream?: boolean;
}

export type ChatStreamEvent =
  | { type: 'delta'; text: string }
  | { type: 'result'; reply: string; rawOperations: unknown[] };

/** 对齐后端 POST /api/projects/:id/chat 响应（工单 B13 契约） */
export interface ChatResponse {
  message: string;
  operations: EditingOperation[];
  timeline?: {
    version: number;
    timelineJson: VideoDSL;
  };
}
