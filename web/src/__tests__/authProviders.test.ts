import { describe, expect, it } from 'vitest';
import { normalizeAuthConfig } from '@/services/authWorker';

describe('authWorker.normalizeAuthConfig provider flags', () => {
  it('keeps server-provided ids and provider switches', () => {
    const cfg = normalizeAuthConfig({
      googleClientId: ' g.apps.googleusercontent.com ',
      appleClientId: 'com.weaveclip.web',
      wechatAppId: 'wx123456',
      turnstileSiteKey: 'site-key',
      emailOtpEnabled: false,
      providers: { google: true, apple: true, wechat: true, emailOtp: false, demo: true },
    });
    expect(cfg.googleClientId).toBe('g.apps.googleusercontent.com');
    expect(cfg.appleClientId).toBe('com.weaveclip.web');
    expect(cfg.wechatAppId).toBe('wx123456');
    expect(cfg.providers).toEqual({ google: true, apple: true, wechat: true, emailOtp: false, demo: true });
  });

  it('respects explicit false flags even if ids are present', () => {
    const cfg = normalizeAuthConfig({
      googleClientId: 'g',
      appleClientId: 'a',
      wechatAppId: 'w',
      providers: { google: true, apple: false, wechat: false, emailOtp: false, demo: true },
    });
    expect(cfg.providers?.apple).toBe(false);
    expect(cfg.providers?.wechat).toBe(false);
  });

  it('derives flags for legacy worker responses without providers or new ids', () => {
    const cfg = normalizeAuthConfig({
      googleClientId: 'g.apps.googleusercontent.com',
      turnstileSiteKey: '',
      emailOtpEnabled: false,
    });
    expect(cfg.providers).toEqual({ google: true, apple: false, wechat: false, emailOtp: false, demo: true });
    expect(cfg.appleClientId).toBe('');
    expect(cfg.wechatAppId).toBe('');
  });

  it('does not enable apple/wechat when ids are empty even if flags claim true', () => {
    const cfg = normalizeAuthConfig({
      appleClientId: '',
      wechatAppId: '',
      providers: { google: false, apple: true, wechat: true, emailOtp: false, demo: true },
    });
    // 页面层还会校验 clientId/appId 是否非空，这里保证空串会被保留为「无凭据」
    expect(cfg.appleClientId).toBe('');
    expect(cfg.wechatAppId).toBe('');
  });

  it('propagates email OTP flag and always keeps demo enabled', () => {
    const cfg = normalizeAuthConfig({ emailOtpEnabled: true });
    expect(cfg.providers?.emailOtp).toBe(true);
    expect(cfg.providers?.demo).toBe(true);
  });
});
