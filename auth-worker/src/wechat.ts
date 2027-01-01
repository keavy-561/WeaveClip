/**
 * 微信开放平台网站应用登录：code → access_token/openid → userinfo。
 *
 * 仅在服务端换取（需要 AppSecret），前端只拿到一次性授权 code。
 */

export interface WechatIdentity {
  openid: string;
  unionid: string | null;
  nickname: string | null;
  avatar: string | null;
  /** userinfo 拉取失败时仍可凭 openid 登录（但不含昵称/头像）。 */
  profileLoaded: boolean;
}

export interface WechatExchangeDeps {
  fetchFn?: typeof fetch;
  /** 测试可注入自有 API 地址；默认 https://api.weixin.qq.com。 */
  apiBase?: string;
}

const DEFAULT_WECHAT_API_BASE = 'https://api.weixin.qq.com';

interface WechatTokenResponse {
  errcode?: number;
  errmsg?: string;
  access_token?: string;
  openid?: string;
  unionid?: string;
  scope?: string;
}

interface WechatUserInfoResponse {
  errcode?: number;
  errmsg?: string;
  openid?: string;
  unionid?: string;
  nickname?: string;
  headimgurl?: string;
}

export async function exchangeWechatCode(
  code: string,
  appId: string,
  appSecret: string,
  deps: WechatExchangeDeps = {},
): Promise<WechatIdentity> {
  if (!appId || !appSecret) throw new Error('wechat app credentials not configured');
  if (!code) throw new Error('missing wechat code');
  const fetchFn = deps.fetchFn ?? fetch;
  const base = (deps.apiBase ?? DEFAULT_WECHAT_API_BASE).replace(/\/+$/, '');

  const tokenUrl =
    `${base}/sns/oauth2/access_token?appid=${encodeURIComponent(appId)}` +
    `&secret=${encodeURIComponent(appSecret)}&code=${encodeURIComponent(code)}&grant_type=authorization_code`;
  const tokenRes = await fetchFn(tokenUrl, { headers: { Accept: 'application/json' } });
  if (!tokenRes.ok) throw new Error(`wechat token http ${tokenRes.status}`);
  const tokenData = (await tokenRes.json()) as WechatTokenResponse;
  if (tokenData.errcode) throw new Error(`wechat oauth error ${tokenData.errcode}: ${tokenData.errmsg || ''}`);
  if (!tokenData.access_token || !tokenData.openid) throw new Error('wechat token response missing access_token/openid');

  const identity: WechatIdentity = {
    openid: tokenData.openid,
    unionid: tokenData.unionid ? tokenData.unionid : null,
    nickname: null,
    avatar: null,
    profileLoaded: false,
  };

  try {
    const infoUrl =
      `${base}/sns/userinfo?access_token=${encodeURIComponent(tokenData.access_token)}` +
      `&openid=${encodeURIComponent(tokenData.openid)}&lang=zh_CN`;
    const infoRes = await fetchFn(infoUrl, { headers: { Accept: 'application/json' } });
    if (infoRes.ok) {
      const info = (await infoRes.json()) as WechatUserInfoResponse;
      if (!info.errcode) {
        identity.profileLoaded = true;
        if (info.nickname) identity.nickname = info.nickname;
        if (info.headimgurl) identity.avatar = info.headimgurl;
        if (info.unionid) identity.unionid = info.unionid;
      }
    }
  } catch {
    // userinfo 失败不阻断登录：openid 已确认身份
  }
  return identity;
}
