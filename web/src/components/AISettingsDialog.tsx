import { useEffect, useState } from 'react';
import { KeyRound, Loader2 } from 'lucide-react';
import { Dialog, DialogContent } from '@/components/ui/dialog';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { useAppTranslation } from '@/hooks/useAppTranslation';
import { cn } from '@/lib/utils';
import {
  DEFAULT_AI_SETTINGS,
  aiSettingsService,
  type AISettings,
  type AISettingsKind,
} from '@/services/aiSettingsService';

interface Props {
  open: boolean;
  onOpenChange: (open: boolean) => void;
}

/**
 * 用户自定义 API Key 设置（BYOK）。仅桌面端 / 真实后端模式显示；
 * Key 只发往本机 Go 后端（或用户自己的服务端），不会被写入浏览器存储。
 */
export function AISettingsDialog({ open, onOpenChange }: Props) {
  const { t } = useAppTranslation();
  const [form, setForm] = useState<AISettings>({ ...DEFAULT_AI_SETTINGS, apiKey: '' });
  const [savedKey, setSavedKey] = useState('');
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');
  const [done, setDone] = useState(false);

  useEffect(() => {
    if (!open) return;
    let cancelled = false;
    setLoading(true);
    setError('');
    setDone(false);
    aiSettingsService
      .get()
      .then((s) => {
        if (cancelled) return;
        setSavedKey(s.apiKey || '');
        setForm((f) => ({ ...f, kind: s.kind || DEFAULT_AI_SETTINGS.kind, baseUrl: s.baseUrl || '', model: s.model || '', apiKey: '' }));
      })
      .catch(() => {
        if (!cancelled) setError(t('aiSettings.loadError'));
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [open, t]);

  const handleSave = async () => {
    setSaving(true);
    setError('');
    try {
      const res = await aiSettingsService.save(form);
      setSavedKey(res.apiKey || '');
      setForm((f) => ({ ...f, apiKey: '' }));
      setDone(true);
    } catch {
      setError(t('aiSettings.saveError'));
    } finally {
      setSaving(false);
    }
  };

  const kinds: { value: AISettingsKind; label: string; baseUrlHint: string; modelHint: string }[] = [
    { value: 'openai', label: 'OpenAI 兼容', baseUrlHint: 'https://api.openai.com/v1（兼容接口可填自定义地址）', modelHint: 'gpt-4o-mini' },
    { value: 'anthropic', label: 'Anthropic', baseUrlHint: 'https://api.anthropic.com（可留空）', modelHint: 'claude-sonnet-4-5' },
  ];
  const current = kinds.find((k) => k.value === form.kind) ?? kinds[0];

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent title={t('aiSettings.title')} className="max-w-lg">
        {loading ? (
          <div className="flex items-center gap-2 py-8 text-sm text-weave-txt3">
            <Loader2 size={16} className="animate-spin" /> {t('common.loading')}
          </div>
        ) : (
          <div className="space-y-4">
            <p className="text-xs leading-relaxed text-weave-txt3">{t('aiSettings.desc')}</p>

            <div className="grid grid-cols-2 gap-2">
              {kinds.map((k) => (
                <button
                  key={k.value}
                  type="button"
                  onClick={() => setForm((f) => ({ ...f, kind: k.value }))}
                  className={cn(
                    'rounded-lg border px-3 py-2 text-left text-xs font-medium transition-colors cursor-pointer',
                    form.kind === k.value ? 'border-weave-ai bg-weave-ai/10 text-weave-ai' : 'border-weave-line text-weave-txt2 hover:border-weave-line2'
                  )}
                >
                  {k.label}
                </button>
              ))}
            </div>

            <label className="block">
              <span className="mb-1 block text-xs text-weave-txt2">{t('aiSettings.apiKey')}</span>
              <Input
                type="password"
                autoComplete="off"
                value={form.apiKey}
                onChange={(e) => setForm((f) => ({ ...f, apiKey: e.target.value }))}
                placeholder={savedKey ? `${t('aiSettings.savedKey')}: ${savedKey}` : 'sk-…'}
                data-testid="ai-settings-key"
              />
            </label>

            <label className="block">
              <span className="mb-1 block text-xs text-weave-txt2">{t('aiSettings.baseUrl')}</span>
              <Input
                value={form.baseUrl}
                onChange={(e) => setForm((f) => ({ ...f, baseUrl: e.target.value }))}
                placeholder={current.baseUrlHint}
                data-testid="ai-settings-baseurl"
              />
            </label>

            <label className="block">
              <span className="mb-1 block text-xs text-weave-txt2">{t('aiSettings.model')}</span>
              <Input
                value={form.model}
                onChange={(e) => setForm((f) => ({ ...f, model: e.target.value }))}
                placeholder={current.modelHint}
                data-testid="ai-settings-model"
              />
            </label>

            {error && <p className="text-xs text-red-400">{error}</p>}
            {done && <p className="text-xs text-weave-teal" data-testid="ai-settings-saved">{t('aiSettings.saved')}</p>}

            <div className="flex justify-end gap-2 pt-1">
              <Button variant="ghost" size="sm" onClick={() => onOpenChange(false)}>
                {t('common.close')}
              </Button>
              <Button variant="ai" size="sm" onClick={() => void handleSave()} disabled={saving} data-testid="ai-settings-save">
                <KeyRound size={14} />
                {saving ? t('aiSettings.saving') : t('aiSettings.save')}
              </Button>
            </div>
          </div>
        )}
      </DialogContent>
    </Dialog>
  );
}
