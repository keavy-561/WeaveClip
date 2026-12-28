export interface VideoDSL {
  version: string;
  duration: number;
  fps: number;
  width: number;
  height: number;
  tracks: Track[];
}

export interface Track {
  id: string;
  type: 'video' | 'caption' | 'audio' | 'effect';
  clips: Clip[];
}

export interface Clip {
  id: string;
  assetId?: string;
  start: number;
  duration: number;
  sourceStart?: number;
  sourceDuration?: number;
  speed?: number;
  volume?: number;
  /** 亮度（-100 ~ 100），供检查器调色 tab 绑定 */
  brightness?: number;
  /** 对比度（-100 ~ 100），供检查器调色 tab 绑定 */
  contrast?: number;
  text?: string;
  transition?: string;
  style?: CaptionStyle;
  effectType?: string;
  params?: Record<string, unknown>;
}

export interface CaptionStyle {
  font: string;
  size: number;
  color: string;
  position: 'top' | 'center' | 'bottom';
  animation: 'none' | 'fadeIn' | 'typewriter' | 'pop';
}

export type EditingOperation =
  | { operation: 'trim'; clipId: string; start: number; end: number; sourceStart?: number }
  | { operation: 'replace'; clipId: string; assetId: string }
  | { operation: 'delete'; clipId: string }
  | { operation: 'reorder'; clipIds: string[] }
  | { operation: 'split'; clipId: string; splitPoint: number }
  | { operation: 'add_clip'; trackId: string; assetId: string; start: number; duration: number }
  | { operation: 'add_caption'; text: string; start: number; end: number; style?: CaptionStyle }
  | { operation: 'change_music'; assetId: string }
  | { operation: 'change_speed'; clipId: string; speed: number }
  | { operation: 'change_volume'; clipId: string; volume: number }
  | { operation: 'adjust_color'; clipId: string; brightness?: number; contrast?: number }
  | { operation: 'set_transition'; clipId: string; transition: string }
  | { operation: 'batch'; operations: EditingOperation[] };
