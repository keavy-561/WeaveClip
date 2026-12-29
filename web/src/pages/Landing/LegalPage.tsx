import type { TFunction } from 'i18next';
import { Mail } from 'lucide-react';
import { useAppTranslation } from '@/hooks/useAppTranslation';
import { SitePageShell } from './SitePageShell';

type LegalSection = { h: string; p: string[] };

function readSections(t: TFunction, prefix: string): LegalSection[] {
  return (t(prefix, { returnObjects: true }) as LegalSection[]) ?? [];
}

export const LEGAL_CONTACT_EMAIL = 'legal@weaveclip.dev';

/** 隐私政策 / 服务条款共用渲染器：内容全部来自 i18n（zh/en 各自独立撰写，不是机翻）。 */
export function LegalPage({
  kind,
  pageTestId,
}: {
  kind: 'privacy' | 'terms';
  pageTestId: string;
}) {
  const { t } = useAppTranslation();
  const meta = t(`landing.${kind}.meta`, { returnObjects: true }) as { title: string; updated: string; intro: string };
  const sections = readSections(t, `landing.${kind}.sections`);
  const title = t(`landing.${kind}.pageTitle`);

  return (
    <SitePageShell title={`WeaveClip 织剪 — ${title}`} pageTestId={pageTestId}>
      <article className="wc-legal">
        <p className="text-xs font-semibold uppercase tracking-wider text-[#155dfc]">{title}</p>
        <h1 className="mt-3 text-3xl font-bold tracking-tight text-[#101828] sm:text-4xl">{meta.title}</h1>
        <p className="mt-2 text-xs text-[#98a2b3]">{t('landing.legal.updated')} {meta.updated}</p>
        <p className="mt-6 text-[15px] leading-relaxed text-[#344054]">{meta.intro}</p>

        {sections.map((section, i) => (
          <section key={section.h} data-testid={`${pageTestId}-section-${i}`} className="mt-10">
            <h2 className="text-lg font-semibold text-[#101828]">
              <span className="mr-2 text-[#155dfc]">{String(i + 1).padStart(2, '0')}</span>
              {section.h}
            </h2>
            {section.p.map((para) => (
              <p key={para} className="mt-3 text-[15px] leading-relaxed text-[#475467]">
                {para}
              </p>
            ))}
          </section>
        ))}

        <section className="mt-12 rounded-2xl border border-[#e4e7ec] bg-[#f8fafc] p-6">
          <div className="flex items-start gap-3">
            <Mail size={18} className="mt-0.5 shrink-0 text-[#155dfc]" />
            <div>
              <h2 className="text-base font-semibold text-[#101828]">{t('landing.legal.contactTitle')}</h2>
              <p className="mt-1 text-sm leading-relaxed text-[#475467]">{t('landing.legal.contactBody')}</p>
              <a href={`mailto:${LEGAL_CONTACT_EMAIL}`} className="mt-2 inline-block text-sm font-medium text-[#155dfc] hover:underline">
                {LEGAL_CONTACT_EMAIL}
              </a>
            </div>
          </div>
        </section>
      </article>
    </SitePageShell>
  );
}

export function PrivacyPage() {
  return <LegalPage kind="privacy" pageTestId="privacy-page" />;
}

export function TermsPage() {
  return <LegalPage kind="terms" pageTestId="terms-page" />;
}
