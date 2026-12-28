import { clsx, type ClassValue } from 'clsx';
import { twMerge } from 'tailwind-merge';

export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs));
}

export const isRealApiMode = () => import.meta.env.VITE_API_MODE === 'real';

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
