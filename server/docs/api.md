# WeaveClip API 文档

Base URL: `/api`

## 通用约定

- 请求体/响应体均为 JSON。
- 成功响应直接返回数据体，不加外层 `success/data` 信封。
- 失败响应统一结构：`{ "success": false, "code": "...", "message": "...", "request_id": "uuid" }`。
- `DELETE` 成功返回 `204 No Content`。
- 所有受保护端点需在 `Authorization: Bearer <token>` 中携带 JWT。
- 文档定位（2026-09-19 v1.1）：本文件为接口契约，列出已实现端点；后续新增端点同步在此登记并在文末变更记录注明。

## 公开端点

### `GET /api/health`

健康检查。

响应 200：
```json
{
  "status": "ok",
  "time": "2025-01-01T00:00:00Z"
}
```

### `GET /api/health?deep=true`

深度健康检查（含 DB/Redis/MinIO 探测）。

响应 200：
```json
{
  "status": "ok",
  "time": "2025-01-01T00:00:00Z",
  "db": "ok",
  "redis": "ok",
  "minio": "ok"
}
```

### `POST /api/auth/register`

注册新用户。

请求体：
```json
{
  "email": "user@example.com",
  "password": "SecurePass123",
  "name": "User Name"
}
```

响应 201：
```json
{
  "user": {
    "id": 1,
    "email": "user@example.com",
    "name": "User Name",
    "createdAt": "2025-01-01T00:00:00Z",
    "updatedAt": "2025-01-01T00:00:00Z"
  }
}
```

错误 400：
```json
{
  "success": false,
  "code": "VALIDATION_ERROR",
  "message": "invalid email format",
  "request_id": "uuid"
}
```

### `POST /api/auth/login`

登录获取 JWT。

请求体：
```json
{
  "email": "user@example.com",
  "password": "SecurePass123"
}
```

响应 200：
```json
{
  "token": "eyJhbGciOi...",
  "user": { "id": 1, "email": "user@example.com", "name": "User Name" }
}
```

错误 401：
```json
{
  "success": false,
  "code": "UNAUTHORIZED",
  "message": "invalid email or password",
  "request_id": "uuid"
}
```

### `GET /api/auth/me`

获取当前用户信息（需 JWT）。

响应 200：
```json
{
  "user": { "id": 1, "email": "user@example.com", "name": "User Name" }
}
```

## 受保护端点（需 Bearer Token）

### `GET /api/settings/ai`

读取当前用户的 BYOK 模型配置。密钥只返回脱敏值。响应同时包含扁平字段（`kind` / `baseUrl` / `apiKey` / `model`）与嵌套 `setting`，兼容网页设置面板。

该配置按用户解析后同时用于：对话剪辑 `/chat`（harness 工具调用）、一句话生成 `/generate`、四幕大纲 `/ai/outline`，以及 OpenAI 兼容类型下的 Whisper 转写（生成前补转写、`/analyze` 分析任务按项目属主解析）。未配置或类型不适用时回退服务端环境变量（`OPENAI_*` / `ANTHROPIC_*`）。

### `PUT /api/settings/ai`

保存 BYOK 配置。请求体：`{ "kind": "openai"|"anthropic", "baseUrl": "...", "apiKey": "...", "model": "..." }`。`apiKey` 留空表示沿用已保存密钥。

### `GET /api/projects`

获取当前用户项目列表。

响应 200：
```json
{
  "projects": [
    {
      "id": 1,
      "userId": 1,
      "name": "My Video",
      "status": "draft",
      "duration": 45,
      "aspectRatio": "9:16",
      "style": "cinematic",
      "createdAt": "2025-01-01T00:00:00Z",
      "updatedAt": "2025-01-01T00:00:00Z"
    }
  ]
}
```

### `POST /api/projects`

创建项目。

请求体：
```json
{
  "name": "My Video",
  "duration": 45,
  "aspectRatio": "9:16",
  "style": "cinematic"
}
```

响应 201：
```json
{
  "project": { "id": 1, "userId": 1, "name": "My Video", "status": "draft", ... }
}
```

### `GET /api/projects/:id`

获取项目详情。

响应 200：
```json
{
  "project": { "id": 1, "userId": 1, "name": "My Video", ... }
}
```

