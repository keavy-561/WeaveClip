/** Resend 事务邮件发送（邮箱验证码）。 */

const RESEND_API_URL = 'https://api.resend.com/emails';

export interface SendOtpEmailDeps {
  apiKey: string;
  from: string;
  appUrl: string;
  fetchFn?: typeof fetch;
}

function escapeHtml(input: string): string {
  return input
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;');
}

export function buildOtpEmailHtml(code: string, appUrl: string, ttlMinutes: number): string {
  const brand = escapeHtml(appUrl || 'WeaveClip');
  return `<!DOCTYPE html>
<html lang="zh-CN"><body style="margin:0;padding:32px 16px;background:#f4f6fb;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI','PingFang SC','Microsoft YaHei',sans-serif;color:#101828">
  <div style="max-width:480px;margin:0 auto;background:#ffffff;border-radius:16px;padding:32px;border:1px solid #e4e7ec">
    <div style="font-size:18px;font-weight:700;color:#155dfc;margin-bottom:8px">WeaveClip 织剪</div>
    <h1 style="font-size:20px;margin:0 0 12px">登录验证码</h1>
    <p style="font-size:14px;line-height:1.7;color:#475467;margin:0 0 20px">你正在登录 WeaveClip。请在页面中输入下面的 ${ttlMinutes} 分钟内有效的验证码：</p>
    <div style="font-size:32px;font-weight:700;letter-spacing:10px;text-align:center;padding:16px 8px;border-radius:12px;background:#eff4ff;color:#155dfc">${escapeHtml(code)}</div>
    <p style="font-size:12px;line-height:1.7;color:#667085;margin:20px 0 0">如果这不是你本人的操作，请忽略这封邮件，你的账号不会有任何变化。</p>
    <p style="font-size:12px;color:#98a2b3;margin:16px 0 0">${brand}</p>
  </div>
</body></html>`;
}

export async function sendOtpEmail(
  to: string,
  code: string,
  ttlMinutes: number,
  deps: SendOtpEmailDeps,
): Promise<void> {
  if (!deps.apiKey || !deps.from) {
    throw new Error('resend not configured');
  }
  const fetchFn = deps.fetchFn ?? fetch;
  const res = await fetchFn(RESEND_API_URL, {
    method: 'POST',
    headers: {
      Authorization: `Bearer ${deps.apiKey}`,
      'Content-Type': 'application/json',
    },
    body: JSON.stringify({
      from: deps.from,
      to: [to],
      subject: `WeaveClip 登录验证码：${code}`,
      html: buildOtpEmailHtml(code, deps.appUrl, ttlMinutes),
      text: `WeaveClip 登录验证码：${code}（${ttlMinutes} 分钟内有效）。如非本人操作请忽略。`,
    }),
  });
  if (!res.ok) {
    const text = await res.text().catch(() => '');
    throw new Error(`resend http ${res.status}: ${text.slice(0, 200)}`);
  }
}