# WeaveClip Auth Worker · 统一身份认证微服务

官网（Landing）与软件本体（编辑器 / 桌面端）共用的一套身份认证服务：**Cloudflare Worker + D1**，零运行时依赖（JWT 使用 Web Crypto 实现 HS256，Google ID Token 通过 Google JWKS 做 RS256 验签）。

- 当前仅开放 **Google 注册 / 登录** 与 **演示账号一键登录**
- Apple / 邮箱验证码 / 微信等入口在前端保留但禁用（标“即将开放”）；邮箱验证码接口与 Resend 发送链路已就绪，`ENABLE_EMAIL_OTP=true` 即可启用
- Turnstile 人机验证（未配置 Site Key/Secret 时自动跳过，便于本地开发）

## 目录

```text
auth-worker/
├── wrangler.toml          # Worker + D1 绑定与公开 vars
├── migrations/0001_init.sql
└── src/
    ├── index.ts           # fetch 路由入口 + CORS / body 大小限制
    ├── handlers.ts        # 各端点处理逻辑
    ├── google.ts          # Google ID Token（RS256 / JWKS）校验
    ├── turnstile.ts       # Turnstile siteverify
    ├── resend.ts          # Resend 邮箱验证码发送
    ├── crypto.ts          # HS256 JWT 签发/验签、随机串、OTP 哈希
    ├── store.ts           # D1 存储层（用户、refresh 会话、限流计数）
    ├── memory-store.ts    # 单测用内存实现
    └── *.test.ts          # Node 原生测试（strip-types）
```

## 端点

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/health` | 健康检查 |
| GET | `/v1/auth/keys` | JWKS：配置 `JWT_PRIVATE_KEY` 后返回 ES256 公钥（Go 后端 / 桌面端只持有公钥即可验签） |
| GET | `/v1/auth/config` | 下发前端公开配置：`googleClientId`、`turnstileSiteKey`、`emailOtpEnabled` |
| POST | `/v1/auth/google` | `{ credential, turnstileToken? }` → 校验 Google ID Token，按 `sub` 查找/创建用户，签发会话 |
| POST | `/v1/auth/demo` | `{ turnstileToken? }` → 演示账号一键登录（`role=demo`，`demo@weaveclip.dev`） |
| POST | `/v1/auth/email/otp` | `{ email, turnstileToken? }` → 发送 6 位邮箱验证码（需 `ENABLE_EMAIL_OTP=true`） |
| POST | `/v1/auth/email/verify` | `{ email, code, turnstileToken? }` → 校验验证码并签发会话 |
| POST | `/v1/auth/refresh` | `{ refreshToken }` → 轮换 refresh token；复用已撤销 token 会吊销该用户全部会话 |
| POST | `/v1/auth/logout` | `{ refreshToken }` → 撤销当前会话 |
| GET | `/v1/auth/me` | `Authorization: Bearer <access>` → 当前用户信息 |

统一错误格式：`{ "error": { "code": "...", "message": "..." } }`。

### Token 约定（与 Go 后端共用）

- 算法：配置 `JWT_PRIVATE_KEY` 后为 `ES256`（带 `kid`），否则本地开发回退 `HS256`；`iss = weaveclip-auth`，`aud = weaveclip`
- payload：`sub`、`email`、`name`、`avatar`、`role`（`user` / `demo`）、`provider`（`google` / `demo` / `email`）、`jti`、`iat`、`exp`
- access token 有效期默认 1 小时；refresh token 30 天、每次刷新轮换并落 D1
- Worker 的 `JWT_SECRET` 必须与 Go 后端 `JWT_SECRET` 一致（≥ 32 位）

## 本地开发

```bash
cd auth-worker

# 1. 创建 D1 数据库，把输出的 database_id 填入 wrangler.toml
npx wrangler d1 create weaveclip-auth

# 2. 执行迁移（本地 / 线上）
npx wrangler d1 migrations apply weaveclip-auth --local
npx wrangler d1 migrations apply weaveclip-auth --remote

# 3. 配置本地密钥
cp .dev.vars.example .dev.vars
# 编辑 .dev.vars 填入 JWT_SECRET / GOOGLE_CLIENT_ID / TURNSTILE_* / RESEND_*