错误 404：
```json
{
  "success": false,
  "code": "NOT_FOUND",
  "message": "project not found",
  "request_id": "uuid"
}
```

### `PATCH /api/projects/:id`

部分更新项目（2026-09-19 已由 main 分支实现，对应工单 B08）：仅更新请求体中出现的非空字段，未提供的字段保持不变。

请求体（所有字段可选）：
```json
{
  "name": "Renamed Video",
  "duration": 30,
  "aspectRatio": "16:9",
  "style": "energetic"
}
```

响应 200：
```json
{
  "project": { "id": 1, "userId": 1, "name": "Renamed Video", "status": "draft", ... }
}
```

错误 404：项目不存在；403 `FORBIDDEN`：非属主访问；不可变字段（如 `userId`）被忽略。

### `DELETE /api/projects/:id`

删除项目。

响应 204：无内容

### `GET /api/projects/:id/assets`

获取项目资产列表。

响应 200：
```json
{
  "assets": [
    {
      "id": 1,
      "projectId": 1,
      "type": "video",
      "storagePath": "/mock/nyc_bridge.mp4",
      "fileName": "nyc_bridge.mp4",
      "fileSize": 52428800,
      "duration": 15.2,
      "width": 1920,
      "height": 1080,
      "createdAt": "2025-01-01T00:00:00Z"
    }
  ]
}
```

### `POST /api/projects/:id/assets`

注册资产元数据（**mock/调试用途**。2026-09-19 裁定 D1：真实文件上传一律走下方 presign/confirm 两步契约，本端点不作为真实上传路径）。

请求体：
```json
{
  "type": "video",
  "storagePath": "/mock/a.mp4",
  "fileName": "a.mp4",
  "fileSize": 1024,
  "duration": 10.5,
  "width": 1920,
  "height": 1080
}
```

响应 201：
```json
{
  "asset": { "id": 1, "projectId": 1, "type": "video", "fileName": "a.mp4", ... }
}
```

### `POST /api/projects/:id/assets/presign`

生成预签名上传 URL（素材直传第一步，2026-09-19 裁定 D1）。服务端生成受控 `storageKey` 并预创建 asset 记录。

请求体：
```json
{
  "fileName": "travel_clip.mp4",
  "fileSize": 52428800,
  "type": "video"
}
```

响应 201：
```json
{
  "uploadUrl": "https://minio.local/weaveclip/projects/1/assets/2/travel_clip.mp4?X-Amz-Signature=...",
  "assetId": 2
}
```

客户端凭 `uploadUrl` 以 `PUT` 直传文件到对象存储，完成后调用 confirm。

错误 400 `VALIDATION_ERROR`：`type` 不在 `video/audio/image` 白名单或 `fileSize` 超限；404：项目不存在；403：非属主访问。

### `POST /api/projects/:id/assets/confirm`

确认上传完成（素材直传第二步，2026-09-19 裁定 D1）。服务端校验对象存在与大小上限（500MB）后落库，并触发元数据提取（ffprobe）与缩略图生成（ffmpeg）。

请求体：
```json
{
  "assetId": 2,
  "storagePath": "projects/1/assets/2/travel_clip.mp4"
}
```

响应 201：
```json
{
  "asset": { "id": 2, "projectId": 1, "type": "video", "fileName": "travel_clip.mp4", "storagePath": "projects/1/assets/2/travel_clip.mp4", ... }
}
```

错误 404：对象不存在或 `assetId` 无效；400 `VALIDATION_ERROR`：文件大小超上限。

### `GET /api/assets/:id`

获取资产详情。

响应 200：
```json
{
  "asset": { "id": 1, "projectId": 1, "type": "video", "fileName": "a.mp4", ... }
}
```

错误 404：
```json
{
  "success": false,
  "code": "NOT_FOUND",
  "message": "asset not found",
  "request_id": "uuid"
}
```

### `DELETE /api/assets/:id`

删除资产。

响应 204：无内容

### `GET /api/projects/:id/timeline`

获取项目时间线（2026-09-19 裁定 D3：timelines 多版本设计，每次 PUT 产生新版本行）。`?version=` 可选，缺省返回最新版本。

查询参数：
- `version`（可选）：指定版本号，缺省为最新版本。

