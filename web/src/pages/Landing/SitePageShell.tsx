import type { ReactNode } from 'react';
import { Globe } from 'lucide-react';
import { useNavigate } from 'react-router-dom';
import { useAppTranslation } from '@/hooks/useAppTranslation';
import { useI18n } from '@/contexts/I18nContext';
import { useLightPageTheme } from '@/hooks/useLightPageTheme';
import { LandingWordmark } from '@/components/LandingMark';
import { ButtonLink } from '@/components/base/buttons/button';

/**
 * 官网浅色子页（下载 / 隐私 / 条款）共用的壳：顶栏 + 语言切换 + 页脚。
 * 样式与 Landing 保持同一色系（白底、蓝色主按钮、浅灰分隔线）。
 */
export function SitePageShell({
  title,
  children,
  pageTestId,
}: {
  title: string;
  children: ReactNode;
  pageTestId: string;
}) {
  const { t } = useAppTranslation();
  const { language, changeLanguage } = useI18n();
  const navigate = useNavigate();
  useLightPageTheme(title);

  const isZh = language.toLowerCase().startsWith('zh');

  return (
    <div className="wc-landing wc-light min-h-screen bg-white text-[#101828]" data-testid={pageTestId}>
      <header className="sticky top-0 z-30 border-b border-[#eef0f4] bg-white/85 backdrop-blur">
        <div className="mx-auto flex h-16 max-w-6xl items-center justify-between px-6">
          <button type="button" onClick={() => navigate('/')} className="cursor-pointer" aria-label="WeaveClip">
            <LandingWordmark tone="dark" markSize={28} />
          </button>
          <div className="flex items-center gap-2">
            <ButtonLink href="/" variant="secondary" size="medium" className="h-9 rounded-full border-0 px-4 text-sm font-semibold">
              {t('landing.legal.backHome')}
            </ButtonLink>
            <button
              type="button"
              onClick={() => changeLanguage(isZh ? 'en' : 'zh')}
              data-testid="site-lang-toggle"
              className="flex h-9 cursor-pointer items-center gap-1.5 rounded-full border border-black/10 bg-white px-3 text-xs font-medium text-[#344054] transition-colors hover:bg-[#f8fafc]"
            >
              <Globe size={13} />
              {isZh ? 'EN' : '中文'}
            </button>
          </div>
        </div>
      </header>

      <main className="mx-auto w-full max-w-3xl px-6 py-14 sm:py-20">{children}</main>

      <footer className="border-t border-[#eef0f4] bg-white">
        <div className="mx-auto flex max-w-3xl flex-col gap-3 px-6 py-8 text-xs text-[#98a2b3] sm:flex-row sm:items-center sm:justify-between">
          <span>© 2026 WeaveClip · {t('landing.footer.builtWith')}</span>
          <span className="inline-flex items-center gap-4">
            <a href="/privacy" className="hover:text-[#155dfc]">{t('landing.footer.linkPrivacy')}</a>
            <a href="/terms" className="hover:text-[#155dfc]">{t('landing.footer.linkTerms')}</a>
          </span>
        </div>
      </footer>
    </div>
  );
}
