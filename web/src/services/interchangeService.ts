import api from './api';

export interface OpenFilmImportResult {
  version: number;
  importedClips: number;
  assets: Array<{ id: number; fileName: string; type: string; src: string }>;
  warnings: string[];
}

export interface OpenFilmExport {
  blob: Blob;
  /** 后端转换告警条数（响应头 X-WeaveClip-Warnings）；明细见包内 README.txt */
  warnings: number;
}

/** OpenFilm Protocol 0.1 互通（WO16）：film.html ⇄ WeaveClip 时间线 */
export const interchangeService = {
  /** POST /api/projects/:id/interchange/openfilm/import —— 请求体为工程 zip 或单个 film.html */
  importOpenFilm: async (projectId: string, file: File): Promise<OpenFilmImportResult> => {
    const type = file.name.toLowerCase().endsWith('.zip') ? 'application/zip' : 'text/html';
    const { data } = await api.post<{ import: OpenFilmImportResult }>(
      `/projects/${projectId}/interchange/openfilm/import`,
      file,
      { headers: { 'Content-Type': type } },
    );
    return data.import;
  },

  /** POST /api/projects/:id/interchange/openfilm/export —— 返回 OpenFilm 工程 zip */
  exportOpenFilm: async (projectId: string): Promise<OpenFilmExport> => {
    const res = await api.post<Blob>(
      `/projects/${projectId}/interchange/openfilm/export`,
      undefined,
      { responseType: 'blob' },
    );
    const raw = res.headers['x-weaveclip-warnings'];
    const warnings = typeof raw === 'string' ? Number.parseInt(raw, 10) : 0;
    return { blob: res.data, warnings: Number.isFinite(warnings) ? warnings : 0 };
  },
};