响应 200：
```json
{
  "timeline": {
    "id": 1,
    "projectId": 1,
    "version": 3,
    "createdAt": "2025-01-01T00:00:00Z",
    "timelineJson": {
      "version": "1.0",
      "duration": 45,
      "fps": 30,
      "width": 1080,
      "height": 1920,
      "tracks": [ ... ]
    }
  }
}
```

`timelineJson` 为 Video DSL JSON，类型定义见 doc/development-plan.md §10。

错误 404：项目不存在或尚无任何版本。

### `PUT /api/projects/:id/timeline`

保存时间线（2026-09-19 裁定 D3）：服务端校验后插入新版本行，version 递增，不覆盖历史版本。

请求体（Video DSL JSON）：
```json
{
  "version": "1.0",
  "duration": 45,
  "fps": 30,
  "width": 1080,
  "height": 1920,
  "tracks": [ ... ]
}
```

响应 201：
```json
{
  "timeline": { "id": 2, "projectId": 1, "version": 4, "createdAt": "2025-01-01T00:00:00Z" }
}
```

错误 422 `UNPROCESSABLE_ENTITY`：DSL 结构校验不通过；404：项目不存在。

### `POST /api/projects/:id/analyze`

提交素材分析任务（异步）。

请求体：
```json
{
  "assetIds": [1, 2]
}
```

响应 202：
```json
{
  "analysisId": 1,
  "status": "pending"
}
```

错误 422 `UNPROCESSABLE_ENTITY`：`assetIds` 为空或项目下无可分析素材；404：项目不存在。

### `GET /api/projects/:id/analysis`

查询素材分析进度与结果。`?analysisId=` 可选，缺省返回最近一次分析。

响应 200（进行中）：
```json
{
  "status": "processing",
  "progress": 40
}
```

响应 200（已完成）：
```json
{
  "status": "completed",
  "progress": 100,
  "results": {
    "clipsAnalyzed": 24,
    "speakersDetected": 18,
    "transcriptGenerated": true,
    "scenesIdentified": true,
    "bestMomentsFound": true,
    "summary": {
      "strongMoments": 8,
      "talkingHead": 5,
      "bRoll": 12,
      "duplicates": 3
    }
  }
}
```

### `POST /api/projects/:id/generate`

提交 AI 生成任务（一句话生成第一版时间线，异步执行）。

请求体：
```json
{
  "prompt": "Create a 45-second energetic NYC travel vlog",
  "answers": { "style": "cinematic" }
}
```

`answers` 可选：当上一次生成返回 `need_input` 时，客户端携带对追问的回答重新 POST 本端点。

响应 202：
```json
{
  "generationId": 1,
  "status": "pending"
}
```

错误 422 `UNPROCESSABLE_ENTITY`：项目下无素材；404：项目不存在。

### `GET /api/generations/:id`

查询生成任务状态与结果。`status` 取值：`pending` / `parsing` / `planning` / `generating` / `need_input` / `completed` / `failed`。

响应 200（需求模糊，待用户补充）：
```json
{
  "status": "need_input",
  "questions": [
    { "id": "style", "question": "你想要哪种整体风格？", "options": ["cinematic", "energetic", "storytelling"] }
  ]
}
```

响应 200（已完成）：
```json
{
  "status": "completed",
  "timeline": { "duration": 45, "fps": 30, "width": 1080, "height": 1920, "tracks": [ ... ] }
}
```

响应 200（失败）：
```json
{
  "status": "failed",
  "error": "LLM output failed timeline validation"
}
```

### `POST /api/projects/:id/chat`

AI 对话式修改时间线（同步返回）。服务端将返回的 operations 应用到当前时间线并落库新版本，同时写入 edits 编辑记录。

请求体：
```json
{
  "message": "Make the first five seconds more energetic",
  "selectedClipId": "clip_01"
}
```

`selectedClipId` 可选：传入时 AI 仅针对选中片段做上下文感知修改。

响应 200：
```json
{
  "message": "I replaced the opening with a faster sequence. Shortened from 12.4s to 7.8s.",
  "operations": [
    { "operation": "replace", "clipId": "clip_01", "assetId": "asset_08" },
    { "operation": "trim", "clipId": "clip_02", "start": 0, "end": 7.8 }
  ],
  "timeline": { ... }
}
```

`operations` 数组元素为 EditingOperation，类型定义见 doc/development-plan.md §10.2。

### `POST /api/projects/:id/render`

