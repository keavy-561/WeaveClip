import { useState } from 'react';
import { CheckCircle2, ChevronDown, Download, Github, Monitor, ShieldCheck, Terminal } from 'lucide-react';
import { useAppTranslation } from '@/hooks/useAppTranslation';
import { SitePageShell } from './SitePageShell';
import { ButtonLink } from '@/components/base/buttons/button';

export const GITHUB_URL = 'https://github.com/keavy-561/WeaveClip';
export const RELEASES_URL = `${GITHUB_URL}/releases`;

/**
 * 桌面端安装包信息。安装包由 Tauri 构建流水线产出并上传到 GitHub Releases；
 * 在首个版本发布前 `url` 为空，页面会显示“即将发布”并引导到 Releases 页。
 */
export const DESKTOP_RELEASES = {
  version: '0.1.0',
  platforms: {
    windows: { url: '', size: '' },
    macos: { url: '', size: '' },
  },
} as const;

export function DownloadPage() {
  const { t } = useAppTranslation();
  const [openFaq, setOpenFaq] = useState<number | null>(0);

  const platforms = [
    {
      key: 'windows' as const,
      icon: Monitor,
      name: 'Windows',
      req: t('landing.download.windowsReq'),
      release: DESKTOP_RELEASES.platforms.windows,
    },
    {
      key: 'macos' as const,
      icon: Monitor,
      name: 'macOS',
      req: t('landing.download.macosReq'),
      release: DESKTOP_RELEASES.platforms.macos,
    },
  ];

  const faqs = [0, 1, 2].map((i) => ({
    q: t(`landing.download.faq${i + 1}q`),
    a: t(`landing.download.faq${i + 1}a`),
  }));

  return (
    <SitePageShell title="WeaveClip 织剪 — 下载桌面端" pageTestId="download-page">
      <section className="text-center">
        <p className="inline-flex items-center gap-1.5 rounded-full border border-[#dbe4ff] bg-[#eff4ff] px-3 py-1 text-xs font-semibold text-[#155dfc]">
          <Download size={12} /> {t('landing.download.badge')} v{DESKTOP_RELEASES.version}
        </p>
        <h1 className="mt-5 text-3xl font-bold tracking-tight text-balance sm:text-5xl">{t('landing.download.title')}</h1>
        <p className="mx-auto mt-4 max-w-2xl text-base leading-relaxed text-[#475467]">{t('landing.download.sub')}</p>
      </section>

      <section className="mt-12 grid gap-5 sm:grid-cols-2">
        {platforms.map(({ key, icon: Icon, name, req, release }) => {
          const ready = release.url !== '';
          return (
            <div key={key} data-testid={`download-card-${key}`} className="flex flex-col rounded-2xl border border-[#e4e7ec] bg-white p-6 shadow-[0_8px_30px_-18px_rgba(16,24,40,0.35)]">
              <div className="flex items-center gap-3">
                <span className="flex h-11 w-11 items-center justify-center rounded-xl bg-[#eff4ff] text-[#155dfc]">
                  <Icon size={22} />
                </span>
                <div>
                  <h2 className="text-lg font-semibold text-[#101828]">{name}</h2>
                  <p className="text-xs text-[#98a2b3]">{req}</p>
                </div>
              </div>
              <ul className="mt-5 space-y-2 text-sm text-[#475467]">
                {(t(`landing.download.${key}Includes`, { returnObjects: true }) as string[]).map((item) => (
                  <li key={item} className="flex items-start gap-2">
                    <CheckCircle2 size={16} className="mt-0.5 shrink-0 text-[#155dfc]" />
                    <span>{item}</span>
                  </li>
                ))}
              </ul>
              <div className="mt-6 flex flex-1 flex-col gap-3 pt-2">
                {ready ? (
                  <a
                    href={release.url}
                    data-testid={`download-btn-${key}`}
                    className="inline-flex h-11 cursor-pointer items-center justify-center gap-2 rounded-full bg-[#155dfc] px-5 text-sm font-semibold text-white shadow-[0_6px_20px_-6px_rgba(21,93,252,0.65)] transition-colors hover:bg-[#0f4cdb]"
                  >
                    <Download size={16} /> {t('landing.download.btn')} <span className="text-white/70">{release.size}</span>
                  </a>
                ) : (
                  <button
                    type="button"
                    disabled
                    data-testid={`download-btn-${key}`}
                    title={t('landing.download.coming')}
                    className="inline-flex h-11 cursor-not-allowed items-center justify-center gap-2 rounded-full bg-[#f2f4f7] px-5 text-sm font-semibold text-[#98a2b3]"
                  >
                    <Download size={16} /> {t('landing.download.coming')}
                  </button>
                )}
                <a href={RELEASES_URL} target="_blank" rel="noreferrer noopener" className="text-center text-xs font-medium text-[#155dfc] hover:underline">
                  {t('landing.download.allReleases')}
                </a>
              </div>
            </div>
          );
        })}
      </section>

      <section className="mt-8 rounded-2xl border border-[#e4e7ec] bg-[#f8fafc] p-6">
        <div className="flex flex-col gap-4 sm:flex-row sm:items-start sm:justify-between">
          <div className="flex gap-4">
            <span className="flex h-11 w-11 shrink-0 items-center justify-center rounded-xl bg-white text-[#344054] shadow-sm">
              <Terminal size={20} />
            </span>
            <div>
              <h2 className="text-base font-semibold text-[#101828]">{t('landing.download.sourceTitle')}</h2>
              <p className="mt-1 text-sm leading-relaxed text-[#475467]">{t('landing.download.sourceDesc')}</p>
            </div>
          </div>
          <ButtonLink href={GITHUB_URL} variant="secondary" size="medium" className="h-10 shrink-0 rounded-full px-4 text-sm font-semibold">
            <Github size={16} /> {t('landing.download.sourceBtn')}
          </ButtonLink>
        </div>
      </section>

      <section className="mt-12">
        <div className="flex items-start gap-3">
          <ShieldCheck size={20} className="mt-1 shrink-0 text-[#155dfc]" />
          <p className="text-sm leading-relaxed text-[#475467]">{t('landing.download.privacyNote')}</p>
        </div>
      </section>

      <section className="mt-12">
        <h2 className="text-xl font-semibold text-[#101828]">{t('landing.download.faqTitle')}</h2>
        <div className="mt-4 divide-y divide-[#eef0f4] rounded-2xl border border-[#e4e7ec] bg-white">
          {faqs.map((item, i) => {
            const open = openFaq === i;
            return (
              <div key={item.q}>
                <button
                  type="button"
                  onClick={() => setOpenFaq(open ? null : i)}
                  aria-expanded={open}
                  className="flex w-full cursor-pointer items-center justify-between gap-4 px-5 py-4 text-left text-sm font-semibold text-[#101828]"
                >
                  {item.q}
                  <ChevronDown size={16} className={open ? 'rotate-180 text-[#98a2b3] transition-transform' : 'text-[#98a2b3] transition-transform'} />
                </button>
                {open && <p className="px-5 pb-4 text-sm leading-relaxed text-[#475467]">{item.a}</p>}
              </div>
            );
          })}
        </div>
      </section>
    </SitePageShell>
  );
}
