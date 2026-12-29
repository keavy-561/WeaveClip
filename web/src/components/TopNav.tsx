import { useState } from 'react';
import { Link, useLocation, useNavigate } from 'react-router-dom';
import { Globe, Sparkles, LayoutGrid, Clapperboard, Wand2, LogOut, Settings } from 'lucide-react';
import { useI18n } from '@/contexts/I18nContext';
import { useAppTranslation } from '@/hooks/useAppTranslation';
import { BrandLogo } from '@/components/BrandLogo';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { cn, isRealApiMode, isWebDemoMode } from '@/lib/utils';
import { authService } from '@/services/authService';
import { AISettingsDialog } from '@/components/AISettingsDialog';
import { getStoredAuthUser, TOKEN_KEY } from '@/services/authWorker';

export function TopNav() {
  const { t } = useAppTranslation();
  const { language, changeLanguage } = useI18n();
  const location = useLocation();
  const navigate = useNavigate();
  const demoMode = isWebDemoMode();
  const [user] = useState(() => getStoredAuthUser());
  const [aiSettingsOpen, setAiSettingsOpen] = useState(false);
  const showAiSettings = isRealApiMode();
  const displayName = user?.name || user?.email?.split('@')[0] || t('common.demoUser');

  const handleLogout = async () => {
    try {
      await authService.logout();
    } catch {
      try { localStorage.removeItem(TOKEN_KEY); } catch { /* ignore */ }
    }
    navigate('/login', { replace: true });
  };

  const items = [
    { to: '/app', label: t('nav.home'), icon: LayoutGrid, match: (p: string) => p === '/app' || p === '/projects' || p.startsWith('/projects/') },
    { to: '/create', label: t('nav.create'), icon: Wand2, match: (p: string) => p.startsWith('/create') },
    { to: '/editor/demo-tokyo', label: t('nav.editor'), icon: Clapperboard, match: (p: string) => p.startsWith('/editor') },
  ];

  return (
    <header className="sticky top-0 z-40 flex h-16 items-center justify-between border-b border-weave-line bg-weave-bg/90 px-6 backdrop-blur-md">
      <div className="flex items-center gap-10">
        <Link to="/app" className="transition-opacity hover:opacity-85">
          <BrandLogo subtitle={t('common.brandTag')} />
        </Link>
        <nav className="flex items-center gap-1">
          {items.map((it) => {
            const active = it.match(location.pathname);
            const Icon = it.icon;
            return (
              <Link
                key={it.to}
                to={it.to}
                className={cn(
                  'flex items-center gap-2 rounded-lg px-3.5 py-2 text-[13px] font-medium transition-colors',
                  active ? 'bg-weave-elev text-weave-teal' : 'text-weave-txt2 hover:bg-weave-panel hover:text-weave-txt'
                )}
              >
                <Icon size={15} />
                {it.label}
              </Link>
            );
          })}
        </nav>
      </div>

      <div className="flex items-center gap-3">
        <Badge variant={demoMode ? 'ai' : 'teal'} className="hidden sm:inline-flex">
          <Sparkles size={11} />
          {demoMode ? t('common.webDemoBadge') : t('common.mockBadge')}
        </Badge>
        <button
          type="button"
          onClick={() => changeLanguage(language.startsWith('zh') ? 'en' : 'zh')}
          className="flex h-8 items-center gap-1.5 rounded-md border border-weave-line bg-weave-panel px-2.5 text-xs text-weave-txt2 hover:border-weave-line2 hover:text-weave-txt cursor-pointer"
        >
          <Globe size={13} />
          {t('common.switchLang')}
        </button>
        <Button variant="ai" size="sm" className="h-8 px-3.5" onClick={() => navigate('/create')}>
          {t('home.startCreate')}
        </Button>
        {showAiSettings && (
          <button
            type="button"
            onClick={() => setAiSettingsOpen(true)}
            title={t('aiSettings.title')}
            aria-label={t('aiSettings.title')}
            data-testid="nav-ai-settings"
            className="flex h-8 w-8 items-center justify-center rounded-md border border-weave-line bg-weave-panel text-weave-txt2 transition-colors hover:border-weave-line2 hover:text-weave-txt cursor-pointer"
          >
            <Settings size={14} />
          </button>
        )}
        <span className="hidden items-center gap-2 rounded-md border border-weave-line bg-weave-panel px-2.5 py-1 text-xs text-weave-txt2 md:inline-flex" data-testid="nav-user">
          <span className="flex h-5 w-5 items-center justify-center rounded-full bg-weave-ai/20 text-[10px] font-semibold text-weave-ai">
            {displayName.slice(0, 1).toUpperCase()}
          </span>
          <span className="max-w-[96px] truncate">{displayName}</span>
        </span>
        <button
          type="button"
          onClick={() => void handleLogout()}
          title={t('common.logout')}
          aria-label={t('common.logout')}
          data-testid="nav-logout"
          className="flex h-8 w-8 items-center justify-center rounded-md border border-weave-line bg-weave-panel text-weave-txt2 transition-colors hover:border-weave-line2 hover:text-weave-txt cursor-pointer"
        >
          <LogOut size={14} />
        </button>
      </div>
      {showAiSettings && <AISettingsDialog open={aiSettingsOpen} onOpenChange={setAiSettingsOpen} />}
    </header>
  );
}
