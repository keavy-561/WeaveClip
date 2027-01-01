import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { Link, useNavigate, useSearchParams } from 'react-router-dom';
import { RiArrowLeftLine, RiCheckLine, RiGlobalLine, RiMailLine, RiSparkling2Line, RiWechatLine } from '@remixicon/react';
import { Button } from '@/components/base/buttons/button';
import { SocialButton } from '@/components/base/social-button/social-button';
import { LandingWordmark } from '@/components/LandingMark';
import { TurnstileWidget } from '@/components/auth/TurnstileWidget';
import { useI18n } from '@/contexts/I18nContext';
import { useLightPageTheme } from '@/hooks/useLightPageTheme';
import { loadAppleSignInScript, loadGoogleIdentityScript } from '@/lib/externalScripts';
import { cn, isRemoteAuthEnabled } from '@/lib/utils';
import { authService } from '@/services/authService';
import { fetchAuthConfig, TOKEN_KEY, type AuthPublicConfig } from '@/services/authWorker';

type BusyKind = 'google' | 'demo' | 'apple' | 'wechat' | null;

const WECHAT_STATE_KEY = 'weave:wechat_oauth_state';

function randomState(): string {
  try {
    const bytes = new Uint8Array(12);
    crypto.getRandomValues(bytes);
    return Array.from(bytes, (b) => b.toString(16).padStart(2, '0')).join('');
  } catch {
    return `${Date.now().toString(16)}${Math.random().toString(16).slice(2, 10)}`;
  }
}

function sanitizeRedirect(raw: string | null): string {
  if (!raw || !raw.startsWith('/') || raw.startsWith('//')) return '/app';
  return raw;
}