提交渲染导出任务（异步），以项目最新时间线为渲染对象。

请求体：
```json
{
  "format": "mp4",
  "resolution": "1080x1920",
  "fps": 30,
  "quality": "mid",
  "mode": "fast"
}
```

- `quality`：`high | mid（默认）| low`，仅作用于快速（FFmpeg）管线。
- `mode`（WO17 双渲染模式）：`fast`（默认，Go + FFmpeg）| `effects`（OpenFilm 浏览器逐帧渲染，支持网页动效；同一份时间线 DSL，导出为 OpenFilm Protocol 0.1 工程后渲染）。缺省/空串按 `fast`。
- `mode` 非法 → 400；`effects` 但 worker 侧渲染器不可用（未安装 effects-renderer 依赖 / chromium-headless-shell）→ 503 `EFFECTS_RENDERER_UNAVAILABLE`，**不静默回退**快速模式。

响应 202：
```json
{
  "renderId": 1,
  "status": "pending",
  "mode": "fast"
}
```

### `GET /api/renders/:id`

查询渲染任务状态与产物。

响应 200（进行中）：
```json
{
  "status": "processing",
  "progress": 45
}
```

响应 200（已完成）：
```json
{
  "status": "completed",
  "progress": 100,
  "mode": "effects",
  "downloadUrl": "https://minio.local/weaveclip/renders/1/output.mp4",
  "warnings": [
    "clip \"c1\": audio denoise is a fast-mode (FFmpeg) feature and is not applied in effects mode"
  ]
}
```

- `mode`：本次渲染实际使用的引擎（`fast | effects`）。
- `warnings`：引擎能力边界告警数组（可为 null）。快速模式列出被忽略的转场/动画/特效名；特效模式列出未应用的快速模式独有参数（降噪/补帧/保调）、字幕 ASS 动画、画质档位说明、画幅比例差异与 OpenFilm 渲染提示。**逐条列出，不静默丢弃**。

失败时 `status=failed` 并附 `error` 字段；实时进度推送另见下方 WebSocket 端点。

## WebSocket 端点

### `GET /ws/render/:renderId`

渲染进度实时推送（2026-09-19 裁定 D2：进度属于某次渲染任务，路径参数为 `renderId`）。

- 握手：`GET /ws/render/:renderId?token=<JWT>`。浏览器 WebSocket 握手无法携带 `Authorization` 头，统一使用 `?token=` 查询参数鉴权；未带 token 或 token 无效时握手被拒。
- 服务端推送三种 JSON 消息：

```json
{ "type": "progress", "data": { "percent": 45, "stage": "concatenating clips" } }
{ "type": "completed", "data": { "downloadUrl": "https://s3.../render/xxx.mp4", "fileSize": 15728640, "mode": "effects", "warnings": ["..."], "renderSeconds": 13.4 } }
{ "type": "error", "data": { "message": "FFmpeg error: ..." } }
```

- 断线重连后可轮询 `GET /api/renders/:id` 兜底。

## 云端模板

模板分内置模板（服务启动时幂等写入 6 套）与用户自建模板；均为登录后端点。

### `GET /api/templates`
返回内置模板 + 当前用户自建模板（内置在前，按 `sortOrder` 排序）。

响应 200：
```json
{
  "templates": [
    {
      "id": 1,
      "key": "food-beat",
      "title": "爆款美食卡点模板",
      "description": "食材特写 + 出餐瞬间踩鼓点，暖色调，字幕突出菜名与价格",
      "prompt": "把素材剪成美食探店卡点混剪：……",
      "category": "food",
      "aspectRatio": "16:9",
      "durationSec": 15,
      "coverUrl": "/samples/food.jpg",
      "usesCount": 124000,
      "builtin": true,
      "sortOrder": 1,
      "createdAt": "2027-01-01T00:00:00Z",
      "updatedAt": "2027-01-01T00:00:00Z"
    }
  ]
}
```

### `POST /api/templates`
创建用户自定义模板（`builtin=false`，归属当前用户）。

请求体：`{ "title": "必填，≤120 字", "prompt": "必填，≤2000 字", "description"?: "≤500 字", "category"?: "≤32 字，默认 custom", "aspectRatio"?: "16:9|9:16|1:1，默认 16:9", "durationSec"?: 3~600，默认 15, "coverUrl"?: "以 / 或 http(s):// 开头，≤512 字" }`

