import type { AssetAnalysis } from "./asset";
export interface ApiResponse<T> {
  success: boolean;
  data: T;
  message?: string;
}

export interface PaginatedResponse<T> {
  items: T[];
  total: number;
  page: number;
  pageSize: number;
}

export interface AnalyzeStatus {
  analysisId?: number | string;
  status: string;
  progress: number;
  error?: string;
  results?: Array<{
    assetId: number | string;
    fileName: string;
    analysis: AssetAnalysis;
  }>;
}

export interface RenderStatus {
  id: string;
  status: 'pending' | 'rendering' | 'completed' | 'failed';
  progress: number;
  downloadUrl?: string;
  fileSize?: number;
  error?: string;
}
