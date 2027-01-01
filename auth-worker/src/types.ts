/**
 * WeaveClip 统一身份认证微服务 —— 共享类型。
 *
 * 运行在 Cloudflare Workers + D1 上，不依赖任何第三方运行时库：
 * JWT（HS256）、Google ID Token（RS256 + Google JWKS）、Turnstile、Resend
 * 全部基于 Web Crypto / fetch 实现。
 */

export type UserRole = 'user' | 'demo';

export type AuthProvider = 'google' | 'demo' | 'email' | 'apple' | 'wechat';

export interface UserRecord {
  id: string;
  email: string;
  name: string;
  avatar: string | null;
  role: UserRole;
  provider: AuthProvider;
  googleSub: string | null;
  appleSub: string | null;
  wechatOpenid: string | null;
  wechatUnionid: string | null;
  createdAt: number;
  updatedAt: number;
}

export interface RefreshTokenRecord {
  id: string;
  userId: string;
  tokenHash: string;
  expiresAt: number;
  revokedAt: number | null;
  createdAt: number;
}

export interface OtpRecord {
  id: number;
  email: string;
  codeHash: string;
  expiresAt: number;
  consumedAt: number | null;
  attempts: number;
  createdAt: number;
}

export interface RateLimitResult {
  allowed: boolean;
  remaining: number;
  retryAfterSec: number;
}

export interface AuthStore {
  findUserByGoogleSub(sub: string): Promise<UserRecord | null>;
  findUserByAppleSub(sub: string): Promise<UserRecord | null>;
  findUserByWechatOpenid(openid: string): Promise<UserRecord | null>;
  findUserByEmail(email: string): Promise<UserRecord | null>;
  findUserById(id: string): Promise<UserRecord | null>;
  insertUser(user: UserRecord): Promise<void>;
  updateUser(user: UserRecord): Promise<void>;

  insertRefreshToken(token: RefreshTokenRecord): Promise<void>;
  findRefreshTokenByHash(hash: string): Promise<RefreshTokenRecord | null>;
  revokeRefreshToken(id: string, at: number): Promise<void>;
  revokeAllRefreshTokensForUser(userId: string, at: number): Promise<void>;

  insertOtp(otp: Omit<OtpRecord, 'id'>): Promise<void>;
  findLatestActiveOtp(email: string, now: number): Promise<OtpRecord | null>;
  updateOtp(otp: OtpRecord): Promise<void>;

  consumeRateLimit(bucket: string, limit: number, windowSec: number, now: number): Promise<RateLimitResult>;
}

/** Worker 环境变量与 Secret（wrangler.toml [vars] + `wrangler secret put`）。 */
export interface Env {
  DB: D1DatabaseLike;
  /** Google OAuth Web Client ID，同时用于校验 ID Token 的 aud。 */
  GOOGLE_CLIENT_ID?: string;
  /** Apple Service ID（Web 端 Sign in with Apple 的 client_id），同时用于校验 id_token 的 aud。 */
  APPLE_CLIENT_ID?: string;
  /** 微信开放平台网站应用 AppID（公开值，通过 /v1/auth/config 下发）。 */
  WECHAT_APP_ID?: string;
  /** 微信开放平台网站应用 AppSecret（secret，仅服务端换码使用）。 */
  WECHAT_APP_SECRET?: string;
  /** HS256 签名密钥；Go 后端需配置同一个值以校验本服务签发的 JWT。 */
  JWT_SECRET?: string;
  /** PKCS#8 PEM（EC P-256）；配置后使用 ES256。 */
  JWT_PRIVATE_KEY?: string;
  /** 允许跨域访问本服务的站点来源，逗号分隔。 */
  ALLOWED_ORIGINS?: string;
  /** 访问令牌有效期（秒），默认 3600。 */
  ACCESS_TTL_SECONDS?: string;
  /** 刷新令牌有效期（秒），默认 30 天。 */
  REFRESH_TTL_SECONDS?: string;
  /** Cloudflare Turnstile 服务端密钥；留空表示本地开发跳过人机校验。 */
  TURNSTILE_SECRET?: string;
  /** 前端公开展示的 Turnstile Site Key，通过 /v1/auth/config 下发。 */
  TURNSTILE_SITE_KEY?: string;
  /** Resend API Key 与发件人；未配置时验证码接口返回 503。 */
  RESEND_API_KEY?: string;
  RESEND_FROM?: string;
  /** 邮箱验证码登录开关（"true" 时开放）。 */
  ENABLE_EMAIL_OTP?: string;
  /** 官网地址，用于邮件模板里的链接。 */
  APP_URL?: string;
  /** 可选 OTP 哈希胡椒；缺省时回退到 JWT_SECRET。 */
  OTP_PEPPER?: string;
}

export interface AuthConfig {
  googleClientId: string;
  appleClientId: string;
  wechatAppId: string;
  wechatAppSecret: string;
  jwtSecret: string;
  /** PKCS#8 PEM（EC P-256）。配置后使用 ES256 签名并通过 /v1/auth/keys 下发公钥。 */
  jwtPrivateKeyPem?: string;
  allowedOrigins: string[];
  accessTtlSec: number;
  refreshTtlSec: number;
  turnstileSecret: string;
  turnstileSiteKey: string;
  resendApiKey: string;
  resendFrom: string;
  emailOtpEnabled: boolean;
  appUrl: string;
  otpPepper: string;
}

/** 仅声明本服务实际用到的 D1 接口，避免引入 @cloudflare/workers-types 依赖。 */
export interface D1ResultLike<T = Record<string, unknown>> {
  results?: T[];
  success: boolean;
  meta?: { changes?: number };
}

export interface D1PreparedStatementLike {
  bind(...values: unknown[]): D1PreparedStatementLike;
  first<T = Record<string, unknown>>(colName?: string): Promise<T | null>;
  all<T = Record<string, unknown>>(): Promise<D1ResultLike<T>>;
  run(): Promise<D1ResultLike>;
}

export interface D1DatabaseLike {
  prepare(query: string): D1PreparedStatementLike;
  batch(statements: D1PreparedStatementLike[]): Promise<D1ResultLike[]>;
}