响应 201：`{ "template": { ... } }`；入参非法返回 400（`message` 包含具体原因）。

### `DELETE /api/templates/:id`
仅可删除本人创建的自定义模板，成功返回 204；内置模板、他人模板或不存在均返回 404。

## 支付（Billing）

套餐目录与下单基于 Stripe Checkout。未配置 `STRIPE_SECRET_KEY` 时套餐/订阅/订单查询仍可用，`POST /api/billing/checkout` 返回 503 `BILLING_NOT_CONFIGURED`。

### `GET /api/billing/plans`（公开）
响应 200：
```json
{
  "plans": [
    { "id": "free", "name": "免费版", "priceCents": 0, "currency": "cny", "interval": "", "features": ["1080P 导出"], "purchasable": false },
    { "id": "pro-monthly", "name": "Pro 月付", "priceCents": 2900, "currency": "cny", "interval": "month", "features": ["4K 导出"], "purchasable": true },
    { "id": "pro-yearly", "name": "Pro 年付", "priceCents": 19900, "currency": "cny", "interval": "year", "features": ["4K 导出"], "purchasable": true }
  ],
  "stripeConfigured": false
}
```

### `POST /api/billing/checkout`（鉴权）
请求体：`{ "planId": "pro-monthly" }`

响应 201：
```json
{
  "order": { "id": 1, "orderNo": "wc_xxxxxxxx", "planId": "pro-monthly", "amountCents": 2900, "currency": "cny", "status": "pending", "checkoutUrl": "https://checkout.stripe.com/c/pay/..." },
  "checkoutUrl": "https://checkout.stripe.com/c/pay/..."
}
```
- 未知/不可购买套餐 → 400；未配置 Stripe → 503 `BILLING_NOT_CONFIGURED`；Stripe 下单失败 → 502 `PAYMENT_PROVIDER_ERROR`（订单记录置为 `failed`）。

### `POST /api/billing/webhook`（公开，Stripe 调用）
- 必须携带 `Stripe-Signature: t=<unix>,v1=<hex>`：按 Stripe 规范校验 `HMAC-SHA256(secret, "<t>.<payload>")`，时间戳容忍窗口 ±5 分钟。未配置 `STRIPE_WEBHOOK_SECRET` → 503；缺失/不匹配/超窗 → 400 `INVALID_SIGNATURE`。
- 处理事件：
  - `checkout.session.completed`：仅当 `payment_status=paid` 时履约（延迟支付方式等 `async_payment_succeeded`）；
  - `checkout.session.async_payment_succeeded`：履约；
  - `checkout.session.async_payment_failed`：`pending` 订单置 `failed`；
  - `checkout.session.expired`：`pending` 订单置 `canceled`（已支付订单不受影响）；
  - 其他事件忽略并返回 200。
- 履约规则：`amount_total` / `currency` 必须与订单一致，否则 400 `INVALID_EVENT` 且不履约；订单置 `paid` 并记录 `granted_until`；用户 `plan` 更新为该套餐并顺延到期时间（续费从现有到期时间叠加）；同一事件重复投递保持幂等（不重复延长）。找不到订单 → 400 `INVALID_EVENT`。
- 成功响应：`{ "received": true }`。

### `GET /api/billing/subscription`（鉴权）
响应 200：`{ "plan": "free", "planExpiresAt": null }`；已过期的付费套餐对外按 `free` 返回。

### `GET /api/billing/orders`（鉴权）
响应 200：`{ "orders": [ ... ] }`（最新在前）。

## OpenFilm 协议互通（WO16）

