import { useEffect, useRef, useState } from 'react';
import { loadTurnstileScript } from '@/lib/externalScripts';

interface TurnstileWidgetProps {
  siteKey: string;
  action?: string;
  /** 每次提交失败后递增，用于重置一次性 token */
  resetKey?: number;
  onToken: (token: string) => void;
  className?: string;
}

/**
 * Cloudflare Turnstile 人机验证（显式渲染）。
 * 未配置 Site Key（本地开发）时不渲染任何内容，认证微服务在未配置 Secret 时同样跳过校验。
 */
export function TurnstileWidget({ siteKey, action, resetKey = 0, onToken, className }: TurnstileWidgetProps) {
  const containerRef = useRef<HTMLDivElement>(null);
  const widgetIdRef = useRef<string | null>(null);
  const onTokenRef = useRef(onToken);
  onTokenRef.current = onToken;
  const [loadError, setLoadError] = useState(false);

  useEffect(() => {
    if (!siteKey) return;
    let cancelled = false;
    onTokenRef.current('');
    loadTurnstileScript()
      .then(() => {
        if (cancelled || !containerRef.current || !window.turnstile) return;
        if (widgetIdRef.current) {
          window.turnstile.remove(widgetIdRef.current);
          widgetIdRef.current = null;
        }
        widgetIdRef.current = window.turnstile.render(containerRef.current, {
          sitekey: siteKey,
          action,
          theme: 'light',
          callback: (token) => onTokenRef.current(token),
          'expired-callback': () => onTokenRef.current(''),
          'error-callback': () => onTokenRef.current(''),
        });
      })
      .catch(() => {
        if (!cancelled) setLoadError(true);
      });
    return () => {
      cancelled = true;
      if (widgetIdRef.current && window.turnstile) {
        try {
          window.turnstile.remove(widgetIdRef.current);
        } catch {
          /* ignore */
        }
      }
      widgetIdRef.current = null;
    };
  }, [siteKey, action]);

  useEffect(() => {
    if (!resetKey || !siteKey) return;
    if (widgetIdRef.current && window.turnstile) {
      try {
        window.turnstile.reset(widgetIdRef.current);
      } catch {
        /* ignore */
      }
    }
    onTokenRef.current('');
  }, [resetKey, siteKey]);

  if (!siteKey) return null;

  return (
    <div className={className} data-testid="turnstile-widget">
      <div ref={containerRef} />
      {loadError && (
        <p className="text-caption-1-regular text-text-tertiary">
          人机验证组件加载失败，请检查网络或关闭广告拦截插件后刷新页面。
        </p>
      )}
    </div>
  );
}