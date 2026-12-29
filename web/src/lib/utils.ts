import { clsx, type ClassValue } from 'clsx';
import { twMerge } from 'tailwind-merge';

export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs));
}

/**
 * 网页演示版（官网入口）：仅保留草稿箱 / 时间线编辑 / 预览 / AI 对话演示 / 轻量导出，
 * 真实上传、LLM/ASR 与 FFmpeg 渲染仅在桌面端或完整部署中提供。
 * 打开方式：VITE_WEB_DEMO=true。
 */
export const isWebDemoMode = () => import.meta.env.VITE_WEB_DEMO === 'true';

/** 真实后端数据模式；网页演示版强制走本地演示数据，不访问 Go 数据接口。 */
export const isRealApiMode = () => import.meta.env.VITE_API_MODE === 'real' && !isWebDemoMode();

/** 统一身份认证微服务（Cloudflare Worker）地址；未配置时回退到本地 mock 认证。 */
export function getAuthApiBase(): string {
  const configured = (import.meta.env.VITE_AUTH_API_BASE || '').trim();
  if (configured) return configured.replace(/\/+$/, '');
  if (import.meta.env.VITE_API_MODE === 'real' && !isWebDemoMode()) return 'http://localhost:8787';
  return '';
}

/** 是否启用远程统一认证（Google / 演示账号 / 邮箱验证码都由认证微服务签发 token）。 */
export const isRemoteAuthEnabled = () => Boolean(getAuthApiBase());

export function formatTimecode(seconds: number, fps = 25): string {
  const safe = Math.max(0, seconds);
  const totalFrames = Math.floor(safe * fps);
  const s = Math.floor(totalFrames / fps);
  const f = totalFrames % fps;
  const hh = String(Math.floor(s / 3600)).padStart(2, '0');
  const mm = String(Math.floor((s % 3600) / 60)).padStart(2, '0');
  const ss = String(s % 60).padStart(2, '0');
  const ff = String(f).padStart(2, '0');
  return `${hh}:${mm}:${ss}:${ff}`;
}

export function formatClock(seconds: number): string {
  const safe = Math.max(0, seconds);
  const m = Math.floor(safe / 60);
  const s = Math.floor(safe % 60);
  return `${String(m).padStart(2, '0')}:${String(s).padStart(2, '0')}`;
}
