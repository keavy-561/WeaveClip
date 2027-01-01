/// <reference types="vite/client" />

interface ImportMetaEnv {
  readonly VITE_API_MODE?: 'mock' | 'real';
  readonly VITE_API_BASE_URL?: string;
  /** Cloudflare 身份认证微服务地址，如 https://weaveclip-auth.xxx.workers.dev */
  readonly VITE_AUTH_API_BASE?: string;
  /** true 时启用网页演示版（官网登录后的基础演示能力 + 轻量导出） */
  readonly VITE_WEB_DEMO?: string;
  /** 未拿到认证微服务 /v1/auth/config 时的兜底公开配置 */
  readonly VITE_GOOGLE_CLIENT_ID?: string;
  readonly VITE_TURNSTILE_SITE_KEY?: string;
  /** 未拿到认证微服务 /v1/auth/config 时的兜底公开配置（Apple Service ID / 微信 AppID） */
  readonly VITE_APPLE_CLIENT_ID?: string;
  readonly VITE_WECHAT_APP_ID?: string;
}

interface ImportMeta {
  readonly env: ImportMetaEnv;
}

interface Window {
  google?: {
    accounts: {
      id: {
        initialize(config: {
          client_id: string;
          callback: (response: { credential?: string }) => void;
          ux_mode?: 'popup' | 'redirect';
          auto_select?: boolean;
          cancel_on_tap_outside?: boolean;
          itp_support?: boolean;
          locale?: string;
        }): void;
        renderButton(
          parent: HTMLElement,
          options: {
            type?: 'standard' | 'icon';
            theme?: 'outline' | 'filled_blue' | 'filled_black';
            size?: 'large' | 'medium' | 'small';
            shape?: 'rectangular' | 'pill' | 'circle' | 'square';
            text?: 'signin_with' | 'signup_with' | 'continue_with' | 'signin';
            logo_alignment?: 'left' | 'center';
            width?: number;
            locale?: string;
          },
        ): void;
        disableAutoSelect?(): void;
        cancel?(): void;
      };
    };
  };
  AppleID?: {
    auth: {
      init(config: {
        clientId: string;
        scope?: string;
        redirectURI: string;
        state?: string;
        nonce?: string;
        usePopup?: boolean;
      }): void;
      signIn(): Promise<{
        authorization?: { id_token?: string; code?: string; state?: string };
        user?: { name?: { firstName?: string; lastName?: string }; email?: string };
      }>;
    };
  };
  turnstile?: {
    render(
      container: HTMLElement | string,
      options: {
        sitekey: string;
        action?: string;
        theme?: 'light' | 'dark' | 'auto';
        size?: 'normal' | 'compact' | 'flexible';
        callback?: (token: string) => void;
        'error-callback'?: (code?: string) => void;
        'expired-callback'?: () => void;
        'timeout-callback'?: () => void;
      },
    ): string;
    reset(widgetId?: string): void;
    remove(widgetId?: string): void;
  };
}