与开源项目 [OpenFilm](https://github.com/openfilm/openfilm)（MIT）的 **OpenFilm Protocol 0.1** 工程格式互通：OpenFilm 以 `film.html` 描述影片（`<section>` 为轨道、`<video>/<img>/<audio>` 为片段、`<track kind="captions">` 为字幕），WeaveClip 以时间线 DSL 描述影片。两端点在两种格式之间双向转换，媒体随工程一起流动。

### `POST /api/projects/:id/interchange/openfilm/import`（鉴权）
请求体为 **OpenFilm 工程 zip**（`Content-Type: application/zip`，包含 `film.html` 与其引用的媒体/字幕）或 **单个 `film.html`**（`Content-Type: text/html`）。该路由不受全局 BodyLimit 约束，但上限 1GB；zip 最多 4096 个条目、解压总量 2GB。

处理流程：
1. zip 内被 `film.html` 引用的媒体（按相对路径，找不到时按唯一文件名兜底）写入项目存储并创建为 `ready` 素材（同步执行元数据探针），字幕 VTT 随包读取；
2. 片段映射：`video/img` → `video` 轨、`audio` → `audio` 轨、`<track kind="captions">` → `text` 轨；`#t=in,out` → `trimIn/trimOut`，`at` → `start`，`speed`/`volume`/`muted`、`style` 的 `left/top/width/height` → `scale/posX/posY`，`rotate`/`opacity`、`overrides.fade` → `animIn/animOut: fade`；
3. 转换结果保存为项目时间线的**新版本**（label `openfilm-import`）。

无法对应的部分（`<iframe>` 页面、`speed-curve`、CSS 外观如 `border-radius`、隐藏轨道、禁用片段、非项目素材、任意秒数淡入淡出被固定 0.35s 动画窗近似）**逐条写入 `warnings`**，不静默丢弃；如果没有任何片段可导入，返回 400 而不是生成空时间线。

响应 200：
```json
{
  "import": {
    "version": 7,
    "importedClips": 12,
    "assets": [{ "id": 31, "fileName": "a.mp4", "type": "video", "src": "media/a.mp4" }],
    "warnings": ["clip \"page-1\": OpenFilm feature \"page\" has no WeaveClip equivalent; imported without it"]
  }
}
```

错误：400 `invalid interchange payload: …`（zip 损坏 / 无 `film.html` / 无可播放片段）、404 项目不存在。

### `POST /api/projects/:id/interchange/openfilm/export`（鉴权）
把项目**最新时间线版本**导出为 OpenFilm 工程，响应 `application/zip`（`Content-Disposition: attachment`）：
- `film.html`：字幕轨为第一个 `<section>`（协议规定首节在最上层），视频轨按 WeaveClip 主轨在底、叠加轨在上的顺序倒序输出；`scale/posX/posY` → 舞台盒子，`rotate/opacity` → CSS，`brightness/contrast/effectType` → CSS `filter`，`cutout` → `--of-cutout*`；`animIn/animOut` 的 `fade` → `overrides.fade`，`rise/zoom` → 生成的 `@keyframes`；与下一片段的 `transition` → 相邻片段放入交替 `<section>` 并按渲染编译器同一公式重叠（`min(0.4, 0.4×较短片段)`）+ 淡入淡出，非 `fade` 类转场按交叉淡化近似并告警；
- `subtitles/<track>.vtt`：文本轨 → WebVTT cue（`line:` 由 `position` 换算，`::cue` 近似字体/颜色/字号）；
- `assets/<assetId>-<fileName>`：从对象存储读取的媒体本体（存储中缺失时在 `warnings` 中报告）；
- `README.txt`：转换说明与告警明细。

响应头 `X-WeaveClip-Warnings` 为告警条数。错误：404 项目/时间线不存在，400 时间线结构非法。

## 运维指标

### `GET /api/metrics`
Prometheus 文本格式（`Content-Type: text/plain; version=0.0.4`）。配置 `METRICS_TOKEN` 后需携带 `Authorization: Bearer <token>` 或 `?token=<token>`（否则 401）；未配置时公开。

指标：
- `weaveclip_http_requests_total{method,route,status}`、`weaveclip_http_request_duration_seconds_sum{method,route}`、`weaveclip_http_request_duration_seconds_count{method,route}`（`route` 为 gin 路由模板，未匹配记 `unmatched`）
- `weaveclip_queue_enqueued_total{type}`、`weaveclip_queue_processed_total{type,result}`（`result=ok|failed`）
- `weaveclip_queue_pending|active|scheduled|retry{type}`（真实模式来自 asynq Inspector，mock/单机模式 `active` 为内联在途任务数）
- `weaveclip_process_uptime_seconds`、`weaveclip_goroutines`

## 常见错误码

| code | http status | 说明 |
|------|-------------|------|
| `VALIDATION_ERROR` | 400 | 参数校验失败 |
| `UNPROCESSABLE_ENTITY` | 422 | 请求语义不满足（DSL 校验不通过、无待分析/生成素材等） |
| `UNAUTHORIZED` | 401 | 未认证或 token 无效 |
| `FORBIDDEN` | 403 | 无权限访问资源 |
| `NOT_FOUND` | 404 | 资源不存在 |
| `CONFLICT` | 409 | 资源冲突（如乐观锁版本不一致） |
| `INTERNAL_ERROR` | 500 | 服务器内部错误 |
| `BILLING_NOT_CONFIGURED` | 503 | 支付 / Webhook 密钥未配置 |
| `EFFECTS_RENDERER_UNAVAILABLE` | 503 | 特效模式渲染器不可用（effects-renderer 依赖 / chromium-headless-shell 未安装）；请改用快速模式或安装依赖 |
| `PAYMENT_PROVIDER_ERROR` | 502 | Stripe 下单失败 |
| `INVALID_SIGNATURE` | 400 | Webhook `Stripe-Signature` 校验失败 |
| `INVALID_EVENT` | 400 | Webhook 事件负载非法，或金额/币种/套餐与订单不匹配 |

## 前端联调开关

- `VITE_API_MODE=mock`（默认）：前端走本地 Mock 数据，不请求后端。
- `VITE_API_MODE=real`：前端使用真实 API。

后端 Mock 开关：
- `MOCK_MODE=true`：启用后端 Mock 降级。
- `MOCK_MODE=false` 或未设置：DB 连接失败直接启动失败。

## 变更记录

| 日期 | 版本 | 变更内容 |
|---|---|---|
| 2026-09-19 | v1.1 | 更新为目标契约：补齐 PATCH /projects/:id、素材 presign/confirm、timeline 版本化 GET/PUT、analyze/analysis、generate/generations（含 need_input 追问）、chat、render/renders 与 WebSocket 渲染进度端点契约；按 D1 注明单步素材注册为 mock/调试用途；按 D2 统一 WS 路径参数为 :renderId；路径参数统一为 :id；错误码表新增 422。 |
| 2027-01-01 | v1.2 | 补记已实现端点：`GET/PUT /api/settings/ai`（BYOK，响应同时提供扁平字段与 `setting`）、`GET /api/assets/:id/stream`、`GET /api/projects/:id/timeline/versions`、`GET /api/renders/:id/download`、chat `dryRun`/`stream` SSE、generate 的 `aspectRatio`/`durationSec`/`autoCaption`/`autoMusic`。分析任务额外写入 `beats` 与 `multicam`；渲染默认启用 -14 LUFS 响度归一。 |
| 2027-01-01 | v1.3 | BYOK 由仅对话扩展到 `/generate`、`/ai/outline` 与 Whisper 转写（生成 / `/analyze`）；DSL 片段新增 `effectType`（`vivid`/`mono`/`vintage`，渲染生效）；主轨 `params.opacity`、`params.cutout` 与 `animIn`/`animOut` 的 `rise`/`zoom` 进入 FFmpeg 成片；字幕 `style.animation` 支持 `fadeIn`/`pop`/`typewriter`。 |
| 2027-01-02 | v1.5 | 新增 OpenFilm 协议互通端点（`POST /api/projects/:id/interchange/openfilm/import|export`）：OpenFilm 工程 zip / `film.html` 导入为时间线新版本（媒体入库为素材、字幕转文本轨、无法对应项逐条告警），最新时间线导出为含 `film.html` + 字幕 + 媒体的 OpenFilm 工程 zip；导入路由豁免全局 BodyLimit（自行限制 1GB）。 |
| 2027-01-01 | v1.4 | 新增云端模板端点（`GET/POST/DELETE /api/templates`）；新增支付端点（`GET /api/billing/plans`、`POST /api/billing/checkout`、`POST /api/billing/webhook`、`GET /api/billing/subscription|orders`）；新增 `GET /api/metrics` 运维指标与对应错误码。 |
| 2027-01-02 | v1.6 | 双渲染模式（WO17）：`POST /api/projects/:id/render` 新增 `mode`（`fast` 默认 / `effects`）与 `quality` 契约说明；渲染行与 WS completed 消息新增 `mode` / `warnings`（特效模式附 `renderSeconds`）；新增 503 `EFFECTS_RENDERER_UNAVAILABLE`（特效渲染器不可用明确失败，不静默回退）；非法 mode → 400。 |
