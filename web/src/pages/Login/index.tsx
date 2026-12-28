import { useState } from 'react';
import { useNavigate, Link } from 'react-router-dom';
import { ArrowLeft } from 'lucide-react';
import { BrandLogo } from '@/components/BrandLogo';
import { Input } from '@/components/ui/input';
import { Button } from '@/components/ui/button';
import { useAppTranslation } from '@/hooks/useAppTranslation';

export function LoginPage() {
  const { t } = useAppTranslation();
  const navigate = useNavigate();
  const [email, setEmail] = useState('demo@weaveclip.dev');
  const [password, setPassword] = useState('demo1234');

  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    localStorage.setItem('weaveclip-token', 'demo-session-token');
    navigate('/editor/demo-tokyo');
  };

  return (
    <div className="flex min-h-screen flex-col items-center justify-center bg-weave-bg px-4">
      <Link to="/" className="mb-6 flex items-center gap-1.5 text-xs text-weave-txt3 hover:text-weave-txt">
        <ArrowLeft size={13} /> {t('common.back')}
      </Link>
      <form onSubmit={submit} className="w-full max-w-sm space-y-4 rounded-2xl border border-weave-line bg-weave-panel p-7 shadow-2xl">
        <BrandLogo />
        <div>
          <h1 className="text-lg font-bold text-weave-txt">{t('login.title')}</h1>
          <p className="mt-1 text-xs text-weave-txt3">{t('login.sub')}</p>
        </div>
        <div className="space-y-1.5">
          <label className="text-xs text-weave-txt2">{t('login.email')}</label>
          <Input value={email} onChange={(e) => setEmail(e.target.value)} required type="email" />
        </div>
        <div className="space-y-1.5">
          <label className="text-xs text-weave-txt2">{t('login.password')}</label>
          <Input value={password} onChange={(e) => setPassword(e.target.value)} required type="password" />
        </div>
        <Button type="submit" variant="default" size="lg" className="w-full">{t('login.submit')}</Button>
        <p className="text-center text-[11px] leading-relaxed text-weave-txt3">{t('login.tip')}</p>
      </form>
    </div>
  );
}
export default LoginPage;
