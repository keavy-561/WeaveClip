/**
 * Cloudflare Turnstile 服务端校验。
 *
 * TURNSTILE_SECRET 未配置时（本地开发）直接放行；生产环境必须配置并开启
 * Turnstile，否则注册/登录接口将暴露在脚本刷量风险下（README 有部署清单）。
 */

const SITEVERIFY_URL = 'https://challenges.cloudflare.com/turnstile/v0/siteverify';

export interface TurnstileResult {
  ok: boolean;
  skipped: boolean;
  errorCodes?: string[];
}

export async function verifyTurnstile(
  token: string,
  secret: string,
  remoteIp: string,
  fetchFn: typeof fetch = fetch,
): Promise<TurnstileResult> {
  if (!secret) return { ok: true, skipped: true };
  if (!token) return { ok: false, skipped: false, errorCodes: ['missing-input-response'] };
  const form = new URLSearchParams();
  form.set('secret', secret);
  form.set('response', token);
  if (remoteIp && remoteIp !== 'unknown') form.set('remoteip', remoteIp);
  try {
    const res = await fetchFn(SITEVERIFY_URL, {
      method: 'POST',
      headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
      body: form.toString(),
    });
    if (!res.ok) return { ok: false, skipped: false, errorCodes: [`http_${res.status}`] };
    const data = (await res.json()) as { success?: boolean; 'error-codes'?: string[] };
    return {
      ok: data.success === true,
      skipped: false,
      errorCodes: Array.isArray(data['error-codes']) ? data['error-codes'] : undefined,
    };
  } catch {
    return { ok: false, skipped: false, errorCodes: ['network_error'] };
  }
}