# 4. 启动本地 Worker（默认 http://localhost:8787）
npx wrangler dev
```

前端联调：在 `web/.env.local` 中设置

```bash
VITE_API_MODE=real
VITE_AUTH_API_BASE=http://localhost:8787
# 可选：官网登录后的网页演示版
VITE_WEB_DEMO=true
```

## 运行测试

```bash
cd auth-worker
node --experimental-strip-types --test src/*.test.ts
```

17 个用例覆盖：ES256 签发/验签与防降级、健康检查与配置、CORS、演示账号登录、Google 新建 / 复用 / 按邮箱关联、错误码、Turnstile 与限流（失败也消耗配额，超限返回 429）、邮箱验证码全流程、refresh 轮换 / 重放吊销 / 过期 / 登出、`/me`、请求体过大 413、非法 JSON 400、未知路由 404。

## 生产部署

```bash
cd auth-worker

# 1. 写入 Secrets（不要提交到仓库）
node scripts/gen-keys.mjs --out ./.keys      # 生成 ES256 密钥对（推荐）
npx wrangler secret put JWT_PRIVATE_KEY < ./.keys/jwt-private.pem   # Worker 用私钥签发 ES256
# 公钥 ./.keys/jwt-public.pem 配置到 Go 后端 CF_AUTH_PUBLIC_KEY_PEM；桌面端内置同一公钥
npx wrangler secret put JWT_SECRET          # 仅在未配置私钥（HS256 回退）时需要，>=32 位且与 Go 后端一致
npx wrangler secret put TURNSTILE_SECRET    # Cloudflare Turnstile 服务端密钥
npx wrangler secret put RESEND_API_KEY      # 启用邮箱验证码时需要
npx wrangler secret put RESEND_FROM         # 例如 "WeaveClip <no-reply@auth.yourdomain.com>"
npx wrangler secret put OTP_PEPPER          # 可选，验证码哈希胡椒（缺省回退 JWT_SECRET）

# 2. 在 wrangler.toml 的 [vars] 中配置公开值
#    GOOGLE_CLIENT_ID / TURNSTILE_SITE_KEY / ALLOWED_ORIGINS / APP_URL / ENABLE_EMAIL_OTP

# 3. 部署
npx wrangler deploy
```

### 第三方配置清单

| 配置 | 位置 | 说明 |
| --- | --- | --- |
| D1 `database_id` | `wrangler.toml` | `npx wrangler d1 create weaveclip-auth` 后替换占位符，并执行远程迁移 |
| Google OAuth Client ID | `[vars] GOOGLE_CLIENT_ID` | Google Cloud Console → Credentials → OAuth 2.0 Web Client；**Authorized JavaScript origins** 添加官网域名、`http://localhost:3000`、`http://localhost:4173`；无需 Client Secret（Worker 只验证 ID Token） |
| Turnstile Site Key / Secret | `[vars]` / secret | Cloudflare Dashboard → Turnstile → 新建站点；把官网域名加入 hostname |
| Resend API Key / From | secrets | 发件域名需在 Resend 完成验证；`ENABLE_EMAIL_OTP=true` 后开放邮箱验证码 |
| `ALLOWED_ORIGINS` | `[vars]` | 逗号分隔的前端来源白名单（CORS），包含官网正式域名与本地开发地址 |
| `APP_URL` | `[vars]` | 官网正式地址，用于生成邮件等场景链接 |
| `JWT_PRIVATE_KEY` | secret | **推荐**。ES256 私钥（PKCS#8 PEM），`node scripts/gen-keys.mjs` 生成；配置后 Worker 用 ES256 签名，并拒绝 HS256 令牌（防降级） |
| `CF_AUTH_PUBLIC_KEY_PEM` | Go / 桌面端 | 对应公钥（SPKI PEM）。也可改用 `CF_AUTH_JWKS_URL=<worker>/v1/auth/keys` 远程获取。桌面端（`APP_ENV=desktop`）只内置公钥，禁止 HS256 回退 |
| `JWT_SECRET` | secret | 仅 HS256 回退模式（本地开发）使用，>=32 位且与 Go 后端一致 |

## Go 后端桥接

Go 后端在 `AUTH_MODE=cloudflare` 时：

- 不再注册本地 `/api/auth/register`、`/api/auth/login`；
- `Auth()` / `WSQueryAuth()` 中间件校验 Worker 签发的 JWT（ES256 或 HS256 回退 / `iss=weaveclip-auth` / `aud=weaveclip` / 必须含 `exp` 与字符串 `sub`，如 `usr_…` / `demo-user-0001`）；
- 按 `cf_sub` 查找本地用户，不存在时按邮箱关联已有账号或新建（`role` 仅接受 `demo` / `user`），再把请求映射为本地 `uint user_id`。

```bash
# Go 侧环境变量
export AUTH_MODE=cloudflare
export JWT_SECRET=<与 Worker 相同的密钥>
```

本地无 Worker 时保持默认 `AUTH_MODE=local` 即可继续使用旧的邮箱密码登录。