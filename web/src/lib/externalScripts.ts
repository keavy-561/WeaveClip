/** 按需加载第三方脚本（Google Identity Services / Cloudflare Turnstile），同一脚本只加载一次。 */

const scriptCache = new Map<string, Promise<void>>();

export function loadExternalScript(id: string, src: string): Promise<void> {
  if (typeof document === 'undefined') {
    return Promise.reject(new Error('document is not available'));
  }
  const cached = scriptCache.get(id);
  if (cached) return cached;
  const promise = new Promise<void>((resolve, reject) => {
    const existing = document.getElementById(id) as HTMLScriptElement | null;
    if (existing) {
      if (existing.dataset.loaded === 'true') {
        resolve();
        return;
      }
      existing.addEventListener('load', () => resolve(), { once: true });
      existing.addEventListener('error', () => reject(new Error(`failed to load script: ${id}`)), { once: true });
      return;
    }
    const el = document.createElement('script');
    el.id = id;
    el.src = src;
    el.async = true;
    el.defer = true;
    el.addEventListener('load', () => {
      el.dataset.loaded = 'true';
      resolve();
    });
    el.addEventListener('error', () => {
      scriptCache.delete(id);
      el.remove();
      reject(new Error(`failed to load script: ${id}`));
    });
    document.head.appendChild(el);
  });
  scriptCache.set(id, promise);
  return promise;
}

export const loadGoogleIdentityScript = () =>
  loadExternalScript('google-identity-script', 'https://accounts.google.com/gsi/client');

export const loadTurnstileScript = () =>
  loadExternalScript('cf-turnstile-script', 'https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit');
export const loadAppleSignInScript = () =>
  loadExternalScript('apple-signin-script', 'https://appleid.cdn-apple.com/appleauth/static/jsapi/appleid/1/en_US/appleid.auth.js');
