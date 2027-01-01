import { useEffect, useMemo, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { ArrowRight, Play, Plus, Search, Sparkles, Wand2, Clock, Film, Zap } from 'lucide-react';
import { useAppTranslation } from '@/hooks/useAppTranslation';
import { TopNav } from '@/components/TopNav';
import { MOCK_DRAFTS, type DraftCardItem } from '@/data/mockProject';
import { projectService } from '@/services/projectService';
import { FALLBACK_TEMPLATES, formatUsesCount, templateService, type TemplateItem } from '@/services/templateService';
import type { Project } from '@/types/project';
import { isRealApiMode, isWebDemoMode } from '@/lib/utils';
import { Button } from '@/components/ui/button';
import { Badge } from '@/components/ui/badge';
import { Input } from '@/components/ui/input';
import { cn } from '@/lib/utils';

export function HomePage() {
  const { t, language } = useAppTranslation();
  const navigate = useNavigate();
  const [prompt, setPrompt] = useState('');
  const [query, setQuery] = useState('');
  const [filter, setFilter] = useState<'all' | 'recent' | 'ai'>('all');
  const realMode = isRealApiMode();
  const demoMode = isWebDemoMode();
  const [realProjects, setRealProjects] = useState<Project[]>([]);
  const [loadingDrafts, setLoadingDrafts] = useState(realMode);
  const [draftsError, setDraftsError] = useState<string | null>(null);
  const [reloadTick, setReloadTick] = useState(0);
  const [templates, setTemplates] = useState<TemplateItem[]>(FALLBACK_TEMPLATES);

  // 云端模板：真实 API 模式拉取 /api/templates；离线或失败时保留本地兜底目录
  useEffect(() => {
    if (!realMode) {
      setTemplates(FALLBACK_TEMPLATES);
      return;
    }
    let cancelled = false;
    templateService
      .list()
      .then((list) => {
        if (!cancelled && list.length > 0) setTemplates(list);
      })
      .catch(() => {
        /* 模板拉取失败不阻塞首页，保留兜底目录 */
      });
    return () => {
      cancelled = true;
    };
  }, [realMode]);

  useEffect(() => {
    if (!realMode) return;
    let cancelled = false;
    setLoadingDrafts(true);
    setDraftsError(null);
    projectService
      .list()
      .then((list) => {
        if (cancelled) return;
        setRealProjects(list.map((p) => ({ ...p, id: String(p.id) })));
        setLoadingDrafts(false);
      })
      .catch((err: unknown) => {
        if (cancelled) return;
        setDraftsError(err instanceof Error ? err.message : t('home.draftsLoadFailed'));
        setLoadingDrafts(false);
      });
    return () => {
      cancelled = true;
    };
  }, [realMode, reloadTick, t]);

  const isZh = language.toLowerCase().startsWith('zh');
  const formatRelative = (iso?: string): string => {
    if (!iso) return '';
    const ts = Date.parse(iso);
    if (Number.isNaN(ts)) return '';
    const diffMin = Math.max(0, Math.floor((Date.now() - ts) / 60000));
    if (diffMin < 1) return isZh ? '刚刚' : 'Just now';
    if (diffMin < 60) return isZh ? `${diffMin} 分钟前` : `${diffMin}m ago`;
    const hours = Math.floor(diffMin / 60);
    if (hours < 24) return isZh ? `${hours} 小时前` : `${hours}h ago`;
    const days = Math.floor(hours / 24);
    if (days < 7) return isZh ? `${days} 天前` : `${days}d ago`;
    return new Date(ts).toLocaleDateString(isZh ? 'zh-CN' : 'en-US');
  };
  const formatDuration = (sec?: number | null): string => {
    const total = Math.max(0, Math.round(sec || 0));
    const m = String(Math.floor(total / 60)).padStart(2, '0');
    const s = String(total % 60).padStart(2, '0');
    return `${m}:${s}`;
  };

  const realCards: Array<DraftCardItem & { updatedTs: number }> = useMemo(
    () =>
      realProjects.map((p, idx) => {
        const ratio = p.aspectRatio || '16:9';
        const ts = Date.parse(p.updatedAt || '') || 0;
        return {
          id: String(p.id),
          projectId: String(p.id),
          title: p.name || `Project #${p.id}`,
          updatedLabel: formatRelative(p.updatedAt),
          resolution: ratio === '16:9' ? '1080P' : ratio,
          duration: formatDuration(p.duration),
          ratio,
          thumb: p.thumbnailUrl || ['/samples/tokyo-street.jpg', '/samples/cafe.jpg', '/samples/night-alley.jpg'][idx % 3],
          // 后端默认 style 为 cinematic，非 AI 生成标识；尚无来源字段前不伪造 AI 徽标
          aiAssisted: false,
          updatedTs: ts,
        };
      }),
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [realProjects, isZh]
  );

  const latestRealId = useMemo(() => {
    if (!realCards.length) return null;
    return [...realCards].sort((a, b) => b.updatedTs - a.updatedTs)[0].projectId;
  }, [realCards]);

  const goCreate = (text?: string) => {
    const q = text || prompt;
    navigate(q ? `/create?prompt=${encodeURIComponent(q)}` : '/create');
  };

  const sourceDrafts: Array<DraftCardItem & { updatedTs?: number }> = realMode ? realCards : MOCK_DRAFTS;
  const drafts = sourceDrafts
    .filter((d) => {
      const okQ = !query || d.title.toLowerCase().includes(query.toLowerCase());
      const okF = filter === 'all' || (filter === 'ai' ? Boolean(d.aiAssisted) : true);
      return okQ && okF;
    })
    .sort((a, b) => (realMode ? (filter === 'recent' || filter === 'all' ? (b.updatedTs || 0) - (a.updatedTs || 0) : 0) : 0));

  return (
    <div className="min-h-screen bg-weave-bg text-weave-txt" data-testid="home-page">
      <TopNav />

      {demoMode && (
        <div
          className="border-b border-weave-ai/25 bg-weave-ai/10 px-6 py-2.5 text-xs leading-relaxed text-[#C7BFFF]"
          data-testid="web-demo-banner"
        >
          <div className="mx-auto flex max-w-6xl items-start gap-2">
            <Sparkles size={13} className="mt-0.5 shrink-0" />
            <span>{t('home.webDemoBanner')}</span>
          </div>
        </div>
      )}

      {/* Hero */}
      <section className="relative overflow-hidden border-b border-weave-line px-6 pb-10 pt-11">
        <div className="pointer-events-none absolute -right-20 -top-32 h-[460px] w-[640px] rounded-full bg-weave-ai/15 blur-[110px]" />
        <div className="pointer-events-none absolute -left-24 bottom-0 h-[300px] w-[420px] rounded-full bg-weave-teal/10 blur-[100px]" />

        <div className="mx-auto grid max-w-6xl grid-cols-1 items-center gap-10 lg:grid-cols-[1.15fr_0.85fr]">
          <div>
            <Badge variant="ai" className="px-2.5 py-1 text-xs">
              <Sparkles size={12} />
              {t('home.badge')}
            </Badge>
            <h1 className="mt-4 text-4xl font-extrabold leading-[1.18] tracking-tight md:text-[44px]">
              {t('home.heroTitle1')}
              <span className="bg-gradient-to-r from-weave-ai via-[#B5A9FF] to-weave-teal bg-clip-text text-transparent">{t('home.heroTitle2')}</span>
            </h1>
            <p className="mt-3.5 max-w-xl text-sm leading-relaxed text-weave-txt2">{t('home.heroSub')}</p>

            <div className="mt-6 flex items-center gap-3 rounded-2xl border border-weave-line2 bg-weave-panel p-2.5 shadow-[0_12px_40px_rgba(0,0,0,0.35)] focus-within:border-weave-ai/60">
              <Wand2 size={18} className="ml-2 shrink-0 text-weave-ai" />
              <input
                value={prompt}
                onChange={(e) => setPrompt(e.target.value)}
                onKeyDown={(e) => e.key === 'Enter' && goCreate()}
                placeholder={t('home.heroPlaceholder')}
                className="h-10 min-w-0 flex-1 bg-transparent text-[13px] text-weave-txt placeholder:text-weave-txt3 focus:outline-none"
                data-testid="hero-prompt-input"
              />
              <Button variant="ai" className="h-10 shrink-0 px-4" onClick={() => goCreate()}>
                {t('home.startCreate')}
                <ArrowRight size={15} />
              </Button>
            </div>

            <div className="mt-3.5 flex flex-wrap items-center gap-2 text-xs text-weave-txt3">
              <span>{t('home.tryLabel')}</span>
              {[
                t('home.chip1'), t('home.chip2'), t('home.chip3'), t('home.chip4'),
              ].map((chip, i) => (
                <button
                  key={chip}
                  type="button"
                  onClick={() => {
                    setPrompt(chip);
                    goCreate(chip);
                  }}
                  data-chip={i}
                  className="rounded-full border border-weave-line bg-weave-panel px-2.5 py-1 text-[11.5px] text-weave-txt2 hover:border-weave-ai/40 hover:text-weave-txt cursor-pointer"
                >
                  {chip}
                </button>
              ))}
            </div>

            <div className="mt-7 flex items-center gap-4">
              <Button
                variant="default"
                size="lg"
                onClick={() => (realMode ? (latestRealId ? navigate(`/editor/${latestRealId}`) : goCreate()) : navigate('/editor/demo-tokyo'))}
                data-testid="hero-open-editor"
              >
                <Play size={15} fill="currentColor" />
                {t('home.openEditor')}
              </Button>
              <div className="flex items-center gap-5 pl-2 text-xs text-weave-txt3">
                <div className="flex items-center gap-1.5"><Film size={14} className="text-weave-teal" /><strong className="text-base font-bold text-weave-txt" data-testid="home-draft-count">{realMode ? realProjects.length : 8}</strong>{t('home.statDrafts')}</div>
                <div className="flex items-center gap-1.5"><Zap size={14} className="text-weave-ai" /><strong className="text-base font-bold text-weave-txt">10+</strong>{t('home.statAssets')}</div>
                <div className="hidden items-center gap-1.5 sm:flex"><Clock size={14} className="text-weave-teal" /><strong className="text-base font-bold text-weave-txt">-72%</strong>{t('home.statSaved')}</div>
              </div>
            </div>
          </div>

          {/* Hero visual: floating proposal + preview card */}
          <div className="relative hidden lg:block">
            <div className="rounded-2xl border border-weave-line2 bg-weave-panel p-3 shadow-2xl">
              <div className="relative overflow-hidden rounded-xl">
                <img src="/samples/tokyo-night.jpg" alt="featured preview" className="aspect-video w-full object-cover" />
                <div className="absolute inset-x-0 bottom-0 flex items-end justify-between bg-gradient-to-t from-black/85 to-transparent p-3">
                  <span className="text-sm font-bold text-white drop-shadow">东京的雨夜</span>
                  <span className="rounded bg-black/65 px-1.5 py-0.5 font-mono text-[10px] text-weave-teal">00:08:18</span>
                </div>
              </div>
              <div className="mt-3 rounded-xl border border-weave-ai/35 bg-[#1D1B2B] p-3">
                <div className="flex items-center justify-between text-[11px] text-[#C7BFFF]">
                  <span className="flex items-center gap-1.5 font-semibold"><Sparkles size={12} />{t('editor.proposal.badge')}</span>
                  <span className="font-mono text-weave-teal">-4.8s</span>
                </div>
                <div className="mt-2 space-y-1 text-[11.5px] text-weave-txt2">
                  <div>• 去掉 3 处气口与停顿 <span className="float-right font-mono text-weave-teal">-2.4s</span></div>
                  <div>• 前 3 段变速至 1.15x <span className="float-right font-mono text-weave-teal">-1.6s</span></div>
                  <div>• 片头新增主标题字幕 <span className="float-right text-weave-txt3">淡入</span></div>
                </div>
                <div className="mt-3 flex gap-2">
                  <button type="button" onClick={() => navigate('/editor/demo-tokyo')} className="flex-1 rounded-md bg-weave-ai py-1.5 text-[11px] font-semibold text-white hover:brightness-110 cursor-pointer">{t('editor.proposal.apply')}</button>
                </div>
              </div>
            </div>
          </div>
        </div>
      </section>

      {/* Drafts */}
      <main className="mx-auto max-w-6xl px-6 py-8">
        {/* Continue banner */}
        <button
          type="button"
          onClick={() => (realMode ? (latestRealId ? navigate(`/editor/${latestRealId}`) : goCreate()) : navigate('/editor/demo-tokyo'))}
          data-testid="continue-banner"
          className="group mb-7 flex w-full items-center justify-between rounded-2xl border border-weave-teal/30 bg-gradient-to-r from-[#142927] via-weave-panel to-[#1E1B31] p-3.5 text-left transition-colors hover:border-weave-teal/60 cursor-pointer"
        >
          <div className="flex items-center gap-4">
            <img src="/samples/tokyo-street.jpg" alt="continue" className="h-14 w-24 rounded-lg object-cover" />
            <div>
              <div className="text-[13.5px] font-semibold text-weave-txt">{t('home.continueTitle')}</div>
              <div className="mt-0.5 text-xs text-weave-txt2">{t('home.continueDesc')}</div>
            </div>
          </div>
          <span className="mr-2 flex items-center gap-1.5 text-xs font-medium text-weave-teal">
            {t('home.openDraft')} <ArrowRight size={14} className="transition-transform group-hover:translate-x-1" />
          </span>
        </button>

        <div className="flex flex-wrap items-end justify-between gap-4">
          <div>
            <h2 className="text-xl font-bold text-weave-txt">{t('home.draftsTitle')}</h2>
            <p className="mt-1 text-xs text-weave-txt3">{t('home.draftsSub')}</p>
          </div>
          <div className="flex items-center gap-2.5">
            <div className="relative">
              <Search size={13} className="absolute left-2.5 top-2.5 text-weave-txt3" />
              <Input value={query} onChange={(e) => setQuery(e.target.value)} placeholder={t('home.searchDraft')} className="w-48 pl-7" />
            </div>
            <div className="flex rounded-lg border border-weave-line bg-weave-panel p-0.5">
              {([
                ['all', t('home.filterAll')],
                ['recent', t('home.filterRecent')],
                ['ai', t('home.filterAi')],
              ] as const).map(([k, label]) => (
                <button
                  key={k}
                  type="button"
                  onClick={() => setFilter(k)}
                  className={cn('rounded-md px-2.5 py-1 text-xs cursor-pointer', filter === k ? 'bg-weave-elev text-weave-txt' : 'text-weave-txt3 hover:text-weave-txt')}
                >
                  {label}
                </button>
              ))}
            </div>
            <Button variant="secondary" onClick={() => goCreate()}>
              <Plus size={14} />{t('home.newDraft')}
            </Button>
          </div>
        </div>

        {realMode && draftsError && (
          <div className="mt-4 flex items-center justify-between rounded-xl border border-red-500/40 bg-red-500/10 px-4 py-3 text-xs text-red-200" data-testid="drafts-error">
            <span>{t('home.draftsLoadFailed')}{draftsError ? `：${draftsError}` : ''}</span>
            <button type="button" onClick={() => setReloadTick((n) => n + 1)} className="rounded bg-white/10 px-2.5 py-1 font-medium hover:bg-white/20 cursor-pointer">{t('home.retry')}</button>
          </div>
        )}
        {realMode && loadingDrafts ? (
          <div className="mt-5 rounded-xl border border-dashed border-weave-line py-12 text-center text-xs text-weave-txt3" data-testid="drafts-loading">Loading…</div>
        ) : (
        <div className="mt-5 grid grid-cols-2 gap-4 md:grid-cols-4">
          {drafts.map((d) => (
            <button
              key={d.id}
              type="button"
              onClick={() => navigate(`/editor/${d.projectId}`)}
              className="group overflow-hidden rounded-xl border border-weave-line bg-weave-panel text-left transition-all hover:-translate-y-0.5 hover:border-weave-teal/45 hover:shadow-xl cursor-pointer"
              data-testid={`draft-${d.id}`}
            >
              <div className="relative aspect-video overflow-hidden bg-black">
                <img src={d.thumb} alt={d.title} className="h-full w-full object-cover transition-transform duration-300 group-hover:scale-105" />
                {d.aiAssisted && (
                  <span className="absolute left-2 top-2 flex items-center gap-1 rounded bg-weave-ai/90 px-1.5 py-0.5 text-[10px] font-semibold text-white">
                    <Sparkles size={9} />AI
                  </span>
                )}
                <span className="absolute bottom-2 left-2 rounded bg-black/70 px-1.5 py-0.5 font-mono text-[10px] text-white/90">{d.resolution} · {d.ratio}</span>
                <span className="absolute bottom-2 right-2 rounded bg-black/75 px-1.5 py-0.5 font-mono text-[10px] text-white">{d.duration}</span>
              </div>
              <div className="p-3">
                <div className="truncate text-[13px] font-medium text-weave-txt group-hover:text-weave-teal">{d.title}</div>
                <div className="mt-1 text-[11px] text-weave-txt3">{d.updatedLabel}</div>
              </div>
            </button>
          ))}
          {drafts.length === 0 && !draftsError && (
            <div className="col-span-full rounded-xl border border-dashed border-weave-line py-12 text-center text-xs text-weave-txt3" data-testid="drafts-empty">
              {realMode && realProjects.length === 0 && !query ? t('home.emptyDrafts') : t('home.emptySearch')}
              {realMode && realProjects.length === 0 && !query && (
                <div className="mt-3">
                  <Button size="sm" variant="default" onClick={() => goCreate()}><Plus size={13} />{t('home.newDraft')}</Button>
                </div>
              )}
            </div>
          )}
        </div>
        )}

        {/* Templates */}
        <div className="mt-10">
          <div className="flex items-end justify-between">
            <div>
              <h2 className="text-lg font-bold text-weave-txt">{t('home.templatesTitle')}</h2>
              <p className="mt-1 text-xs text-weave-txt3">{t('home.templatesSub')}</p>
            </div>
          </div>
          <div className="mt-4 grid grid-cols-1 gap-4 md:grid-cols-3">
            {templates.map((tp) => (
              <button
                key={tp.id}
                type="button"
                onClick={() => goCreate(tp.prompt || tp.title)}
                className="group flex items-center gap-3 rounded-xl border border-weave-line bg-weave-panel p-2.5 text-left hover:border-weave-ai/50 cursor-pointer"
                data-testid="template-card"
              >
                <img src={tp.coverUrl} alt={tp.title} className="h-16 w-24 rounded-lg object-cover" />
                <div className="min-w-0">
                  <div className="truncate text-[13px] font-semibold text-weave-txt group-hover:text-[#C7BFFF]">{tp.title}</div>
                  <div className="mt-1 text-[11px] text-weave-txt3">{formatUsesCount(tp.usesCount)} {t('home.usersUnit')}</div>
                </div>
              </button>
            ))}
          </div>
        </div>
      </main>

      <footer className="border-t border-weave-line py-5 text-center text-xs text-weave-txt3">
        Weave — AI Native Video Editing Workspace · React 18 + assistant-ui + Tailwind CSS v4
      </footer>
    </div>
  );
}
export default HomePage;
