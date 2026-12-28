import { useState } from 'react';
import { useNavigate, Link } from 'react-router-dom';
import { ArrowLeft, Loader2 } from 'lucide-react';
import { BrandLogo } from '@/components/BrandLogo';
import { Input } from '@/components/ui/input';
import { Button } from '@/components/ui/button';
import { useAppTranslation } from '@/hooks/useAppTranslation';
import { authService } from '@/services/authService';
import { isRealApiMode } from '@/lib/utils';
import { cn } from '@/lib/utils';

export function LoginPage() {
  const { t } = useAppTranslation();
  const navigate = useNavigate();
  const real = isRealApiMode();
  const [mode, setMode] = useState<'login' | 'register'>('login');
  const [email, setEmail] = useState(real ? '' : 'demo@weaveclip.dev');
  const [password, setPassword] = useState(real ? '' : 'demo1234');
  const [name, setName] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      if (mode === 'register') {
        await authService.register(email.trim(), password, name.trim() || undefined);
      }
      // 后端 /auth/register 仅返回 user，紧接着走 login 换 JWT
      const res = await authService.login(email.trim(), password);
      localStorage.setItem('weaveclip-token', res.token);
      navigate(real ? '/' : '/editor/demo-tokyo');
    } catch (err) {
      setError(err instanceof Error ? err.message : t('login.failed'));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="flex min-h-screen flex-col items-center justify-center bg-weave-bg px-4">
      <Link to="/" className="mb-6 flex items-center gap-1.5 text-xs text-weave-txt3 hover:text-weave-txt">
        <ArrowLeft size={13} /> {t('common.back')}
      </Link>
      <form onSubmit={submit} className="w-full max-w-sm space-y-4 rounded-2xl border border-weave-line bg-weave-panel p-7 shadow-2xl" data-testid="auth-form">
        <BrandLogo />
        <div>
          <h1 className="text-lg font-bold text-weave-txt">{mode === 'login' ? t('login.title') : t('login.registerTitle')}</h1>
          <p className="mt-1 text-xs text-weave-txt3">{mode === 'login' ? t('login.sub') : t('login.registerSub')}</p>
        </div>

        <div className="grid grid-cols-2 gap-1 rounded-lg bg-[#141519] p-1" role="tablist" aria-label="auth mode">
          <button
            type="button"
            role="tab"
            aria-selected={mode === 'login'}
            data-testid="tab-login"
            onClick={() => { setMode('login'); setError(null); }}
            className={cn('rounded-md py-1.5 text-xs cursor-pointer', mode === 'login' ? 'bg-weave-elev text-weave-teal font-semibold' : 'text-weave-txt3 hover:text-weave-txt')}
          >
            {t('login.tabLogin')}
          </button>
          <button
            type="button"
            role="tab"
            aria-selected={mode === 'register'}
            data-testid="tab-register"
            onClick={() => { setMode('register'); setError(null); }}
            className={cn('rounded-md py-1.5 text-xs cursor-pointer', mode === 'register' ? 'bg-weave-elev text-weave-teal font-semibold' : 'text-weave-txt3 hover:text-weave-txt')}
          >
            {t('login.tabRegister')}
          </button>
        </div>

        <div className="space-y-1.5">
          <label className="text-xs text-weave-txt2">{t('login.email')}</label>
          <Input value={email} onChange={(e) => setEmail(e.target.value)} required type="email" />
        </div>
        <div className="space-y-1.5">
          <label className="text-xs text-weave-txt2">{t('login.password')}</label>
          <Input value={password} onChange={(e) => setPassword(e.target.value)} required type="password" minLength={mode === 'register' ? 6 : undefined} />
        </div>
        {mode === 'register' && (
          <div className="space-y-1.5">
            <label className="text-xs text-weave-txt2">{t('login.nameLabel')}</label>
            <Input value={name} onChange={(e) => setName(e.target.value)} placeholder={t('login.namePlaceholder')} data-testid="register-name" />
          </div>
        )}
        {error && (
          <div className="rounded-lg border border-red-500/40 bg-red-500/10 px-3 py-2 text-xs text-red-300" data-testid="login-error">
            {error}
          </div>
        )}
        <Button type="submit" variant="default" size="lg" className="w-full" disabled={busy} data-testid="auth-submit">
          {busy && <Loader2 size={15} className="animate-spin" />}
          {mode === 'login' ? t('login.submit') : t('login.registerSubmit')}
        </Button>
        <p className="text-center text-[11px] leading-relaxed text-weave-txt3">{mode === 'login' ? t('login.tip') : t('login.registerTip')}</p>
      </form>
    </div>
  );
}
export default LoginPage;
