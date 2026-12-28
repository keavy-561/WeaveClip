export type AssetType = 'video' | 'audio' | 'image';

export interface Asset {
  id: string;
  projectId: string;
  type: AssetType;
  storagePath: string;
  fileName: string;
  fileSize: number;
  duration: number | null;
  width: number | null;
  height: number | null;
  thumbnailUrl: string | null;
  fps: number | null;
  codec: string | null;
  playbackUrl?: string | null;
  transcript: Record<string, unknown> | null;
  metadata: Record<string, unknown> | null;
  analysis: AssetAnalysis | null;
  createdAt: string;
}

export interface TranscriptSegmentInfo {
  start: number;
  end: number;
  text: string;
}

export interface AssetAnalysis {
  status?: string;
  reason?: string;
  processedAt?: string;
  clipsAnalyzed?: number;
  scenes?: Array<{ time: number }>;
  scenesError?: string;
  transcript?: {
    text?: string;
    segments?: TranscriptSegmentInfo[];
  };
  transcriptError?: string;
  transcriptStatus?: string;
  visionStatus?: string;
  visionError?: string;
  vision?: {
    strongMoments?: Array<{ time: number; reason?: string }>;
    talkingHead?: boolean;
    bRoll?: Array<{ time: number; reason?: string }>;
  };
  [key: string]: unknown;
}
