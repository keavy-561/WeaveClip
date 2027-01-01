import api from './api';

/** 云端模板（对应 Go 后端 `GET /api/templates`，内置模板 + 用户自建模板）。 */
export interface TemplateItem {
  id: string;
  title: string;
  prompt: string;
  description?: string;
  category?: string;
  aspectRatio?: string;
  durationSec?: number;
  coverUrl: string;
  usesCount: number;
  builtin: boolean;
}

export interface TemplateDTO {
  id: number;
  title: string;
  prompt: string;
  description?: string;
  category?: string;
  aspectRatio?: string;
  durationSec?: number;
  coverUrl?: string;
  usesCount?: number;
  builtin?: boolean;
}

const FALLBACK_COVER = '/samples/food.jpg';

/** 后端模板 → 前端模板；缺省字段给出安全兜底，保证卡片不出现空图/空标题。 */
export function mapTemplateDTO(dto: TemplateDTO): TemplateItem {
  return {
    id: String(dto.id),
    title: (dto.title || '').trim() || '未命名模板',
    prompt: (dto.prompt || '').trim() || (dto.title || '').trim(),
    description: dto.description,
    category: dto.category,
    aspectRatio: dto.aspectRatio,
    durationSec: dto.durationSec,
    coverUrl: dto.coverUrl && dto.coverUrl.trim() ? dto.coverUrl : FALLBACK_COVER,
    usesCount: Math.max(0, Math.floor(dto.usesCount ?? 0)),
    builtin: Boolean(dto.builtin),
  };
}

/** 使用人数：≥1w 显示 “12.4w”，否则原样显示。 */
export function formatUsesCount(n: number): string {
  if (!Number.isFinite(n) || n <= 0) return '0';
  if (n >= 10000) {
    const w = (n / 10000).toFixed(1).replace(/\.0$/, '');
    return `${w}w`;
  }
  return String(Math.floor(n));
}

/** 离线/后端不可达时的兜底模板目录（与后端内置模板保持一致的首屏三条）。 */
export const FALLBACK_TEMPLATES: TemplateItem[] = [
  { id: 'local-tp1', title: '爆款美食卡点模板', prompt: '把素材剪成美食探店卡点混剪：特写食材和出餐瞬间，节奏跟随鼓点，暖色调，字幕标注菜名和价格', coverUrl: '/samples/food.jpg', usesCount: 124000, builtin: true, aspectRatio: '16:9', durationSec: 15, category: 'food' },
  { id: 'local-tp2', title: '赛博都市夜景转场', prompt: '把夜景素材剪成赛博都市风格：霓虹灯光和车流快速转场，青橙对比色调，节奏紧凑', coverUrl: '/samples/city.jpg', usesCount: 89000, builtin: true, aspectRatio: '16:9', durationSec: 20, category: 'city' },
  { id: 'local-tp3', title: '数码开箱高级感片头', prompt: '把开箱素材剪成高级感数码片头：产品细节特写开场，胶片质感，关键卖点字幕卡点出现', coverUrl: '/samples/camera.jpg', usesCount: 52000, builtin: true, aspectRatio: '16:9', durationSec: 18, category: 'tech' },
];

export interface CreateTemplatePayload {
  title: string;
  prompt: string;
  description?: string;
  category?: string;
  aspectRatio?: string;
  durationSec?: number;
  coverUrl?: string;
}

export const templateService = {
  /** GET /api/templates */
  async list(): Promise<TemplateItem[]> {
    const { data } = await api.get<{ templates: TemplateDTO[] }>('/templates');
    return (data.templates ?? []).map(mapTemplateDTO);
  },

  /** POST /api/templates */
  async create(payload: CreateTemplatePayload): Promise<TemplateItem> {
    const { data } = await api.post<{ template: TemplateDTO }>('/templates', payload);
    return mapTemplateDTO(data.template);
  },

  /** DELETE /api/templates/:id（仅自建模板可删） */
  async remove(id: string): Promise<void> {
    await api.delete(`/templates/${id}`);
  },
};
