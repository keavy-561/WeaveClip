import api from './api';

/** 用户自带 API Key（BYOK）的 AI 服务配置，对应 Go 后端 `GET/PUT /api/settings/ai`。 */
export type AISettingsKind = 'openai' | 'anthropic';

export interface AISettings {
  kind: AISettingsKind | '';
  baseUrl: string;
  /** 后端始终返回脱敏值（如 `sk-…ab12`），完整 Key 只在保存时上行。 */
  apiKey: string;
  model: string;
}

export const DEFAULT_AI_SETTINGS: Omit<AISettings, 'apiKey'> = {
  kind: 'openai',
  baseUrl: '',
  model: '',
};

export const aiSettingsService = {
  async get(): Promise<AISettings> {
    const { data } = await api.get<AISettings>('/settings/ai');
    return { kind: data.kind ?? DEFAULT_AI_SETTINGS.kind, baseUrl: data.baseUrl ?? '', model: data.model ?? '', apiKey: data.apiKey ?? '' };
  },
  async save(input: AISettings): Promise<AISettings> {
    const payload = {
      kind: input.kind || DEFAULT_AI_SETTINGS.kind,
      baseUrl: input.baseUrl?.trim() ?? '',
      apiKey: input.apiKey?.trim() ?? '',
      model: input.model?.trim() ?? '',
    };
    const { data } = await api.put<AISettings>('/settings/ai', payload);
    return { kind: data.kind ?? input.kind, baseUrl: data.baseUrl ?? input.baseUrl, model: data.model ?? input.model, apiKey: data.apiKey ?? '' };
  },
};
