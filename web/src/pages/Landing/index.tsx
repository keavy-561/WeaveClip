import { useEffect, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import {
  ArrowRight,
  Captions,
  ChevronDown,
  Clapperboard,
  Cloud,
  Cpu,
  Database,
  Download,
  Film,
  Globe,
  Layers,
  Lock,
  MessageSquareText,
  Palette,
  Scissors,
  Server,
  Sparkles,
  Wand2,
  Zap,
} from 'lucide-react';
import { useAppTranslation } from '@/hooks/useAppTranslation';
import { useI18n } from '@/contexts/I18nContext';
import { useLightPageTheme } from '@/hooks/useLightPageTheme';
import { Button, ButtonLink } from '@/components/base/buttons/button';
import { LandingMark, LandingWordmark } from '@/components/LandingMark';
import { cn } from '@/lib/utils';
import './landing.css';
export { PrivacyPage, TermsPage } from './LegalPage';
export { DownloadPage } from './DownloadPage';

const GITHUB_URL = 'https://github.com/keavy-561/WeaveClip';

const WORKFLOW_IMAGES = [
  '/images/landing/ui-create.jpg',
  '/images/landing/ui-editor.jpg',
  '/images/landing/ui-export.jpg',
];

export function LandingPage() {
  const { t } = useAppTranslation();
  const { language, changeLanguage } = useI18n();
  const navigate = useNavigate();
  const [scrolled, setScrolled] = useState(false);
  const [authed, setAuthed] = useState(false);
  const [step, setStep] = useState(0);

  useLightPageTheme('WeaveClip 织剪 — 一句话，让 AI 帮你把视频剪完', { smoothScroll: true });

  useEffect(() => {
    try {
      setAuthed(Boolean(localStorage.getItem('weaveclip-token')));
    } catch {
      setAuthed(false);
    }
  }, []);

  useEffect(() => {
    const onScroll = () => setScrolled(window.scrollY > 24);
    onScroll();
    window.addEventListener('scroll', onScroll, { passive: true });
    return () => window.removeEventListener('scroll', onScroll);
  }, []);

  const isZh = language.toLowerCase().startsWith('zh');
  const toggleLang = () => changeLanguage(isZh ? 'en' : 'zh');
  const startHref = authed ? '/app' : '/login';
  const goStart = () => navigate(startHref);

  const introTags = [
    { icon: Sparkles, title: t('landing.intro.tag1Title'), desc: t('landing.intro.tag1Desc') },
    { icon: Layers, title: t('landing.intro.tag2Title'), desc: t('landing.intro.tag2Desc') },
    { icon: Zap, title: t('landing.intro.tag3Title'), desc: t('landing.intro.tag3Desc') },
  ];

  const features = [
    { icon: MessageSquareText, title: t('landing.features.f1Title'), desc: t('landing.features.f1Desc') },
    { icon: Wand2, title: t('landing.features.f2Title'), desc: t('landing.features.f2Desc') },
    { icon: Captions, title: t('landing.features.f3Title'), desc: t('landing.features.f3Desc') },
    { icon: Scissors, title: t('landing.features.f4Title'), desc: t('landing.features.f4Desc') },
    { icon: Palette, title: t('landing.features.f5Title'), desc: t('landing.features.f5Desc') },
    { icon: Download, title: t('landing.features.f6Title'), desc: t('landing.features.f6Desc') },
  ];

  const steps = [
    {
      icon: Wand2,
      title: t('landing.workflow.s1Title'),
      desc: t('landing.workflow.s1Desc'),
      image: WORKFLOW_IMAGES[0],
      alt: t('landing.workflow.s1Alt'),
    },
    {
      icon: Clapperboard,
      title: t('landing.workflow.s2Title'),
      desc: t('landing.workflow.s2Desc'),
      image: WORKFLOW_IMAGES[1],
      alt: t('landing.workflow.s2Alt'),
    },
    {
      icon: Film,
      title: t('landing.workflow.s3Title'),
      desc: t('landing.workflow.s3Desc'),
      image: WORKFLOW_IMAGES[2],
      alt: t('landing.workflow.s3Alt'),
    },
  ];

  const capabilityGroups = [
    {
      icon: Cpu,
      title: t('landing.capabilities.modelsTitle'),
      desc: t('landing.capabilities.modelsDesc'),
      pills: [
        { label: t('landing.capabilities.pillOpenai'), icon: Sparkles },
        { label: t('landing.capabilities.pillAnthropic'), icon: Sparkles },
        { label: t('landing.capabilities.pillWhisper'), icon: Captions },
        { label: t('landing.capabilities.pillLocalEngine'), icon: Cpu },
      ],
    },
    {
      icon: Server,
      title: t('landing.capabilities.toolsTitle'),
      desc: t('landing.capabilities.toolsDesc'),
      pills: [
        { label: 'FFmpeg', icon: Film },
        { label: t('landing.capabilities.pillStorage'), icon: Database },
        { label: t('landing.capabilities.pillWs'), icon: Zap },
        { label: t('landing.capabilities.pillQueue'), icon: Layers },
        { label: 'PostgreSQL', icon: Database },
      ],
    },
    {
      icon: Cloud,
      title: t('landing.capabilities.infraTitle'),
      desc: t('landing.capabilities.infraDesc'),
      pills: [
        { label: t('landing.capabilities.pillCfAuth'), icon: Lock },
        { label: t('landing.capabilities.pillGoogle'), icon: Globe },
        { label: t('landing.capabilities.pillDemo'), icon: Sparkles },
        { label: t('landing.capabilities.pillDesktop'), icon: Clapperboard },
      ],
    },
  ];

  const featureBullets = [
    t('landing.features.b1'),
    t('landing.features.b2'),
    t('landing.features.b3'),
  ];

  return (
    <div className="wc-landing min-h-screen" data-testid="landing-page">
      {/* ── 悬浮导航 ─────────────────────────────────────────── */}
      <header
        className={cn(
          'fixed inset-x-0 top-0 z-50 transition-all duration-300',
          scrolled
            ? 'border-b border-black/5 bg-white/85 text-[#101828] shadow-[0_8px_30px_-18px_rgba(16,24,40,0.35)] backdrop-blur-xl'
            : 'border-b border-transparent bg-transparent text-white',
        )}
      >
        <div className="mx-auto flex h-16 max-w-7xl items-center justify-between px-5 sm:px-8">
          <button type="button" onClick={() => window.scrollTo({ top: 0, behavior: 'smooth' })} className="cursor-pointer" aria-label="WeaveClip">
            <LandingWordmark tone={scrolled ? 'dark' : 'light'} markSize={30} />
          </button>

          <nav className="hidden items-center gap-1 md:flex" aria-label="Landing navigation">
            {[
              { href: '#features', label: t('landing.nav.features') },
              { href: '#workflow', label: t('landing.nav.workflow') },
              { href: '#capabilities', label: t('landing.nav.capabilities') },
              { href: '#demo', label: t('landing.nav.demo') },
              { href: '/download', label: t('landing.nav.download') },
            ].map((item) => (
              <a
                key={item.href}
                href={item.href}
                className={cn(
                  'rounded-full px-3.5 py-1.5 text-sm font-medium transition-colors',
                  scrolled ? 'text-[#475467] hover:bg-black/5 hover:text-[#101828]' : 'text-white/75 hover:bg-white/10 hover:text-white',
                )}
              >
                {item.label}
              </a>
            ))}
          </nav>

          <div className="flex items-center gap-2 sm:gap-2.5">
            <button
              type="button"
              onClick={toggleLang}
              data-testid="landing-lang-toggle"
              className={cn(
                'flex h-9 items-center gap-1.5 rounded-full px-3 text-xs font-medium transition-colors cursor-pointer',
                scrolled
                  ? 'border border-black/10 bg-white text-[#344054] hover:bg-[#f8fafc]'
                  : 'border border-white/20 bg-white/10 text-white/90 backdrop-blur hover:bg-white/20',
              )}
            >
              <Globe size={13} />
              {isZh ? 'EN' : '中文'}
            </button>
            <ButtonLink
              href="#features"
              variant="secondary"
              size="medium"
              className={cn(
                'hidden h-9 rounded-full border-0 px-4 text-sm font-semibold shadow-sm sm:inline-flex',
                scrolled
                  ? 'bg-white text-[#101828] hover:bg-[#f2f4f7]'
                  : 'bg-white text-[#101828] hover:bg-white/90',
              )}
            >
              {t('landing.nav.learn')}
            </ButtonLink>
            <Button
              variant="primary"
              size="medium"
              onClick={() => navigate(authed ? '/app' : '/login')}
              data-testid="landing-login-btn"
              className="h-9 rounded-full px-4 text-sm font-semibold shadow-[0_6px_20px_-6px_rgba(21,93,252,0.65)]"
            >
              {authed ? t('landing.nav.enterApp') : t('landing.nav.login')}
            </Button>
          </div>
        </div>
      </header>

      {/* ── Hero ─────────────────────────────────────────────── */}
      <section className="relative flex min-h-svh flex-col overflow-hidden bg-[#07090d] text-white">
        <img
          src="/images/landing/ui-editor.jpg"
          alt=""
          aria-hidden
          className="wc-hero-bg pointer-events-none absolute inset-0 h-full w-full scale-110 object-cover opacity-55 blur-[3px] select-none"
        />
        <div className="pointer-events-none absolute inset-0 bg-gradient-to-b from-black/80 via-black/55 to-[#07090d]" />
        <div className="pointer-events-none absolute inset-0 bg-[radial-gradient(55%_50%_at_50%_38%,rgba(21,93,252,0.28),transparent_70%)]" />
        <div className="wc-hero-grid pointer-events-none absolute inset-0 opacity-70" />

        <div className="relative z-10 mx-auto flex w-full max-w-4xl flex-1 flex-col items-center justify-center px-6 pb-28 pt-32 text-center">
          <div className="wc-fade-up">
            <LandingMark size={84} className="mx-auto drop-shadow-[0_18px_40px_rgba(21,93,252,0.45)]" />
          </div>
          <p className="wc-fade-up wc-fade-up-delay-1 mt-7 inline-flex items-center gap-2 rounded-full border border-white/15 bg-white/8 px-4 py-1.5 text-xs font-medium tracking-wide text-white/80 backdrop-blur">
            <span className="h-1.5 w-1.5 rounded-full bg-[#5B9BFF]" />
            {t('landing.hero.badge')}
          </p>
          <h1 className="wc-fade-up wc-fade-up-delay-1 mt-6 text-4xl font-bold leading-[1.1] tracking-tight sm:text-6xl lg:text-7xl">
            {t('landing.hero.title1')}
            <br />
            {t('landing.hero.title2')}
          </h1>
          <p className="wc-fade-up wc-fade-up-delay-2 mt-6 max-w-2xl text-base leading-relaxed text-white/70 sm:text-lg">
            {t('landing.hero.sub')}
          </p>
          <div className="wc-fade-up wc-fade-up-delay-3 mt-9 flex flex-col items-center gap-3 sm:flex-row">
            <Button
              variant="primary"
              onClick={goStart}
              data-testid="landing-hero-cta"
              leadingIcon={Sparkles}
              className="h-12 rounded-full px-8 text-[15px] font-semibold shadow-[0_14px_40px_-10px_rgba(21,93,252,0.75)]"
            >
              {authed ? t('landing.nav.enterApp') : t('landing.hero.primary')}
            </Button>
            <ButtonLink
              href="#features"
              variant="secondary"
              className="h-12 rounded-full border-0 bg-white px-8 text-[15px] font-semibold text-[#101828] shadow-lg hover:bg-white/90"
            >
              {t('landing.hero.secondary')}
            </ButtonLink>
          </div>
          <p className="wc-fade-up wc-fade-up-delay-3 mt-5 text-xs text-white/50">{t('landing.hero.note')}</p>
        </div>

        <a
          href="#features"
          className="wc-scroll-dot absolute bottom-7 left-1/2 z-10 flex -translate-x-1/2 flex-col items-center gap-1 text-xs tracking-wide text-white/60 hover:text-white"
        >
          {t('landing.hero.scroll')}
          <ChevronDown size={16} />
        </a>
      </section>

      {/* ── 介绍 + 三列特性标签 + 大图 ─────────────────────── */}
      <section id="features" className="relative scroll-mt-16 bg-white">
        <div className="mx-auto max-w-6xl px-6 pb-6 pt-24 text-center sm:pt-28">
          <p className="text-xs font-semibold uppercase tracking-[0.22em] text-[#155dfc]">
            {t('landing.intro.eyebrow')}
          </p>
          <h2 className="mx-auto mt-4 max-w-4xl text-balance text-3xl font-bold leading-tight tracking-tight text-[#101828] sm:text-5xl">
            {t('landing.intro.title')}
          </h2>
          <p className="mx-auto mt-5 max-w-2xl text-base leading-relaxed text-[#475467] sm:text-lg">
            {t('landing.intro.desc')}
          </p>

          <div className="mx-auto mt-10 grid max-w-4xl gap-3 sm:grid-cols-3">
            {introTags.map((tag) => (
              <div
                key={tag.title}
                className="wc-card-hover flex items-start gap-3 rounded-2xl border border-[#e4e7ec] bg-[#f8fafc] px-4 py-4 text-left"
              >
                <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-[#eff4ff] text-[#155dfc]">
                  <tag.icon size={17} />
                </span>
                <span>
                  <span className="block text-sm font-semibold text-[#101828]">{tag.title}</span>
                  <span className="mt-0.5 block text-xs leading-relaxed text-[#667085]">{tag.desc}</span>
                </span>
              </div>
            ))}
          </div>
        </div>

        <div className="mx-auto max-w-6xl px-6 pt-10">
          <div className="overflow-hidden rounded-2xl border border-black/10 bg-[#0d0f14] shadow-[0_40px_100px_-30px_rgba(16,24,40,0.45)]">
            <div className="flex items-center gap-1.5 border-b border-white/8 bg-[#12141a] px-4 py-2.5">
              <span className="h-2.5 w-2.5 rounded-full bg-[#ff5f57]/85" />
              <span className="h-2.5 w-2.5 rounded-full bg-[#febc2e]/85" />
              <span className="h-2.5 w-2.5 rounded-full bg-[#28c840]/85" />
              <span className="ml-3 rounded-md bg-white/6 px-2.5 py-0.5 text-[11px] text-white/55">
                weaveclip — {t('landing.intro.caption')}
              </span>
            </div>
            <img
              src="/images/landing/ui-editor.jpg"
              alt={t('landing.intro.imageAlt')}
              loading="lazy"
              className="aspect-video w-full object-cover"
            />
          </div>
          <p className="mt-3 text-center text-xs text-[#98a2b3]">{t('landing.intro.captionFull')}</p>
        </div>

        {/* 六项能力卡片 */}
        <div className="mx-auto max-w-6xl px-6 pb-24 pt-16">
          <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
            {features.map((f) => (
              <article
                key={f.title}
                className="wc-card-hover rounded-2xl border border-[#e4e7ec] bg-white p-6"
              >
                <span className="flex h-10 w-10 items-center justify-center rounded-xl bg-[#eff4ff] text-[#155dfc]">
                  <f.icon size={19} />
                </span>
                <h3 className="mt-4 text-base font-semibold text-[#101828]">{f.title}</h3>
                <p className="mt-1.5 text-sm leading-relaxed text-[#667085]">{f.desc}</p>
              </article>
            ))}
          </div>
        </div>
      </section>

      {/* ── 工作流（分步截图切换） ─────────────────────────── */}
      <section id="workflow" className="scroll-mt-16 border-y border-[#eef0f4] bg-[#f8fafc]">
        <div className="mx-auto max-w-6xl px-6 py-24">
          <div className="mx-auto max-w-2xl text-center">
            <p className="text-xs font-semibold uppercase tracking-[0.22em] text-[#155dfc]">
              {t('landing.workflow.eyebrow')}
            </p>
            <h2 className="mt-4 text-balance text-3xl font-bold tracking-tight text-[#101828] sm:text-4xl">
              {t('landing.workflow.title')}
            </h2>
            <p className="mt-4 text-base leading-relaxed text-[#475467]">{t('landing.workflow.desc')}</p>
          </div>

          <div className="mt-12 grid items-center gap-8 lg:grid-cols-[0.85fr_1.15fr]">
            <div className="space-y-3">
              {steps.map((s, idx) => {
                const active = idx === step;
                return (
                  <button
                    key={s.title}
                    type="button"
                    onClick={() => setStep(idx)}
                    data-testid={`landing-step-${idx}`}
                    aria-pressed={active}
                    className={cn(
                      'flex w-full items-start gap-4 rounded-2xl border px-5 py-4 text-left transition-all cursor-pointer',
                      active
                        ? 'border-[#155dfc]/35 bg-white shadow-[0_20px_50px_-30px_rgba(21,93,252,0.65)]'
                        : 'border-transparent bg-white/55 hover:bg-white',
                    )}
                  >
                    <span
                      className={cn(
                        'flex h-10 w-10 shrink-0 items-center justify-center rounded-xl transition-colors',
                        active ? 'bg-[#155dfc] text-white' : 'bg-[#eff4ff] text-[#155dfc]',
                      )}
                    >
                      <s.icon size={18} />
                    </span>
                    <span className="min-w-0">
                      <span className="flex items-center gap-2">
                        <span className="font-mono text-[11px] font-semibold text-[#98a2b3]">0{idx + 1}</span>
                        <span className="text-[15px] font-semibold text-[#101828]">{s.title}</span>
                      </span>
                      <span className="mt-1 block text-sm leading-relaxed text-[#667085]">{s.desc}</span>
                    </span>
                  </button>
                );
              })}
              <ul className="space-y-2 pt-3 pl-1">
                {featureBullets.map((b) => (
                  <li key={b} className="flex items-center gap-2 text-sm text-[#475467]">
                    <span className="h-1.5 w-1.5 rounded-full bg-[#155dfc]" />
                    {b}
                  </li>
                ))}
              </ul>
            </div>

            <div className="overflow-hidden rounded-2xl border border-black/10 bg-[#0d0f14] shadow-[0_36px_80px_-32px_rgba(16,24,40,0.5)]">
              <img
                key={steps[step].image}
                src={steps[step].image}
                alt={steps[step].alt}
                loading="lazy"
                className="wc-fade-up aspect-video w-full object-cover"
              />
            </div>
          </div>
          <p className="mt-4 text-center text-xs text-[#98a2b3]">{t('landing.workflow.caption')}</p>
        </div>
      </section>

      {/* ── 模型与工具能力矩阵 ─────────────────────────────── */}
      <section id="capabilities" className="scroll-mt-16 bg-white">
        <div className="mx-auto max-w-6xl px-6 py-24">
          <div className="mx-auto max-w-2xl text-center">
            <p className="text-xs font-semibold uppercase tracking-[0.22em] text-[#155dfc]">
              {t('landing.capabilities.eyebrow')}
            </p>
            <h2 className="mt-4 text-balance text-3xl font-bold tracking-tight text-[#101828] sm:text-4xl">
              {t('landing.capabilities.title')}
            </h2>
            <p className="mt-4 text-base leading-relaxed text-[#475467]">{t('landing.capabilities.desc')}</p>
          </div>

          <div className="mt-12 grid gap-4 lg:grid-cols-3">
            {capabilityGroups.map((group) => (
              <div
                key={group.title}
                className="wc-card-hover rounded-2xl border border-[#e4e7ec] bg-[#fcfcfd] p-6"
              >
                <div className="flex items-center gap-3">
                  <span className="flex h-10 w-10 items-center justify-center rounded-xl bg-[#eff4ff] text-[#155dfc]">
                    <group.icon size={18} />
                  </span>
                  <div>
                    <h3 className="text-base font-semibold text-[#101828]">{group.title}</h3>
                    <p className="text-xs text-[#98a2b3]">{group.desc}</p>
                  </div>
                </div>
                <div className="mt-5 flex flex-wrap gap-2">
                  {group.pills.map((pill) => (
                    <span
                      key={pill.label}
                      className="inline-flex items-center gap-1.5 rounded-full border border-[#e4e7ec] bg-white px-3.5 py-1.5 text-[13px] font-medium text-[#344054] shadow-[0_1px_2px_rgba(16,24,40,0.04)]"
                    >
                      <pill.icon size={13} className="text-[#155dfc]" />
                      {pill.label}
                    </span>
                  ))}
                </div>
              </div>
            ))}
          </div>
        </div>
      </section>

      {/* ── 演示 CTA ───────────────────────────────────────── */}
      <section id="demo" className="scroll-mt-16 bg-white pb-24">
        <div className="mx-auto max-w-6xl px-6">
          <div className="wc-cta-glow relative overflow-hidden rounded-[28px] px-8 py-12 text-white sm:px-14 sm:py-16">
            <div className="relative z-10 grid items-center gap-8 lg:grid-cols-[1.2fr_0.8fr]">
              <div>
                <p className="text-xs font-semibold uppercase tracking-[0.22em] text-[#8fb8ff]">
                  {t('landing.demo.eyebrow')}
                </p>
                <h2 className="mt-3 text-balance text-2xl font-bold tracking-tight sm:text-4xl">{t('landing.demo.title')}</h2>
                <p className="mt-4 max-w-xl text-sm leading-relaxed text-white/70 sm:text-base">
                  {t('landing.demo.desc')}
                </p>
                <p className="mt-3 text-xs text-white/45">{t('landing.demo.note')}</p>
              </div>
              <div className="flex flex-col gap-3 sm:flex-row lg:flex-col lg:items-stretch">
                <Button
                  variant="primary"
                  onClick={goStart}
                  leadingIcon={Sparkles}
                  data-testid="landing-demo-cta"
                  className="h-12 rounded-full px-7 text-[15px] font-semibold shadow-[0_14px_40px_-10px_rgba(21,93,252,0.8)]"
                >
                  {t('landing.demo.primary')}
                </Button>
                <a
                  href={GITHUB_URL}
                  target="_blank"
                  rel="noreferrer noopener"
                  className="inline-flex h-12 items-center justify-center gap-2 rounded-full border border-white/20 bg-white/8 px-7 text-[15px] font-semibold text-white transition-colors hover:bg-white/16"
                >
                  {t('landing.demo.secondary')}
                  <ArrowRight size={16} />
                </a>
              </div>
            </div>
          </div>
        </div>
      </section>

      {/* ── 页脚 ───────────────────────────────────────────── */}
      <footer className="border-t border-[#eef0f4] bg-white">
        <div className="mx-auto max-w-6xl px-6 py-14">
          <div className="grid gap-10 md:grid-cols-[1.4fr_1fr_1fr_1fr]">
            <div>
              <LandingWordmark markSize={30} />
              <p className="mt-4 max-w-xs text-sm font-medium leading-relaxed text-[#344054]">
                {t('landing.footer.slogan')}
              </p>
              <p className="mt-2 max-w-xs text-xs leading-relaxed text-[#98a2b3]">
                {t('landing.footer.desc')}
              </p>
            </div>
            <div>
              <h4 className="text-xs font-semibold uppercase tracking-wider text-[#98a2b3]">
                {t('landing.footer.colProduct')}
              </h4>
              <ul className="mt-4 space-y-2.5 text-sm text-[#475467]">
                <li><a href="#features" className="hover:text-[#155dfc]">{t('landing.nav.features')}</a></li>
                <li><a href="#workflow" className="hover:text-[#155dfc]">{t('landing.nav.workflow')}</a></li>
                <li><a href="#capabilities" className="hover:text-[#155dfc]">{t('landing.nav.capabilities')}</a></li>
                <li><a href="/login" className="hover:text-[#155dfc]">{t('landing.nav.login')}</a></li>
              </ul>
            </div>
            <div>
              <h4 className="text-xs font-semibold uppercase tracking-wider text-[#98a2b3]">
                {t('landing.footer.colResources')}
              </h4>
              <ul className="mt-4 space-y-2.5 text-sm text-[#475467]">
                <li>
                  <a href={GITHUB_URL} target="_blank" rel="noreferrer noopener" className="hover:text-[#155dfc]">
                    {t('landing.footer.linkGithub')}
                  </a>
                </li>
                <li>
                  <a href={`${GITHUB_URL}/blob/main/README.md`} target="_blank" rel="noreferrer noopener" className="hover:text-[#155dfc]">
                    {t('landing.footer.linkReadme')}
                  </a>
                </li>
                <li>
                  <a href={`${GITHUB_URL}/issues`} target="_blank" rel="noreferrer noopener" className="hover:text-[#155dfc]">
                    {t('landing.footer.linkIssues')}
                  </a>
                </li>
                <li>
                  <a href={`${GITHUB_URL}/blob/main/LICENSE`} target="_blank" rel="noreferrer noopener" className="hover:text-[#155dfc]">
                    {t('landing.footer.linkLicense')}
                  </a>
                </li>
                <li><a href="/privacy" className="hover:text-[#155dfc]">{t('landing.footer.linkPrivacy')}</a></li>
                <li><a href="/terms" className="hover:text-[#155dfc]">{t('landing.footer.linkTerms')}</a></li>
              </ul>
            </div>
            <div>
              <h4 className="text-xs font-semibold uppercase tracking-wider text-[#98a2b3]">
                {t('landing.footer.colAccount')}
              </h4>
              <ul className="mt-4 space-y-2.5 text-sm text-[#475467]">
                <li><a href="/login" className="hover:text-[#155dfc]">{t('landing.footer.linkLogin')}</a></li>
                <li><a href="/app" className="hover:text-[#155dfc]">{t('landing.footer.linkWorkspace')}</a></li>
                <li><a href="/download" className="hover:text-[#155dfc]">{t('landing.footer.linkDesktop')}</a></li>
                <li className="text-[#98a2b3]">{t('landing.footer.linkEmail')}</li>
              </ul>
            </div>
          </div>

          <div className="mt-12 flex flex-col items-center justify-between gap-3 border-t border-[#eef0f4] pt-6 text-xs text-[#98a2b3] sm:flex-row">
            <span>© 2026 WeaveClip · {t('landing.footer.builtWith')}</span>
            <span className="inline-flex items-center gap-1.5">
              <Sparkles size={12} className="text-[#155dfc]" />
              {t('landing.footer.trademark')}
            </span>
          </div>
        </div>
      </footer>
    </div>
  );
}

export default LandingPage;