export function LoginPage() {
  const { t, language, changeLanguage } = useI18n();
  const navigate = useNavigate();
  const [searchParams] = useSearchParams();
  const redirect = useMemo(() => sanitizeRedirect(searchParams.get('redirect')), [searchParams]);

  useLightPageTheme(t('login.pageTitle'));

  const isZh = language.startsWith('zh');
  const remote = isRemoteAuthEnabled();

  const [config, setConfig] = useState<AuthPublicConfig | null>(null);
  const [configLoaded, setConfigLoaded] = useState(!remote);
  const [configError, setConfigError] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState<BusyKind>(null);
  const [turnstileResetKey, setTurnstileResetKey] = useState(0);
  const [googleReady, setGoogleReady] = useState(false);
  const [googleFailed, setGoogleFailed] = useState(false);
  const [googleSlotVisible, setGoogleSlotVisible] = useState(false);
  const [turnstileToken, setTurnstileToken] = useState('');
  const [appleReady, setAppleReady] = useState(false);
  const [appleFailed, setAppleFailed] = useState(false);

  const turnstileRef = useRef('');
  const googleSlotRef = useRef<HTMLDivElement>(null);
  const busyRef = useRef<BusyKind>(null);
  busyRef.current = busy;

  const googleClientId = (config?.googleClientId || import.meta.env.VITE_GOOGLE_CLIENT_ID || '').trim();
  const turnstileSiteKey = (config?.turnstileSiteKey || import.meta.env.VITE_TURNSTILE_SITE_KEY || '').trim();
  // Apple / 微信登录：仅当认证微服务下发对应凭据（providers 开关为真）时才启用，否则保持禁用并显示「即将开放」
  const appleClientId = (config?.appleClientId || '').trim();
  const wechatAppId = (config?.wechatAppId || '').trim();
  const appleEnabled = Boolean(remote && config && config.providers?.apple !== false && appleClientId);
  const wechatEnabled = Boolean(remote && config && config.providers?.wechat !== false && wechatAppId);
  const anySecondaryEnabled = appleEnabled || wechatEnabled;

  // 拉取认证微服务的公开配置（Google Client ID / Turnstile Site Key）
  useEffect(() => {
    if (!remote) return;
    let cancelled = false;
    fetchAuthConfig()
      .then((cfg) => {
        if (cancelled) return;
        setConfig(cfg);
        setConfigLoaded(true);
      })
      .catch(() => {
        if (cancelled) return;
        setConfigError(true);
        setConfigLoaded(true);
      });
    return () => {
      cancelled = true;
    };
  }, [remote]);

  const handleTurnstileToken = useCallback((token: string) => {
    turnstileRef.current = token;
    setTurnstileToken(token);
  }, []);

  const resetAfterFailure = useCallback(() => {
    turnstileRef.current = '';
    setTurnstileToken('');
    setTurnstileResetKey((k) => k + 1);
  }, []);

  const finishLogin = useCallback(
    (res: { token?: string } | null | undefined, user?: { role?: string } | null) => {
      // mock 登录不落盘 token，这里统一补写，保证后续路由与 api 层可读取会话
      if (res?.token) {
        try {
          localStorage.setItem(TOKEN_KEY, res.token);
        } catch {
          /* ignore */
        }
      }
      if (user?.role === 'demo') {
        try {
          localStorage.setItem('weaveclip-web-demo-session', '1');
        } catch {
          /* ignore */
        }
      }
      navigate(redirect, { replace: true });
    },
    [navigate, redirect],
  );

  const submitGoogleCredential = useCallback(
    async (credential: string) => {
      if (busyRef.current) return;
      setError(null);
      if (remote && turnstileSiteKey && !turnstileRef.current) {
        setError(t('login.turnstileRequired'));
        return;
      }
      setBusy('google');
      try {
        const res = await authService.loginWithGoogle(credential, turnstileRef.current || undefined);
        finishLogin(res, res.user);
      } catch (err) {
        setError(err instanceof Error && err.message ? err.message : t('login.errorGeneric'));
        resetAfterFailure();
      } finally {
        setBusy(null);
      }
    },
    [remote, turnstileSiteKey, t, finishLogin, resetAfterFailure],
  );

  const submitGoogleRef = useRef(submitGoogleCredential);
  submitGoogleRef.current = submitGoogleCredential;

  // 远程模式：用 Google Identity Services 官方按钮渲染（仅开放 Google 登录）
  useEffect(() => {
    if (!remote || !configLoaded || configError || !googleClientId) return;
    setGoogleFailed(false);
    setGoogleReady(false);
    setGoogleSlotVisible(true);
    let cancelled = false;
    loadGoogleIdentityScript()
      .then(() => {
        if (cancelled) return;
        const gis = window.google?.accounts?.id;
        const slot = googleSlotRef.current;
        if (!gis || !slot) {
          setGoogleFailed(true);
          return;
        }
        const locale = isZh ? 'zh_CN' : 'en';
        gis.initialize({
          client_id: googleClientId,
          ux_mode: 'popup',
          locale,
          callback: (response) => {
            if (response.credential) {
              void submitGoogleRef.current(response.credential);
            } else {
              setError(t('login.googleFailed'));
            }
          },
        });
        slot.innerHTML = '';
        gis.renderButton(slot, {
          type: 'standard',
          theme: 'outline',
          size: 'large',
          shape: 'pill',
          text: 'continue_with',
          logo_alignment: 'left',
          width: 400,
          locale,
        });
        setGoogleReady(true);
      })
      .catch(() => {
        if (!cancelled) setGoogleFailed(true);
      });
    return () => {
      cancelled = true;
    };
  }, [remote, configLoaded, configError, googleClientId, isZh, t]);

  // 回退按钮（mock 模式 / 未配置 Client ID / GIS 加载失败时展示）；
  // 只要远程配置成功且尚未失败，就让位给官方按钮，避免出现两个 Google 入口。
  const showFallbackGoogleButton =
    !remote || configError || !googleClientId || googleFailed;

  // Apple：加载 Apple JS SDK 并初始化（仅 provider 启用时）
  useEffect(() => {
    if (!appleEnabled || !appleClientId) return;
    let cancelled = false;
    setAppleFailed(false);
    setAppleReady(false);
    loadAppleSignInScript()
      .then(() => {
        if (cancelled) return;
        const appleId = window.AppleID;
        if (!appleId?.auth) {
          setAppleFailed(true);
          return;
        }
        appleId.auth.init({
          clientId: appleClientId,
          scope: 'name email',
          redirectURI: `${window.location.origin}/login`,
          state: randomState(),
          usePopup: true,
        });
        setAppleReady(true);
      })
      .catch(() => {
        if (!cancelled) setAppleFailed(true);
      });
    return () => {
      cancelled = true;
    };
  }, [appleEnabled, appleClientId]);

  const submitAppleIdToken = useCallback(
    async (idToken: string, name?: string) => {
      if (busyRef.current) return;
      setError(null);
      if (turnstileSiteKey && !turnstileRef.current) {
        setError(t('login.turnstileRequired'));
        return;
      }
      setBusy('apple');
      try {
        const res = await authService.loginWithApple(idToken, name, turnstileRef.current || undefined);
        finishLogin(res, res.user);
      } catch (err) {
        setError(err instanceof Error && err.message ? err.message : t('login.appleFailed'));
        resetAfterFailure();
      } finally {
        setBusy(null);
      }
    },
    [turnstileSiteKey, t, finishLogin, resetAfterFailure],
  );

  const handleAppleLogin = useCallback(async () => {
    if (busyRef.current) return;
    setError(null);
    if (appleFailed || !appleReady || !window.AppleID?.auth) {
      setError(t('login.appleLoadFailed'));
      return;
    }
    if (turnstileSiteKey && !turnstileRef.current) {
      setError(t('login.turnstileRequired'));
      return;
    }
    try {
      const result = await window.AppleID.auth.signIn();
      const idToken = result?.authorization?.id_token;
      if (!idToken) {
        setError(t('login.appleFailed'));
        return;
      }
      const name = [result?.user?.name?.firstName, result?.user?.name?.lastName].filter(Boolean).join(' ').trim();
      await submitAppleIdToken(idToken, name || undefined);
    } catch (err) {
      // 用户关闭弹窗（popup_closed_by_user）不报错提示
      const code = (err as { error?: string } | null)?.error;
      if (code !== 'popup_closed_by_user') setError(t('login.appleFailed'));
    }
  }, [appleFailed, appleReady, turnstileSiteKey, t, submitAppleIdToken]);

  const handleWechatLogin = useCallback(() => {
    if (busyRef.current) return;
    setError(null);
    if (!wechatEnabled || !wechatAppId) {
      setError(t('login.wechatNotConfigured'));
      return;
    }
    const state = randomState();
    try {
      sessionStorage.setItem(WECHAT_STATE_KEY, state);
    } catch {
      /* ignore */
    }
    const redirectUri = `${window.location.origin}/login`;
    const url =
      'https://open.weixin.qq.com/connect/qrconnect' +
      `?appid=${encodeURIComponent(wechatAppId)}` +
      `&redirect_uri=${encodeURIComponent(redirectUri)}` +
      '&response_type=code&scope=snsapi_login' +
      `&state=${encodeURIComponent(state)}#wechat_redirect`;
    setBusy('wechat');
    window.location.href = url;
  }, [wechatEnabled, wechatAppId, t]);

  // 微信扫码回调：/login?code=...&state=... → 校验 state 后把 code 交给认证微服务换会话
  const wechatCallbackHandledRef = useRef(false);
  const wechatCode = searchParams.get('code');
  const wechatState = searchParams.get('state');
  useEffect(() => {
    if (!remote || !configLoaded || !wechatCode || wechatCallbackHandledRef.current) return;
    // 配置了 Turnstile 时等验证令牌就绪再提交，避免回调落地即失败
    if (turnstileSiteKey && !turnstileToken) return;
    wechatCallbackHandledRef.current = true;
    let storedState: string | null = null;
    try {
      storedState = sessionStorage.getItem(WECHAT_STATE_KEY);
      sessionStorage.removeItem(WECHAT_STATE_KEY);
    } catch {
      /* ignore */
    }
    if (!wechatState || !storedState || wechatState !== storedState) {
      setError(t('login.wechatFailed'));
      return;
    }
    void (async () => {
      if (busyRef.current) return;
      setError(null);
      setBusy('wechat');
      try {
        const res = await authService.loginWithWechat(wechatCode, turnstileToken || undefined);
        finishLogin(res, res.user);
      } catch (err) {
        setError(err instanceof Error && err.message ? err.message : t('login.wechatFailed'));
        resetAfterFailure();
      } finally {
        setBusy(null);
      }
    })();
  }, [remote, configLoaded, wechatCode, wechatState, turnstileSiteKey, turnstileToken, t, finishLogin, resetAfterFailure]);

  const handleGoogleFallback = useCallback(async () => {
    if (remote) {
      // 远程模式下没有 Google Client ID / 脚本加载失败时不允许伪登录
      if (configError) setError(t('login.configError'));
      return;
    }
    await submitGoogleCredential('mock-google-credential');
  }, [remote, configError, submitGoogleCredential, t]);

  const handleDemoLogin = useCallback(async () => {
    if (busyRef.current) return;
    setError(null);
    if (remote && turnstileSiteKey && !turnstileRef.current) {
      setError(t('login.turnstileRequired'));
      return;
    }
    setBusy('demo');
    try {
      const res = await authService.loginAsDemo(turnstileRef.current || undefined);
      finishLogin(res, res.user);
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : t('login.errorGeneric'));
      resetAfterFailure();
    } finally {
      setBusy(null);
    }
  }, [remote, turnstileSiteKey, t, finishLogin, resetAfterFailure]);

  const googleDisabledLabel = !remote
    ? t('login.googleBtn')
    : configError || googleFailed
      ? t('login.googleRetry')
      : t('login.googleNotConfigured');

  return (
    <div
      className="wc-light flex min-h-svh w-full bg-white text-[16px] leading-normal text-[#101828] antialiased"
      data-testid="login-page"
      style={{ fontFamily: "'Inter', 'PingFang SC', 'Microsoft YaHei', system-ui, sans-serif" }}
    >
      {/* 左侧品牌面板（桌面端展示） */}
      <aside className="relative hidden w-[46%] max-w-[640px] flex-col justify-between overflow-hidden bg-[#070b14] p-10 text-white lg:flex">
        <img
          src="/images/landing/ui-editor.jpg"
          alt=""
          aria-hidden
          className="pointer-events-none absolute inset-0 h-full w-full object-cover opacity-45"
          style={{ filter: 'blur(1.5px) saturate(1.1)' }}
        />
        <div className="pointer-events-none absolute inset-0 bg-gradient-to-b from-[#070b14]/70 via-[#070b14]/55 to-[#070b14]/95" />
        <div className="pointer-events-none absolute -left-24 top-1/3 h-[420px] w-[420px] rounded-full bg-[#155dfc]/35 blur-[120px]" />

        <Link to="/" className="relative z-10 inline-flex w-fit items-center" aria-label="Weave 官网">
          <LandingWordmark tone="light" markSize={32} />
        </Link>

        <div className="relative z-10 max-w-[480px]">
          <span className="inline-flex items-center gap-1.5 rounded-full border border-white/15 bg-white/10 px-3 py-1 text-[12px] font-medium text-white/85 backdrop-blur">
            <RiSparkling2Line className="size-3.5" />
            {t('login.panelEyebrow')}
          </span>
          <h2 className="mt-5 text-[34px] font-bold leading-[1.22] tracking-tight">
            {t('login.panelTitle')}
          </h2>
          <p className="mt-4 text-[15px] leading-relaxed text-white/70">{t('login.panelDesc')}</p>
          <ul className="mt-7 space-y-3 text-[14px] text-white/85">
            {[t('login.panelPoint1'), t('login.panelPoint2'), t('login.panelPoint3')].map((line) => (
              <li key={line} className="flex items-start gap-2.5">
                <span className="mt-0.5 inline-flex size-5 shrink-0 items-center justify-center rounded-full bg-[#155dfc] text-white">
                  <RiCheckLine className="size-3.5" />
                </span>
                <span>{line}</span>
              </li>
            ))}
          </ul>
        </div>

        <div className="relative z-10 flex items-center justify-between text-[12px] text-white/55">
          <span>{t('login.panelFootnote')}</span>
          <span>MIT License</span>
        </div>
      </aside>

      {/* 右侧登录区 */}
      <main className="relative flex flex-1 flex-col items-center justify-center px-6 py-10 sm:px-10">
        <div className="absolute right-5 top-5 flex items-center gap-2 sm:right-8 sm:top-6">
          <button
            type="button"
            onClick={() => changeLanguage(isZh ? 'en' : 'zh')}
            className="inline-flex h-9 items-center gap-1.5 rounded-full px-3 text-[13px] font-medium text-[#475467] transition-colors hover:bg-[#f2f4f7] hover:text-[#101828]"
          >
            <RiGlobalLine className="size-4" />
            {t('common.switchLang')}
          </button>
          <Link
            to="/"
            className="inline-flex h-9 items-center gap-1.5 rounded-full border border-[#e4e7ec] bg-white px-3.5 text-[13px] font-medium text-[#344054] transition-colors hover:bg-[#f9fafb]"
          >
            <RiArrowLeftLine className="size-4" />
            {t('login.backHome')}
          </Link>
        </div>

        <div className="w-full max-w-[400px]">
          <div className="mb-8 flex items-center justify-between lg:hidden">
            <Link to="/" aria-label="Weave 官网">
              <LandingWordmark markSize={28} />
            </Link>
          </div>

          <h1 className="text-[28px] font-bold leading-tight tracking-tight text-[#101828]">{t('login.title')}</h1>
          <p className="mt-2 text-[14px] leading-relaxed text-[#667085]">{t('login.sub')}</p>

          {remote && configError && (
            <div
              className="mt-5 rounded-xl border border-[#fedf89] bg-[#fffaeb] px-4 py-3 text-[13px] leading-relaxed text-[#b54708]"
              role="status"
            >
              {t('login.configError')}
            </div>
          )}

          {remote && configLoaded && turnstileSiteKey && (
            <div className="mt-5 flex justify-center">
              <TurnstileWidget
                siteKey={turnstileSiteKey}
                action="login"
                resetKey={turnstileResetKey}
                onToken={handleTurnstileToken}
              />
            </div>
          )}

          <div className="mt-5 space-y-3">
            {remote && !configLoaded && (
              <div className="h-11 w-full animate-pulse rounded-full bg-[#f2f4f7]" aria-hidden />
            )}

            {remote && configLoaded && googleClientId && !configError && googleFailed && (
              <div className="rounded-xl border border-[#fecdca] bg-[#fef3f2] px-4 py-3 text-[13px] text-[#b42318]" role="alert">
                {t('login.googleLoadFailed')}
              </div>
            )}

            {googleSlotVisible && (
              <div
                className={cn(
                  'flex min-h-[44px] w-full items-center justify-center overflow-hidden',
                  !googleReady && 'pointer-events-none opacity-0',
                )}
                data-testid="google-gis-slot"
                ref={googleSlotRef}
              />
            )}

            {showFallbackGoogleButton && configLoaded && (
              <SocialButton
                brand="google"
                appearance="white"
                size="medium"
                fullWidth
                disabled={remote || busy !== null}
                data-testid="google-login-btn"
                onClick={() => void handleGoogleFallback()}
                className={cn('h-11 rounded-full text-[15px] font-semibold', remote && 'opacity-60')}
              >
                {googleDisabledLabel}
              </SocialButton>
            )}

            {!remote && configLoaded && (
              <p className="text-center text-[12px] leading-relaxed text-[#98a2b3]">{t('login.mockHint')}</p>
            )}

            {error && (
              <div
                role="alert"
                data-testid="login-error"
                className="rounded-xl border border-[#fecdca] bg-[#fef3f2] px-4 py-3 text-[13px] leading-relaxed text-[#b42318]"
              >
                {error}
              </div>
            )}

            <div className="flex items-center gap-3 py-1">
              <span className="h-px flex-1 bg-[#eaecf0]" />
              <span className="text-[12px] font-medium text-[#98a2b3]">{t('login.or')}</span>
              <span className="h-px flex-1 bg-[#eaecf0]" />
            </div>

            <Button
              variant="secondary"
              size="medium"
              leadingIcon={RiSparkling2Line}
              className="h-11 w-full rounded-full border-[#d0d5dd] bg-white text-[15px] font-semibold text-[#101828] shadow-xs hover:bg-[#f9fafb]"
              disabled={busy !== null}
              data-testid="demo-login-btn"
              onClick={() => void handleDemoLogin()}
            >
              {busy === 'demo' ? t('login.busy') : t('login.demoBtn')}
            </Button>
            <p className="text-center text-[12px] leading-relaxed text-[#667085]">{t('login.demoHint')}</p>
          </div>

          <div className="mt-8">
            <div className="flex items-center justify-between">
              <span className="text-[12px] font-semibold uppercase tracking-wide text-[#98a2b3]">
                {t('login.otherTitle')}
              </span>
              {!anySecondaryEnabled && (
                <span className="rounded-full bg-[#eff4ff] px-2 py-0.5 text-[11px] font-semibold text-[#155dfc]">
                  {t('login.comingSoon')}
                </span>
              )}
            </div>
            <div className="mt-3 space-y-2.5">
              <SocialButton
                brand="apple"
                appearance="white"
                size="medium"
                fullWidth
                disabled={!appleEnabled || busy !== null || appleFailed || !appleReady}
                data-testid="apple-login-btn"
                onClick={() => void handleAppleLogin()}
                className={cn(
                  'h-11 rounded-full text-[14px] font-medium',
                  (!appleEnabled || appleFailed || !appleReady) && 'cursor-not-allowed opacity-55',
                )}
              >
                {t('login.appleBtn')}
              </SocialButton>
              {appleEnabled && appleFailed && (
                <div className="rounded-xl border border-[#fecdca] bg-[#fef3f2] px-4 py-3 text-[13px] text-[#b42318]" role="alert">
                  {t('login.appleLoadFailed')}
                </div>
              )}
              <div className="grid grid-cols-2 gap-2.5">
                <SocialButton
                  brand="custom"
                  config={{ icon: <RiMailLine className="size-[18px]" />, label: t('login.emailBtn'), color: '#475467' }}
                  appearance="white"
                  size="medium"
                  fullWidth
                  disabled
                  data-testid="email-login-btn"
                  className="h-11 cursor-not-allowed rounded-full text-[14px] font-medium opacity-55"
                >
                  {t('login.emailBtn')}
                </SocialButton>
                <SocialButton
                  brand="custom"
                  config={{ icon: <RiWechatLine className="size-[18px]" />, label: t('login.wechatBtn'), color: '#07C160' }}
                  appearance="white"
                  size="medium"
                  fullWidth
                  disabled={!wechatEnabled || busy !== null}
                  data-testid="wechat-login-btn"
                  onClick={() => handleWechatLogin()}
                  className={cn(
                    'h-11 rounded-full text-[14px] font-medium',
                    !wechatEnabled && 'cursor-not-allowed opacity-55',
                  )}
                >
                  {busy === 'wechat' ? t('login.busy') : t('login.wechatBtn')}
                </SocialButton>
              </div>
            </div>
          </div>

          <p className="mt-8 text-center text-[12px] leading-relaxed text-[#98a2b3]">{t('login.terms')}</p>
          <p className="mt-1 text-center text-[12px] text-[#98a2b3]">{t('login.footer')}</p>
          <p className="mt-2 flex items-center justify-center gap-4 text-[12px] text-[#98a2b3]">
            <a href="/privacy" className="hover:text-[#155dfc]">{t('landing.footer.linkPrivacy')}</a>
            <span aria-hidden>·</span>
            <a href="/terms" className="hover:text-[#155dfc]">{t('landing.footer.linkTerms')}</a>
            <span aria-hidden>·</span>
            <a href="/download" className="hover:text-[#155dfc]">{t('landing.footer.linkDesktop')}</a>
          </p>
        </div>
      </main>
    </div>
  );
}

export default LoginPage;