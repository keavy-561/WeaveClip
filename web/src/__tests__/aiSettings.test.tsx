import { afterEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, screen, waitFor } from '@testing-library/react';
import { render } from '@/utils/test-utils';
import { AISettingsDialog } from '@/components/AISettingsDialog';
import { aiSettingsService } from '@/services/aiSettingsService';
import i18n from '@/locales/i18n';

vi.mock('@/services/aiSettingsService', async (importOriginal) => {
  const mod = await importOriginal<typeof import('@/services/aiSettingsService')>();
  return { ...mod, aiSettingsService: { get: vi.fn(), save: vi.fn() } };
});

const mocked = vi.mocked(aiSettingsService);

describe('AISettingsDialog (BYOK)', () => {
  afterEach(() => cleanup());

  it('加载已保存配置并提交脱敏外的完整表单', async () => {
    i18n.changeLanguage('zh');
    mocked.get.mockResolvedValue({ kind: 'anthropic', baseUrl: '', apiKey: 'sk-ant-…ab12', model: 'claude-sonnet-4-5' });
    mocked.save.mockImplementation(async (input) => ({ ...input, apiKey: 'sk-ant-…cd34' }));

    render(<AISettingsDialog open onOpenChange={() => {}} />);

    expect(await screen.findByDisplayValue('claude-sonnet-4-5')).toBeTruthy();
    expect(screen.getByTestId('ai-settings-key')).toHaveProperty('value', '');

    fireEvent.change(screen.getByTestId('ai-settings-key'), { target: { value: 'sk-ant-full' } });
    fireEvent.click(screen.getByTestId('ai-settings-save'));

    await waitFor(() => expect(screen.getByTestId('ai-settings-saved')).toBeTruthy());
    expect(mocked.save).toHaveBeenCalledWith(expect.objectContaining({ kind: 'anthropic', apiKey: 'sk-ant-full', model: 'claude-sonnet-4-5' }));
  });

  it('后端不可用时显示错误而不是崩溃', async () => {
    i18n.changeLanguage('zh');
    mocked.get.mockRejectedValue(new Error('network'));

    render(<AISettingsDialog open onOpenChange={() => {}} />);

    expect(await screen.findByText('读取设置失败')).toBeTruthy();
  });
});
