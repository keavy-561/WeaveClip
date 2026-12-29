/** HTTP 小工具：统一 JSON 响应、错误结构、CORS 与请求体大小保护。 */

export const MAX_BODY_BYTES = 16 * 1024;

export class ApiError extends Error {
  status: number;
  code: string;
  retryAfterSec?: number;

  constructor(status: number, code: string, message: string, retryAfterSec?: number) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
    this.retryAfterSec = retryAfterSec;
  }
}

const SECURITY_HEADERS: Record<string, string> = {
  'X-Content-Type-Options': 'nosniff',
  'Referrer-Policy': 'strict-origin-when-cross-origin',
  'Cache-Control': 'no-store',
};

export function jsonResponse(
  body: unknown,
  status: number,
  corsHeaders: Record<string, string> = {},
): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: {
      'Content-Type': 'application/json; charset=utf-8',
      ...SECURITY_HEADERS,
      ...corsHeaders,
    },
  });
}

export function errorResponse(
  status: number,
  code: string,
  message: string,
  corsHeaders: Record<string, string> = {},
  extraHeaders: Record<string, string> = {},
): Response {
  return new Response(JSON.stringify({ error: { code, message } }), {
    status,
    headers: {
      'Content-Type': 'application/json; charset=utf-8',
      ...SECURITY_HEADERS,
      ...corsHeaders,
      ...extraHeaders,
    },
  });
}

/** 依据 ALLOWED_ORIGINS 生成 CORS 头；未命中白名单时不回显 Origin。 */
export function buildCorsHeaders(origin: string | null, allowedOrigins: string[]): Record<string, string> {
  const allowAll = allowedOrigins.includes('*');
  const allowed = allowAll || (origin !== null && allowedOrigins.includes(origin));
  if (!allowed) return {};
  return {
    'Access-Control-Allow-Origin': allowAll && origin === null ? '*' : (origin as string),
    'Access-Control-Allow-Methods': 'GET,POST,OPTIONS',
    'Access-Control-Allow-Headers': 'Content-Type,Authorization',
    'Access-Control-Max-Age': '600',
    Vary: 'Origin',
  };
}

export function getClientIp(request: Request): string {
  const ip = request.headers.get('CF-Connecting-IP') || request.headers.get('X-Forwarded-For') || '';
  return ip.split(',')[0].trim() || 'unknown';
}

export async function readJsonBody(request: Request): Promise<Record<string, unknown>> {
  const contentLength = Number(request.headers.get('Content-Length') || '0');
  if (contentLength > MAX_BODY_BYTES) {
    throw new ApiError(413, 'payload_too_large', '请求体过大');
  }
  let raw: string;
  try {
    raw = await request.text();
  } catch {
    throw new ApiError(400, 'invalid_body', '无法读取请求体');
  }
  if (raw.length > MAX_BODY_BYTES) {
    throw new ApiError(413, 'payload_too_large', '请求体过大');
  }
  if (!raw.trim()) return {};
  try {
    const parsed = JSON.parse(raw) as unknown;
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
      throw new Error('not an object');
    }
    return parsed as Record<string, unknown>;
  } catch {
    throw new ApiError(400, 'invalid_json', '请求体不是合法的 JSON 对象');
  }
}

export function readString(body: Record<string, unknown>, key: string, maxLength = 2048): string {
  const value = body[key];
  if (typeof value !== 'string') return '';
  return value.trim().slice(0, maxLength);
}

export function normalizeEmail(input: string): string {
  return input.trim().toLowerCase();
}

const EMAIL_RE = /^[^\s@]+@[^\s@]+\.[^\s@]{2,}$/;

export function isValidEmail(email: string): boolean {
  return email.length <= 254 && EMAIL_RE.test(email);
}