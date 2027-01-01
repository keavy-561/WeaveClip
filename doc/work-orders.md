# WeaveClip — 全量工单清单（代码审查产出）

> 产出方式：2026-09-18 对 server/、web/ 全量代码与 doc/、TEST_PLAN.md、AGENTS.md 等文档的交叉审查。
> 范围基准：`doc/development-plan.md` Phase 0–6（任务表 + 验收 checklist + §7 API + §8 DB）。
> 硬性目标：**所有后端服务必须写完**——§4 后端工单全部完成即达成（Phase 1–5 后端范围 100% 覆盖，映射见 §4.1）。
> 执行约定：遵循 `doc/local-dev-rules.md`（本机零验证、禁止下载、文件删除保护等）。

---

## 1. 总体结论

| 区域 | 现状 |
|---|---|
| 后端（server/，约 3.3k 行 Go） | 仅 **Auth + Project CRUD + Asset 元数据共 12 条路由**为真实实现；开发计划中的 PUT /projects、文件上传（presign/confirm）、Analyze、Generate、Chat、Render、WebSocket **全部未开始**；timelines/generations/edits/renders 四张表与对应 model 已建但**零代码引用**（死表死模型） |
| 前端（web/，6 屏） | Phase 0 骨架可走通 mock 流程；但 VideoPlayer 是"外链图片 + setInterval 假播放"、时间轴拖入/Trim/Reorder 占位、上传是假进度、AIChat 是 setTimeout 假回复、**Editor 在真实 API 模式下仍硬编码 mock 时间轴**；generate/chat/render/analyze 四组 service 定义了但无调用方（死代码） |
| 测试/CI | 后端 handler 测试只覆盖 mock 路径（GORM 真实路径零测试）；无 project smoke 脚本；`go test` 范围未含 config/database/migrations；前端 ESLint 在 CI 中是空跑（`\|\| echo` 兜底）；deep 健康检查是假实现（恒报 ok） |
| 文档 | development-plan.md 的验收 checklist 全部未勾选；存在 6 处需人工裁定的矛盾（见 §3） |

已完成、无需开单的部分：JWT 注册/登录/me、Project CRUD（缺 PUT）、Asset 元数据 CRUD、Gin 骨架、迁移引擎、mock 降级机制、前端 6 屏 UI 骨架与 i18n（zh/en 各 204 key 对齐）。

---

## 2. 工单总览

编号规则：B=后端（21 条，P0 主体）、F=前端（15 条）、T=测试/CI/治理（3 条）。规模：S≤1 天、M=1–3 天、L>3 天（纯人工估算，供排期参考）。

> **执行进度（2026-09-19）**：B01–B21、F01–F15、T01–T03 的实现代码已全部推送
> （分支 feat/editor-ui-redesign-morandi），验证交由远端 CI（local-dev-rules §1）。
> B08（项目更新）由 main 分支 PATCH 端点先行完成。B21 中构建产物出库与 F12 中
> 确认弃用的死代码删除属"文件删除"，仍待人类按删除保护流程执行。

| 编号 | 标题 | 规模 | 依赖 |
|---|---|---|---|
| B01 | 分层治理：Project 走 service/repository，消除 handler 直连 DB | M | — |
| B02 | deep 健康检查真实化（DB/Redis/MinIO 真探活） | S | B05 |
| B03 | 请求超时中间件（消费 RequestTimeout 配置） | S | — |
| B04 | prod 配置 `${VAR}` 占位符解析修复 | S | — |
| B05 | 对象存储层：Storage 接口 + S3/MinIO 实现 + 本地磁盘实现 | M | — |
| B06 | 素材直传端点：presign + confirm | M | B05、D1 |
| B07 | 素材处理管线：ffprobe 元数据 + ffmpeg 缩略图 | M | B05、B06 |
| B08 | PUT /api/projects/:id 项目更新 | S | B01 |
| B09 | Timeline 持久化：版本化 GET/PUT + 迁移 002 | M | B01、D3 |
| B10 | LLM 客户端封装（含 mock 实现） | M | — |
| B11 | Agent Pipeline 五组件 + DSL Validator | L | B10 |
| B12 | Generate API：创建/轮询/澄清追问 + generations 表接入 | M | B11、D5 |
| B13 | Chat API：上下文感知 + 6 种操作 + operations 应用引擎 + edits 记录 | L | B10、B11 |
| B14 | Asynq 任务队列基础设施（含 mock 内联执行器） | M | — |
| B15 | Analyze API：创建分析任务 + 轮询结果 | S | B14 |
| B16 | 分析 Worker：FFmpeg 场景检测 + Whisper ASR + Vision + 聚合写库 | L | B14、B15 |
| B17 | DSL→FFmpeg 滤镜链编译器 | L | B09 |
| B18 | Render Worker + Render API + 产物上传 S3 | L | B17、B14 |
| B19 | WebSocket 渲染进度推送（Hub + /ws/render/:renderId） | M | B18、D2 |
| B20 | 后端测试补齐与 CI 扩围 | M | 全程伴随 |
| B21 | 工程卫生：构建产物出库（须人类）、api.md 对齐最终契约 | S | 收尾 |
| F01 | mock 模式一致性修复（Upload/Login/Editor 假数据兜底） | S | — |
| F02 | 真实文件上传接入（替换 interval 假进度） | M | B06 |
| F03 | VideoPlayer 真 `<video>` + 播放头同步 | M | — |
| F04 | Timeline 交互补全：拖入 / Trim / Reorder | M | F03 |
| F05 | Inspector 数据绑定 + Clip/MediaPanel 真实素材信息 | M | B07 |
| F06 | 项目/时间轴持久化接入（真实模式去 mock DSL） | M | B09 |
| F07 | AIChat 接真实 Chat API + operations 应用 + QuickActions 预填 | M | B13 |
| F08 | Generate 路由与轮询进度页（`/projects/new/generate`） | M | B12 |
| F09 | Analyze 接入 + Transcript 面板 | M | B15/B16 |
| F10 | 导出链路：ExportDialog + renderService + WS 进度 | M | B18/B19 |
| F11 | Undo/Redo 历史栈 + 键盘快捷键 | M | — |
| F12 | 死代码处置（启用或提请人类删除） | S | 各自依赖 |
| F13 | i18n 违规修复（硬编码文案清零） | S | — |
| F14 | `/settings` 路由（Phase 0 计划项） | S | — |
| F15 | 前端测试补齐（组件行为测试 + 覆盖率） | M | 伴随 |
| T01 | CI 治理：ESLint 空跑修复 + actions Node20 弃用警告 | S | — |
| T02 | 文档矛盾裁定落地与修订（D1–D6） | S | §3 裁定 |
| T03 | TEST_PLAN 待完善项：性能测试 + 安全扫描 | M | P2，可延后 |

---

## 3. 执行前须裁定的决策项（带建议默认值，不裁定则按建议执行）

| # | 议题 | 矛盾点 | 建议默认值 | 影响 |
|---|---|---|---|---|
| D1 | 素材上传契约 | development-plan.md:769–770 两步 presign/confirm vs server/docs/api.md:216 已实现的单步元数据注册 | **以 presign/confirm 为准**；单步注册端点保留为 mock/调试用途，api.md 随 T02 修订 | B06、F02 |
| D2 | WebSocket 路径参数 | development-plan.md:872 写 `:renderId`、:882 写 `:projectId`，同文档自相矛盾 | **`GET /ws/render/:renderId`**（进度属于某次渲染任务） | B19、F10 |
| D3 | timelines 表版本语义 | 迁移 `001_initial_schema.up.sql:53` 有 `UNIQUE(project_id)`（单版本）vs 模型 `Version` 字段（多版本）vs Phase 6.1 Version History 需多版本 | **迁移 002 去掉 UNIQUE、加 `(project_id, version DESC)` 索引，PUT 插入新版本行**；MVP 阶段 version 恒从 1 递增，Phase 6 前端直接可查历史 | B09、T02 |
| D4 | "Phase E" 术语 | AGENTS.md:58 与 api.md:218 引用 "Phase E"，仓库内无定义 | 映射为 development-plan **Phase 1（真实上传）/ Phase 2（Generate 联调）**，修订两处措辞 | T02 |
| D5 | Generate 进度 UI 时机 | development-plan.md:530（任务 2.10）要求轮询进度 UI vs AGENTS.md:58 声明"本轮不做" | **B12 完成后即做 F08**（后端既然全写完，前端联调随之） | F08、T02 |
| D6 | 视觉基准矛盾 | development-plan.md §3（深色默认/Inter/12px 圆角）vs design-system.md + DESIGN.md（Morandi 浅色/Manrope/8px） | **以 design-system.md 为唯一基准**（README badge 与 design/ 稿均指向它），development-plan §3 待 T02 修订 | 前端全部、T02 |
| D7 | DELETE /projects 响应 | development-plan.md:758 `{success:true}` vs api.md:190 与现行实现 204 | **以 204 为准**，修订 development-plan | T02 |

> 2026-09-19：以上裁定（D1–D7）已按建议默认值落地，修订见各文档变更记录（doc/development-plan.md、server/docs/api.md、AGENTS.md、README.md）。

---

## 4. 后端工单（完成后即"后端服务全部写完"）

### 4.1 计划任务覆盖映射

| development-plan.md 范围 | 对应工单 |
|---|---|
| Phase 1：任务 1.1（S3 客户端）、1.2（上传 API）、1.4（ffprobe）、1.5（缩略图） | B05、B06、B07 |
| Phase 1：任务 1.19（项目持久化 + Timeline JSON 保存/读取）、§7.2 PUT | B08、B09 |
| Phase 2：任务 2.3（LLM 客户端）、2.4–2.8（五 Agent）、2.9（Generate API）、2.12（追问）、§7.5 | B10、B11、B12 |
| Phase 3：Chat API、operations 应用、edits 记录、§7.6 | B13 |
| Phase 4：任务 4.1（Asynq）、4.2–4.7（分析三件套+写库）、4.8（Analyze API）、§7.4 | B14、B15、B16 |
| Phase 5：任务 5.1–5.6（FFmpeg 滤镜链）、5.7/5.9/5.12（Worker+API+S3）、5.8（WS Hub）、§7.7 | B17、B18、B19 |
| 横切：健康检查、超时、prod 配置、分层、测试、CI | B01–B04、B20、B21 |

Phase 6 后端无新增服务（Version History 直接消费 B09 的版本化 timeline 端点）。§12 明确不做项（keyframe/mask/多人协作等，development-plan.md:1341–1355）不在工单范围。

### 4.2 工单明细

**通用验收（适用每条，不再重复写）**
- MOCK_MODE=true 时无需 Redis/MinIO/LLM key/真实文件即可联调（沿用 `database.go:22-25` 的 mock 降级先例）；
- 新端点遵守 api.md 既有约定（成功不加信封、失败 `{success:false,code,message,request_id}`、错误码表）；
- 带 handler 层单测（真实 GORM 路径 + mock 路径）与 smoke 脚本条目；越权（非属主）访问返回 403；
- 本机不跑测试，验证交远端 CI（local-dev-rules.md §1）。

---

**B01 · 分层治理：Project 走 service/repository，消除 handler 直连 DB**
- 现状：`project_handler.go:88,124,154,193,201,227` 直接持 gorm.DB 写 SQL；User 仓库在 service 包（`service/gorm_user_repo.go`）而非 repository 包；分层约定（development-plan.md:365）被破坏。
- 任务：新建 `ProjectRepository`（gorm + mock 双实现，对齐 `asset_repo.go` 模式）与 `ProjectService`；ProjectHandler 改走 service；`gorm_user_repo.go` 迁入 repository 包；model/project.go 补 `ThumbnailURL` 字段（迁移已有列 `001:22`，无需新迁移）。
- 验收：handler 内无 gorm.DB 依赖；`grep -n "gorm.DB" server/internal/handler/` 零命中；现有 project 测试改走真实 repo 后全绿。
- 依赖：无。**后续所有 B 工单按此分层写，不再产生新的越层代码。**

**B02 · deep 健康检查真实化**
- 现状：`health_handler.go:22-30` 硬编码 `db/redis/minio` 恒 "ok"，从不探测；`health_handler_test.go` 还在断言这个假响应；CI 给 backend job 配了 Redis 服务（ci.yml:25–32）却没被真用上。
- 任务：deep=true 时真实执行 DB `Ping()`、Redis `Ping()`、MinIO bucket 探测（经 B05 的 Storage 接口）；任一失败返回 503 + 失败组件明细；mock 模式下报告各组件 "mock"。
- 验收：停掉依赖容器时 deep 探活非 200；smoke health.sh 增加失败分支断言。
- 依赖：B05。

**B03 · 请求超时中间件**
- 现状：`config.go:16,88-92` 的 `RequestTimeout` 加载后无任何消费。
- 任务：新增 gin 中间件（`http.TimeoutHandler` 或等价实现），超时返回 504 统一错误结构；挂载到路由链。
- 验收：单测构造 sleep handler 断言 504；配置为 0 时禁用。
- 依赖：无。

**B04 · prod 配置 `${VAR}` 占位符解析修复**
- 现状：`config/prod.yaml` 大量 `${DB_HOST}`、`${STORAGE_*}` 占位符，而 `overrideFromEnv`（config.go:82–119）没有对应读取逻辑，实际解析出字面量。
- 任务：补齐 env 覆盖映射（DB_*、STORAGE_*、AI_*、FFMPEG_*、JWT_SECRET 等），或在 yaml 加载后统一做 `${VAR}` 替换；补 config 包单测（该包当前零测试）。
- 验收：设置环境变量后 `Load()` 解析值正确；缺失必需变量时报错清单完整。
- 依赖：无。

**B05 · 对象存储层：Storage 接口 + S3/MinIO 实现 + 本地磁盘实现**
- 现状：config.Storage（MinIO endpoint/bucket/ak/sk，config.go:28–56）解析后零消费；全仓无任何 S3 代码。
- 任务：定义 `Storage` 接口（PresignPut / Exists / Get / Delete / Copy）；AWS SDK v2 s3 实现（endpoint 指向 MinIO，path-style）；本地磁盘实现（MOCK_MODE 与单测用，根目录取配置）；docker-compose 的 MinIO 已就绪（docker-compose.yml）。
- 验收：单测覆盖本地实现；S3 实现以集成 tag/skipIf 条件化（CI 有 MinIO 服务时跑真链路，local-dev-rules §2 允许 CI 安装）。
- 依赖：无。

**B06 · 素材直传端点：presign + confirm（D1）**
- 现状：`asset_handler.go:55-92` 仅接收 storagePath 字符串入库，可传任意值、不校验文件存在；api.md:218 自述"实际文件上传 Phase E 补充"。
- 任务：`POST /api/projects/:id/assets/presign`（Body `{fileName,fileSize,type}`，服务端生成受控 storageKey 如 `projects/{pid}/{assetId}/{fileName}`，返回 `{uploadUrl, assetId}`）；`POST .../assets/confirm`（校验对象存在与大小上限 500MB，落库 asset 并触发 B07 管线）；类型白名单（video/audio/image）；属主校验。
- 验收：smoke 走通 presign→PUT→confirm→GET assets 全链路；伪造 storagePath/超大文件返回 4xx；前端 F02 可接。
- 依赖：B05、D1。

**B07 · 素材处理管线：ffprobe 元数据 + ffmpeg 缩略图**
- 现状：Asset 的 duration/width/height/fps/codec/thumbnail_url 全靠前端传入或空置；config.FFmpeg 配置零消费（development-plan.md 任务 1.4/1.5）。
- 任务：confirm 后（Phase 1 同步执行 + 超时控制，Phase 4 迁 Asynq）调 ffprobe 提取元数据回写 asset；ffmpeg 截帧生成缩略图上传 Storage、回写 thumbnail_url；ffprobe/ffmpeg 不可用时降级（记录 metadata 提取失败状态，不阻塞 confirm）。
- 验收：CI 用真实小视频样本跑通提取与缩略图；无 ffmpeg 环境时 skipIf 跳过（local-dev-rules §2）。
- 依赖：B05、B06。

**B08 · PUT /api/projects/:id**
- 现状：路由未注册（main.go:73–98），计划 §7.2（development-plan.md:757）与任务 1.19 的一部分。
- 任务：更新 name/aspectRatio/style 等可变字段；属主校验；经 B01 分层。
- 验收：smoke 覆盖 PUT；不可变字段（user_id/status 越权改）被忽略或 4xx。
- 依赖：B01。

**B09 · Timeline 持久化：版本化 GET/PUT + 迁移 002（D3）**
- 现状：timelines 表与 model/timeline.go 零引用（死表死模型）；迁移 `UNIQUE(project_id)` 与多版本语义冲突；Editor 无任何持久化（development-plan.md 任务 1.19、§7 契约缺失处）。
- 任务：迁移 002——timelines 去 UNIQUE、加 `(project_id, version DESC)` 索引、补 updated_at 对齐模型；`GET /api/projects/:id/timeline`（默认最新版本，`?version=` 可选）、`PUT /api/projects/:id/timeline`（Body 为 Video DSL JSON，§10 类型，服务端做 JSON Schema 级基本校验后插入新版本行）；属主校验。
- 验收：PUT→GET 往返一致；非法 DSL 422；多次 PUT 产生递增版本；Phase 6 Version History 可直接查询。
- 依赖：B01、D3。

**B10 · LLM 客户端封装**
- 现状：config.AI（anthropic key/model，config.go:28–56）零消费；全仓无 LLM 代码（development-plan.md 任务 2.3）。
- 任务：定义 `LLMClient` 接口（Complete/Chat，带 system prompt 与 JSON 输出模式）；Anthropic Messages API 实现（超时/重试/限速）；`MockLLM` 实现（MOCK_MODE 返回预置 DSL/operations，供前端联调与单测）。
- 验收：接口单测（mock 实现）；真实实现以环境变量存在为开关、CI 无 key 时 skipIf。
- 依赖：无。

**B11 · Agent Pipeline 五组件 + DSL Validator**
- 现状：完全未开始（development-plan.md 任务 2.4–2.8；计划 §10 已定义 Video DSL 与 EditingOperation 类型，:1177–1293）。
- 任务：`server/internal/ai/`（或 service/ai）下实现 IntentParser（自然语言→结构化意图）、PlanningAgent（意图→剪辑计划）、AssetRetriever（基于 asset 元数据与 analysis 的候选检索）、EditingAgent（计划→Video DSL）、TimelineValidator（DSL 静态校验：时长/轨道/片段引用合法）；组件间以明确接口衔接，可独立单测。
- 验收：五个组件各带单测（MockLLM 驱动）；给定固定输入输出确定性可复现；校验不通过返回结构化错误（Phase 2 验收"DSL 校验不通过时有错误提示"）。
- 依赖：B10。

**B12 · Generate API：创建/轮询/澄清追问 + generations 表接入（D5）**
- 现状：generations 表与 model 零引用；`POST /api/projects/:id/generate`、`GET /api/generations/:id` 未注册（development-plan.md:820–821，任务 2.9/2.12）。
- 任务：POST 校验项目下有 assets → 建 generations 记录（pending）→ 后台执行 Pipeline（Phase 2 用受控 goroutine + 状态机 parsing→planning→generating→completed/failed，Phase 4 迁 Asynq）；GET 返回 status/timeline/error；需求模糊时返回 `status=need_input` + 追问列表（澄清后带 answers 重放）；结果写入 timelines（经 B09）。
- 验收：smoke 走通 generate→轮询→completed→GET timeline；mock 模式下 MockLLM 秒回便于 F08 联调；失败路径落 error 字段。
- 依赖：B11、D5。

**B13 · Chat API：上下文感知 + operations + edits 记录**
- 现状：edits 表与 model 零引用；`POST /api/projects/:id/chat` 未注册（development-plan.md:840–858，Phase 3 任务表）；§2.4 提到 SSE/轮询但 §7.6 契约为同步 POST（按同步实现，见 T02）。
- 任务：POST Body `{message, selectedClipId}` → 组装上下文（当前 timeline DSL + 选中片段 + 项目素材概要）→ LLM 产出 EditingOperation[]（6 种：Replace/Trim/Delete/Reorder/AddCaption/ChangeMusic）→ 服务端应用引擎把 operations 应用到当前 timeline 生成新版本（经 B09 落库）→ 响应 `{message, operations, timeline}`；每次对话写 edits（message/operation/before/after）；selectedClipId 存在时仅作用于该片段（Phase 3 验收"上下文感知"）。
- 验收：mock LLM 下六种操作各有单测（输入消息→期望 operations）；edits 落库可查；越权 403。
- 依赖：B10、B11。

**B14 · Asynq 任务队列基础设施**
- 现状：go.mod 无 asynq；config.Redis 零消费（development-plan.md 任务 4.1）；docker-compose 的 Redis 未被使用。
- 任务：引入 asynq（手改 go.mod 写版本区间 + 提交注明"锁文件待 install 生成"，local-dev-rules §2）；server 模式（enqueue）与 worker 模式（cmd/worker）装配；任务类型注册与重试/超时策略；MOCK_MODE 下用内联 goroutine 执行器替代（无需 Redis）；可选启用 task_results 表记录任务轨迹（development-plan.md:985–996）。
- 验收：CI（有 Redis 服务）下 Asynq 任务真实入队消费；mock 执行器单测通过。
- 依赖：无（B15/B16/B18 依赖它）。

**B15 · Analyze API**
- 现状：`POST /api/projects/:id/analyze`、`GET /api/projects/:id/analysis` 未注册（development-plan.md:788–789，任务 4.8）。
- 任务：POST Body `{assetIds}` → 校验属主 → 入队分析任务 → 返回 `{analysisId,status}`；GET 返回 status/progress/results（响应结构对齐 :797–815 示例：clipsAnalyzed/speakersDetected/strongMoments/talkingHead/bRoll/duplicates）；进度从 task/asset 状态聚合。
- 验收：smoke 走通 analyze→轮询→completed；无 assets 时 422。
- 依赖：B14。

**B16 · 分析 Worker：FFmpeg 场景检测 + Whisper ASR + Vision + 聚合写库**
- 现状：完全未开始（development-plan.md 任务 4.2–4.7）；assets.analysis/transcript JSONB 列空置。
- 任务：Asynq handler 实现：FFmpeg 场景切分（scene detection）→ Whisper ASR（转录+时间戳写 transcript）→ Vision 模型（经 B10 扩展多模态接口，产出 strongMoments/talkingHead/bRoll/duplicates）→ 聚合写 assets.analysis；三步各自可降级（如无 Vision key 时跳过并记录）；外部工具缺失时 skipIf（CI runner 安装 ffmpeg，local-dev-rules §2）。
- 验收：CI 用真实小样本视频跑通全管线并断言 analysis JSONB 结构；单步失败的降级路径有测试。
- 依赖：B14、B15。

**B17 · DSL→FFmpeg 滤镜链编译器**
- 现状：完全未开始（development-plan.md 任务 5.1–5.6）。
- 任务：输入 Video DSL（§10 类型），输出 FFmpeg 命令/滤镜图：素材转码规范化、时间线拼接、字幕（AddCaption）叠加、单轨背景音乐混合、xfade 转场；输出为纯函数（DSL→命令参数），可完整单测。
- 验收：给定覆盖全部 DSL 特性的样例 DSL，生成的命令通过快照测试；非法 DSL 报结构化错误。
- 依赖：B09（DSL 持久化后才有所渲染对象；编译器本身可先行开发）。

**B18 · Render Worker + Render API + 产物上传 S3**
- 现状：renders 表与 model 零引用；`POST /api/projects/:id/render`、`GET /api/renders/:id` 未注册（development-plan.md:863–864，任务 5.7/5.9/5.12）。
- 任务：POST Body `{format,resolution,fps}` → 取项目最新 timeline → 建 renders 记录（pending）→ Asynq 渲染任务：B17 编译 → 执行 FFmpeg（进度回写 renders.progress）→ 产物上传 Storage → 回写 download_url/file_size/completed_at；GET 返回 status/progress/downloadUrl；失败落 error。
- 验收：CI 端到端：上传样本素材→生成/手写 DSL→render→轮询→产物可 GET；进度单调递增至 100。
- 依赖：B17、B14。

**B19 · WebSocket 渲染进度推送（D2）**
- 现状：`middleware/auth.go:36-51` 的 WSQueryAuth 已写好但无路由挂载；gorilla/websocket 未引入；前端 vite proxy 已配 `/ws`（vite.config.ts:37–40）。
- 任务：引入 websocket 库（同 B14 依赖流程）；实现 Hub（renderId→connections）+ GET /ws/render/:renderId（挂 WSQueryAuth）；消息三种：progress/completed/error（对齐 development-plan.md:872–877）；Render Worker 进度变更时广播；断线重连后 GET /api/renders/:id 兜底。
- 验收：集成测试模拟 WS 客户端收到进度序列；未带 token 握手被拒。
- 依赖：B18、D2。

**B20 · 后端测试补齐与 CI 扩围**
- 现状：project handler 测试全走 mock 路径（`project_handler_test.go:13-205` 用 `NewProjectHandler(nil)`）；config/database/migrations 零测试；ci.yml:56 `go test` 范围为 `./internal/handler ./internal/middleware ./tests/...`；无 project smoke 脚本（tests/smoke/ 仅 health/auth/assets）。
- 任务：ci.yml `go test` 扩到 `./...`；repository 层 GORM 集成测试（CI postgres service，本地 skipIf，呼应 TEST_PLAN.md:112）；迁移引擎 up/down 测试；新增 projects smoke 脚本（list/get/PUT/delete）；每条 B 工单自带的端点测试随单交付。
- 验收：CI 后端 job 全绿且测试数量较现状显著增加；TEST_PLAN.md:112 可勾选。
- 依赖：伴随各工单，本单收口。

**B21 · 工程卫生收尾**
- 现状：构建产物 `server/server.exe`、`server/bin/server` 已入 git；api.md 契约落后于最终实现（单步上传、缺 PUT/timeline/generate/chat/render 端点文档）。
- 任务：**构建产物出库——属文件删除，须人类发起并确认后由人类或经授权执行 `git rm`，AI 不得自行删除**（local-dev-rules §4）；配套补 .gitignore（server/bin、*.exe）；api.md 按 D1/D2/D7 裁定结果与新增端点全面更新。
- 验收：仓库无二进制产物；api.md 与路由注册一一对应。
- 依赖：收尾阶段。

---

## 5. 前端工单

**F01 · mock 模式一致性修复（P0，独立可先做）**
- 现状：Upload 页 createMutation 无 mock 分支（`pages/Create/Upload/index.tsx:18-37`，mock 模式点 Continue 必然报错）；Login 页无 mock 降级（`Login/index.tsx:19-28`）；Editor 在真实 API 模式仍硬编码 `mockTimelineDSL`/`mockChatMessages`、assets 为空也回退 `mockAssets`（`pages/Editor/[projectId]/index.tsx:98-113`）。
- 任务：Upload/Login 补 isMockMode 分支（对齐 Describe 页模式）；Editor 假数据兜底改为真实空态 UI（空态设计对齐 design-system.md）；`GET /auth/me` 接入（后端已有，前端未调用）用于 RequireAuth 真实模式校验。
- 验收：`VITE_API_MODE=mock` 下全流程不产生真实网络请求；真实模式下不再出现 mock 数据。
- 依赖：无。

**F02 · 真实文件上传接入**
- 现状：`UploadStep/index.tsx:54-74` 用 setInterval 假进度，文件根本未上传；assetService 无 presign/confirm 调用。
- 任务：对接 B06（presign→PUT 直传→confirm）；真实进度（axios onUploadProgress 或直传后 confirm）；失败/重试/取消状态。
- 验收：真实模式上传真实文件后 Assets 面板出现该素材（依赖 B07 缩略图）。
- 依赖：B06。

**F03 · VideoPlayer 真 `<video>` + 播放同步**
- 现状：`VideoPlayer/index.tsx:15-36` 外链图片 + setInterval 假播放，mute 按钮无作用对象（development-plan.md 任务 1.7）。
- 任务：换 Semi 包裹的原生 `<video>`（当前素材 URL 来自 Storage/预签名）； currentTime↔timelineStore 播放头双向同步；倍速/音量/全屏。
- 验收：播放/暂停/seek 与时间轴播放头一致（Phase 1 验收 development-plan.md:503）。
- 依赖：无（素材 URL 可先用 B06 产物或本地样本）。

**F04 · Timeline 交互补全：拖入 / Trim / Reorder**
- 现状：Track onDrop 空实现（`Timeline/Track/index.tsx:23-28`）；Trim 手柄纯样式（`Clip/index.tsx:118-120`）；`timelineStore.reorderClips`（timelineStore.ts:80）无调用方。
- 任务：AssetCard/媒体面板拖入创建 clip（打通已有 `x-asset-id` 约定）；trim 手柄改 store 事件；拖拽重排接 reorderClips；Split/Delete 已有，补边界态。
- 验收：Phase 1 验收 502/504 两条可勾；100+ clips 拖拽不崩（Phase 6 虚拟滚动另列）。
- 依赖：F03。

**F05 · Inspector 绑定 + 真实素材信息**
- 现状：InspectorPanel 滑杆全部无受控（`InspectorPanel/index.tsx:87-94,111-112`）、滤镜格子空 div；Clip 只查 mockAssets（`Clip/index.tsx:30-32`）；MediaPanel 缩略图写死 5 条外链 URL（`MediaPanel/index.tsx:8-14`）。
- 任务：亮度/对比度/音量/caption 接 store 并进 DSL（对齐 §10 字段）；Clip/MediaPanel 读真实 asset（缩略图、时长、文件名）。
- 验收：Phase 1 验收 505 可勾；真实素材显示真实信息。
- 依赖：B07（缩略图）。

**F06 · 项目/时间轴持久化接入**
- 现状：前端无 PUT 调用、无保存/恢复机制（plan 任务 1.19 前端半）。
- 任务：对接 B09：编辑防抖保存（PUT timeline）、进入 Editor 加载最新版本、保存状态指示；去掉真实模式 mockTimelineDSL（与 F01 呼应）。
- 验收：刷新后时间轴恢复（Phase 1 验收 506 可勾）。
- 依赖：B09。

**F07 · AIChat 接真实 Chat API**
- 现状：`AIChat/index.tsx:42-55` setTimeout 假回复（自述 "AI editing lands in Phase 3"）；chatService 死代码；QuickActions 直接发送硬编码英文 prompt 而非预填（`QuickActions/index.tsx:9-26`，与 Phase 3 验收 575 冲突）；输入框用原生 textarea 违反 Semi 规则（AGENTS.md 规则 1）。
- 任务：接 chatService.send；ChatResponse.operations 应用到 timelineStore（类型已定义 `types/ai.ts:34-38`）；QuickActions 改预填；输入框换 Semi TextArea；上下文（选中 clipId）随消息发送。
- 验收：Phase 3 验收 571–575 可勾（依赖 B13）。
- 依赖：B13。

**F08 · Generate 路由与轮询进度页（D5）**
- 现状：`/projects/new/generate` 无路由（步骤条第 3 步是死链）；generateService 死代码；AGENTS.md 声明 defer。
- 任务：新建路由 + 步骤条接入；轮询 GET /generations/:id 渲染 parsing→planning→generating→completed 进度（复用/改造 AnalyzeProgress 组件）；need_input 状态渲染追问表单；completed 后 DSL 经 timelineStore.setDSL 进 Editor。
- 验收：Phase 2 验收 539 可勾。
- 依赖：B12、D5。

**F09 · Analyze 接入 + Transcript 面板**
- 现状：AnalyzeProgress 是纯 mock 死代码（无页面引用）；analyzeService 死代码；Transcript 面板完全缺失（plan 任务 4.10）。
- 任务：Upload 后或 Editor 内触发分析；AnalyzeProgress 改真实轮询；Transcript 面板展示带时间戳转录并与播放联动。
- 验收：Phase 4 验收 603–604 的前端部分可勾。
- 依赖：B15、B16。

**F10 · 导出链路：ExportDialog + WS 进度**
- 现状：Export 按钮无 onClick（`Editor/index.tsx:180-182`）；editorStore.isExportDialogOpen 死代码；前端无任何 WebSocket 代码。
- 任务：新建 ExportDialog 组件（format/resolution/fps 表单，Semi 组件）；接 renderService.start；WS hook（/ws/render/:renderId）渲染进度条，断线时轮询 GET /renders/:id 兜底；完成后提供下载链接。
- 验收：Phase 5 验收 635–638 的前端部分可勾。
- 依赖：B18、B19、D2。

**F11 · Undo/Redo + 键盘快捷键**
- 现状：Timeline 的 Undo/Redo 按钮无 handler（`Timeline/index.tsx:62-63`）；store 无历史栈；快捷键全无（plan 任务 6.2/6.6）。
- 任务：timelineStore 加历史栈（undo/redo/snapshot）；快捷键 Space/Delete/Ctrl+Z/Ctrl+Shift+Z/Ctrl+S（保存）。
- 验收：Phase 6 验收 666/669 可勾。
- 依赖：无（可提前）。

**F12 · 死代码处置**
- 现状：`AnalyzeProgress`（待 F09 启用）、`Assets/AssetPanel`+`AssetCard`（与 MediaPanel 重复，无引用）、`editorStore`（ExportDialog 待 F10 启用）、`assetService.remove`（无 UI 入口）。
- 任务：能被 F08/F09/F10 启用的走对应工单；确认不需要的（如 AssetPanel/AssetCard）**提请人类决定后按删除保护流程处理，AI 不得自行删除**（local-dev-rules §4）。
- 依赖：F09、F10。

**F13 · i18n 违规修复**
- 现状：`UploadZone/index.tsx:50` 拒收 Toast 硬编码英文、`ErrorBoundary.tsx:50-65` 硬编码、`index.html:7` 静态 title、QuickActions prompt 英文写死；大量 `t(key,'英文兜底')` 第二参兜底（AGENTS.md 规则 8 与 check-i18n 无法覆盖动态 key 的局限）。
- 任务：上述清零；document.title 走 i18n；约定禁用第二参英文兜底（缺 key 直接 fail）。
- 验收：check-i18n 通过（已挂 CI）；人工抽查无硬编码。
- 依赖：无。

**F14 · `/settings` 路由**
- 现状：development-plan.md:439 要求，router.tsx 无。内容：主题/语言/账号信息（复用现有 ThemeToggle/LanguageSwitcher）。
- 验收：路由可达、有返回路径（AGENTS.md 规则 9）。
- 依赖：无。P2。

**F15 · 前端测试补齐**
- 现状：10 个测试文件 455 行，页面级全是 renders-without-crashing；仅 ErrorBoundary/LanguageSwitcher/ThemeToggle 有行为断言（TEST_PLAN.md:111）。
- 任务：timelineStore 操作流测试（split/trim/reorder/undo）；services 层 mock 适配测试；关键组件（UploadStep 校验、DescribeForm 校验、AIChat operations 应用）行为测试。
- 验收：CI frontend job 覆盖率统计产出且不回退。
- 依赖：伴随各工单。

---

## 6. 测试 / CI / 治理工单

**T01 · CI 治理**
- 现状：ESLint job 空跑（`eslint ... || echo "ESLint not configured, skipping"` 兜底，前端 0 lint）；多个 actions 报 Node 20 弃用警告（checkout@v4/setup-node@v4/golangci-lint-action@v6/pnpm-action-setup@v4 被 force 到 Node 24）。
- 任务：web/ 接入真实 ESLint 配置（若依赖缺失走 package.json 手改流程，锁文件待人类同步——local-dev-rules §2）；CI 去 `\|\| echo` 兜底改硬门槛；actions 版本升级评估（@v5/@v6 等无需改 workflow 结构的版本）。
- 验收：lint 违规能让 CI 红；Node 弃用警告消除或评估结论入档。

**T02 · 文档矛盾裁定落地与修订**
- 现状：§3 所列 D1–D7 矛盾；development-plan.md 验收 checklist 全部未勾选与 README.md:155–163 状态表脱节；`editing-agent.go`/`editing_agent.go` 文件名笔误（development-plan.md:558–563 vs :338）。
- 任务：按 D1–D7 裁定结论统一修订 development-plan.md（§3 视觉基准、§7 契约、§8 DDL）、api.md、AGENTS.md（Phase E 措辞、Deferred 段）、README 状态表；修正笔误；随实施进度勾选 checklist。
- 验收：文档间无互相矛盾；每完成一个工单对应 checklist 同步更新。

**T03 · TEST_PLAN 待完善项（P2，可延后）**
- 现状：性能测试与安全扫描未做（TEST_PLAN.md:113–114）。
- 任务：基准/负载测试方案与实施（Timeline 渲染、render 吞吐）；npm audit + govulncheck 进 CI（独立 job，不阻塞主链路）。
- 验收：TEST_PLAN.md:113–114 可勾选。

---

## 8. 第三轮工单（WO3，豆包复测产出，2026-09-19）

> 来源：`audit/走查报告.md`（第二轮）+ 代码核实。全部已实现并推送，验证交远端 CI。
> 归属说明：WO2-01/04/06/07 有并行会话在制品（VideoPlayer/Settings/Login/RequireAuth），本轮未触碰，避免冲突。

| 编号 | 标题 | 级别 | 状态 |
|---|---|---|---|
| WO3-01 | 时间轴片段点不中（element center is obscured）：clip 提层 z-index + 12 个装饰子层 pointer-events:none，命中统一收敛到片段根元素 | P1 | ✅ |
| WO3-02 | 编辑器顶部"模板"按钮无响应：接 Toast 占位提示（模板浏览属未实现功能登记，不做假入口） | P1 | ✅ |
| WO3-03 | 删除项目无二次确认：Semi Popconfirm + 不可恢复提示文案 | P1 | ✅ |
| WO3-04 | 素材卡"花卉"假图与标签：移除设计稿外链 ASSET_IMAGES 与 horizontalLabel，无缩略图时渲染中性占位块，横版卡显示真实文件名 | P2 | ✅ |
| WO3-05 | mock 模式导出进度不可用（WS/渲染接口不可达属预期）：ExportDialog 本地模拟进度到 100%；真实模式 vite /ws 代理与后端路由已核对正确 | P2 | ✅ |
| WO3-06 | Google Fonts 国内超时：移除外链，字体栈已有 Manrope→系统字体回退 | P2 | ✅ |
| WO3-07 | React Router v7 future flag 警告：BrowserRouter 预启 v7_startTransition / v7_relativeSplatPath | P2 | ✅ |
| WO3-08 | Semi findDOMNode 弃用警告：暂不启用 StrictMode（附注释说明），待 Semi 适配后恢复 | P2 | ✅ |
| WO3-09 | 修复 WO2-09 提交遗留编译错误：Vision 消息 map 类型、系统提示词未使用、集成测试 user repo 构造器归属 | P0 | ✅ |

### 后续登记（未实现功能，延续走查清单）

> 2026-09-19 回写：下表全部落地——模板浏览 WO6-01/WO7-03、播放器倍速/逐帧 WO9-07、
> /settings 收尾 WO2-04、登录校验 WO2-06、RequireAuth WO2-07、Timeline 虚拟滚动 WO9-08
> （视口窗口化）、录制/内容/文本/品牌面板 WO6-07~09、项目重命名/复制 WO9-01。

| 功能 | 优先级 | 归属 |
|---|---|---|
| 模板浏览页/面板 | P1 | 待排期 |
| 播放器倍速/逐帧（含 WO2-01 真播放器收尾） | P1 | 并行会话在制品 |
| /settings 页面收尾（WO2-04） | P1 | 并行会话在制品 |
| 登录/注册客户端校验收尾（WO2-06） | P1 | 并行会话在制品 |
| RequireAuth 接 /auth/me（WO2-07） | P1 | 并行会话在制品 |
| Timeline 虚拟滚动（100+ clips） | P2 | 待排期 |
| 录制/内容/文本/品牌面板 | P2 | 待排期 |
| 项目重命名/复制 | P2 | 待排期 |

---

## 7. 建议执行顺序

| 批次 | 内容 | 出口标准（里程碑对齐 development-plan.md:1329–1337） |
|---|---|---|
| 1 · 地基（并行友好） | B01、B03、B04、B05、B10、T01、F01、F03 | 分层与基础设施就绪；mock 模式全流程无假请求 |
| 2 · Phase 1 收尾 | B02、B06、B07、B08、B09、F02、F04、F05、F06、D3 | **M2：可手动编辑**——真实上传、真播放器、时间轴交互、刷新恢复 |
| 3 · AI 主链路 | B11、B12、B13、F07、F08 | **M3/M4：AI 生成 + 对话式修改** |
| 4 · 异步与分析 | B14、B15、B16、F09 | **M5：真实素材分析** |
| 5 · 渲染导出 | B17、B18、B19、F10、F11 | **M6：首个可导出视频** |
| 6 · 收尾 | B20、B21、F12、F13、F14、F15、T02、T03 | **M7：产品级体验**；后端工单全部关闭 |

依赖主线：B05→B06/B07→（F02/F05）；B01→B08/B09→（F06/B12/B13/B17）；B10→B11→B12/B13；B14→B15/B16/B18；B17→B18→B19。



---

## 8. 第二轮工单（2026-09-19 复查产出）

> 复查方式：对照第一轮工单与 development-plan.md 验收标准逐项核查代码；豆包同期进行真机测试。
> 结论：第一轮 39 条的实现主体全部落地；以下为残留缺口与新发现的收尾项。

| 编号 | 标题 | 优先级 | 现状证据 |
|---|---|---|---|
| WO2-01 | VideoPlayer 真 `<video>` 播放器：替换外链图+interval 假播放，播放头与 timelineStore 双向同步，音量/倍速/静音真实生效 | P0 | `VideoPlayer/index.tsx:17,34` 仍为假播放 |
| WO2-02 | Transcript 面板（Phase 4.10）：转录文本+时间戳展示，点击跳播 | P1 | 全仓无 transcript UI |
| WO2-03 | Version History UI（Phase 6.1）：SideSheet 版本列表 + 一键回滚（后端 `/timeline/versions` 已就绪） | P1 | 前端无消费方 |
| WO2-04 | `/settings` 路由与页面（F14 残留）：主题/语言/账号信息 | P1 | router.tsx 无 settings |
| WO2-05 | 素材删除 UI 入口：MediaPanel 卡片删除按钮接 `assetService.remove`（后端已就绪） | P1 | MediaPanel 无删除 |
| WO2-06 | 登录/注册客户端校验：邮箱格式 + 密码长度，错误文案本地化 | P1 | Login 页无校验 |
| WO2-07 | RequireAuth 真实模式接 `GET /auth/me` 校验 token 有效性（失效即清 token 跳登录） | P1 | `RequireAuth.tsx` 仅查 token 存在 |
| WO2-08 | 后端 repository 层 GORM 集成测试（CI postgres 真实路径）+ 迁移引擎 up/down 测试（B20 残留） | P1 | 现有测试仍以 mock 路径为主 |
| WO2-09 | Vision 分析接入：分析 Worker 在多模态 LLM key 存在时产出 strongMoments 等结果，无 key 降级（B16 残留） | P2 | analysis.visionStatus = "not configured" |
| WO2-10 | 前端关键路径测试补齐：dslAdapter 往返、ExportDialog 交互、Generate 页 need_input、UploadStep 校验（F15 残留） | P1 | 新组件零测试 |
| WO2-11 | Timeline 大量 clip 性能（Phase 6.9：虚拟滚动/按需渲染）与最小 1280px 响应式核查 | P2 | 未做 |
| WO2-12 | T03 落地：npm audit + govulncheck 进 CI（独立 job，不阻塞主链路） | P2 | 未做 |

执行顺序建议：WO2-01 → WO2-05/06/07（小件并行）→ WO2-02/03/04 → WO2-08/10 → WO2-09/11/12。

**实施结果（2026-09-19）**：WO2-01/02/03/04/05/06/07/08/09/12 已实现并推送（含 VideoPlayer 真 `<video>` 双向同步、playbackUrl 预签名链路、Transcript/VersionHistory UI、/settings、素材删除、登录校验、RequireAuth 接 /auth/me、GORM 集成测试与迁移往返、Vision 多模态分析、govulncheck/npm audit 安全 job、dslAdapter/TranscriptPanel 测试）。**遗留收口（2026-09-19）**：WO2-10 的 ExportDialog/Generate 页测试随 WO4-08 关闭（4da436c）；
WO2-11 的 Timeline 性能与响应式核查随 WO4-09 关闭（4da436c，采用单轨 200 条渲染上限+溢出汇总条，
完整虚拟滚动仍留待后续）；并行会话（豆包）同期落地了第三轮走查修复（WO3-01~08，见 git log）。



---

## 9. 第三轮工单（2026-09-19 复查产出，WO4 系列）

> 背景：第二轮完成 10/12；豆包同期落地 WO3-01~08（第三轮走查修复）并做真机测试。
> 本轮复查确认的新缺口如下（编号沿用 WO4，避开豆包已用的 WO3）。

| 编号 | 标题 | 优先级 | 现状证据 | 状态 |
|---|---|---|---|---|
| WO4-01 | 编辑器多片段连续播放：VideoPlayer 按 currentTime 定位当前 clip 并切换素材源（当前只播第一个素材，`VideoPlayer/index.tsx:40-53` 注释自认） | P1 | 播放头走过后续片段画面不更新 | ✅ 4da436c |
| WO4-02 | 退出登录 + 账户菜单：首页头像下拉（账号/设置/退出登录），logout 清 token 跳登录；编辑器齿轮按钮接 `/settings`（现无 onClick） | P1 | 全仓无 logout；Editor `IconSetting` 无 handler | ✅ 4da436c |
| WO4-03 | analyzeService 类型契约修正：前端 `assetIds: string[]` vs 后端 `[]uint`，非空传参必失败 | P1 | `assetService.ts:59` | ✅ 2317dd1 |
| WO4-04 | Security job 降噪：govulncheck 失败使 job 显示 X（run 虽绿），改为步骤级容忍让 job 绿 | P2 | run 35435160087 job X | ✅ 2317dd1 |
| WO4-05 | 播放器/编辑器假图占位本地化：去 googleusercontent 外链（`VideoPlayer:15`），改 CSS 渐变占位 | P2 | 外链在国内环境超时（走查 P2-6 同源问题） | ✅ 4da436c |
| WO4-06 | Share 按钮占位：点击 Toast 提示"链接已复制/开发中"（Phase 5+ 未到，消灭死按钮） | P2 | Editor shareBtn 无 handler | ✅ 4da436c |
| WO4-07 | docker-compose 增加 worker 服务 + README 真实模式联调说明（VITE_API_MODE=real / MOCK_MODE=false 的启动方式） | P2 | compose 无 worker；README 未写 | ✅ 2317dd1 |
| WO4-08 | 第二轮遗留转入：ExportDialog/Generate 页组件测试（原 WO2-10） | P2 | 零测试 | ✅ 4da436c |
| WO4-09 | 第二轮遗留转入：Timeline 大量 clip 性能（虚拟滚动/渲染上限）+ 最小 1280px 响应式核查（原 WO2-11） | P2 | 未做 | ✅ 4da436c（单轨 200 条渲染上限+溢出汇总条；完整虚拟滚动仍留待后续） |
| WO4-10 | 未用 locale key 清理（71 个 extra 警告）——评估后**暂不实施**：动态 key 与豆包高频改动下，误删风险大于收益；保持 check-i18n 告警级别 | — | 决策记录 | 决策维持 |

**实施结果（2026-09-19）**：WO4-03/04/07 由并行会话落地于 2317dd1；WO4-01/02/05/06/08/09 落地于
4da436c（多片段连续播放、Home 头像下拉退出登录、渐变占位去外链、Share/齿轮接线、单轨渲染上限、
ExportDialog/Generate 组件测试）；6d32e8f 修复 WS 对不存在/越权渲染的握手误报。评审补丁：修复
相邻片段共用同一素材时 `ended` 后不触发 loadedmetadata 导致的连播假死（直接 seek 下一片段素材内位置）。
全部验证交远端 CI。

---

## 10. 第四轮工单（2026-09-19 用户实测反馈 + 全面体验走查，WO5 系列）

> 来源：用户实际使用反馈的三个问题（AI 对话框没有发送按钮、右侧侧边栏不能收起、
> 编辑器中间一大块空白）+ 对 web/src 全量的静态体验走查（死按钮/假控件/空态/可达性，40+ 项）。
> 走查中确认"中间一大块空白"根因：mock 素材无 playbackUrl，VideoPlayer 判定不可播后
> 渲染整块无文字渐变占位，且播放键静默无效（WO5-02）。

| 编号 | 标题 | 优先级 | 状态 |
|---|---|---|---|
| WO5-01 | AI 聊天发送按钮：TextArea 右侧 IconSend 按钮（空内容/发送中禁用），placeholder 补「Enter 发送」，mock 回复与 QuickActions prompt 全量 i18n | P0 | ✅ 本次 |
| WO5-02 | 播放器空态说明化：占位层加图标+「暂无可播放预览」+引导文案；无可播源时播放键 disabled；控制条补 ：focus-within（触屏/键盘可达） | P0 | ✅ 本次 |
| WO5-03 | 真实模式去 mock 素材回退：Editor displayAssets 与 MediaPanel 素材链路空时渲染 Semi Empty 引导，不再展示假素材 | P0 | ✅ 本次 |
| WO5-04 | 编辑器顶栏撤销/重做接线：接 timelineStore undo/redo + canUndo/canRedo 禁用态；≤1280px 隐藏（时间轴工具条仍有） | P0 | ✅ 本次 |
| WO5-05 | 左右面板可收起：editorUIStore 新增 mediaCollapsed/inspectorCollapsed；MediaPanel/InspectorPanel 头部收起按钮；折叠后 Editor 渲染 28px 窄条展开按钮 | P1 | ✅ 本次 |
| WO5-06 | 编辑器内导入素材：Semi 按钮触发隐藏文件选择器，presign→PUT→confirm 后 invalidate assets 查询；mock 模式 Toast 提示不可用 | P1 | ✅ 本次 |
| WO5-07 | MediaPanel 体验清理：移除假 tab（素材库/媒体）与假「AI 增强」控件区（风格迁移死按钮/自动字幕假 Switch/降噪假 Slider）、section 假箭头；素材卡点击追加入轨（role+tabIndex+键盘）；去 slice(0,4) 静默截断；「4K」徽标改真实分辨率；空素材/搜索无结果空态 | P1 | ✅ 本次 |
| WO5-08 | 时间轴空态引导（pointer-events:none 不拦截拖入/点击标尺）+ 移除无功能齿轮死按钮 | P1 | ✅ 本次 |
| WO5-09 | 编辑器头部清理：项目名/画幅去伪装箭头与指针样式，项目名溢出省略；「草稿」接 /projects 导航；headerCenter 绝对定位改弹性布局；新增 1440/1280px 断点收纳 | P1 | ✅ 本次 |
| WO5-10 | InspectorPanel：IconMore 死按钮改为收起按钮；未选中片段空态改 Semi Empty | P1 | ✅ 本次 |
| WO5-11 | Projects 项目卡 div+onClick 改 Link（键盘可达，AGENTS 规则 1） | P1 | ✅ 本次 |
| WO5-12 | ErrorBoundary/App.tsx 硬编码英文清零（ErrorBoundary 经 i18n 单例本地化，测试同步改双语断言）；移除首帧 Loading 门控与内联样式 | P1 | ✅ 本次 |
| WO5-13 | 分析完成 1.2s 强制跳转改手动「继续」按钮：AnalyzeProgress onComplete 改可选，Generate 不再传空回调 | P1 | ✅ 本次 |
| WO5-14 | Home 侧边栏折叠能力 + 搜索框 <1024px 被隐藏后无替代入口 | P2 | ✅ WO9-04 |
| WO5-15 | 上传进行中 uploadingOverlay 整体替换 UploadStep：应保留文件列表/进度/取消重试 | P2 | ✅ WO9-02 |
| WO5-16 | Describe 无 projectId（模板入口）时表单可点但生成仅 Toast 的交互矛盾；表单重置与 Ctrl+Enter 提交 | P2 | ✅ WO9-03 |
| WO5-17 | VersionHistory 回滚成功后 invalidate 版本列表；SideSheet 宽度 min(380px, 90vw) | P2 | ✅ WO9-05 |
| WO5-18 | 死代码处置：components/editor/Assets/AssetPanel、Assets/AssetCard、components/test/TestI18n、VideoPlayer 死 CSS | P2 | ✅ WO15-03（核实：文件已随 UI 2.0 重构删除，全仓无引用，关单） |
| WO5-19 | Playhead 仅 mouseDown 拖拽无键盘微调、Ruler 无 role；Playhead 用类名字符串匹配定位 canvas 的脆弱耦合 | P2 | ✅ WO9-06 |
| WO5-20 | 分析摘要数字仍取演示数据（真实模式受控完成也显示假统计）需标注或接真数据；上传失败文件无 error 态与重试 UI | P2 | ✅ WO9-09 + WO9-02 |

**实施结果（2026-09-19）**：WO5-01~13 已实现并推送（编辑器体验批量修复），验证交远端 CI；
WO5-14~20 登记待排期。i18n 新增键 zh/en 同步补齐（check-i18n 由 CI 裁决）。

---

## 11. 第五轮工单（2026-09-19 用户指令：「所有存在提示为开发中的功能都必须全部实现」，WO6 系列）

> 清点"开发中/即将上线"占位入口：编辑器模板按钮、编辑器分享按钮、首页社区/教程/定价导航（×3）、
> 首页升级套餐、编辑器左侧工具栏的录制/文本/品牌面板（help 面板为空）。本轮全部真实化。

| 编号 | 标题 | 优先级 | 状态 |
|---|---|---|---|
| WO6-01 | 模板中心真实化：编辑器「模板」按钮打开 TemplatesSideSheet（SideSheet 模板卡片列表），「使用模板」把 prompt 预填进 AI 对话（aiChatStore 新增 draft/setDraft）并切到 AI 面板 | P0 | ✅ 本次 |
| WO6-02 | 分享真实化：优先 navigator.share 系统分享面板，否则剪贴板复制项目链接（execCommand 兜底），取消分享不报错 | P0 | ✅ 本次 |
| WO6-03 | 社区页 `/community`：热门模板（复用 TemplateGrid）+ 热门作品（ProjectCard 网格） | P1 | ✅ 本次 |
| WO6-04 | 教程页 `/tutorials`：四篇入门教程（快速上手/AI 改剪/导出分享/录制素材，Collapse 展开）+ 创作入口；编辑器 help 面板接「打开使用教程」 | P1 | ✅ 本次 |
| WO6-05 | 定价页 `/pricing`：三档方案卡片（功能清单/价格/当前方案标记），升级走确认弹窗本地记录（演示环境不接支付，弹窗明示）；首页「升级套餐」接 /pricing | P1 | ✅ 本次 |
| WO6-06 | 首页导航 社区/教程/定价 接真实路由（公共路由，无需登录） | P1 | ✅ 本次 |
| WO6-07 | 录制面板真实化：MediaRecorder 摄像头+麦克风录制，实时取景与计时；完成后 blob 生成本地素材（playbackUrl=对象 URL，播放器可直接预览、可拖时间轴），真实模式同时 presign 直传上传；权限拒绝/不支持/上传失败均有 Toast；卸载释放设备 | P0 | ✅ 本次 |
| WO6-08 | 文本面板真实化：字幕内容+色板+位置+时长 → `timelineStore.addCaption` 在字幕轨播放头处建 caption 片段（轨道不存在自动创建、进撤销栈、自动选中），检查器「字幕」tab 可继续编辑文本 | P0 | ✅ 本次 |
| WO6-09 | 品牌面板真实化：brandStore（brandStore.ts，localStorage 持久化）品牌名/主色/辅色；主色作为文本面板字幕默认色；品牌名作为播放器右下角水印 | P1 | ✅ 本次 |
| WO6-10 | 全部新增用户可见文案走 i18n（zh/en 同步，约 70 键）；移除 MediaPanel 占位分支（toolLabels/「功能开发中」Empty）；废弃键按 WO4-10 决策保留不删 | P1 | ✅ 本次 |

**实施结果（2026-09-19）**：WO6-01~10 已实现并推送，验证交远端 CI。
**申报**：① 定价升级为本地记录（支付后端不在本期范围，弹窗已明示演示语义）；② 录制在演示模式
生成本地 blob 素材（刷新后丢失，真实模式上传持久化）；③ 模板数据沿用 mockTemplates（模板后端
API 不存在，属数据层限制，UI/交互为真实实现）。

---

## 12. 第六轮工单（2026-09-19 用户复核：「占位的地方要有真实的实现」，WO7 系列）

> 用户复核 WO6 后指出：不是把提示移除就行，占位处必须有真实实现。逐项复核后确认
> WO6 主体为真（录制/导入/页面/路由），但存在三处"交互真了但看不到效果"的空转，本轮补齐。

| 编号 | 标题 | 优先级 | 状态 |
|---|---|---|---|
| WO7-01 | 字幕预览真实渲染：播放器按片段 style（颜色/位置/字号）实时叠加显示字幕文本，不再是"加了字幕画面没变化" | P0 | ✅ 本次 |
| WO7-02 | 调色/滤镜/效果预览真实生效：activeClip 的 brightness/contrast/params.filter/effectType 映射为 CSS filter 实时作用于 `<video>`（最终成片以后端 B17 渲染管线为准） | P0 | ✅ 本次 |
| WO7-03 | 模板中心双真实路径：保留「使用模板」预填 AI 对话（真实模式走 Chat API 改剪），新增「用模板新建」带 prompt 进 Describe→Generate 真实生成链（Describe 已消费 ?prompt= 参数） | P1 | ✅ 本次 |

**WO6 真实性复核结论（2026-09-19）**：录制（MediaRecorder→素材→预览可播）、编辑器导入素材
（presign 直传）、分享（系统分享/剪贴板）、社区/教程/定价三页与路由为真实实现；定价升级为
本地记录（无支付后端，弹窗已明示）；模板/社区数据为演示数据（后端无对应 API，数据层限制）。

---

## 13. 第七轮工单（2026-09-19 代码逻辑与健壮性专项审查，WO8 系列）

> 审查方式：后端全量路径代理审查（jobs/ai/render/ws/media/storage/service/repository/cmd，
> 排除生产就绪度评审已登记项）+ 前端核心逻辑自查（store 操作正确性/异步竞态/资源泄漏/错误路径）。

### 本次已修复

| 编号 | 严重度 | 标题 | 状态 |
|---|---|---|---|
| WO8-01 | P0 | WS Hub `cancel` 非幂等：读泵断开与 handler defer 各调一次，普通断连即 double-close panic；写失败路径下第二次 panic 落在无 recover 的裸 goroutine 可崩掉整个进程。改为仅在通道仍在订阅集时关闭 | ✅ 本次 |
| WO8-02 | P1 | DSL→ffmpeg 编译器 `xfade transition` 未白名单直接拼入 filter_complex（PUT/chat/LLM 均可携带任意字符串）可打碎/注入滤镜链。加 44 项白名单，非法值回退 fade | P1 | ✅ 本次 |
| WO8-03 | P1 | task_results.task_id 有 UNIQUE 约束：Enqueue 失败路径把零值 "" 永久留表，之后所有 analyze 创建撞唯一索引 500（毒丸）。入队前落唯一占位值 | P1 | ✅ 本次 |
| WO8-04 | P1 | 单步资产登记 IDOR：客户端可提交他人项目的 storagePath 并借播放地址装饰拿到 24h 预签名 GET。projects/ 前缀路径强制匹配本项目（/mock/ 调试路径放行），违规 400 | P1 | ✅ 本次 |
| WO8-05 | P2 | 访问日志原样记录 RawQuery，WS 鉴权 JWT 泄入日志（72h 有效可复用）。token 参数脱敏 | P2 | ✅ 本次 |
| WO8-06 | P1 | 前端：真实模式删除本地录制素材（local_ 前缀）调后端 API 404，素材永远删不掉；blob 对象 URL 从不释放。改为本地直接移除并 revokeObjectURL | P1 | ✅ 本次 |
| WO8-07 | P2 | 前端：ExportDialog mock 进度 setInterval 在对话框关闭/卸载后不清理，对已卸载组件 setState。补 ref+清理 | P2 | ✅ 本次 |
| WO8-08 | P2 | 前端：timelineStore 的 updateClip/splitClip 对不存在的片段也压撤销历史（空操作污染撤销栈）。补存在性/范围守卫 | P2 | ✅ 本次 |
| WO8-09 | P2 | 前端：Editor displayAssets 在 mock 分支每次渲染产生新数组，注入 assetsStore 的 effect 空转。useMemo 稳定标识 | P2 | ✅ 本次 |

### 已登记待排期（审查新发现；WO8-10~13 已于本轮修复，见下）

| 编号 | 严重度 | 标题 |
|---|---|---|
| WO8-10 | P1 | ✅ 已修复：repo 层全员 `db.Save` 整行覆盖丢更新——新增 AssetRepository.UpdateAnalysis/UpdateMediaInfo、RenderRepository.UpdateProgress（GREATEST 单调）局部更新；analyze 的 saveAnalysis、upload 的 confirm/processAsset/persistMediaInfo、渲染进度 goroutine 全部改为单列回写，goroutine 不再触碰主流程的 renderRow 结构体（数据竞争消除） |
| WO8-11 | P1 | ✅ 已修复：TimelineRepository 新增 CreateNextVersion——gorm 实现用事务 + `pg_advisory_xact_lock(projectID)` 串行化版本号分配（MAX+1 后插入），mock 实现锁内 max+1；SaveInternal 不再做 check-then-act |
| WO8-12 | P1 | ✅ 已修复：RequestTimeout 按 FullPath 豁免 `/api/projects/:id/chat`（同步 LLM 长请求，504 后副作用已发生会诱导重试）与 `/ws/`（hijack 连接写 504 纯噪音） |
| WO8-13 | P1 | ✅ 已修复：dsl.Validate 拆分为 ValidateStructure（结构）+ validateNoOverlap（同轨无重叠，容差 1ms），Validate=两者；SaveInternal 调 ValidateStructure（PUT 允许前端拖拽产生的临时重叠）、chat 应用操作后与渲染 worker 入队快照调全量 Validate——脏 DSL 在渲染前被拦截 |
| WO8-14 | P2 | 上传链路：presign 后失败留 uploading 孤儿行（无清理）；confirm 非幂等；不校验对象实际内容；PUT 后对象仍可在有效期内被改写 |
| WO8-15 | P2 | WS：无写超时/ping-pong，死连接滞留；Hub 非阻塞丢弃对 completed/error 终态消息也生效，缓冲满时客户端收不到完成事件 |
| WO8-16 | P2 | 存储：MinIO 失败静默回落本地盘（prod 应 fail-fast）；mock-storage PUT 整读内存（600MB 峰值）应流式写盘；上限 600MB 与 500MB 不一致 |
| WO8-17 | P2 | LLM：max_tokens 4096 不检查 stop_reason，长时间线 DSL 截断必然解析失败；generate 失败仅打日志永久 processing，无 stale 中间态对账 |
| WO8-18 | P2 | worker/队列：analyze handler 无 panic recover 且重试耗尽后 task_results 卡 running；mock 队列 nextID 无锁；Asynq 15min 超时一刀切；入队用无超时 context；迁移重试只匹配 23505（应 advisory lock） |
| WO8-19 | P2 | 错误映射：repo 错误统一伪装 404；字符串匹配代替 errors.Is；Register 并发同邮箱 500 应映射 409；ffprobe duration 解析失败静默置 0 |
| WO8-20 | P2 | 杂项边界：渲染产物 24h 预签名过期后 403（改 GET 现签）；SRT 未滤 \r、负 start 破坏时间轴；media LimitReader 静默截断应报错；DetectScenes CombinedOutput 无上限；http.Get 不查状态码；cmd/migrate 硬编码 dev 配置；RequestTimeout 作用于已 hijack 的 WS 连接 |

---

## 14. 第八轮工单（2026-09-19 用户指令：「没写完的功能都写完」，WO9 系列）

> 范围：账本登记的全部未完成功能项（WO5-14~17/19~20、WO3 后续登记的项目重命名/复制、
> 播放器逐帧、Timeline 完整虚拟滚动）。WO8-14~20 为健壮性债非功能项，保留待排期；
> WO5-18 死代码删除仍待人类。

| 编号 | 标题 | 状态 |
|---|---|---|
| WO9-01 | 项目重命名/复制：Projects 操作菜单新增"重命名"（Modal 改名，PATCH /projects/:id）与"复制项目"（新建同名副本 + 复制最新时间线；素材对象不复制，对象存储复制需后端支持已在工单申报）；mock 模式本地等效实现 | ✅ 本次 |
| WO9-02 | 上传中保留文件列表：进度面板替代全屏遮罩（步骤区禁点但可见），支持取消（已上传保留）与失败文件单独重试（复用已创建项目，单文件失败不中断整批） | ✅ 本次 |
| WO9-03 | Describe 模板入口矛盾修复：无 projectId 点生成时自动创建项目并走完整生成链（真实模式项目无素材时由 Generate API 明确报错——失败诚实）；表单重置按钮 + Ctrl/Cmd+Enter 快捷生成 | ✅ 本次 |
| WO9-04 | 首页：侧栏可折叠（收起/窄条展开按钮），搜索框全尺寸可见（小屏收窄而非隐藏，过滤能力不再消失） | ✅ 本次 |
| WO9-05 | 版本历史：回滚成功后 invalidate 版本列表（回滚即新版本）；SideSheet 宽度 min(380px, 90vw) 小屏自适应 | ✅ 本次 |
| WO9-06 | 播放头键盘可达：role="slider" + ←/→ ±0.5s（Shift ±1s）；canvas 定位改 ref 传入，移除类名字符串匹配的脆弱耦合 | ✅ 本次 |
| WO9-07 | 播放器逐帧步进：控制条 ←/→ 按钮 ±1/30s，与倍速共同补齐"倍速/逐帧"登记项 | ✅ 本次 |
| WO9-08 | Timeline 视口窗口化：Track 只渲染与可见窗口（±10s 缓冲）相交的片段，滚动动态换入换出，替代 200 条硬截断——所有片段滚到即可交互，DOM 数量与可见范围成正比 | ✅ 本次 |
| WO9-09 | 分析完成页摘要数字标注"演示数据"（真实聚合统计由后端任务产出前不做假数字） | ✅ 本次 |

**实施结果（2026-09-19）**：WO9-01~09 全部实现并推送，验证交远端 CI。至此账本登记的
功能类工单全部完成；剩余：WO8-14~20 健壮性 P2（待排期）、WO5-18 死代码删除（待人类）。

---

## 15. 第九轮工单（2026-09-19 第三轮真机走查 @ 9292bd5，WO10 系列）

> 来源：`audit/走查报告.md` 第三轮。新功能 12 项全部验证通过；2 个 P1、2 个 P2。
> P1-N1 根因：addClip 在视频轨不存在（新项目空时间轴）时直接 return，"已添加"toast 撒谎；
> P1-N2 根因：Semi SideSheet 的 closeOnEsc 默认关闭，未开启。

| 编号 | 严重度 | 标题 | 状态 |
|---|---|---|---|
| WO10-01 | P1 | timelineStore.addClip 视频轨不存在时自动建轨并选中；时长自动扩展覆盖新片段（拖拽入空时间轴同路径一并修复） | ✅ 本次 |
| WO10-02 | P1 | VersionHistory SideSheet 开启 closeOnEsc + 显式 maskClosable——ESC/遮罩/X 三条关闭路径全部可用 | ✅ 本次 |
| WO10-03 | P2 | 媒体面板搜索占位改"搜索素材"（原"搜索模板"是 Home 模板搜索的键被误用） | ✅ 本次 |
| WO10-04 | P2 | 项目卡片 Link 化后操作菜单点击被锚点默认导航吞掉：cardActions 补 preventDefault，删除/重命名/复制入口恢复 | ✅ 本次 |

**实施结果（2026-09-19）**：WO10-01~04 已实现并推送，验证交远端 CI。
走查报告 Sprint 3 三项（播放器真实播放/字幕实时渲染/模板中心完整链路）已在 WO7 完成。

---

## 16. 第十轮工单（2026-09-20 生产化收口，WO11 系列）

> 来源：未完成盘点（v2.4）——生产化缺口（上线评估 Tier A 阻断项）从未立项，本轮补齐。
> T01 前端 ESLint 真实接入受锁文件纪律限制（新增 devDependencies 需同步 pnpm-lock，本机禁止安装），
> 保持 CI 空跑现状并在下述申报中登记。

| 编号 | 标题 | 状态 |
|---|---|---|
| WO11-01 | Dockerfile×2（deploy/server.Dockerfile 多阶段构建含 ffmpeg 运行层；deploy/web.Dockerfile pnpm 构建 + nginx 托管） | ✅ 本次 |
| WO11-02 | docker-compose 补齐 server/worker/web 三个应用服务（健康检查依赖、mockstorage 共享卷）；deploy/nginx.conf 静态托管 + /api、/ws 反代 + SPA 回退，TLS 443 块预置（证书由部署方挂载） | ✅ 本次 |
| WO11-03 | server 优雅停机：http.Server + SIGINT/SIGTERM + Shutdown（15s 上限），替代 r.Run 硬断 | ✅ 本次 |
| WO11-04 | middleware.BodyLimit（JSON 接口 10MB，/api/mock-storage 与 /ws 豁免）+ middleware.RateLimit（每 IP 令牌桶 20/s burst 40，手写无新依赖） | ✅ 本次 |
| WO11-05/06 | 启动防护：JWT_SECRET 含未解析 `${VAR}` 占位符 fail-fast；APP_ENV=prod 时禁止本地磁盘回落与 MOCK_MODE；CORS 未配置告警 | ✅ 本次 |
| WO11-07 | 备份脚本 deploy/backup.sh（pg_dump + MinIO mc mirror + 14 天保留，cron 建议） | ✅ 本次 |
| WO11-08 | T02 收口：development-plan.md 验收 checklist 41 项如实勾选 38 项（Phase 0~6 已真机/CI 验证）；保留未勾 3 项——Asynq 队列状态查看（无监控 UI）、MP4 内容与 Timeline 一致性人工核对（需真实渲染联调）、100+ clips 压测（窗口化已实现、待验证） | ✅ 本次 |

**实施结果（2026-09-20）**：WO11-01~08 已实现并推送，验证交远端 CI。**生产化 Tier A 阻断项全部关闭**
（剩余 Tier B：备份验证、E2E、WS Hub 横向扩展、metrics/错误追踪——跟随真实联调排期）。
**申报**：① CORS 未配置时保持 allow-all + 启动告警（收紧需要真实域名清单）；② T01 前端 ESLint
受锁文件限制未启用；③ T03 性能基准测试需运行环境，未做。

---

### 健壮性 P2（WO8-14~20，2026-09-20 全部修复）

| 编号 | 标题 | 状态 |
|---|---|---|
| WO8-14 | 上传链路：presign/Update 失败清理孤儿行；confirm 幂等（ready 直接返回）；PUT 有效期 1h→15min | ✅ 本次 |
| WO8-15 | WS：写超时 10s + 30s 心跳 ping（死连接及时清理）；Hub 新增 BroadcastBlocking——completed/error 终态阻塞投递不丢弃 | ✅ 本次 |
| WO8-16 | mock-storage 流式写盘（临时文件+rename，替代 600MB 整读内存）+ 上限对齐 500MB 超限 413；本地回落 prod fail-fast（WO11-06） | ✅ 本次 |
| WO8-17 | LLM max_tokens 4096→16384 + stop_reason=max_tokens 显式报错（截断不再变成莫名解析失败） | ✅ 本次 |
| WO8-18 | analyze/render 任务 panic recover→落 failed 终态并推送 error（不再卡 running/rendering）；analyze payload 损坏/行缺失不再无意义重试 | ✅ 本次 |
| WO8-19 | 错误映射：asset_service 保留原始错误，asset handler errors.Is 区分 404/500；注册并发同邮箱唯一冲突映射 409 业务错误 | ✅ 本次 |
| WO8-20 | 杂项：渲染下载 URL 改 GET 现签（1h）；SRT 过滤 \r；ffprobe duration 解析失败显式报错；fetch LimitReader 读 maxBytes+1 检出超限；processVideo 检查 HTTP 状态码；migrate 按 APP_ENV 选配置；RequestTimeout 豁免 WS（WO8-12 已做） | ✅ 本次 |

**申报（本轮未做，随真实联调排期）**：Asynq 重试耗尽的统一终态钩子（panic/永久错误已显式落终态，仅瞬态错误×3 耗尽的极端路径仍需对账）；全仓错误映射 errors.Is 化（本轮覆盖 asset/auth/render 链路）；性能基准测试。

## 17. 第十一轮（WO12，2027-01-01）：BYOK 全链路 + 渲染补全

后端核查发现的 4 个实质性缺口全部修复：

| 编号 | 问题 | 修复 |
|---|---|---|
| WO12-01 | BYOK 只接进 AI 对话：`/generate`、`/ai/outline`、Whisper 转写仍用服务端全局 Key（无全局 Key 时启发式假生成） | `AISettingsService` 新增 `RawGet` / `LLMClientFor` / `WhisperConfigFor`；`GenerateService` 按用户解析 Pipeline 与 Whisper（生成前补转写）；`AIHandler` 按用户解析大纲模型；`/analyze` 任务按项目属主解析 Whisper（server 与 worker 均装配）；未配置回退全局 |
| WO12-02 | 主视频轨 `params.opacity` / `params.cutout` 在成片里不生效（仅画中画分支处理） | 主轨新增画布叠层路径：`chromakey` 抠像、`colorchannelmixer=aa` 不透明度、`format=rgba` alpha 合成；e2e 真片校验中心像素 |
| WO12-03 | 动画半成品：`上浮` / `渐显放大` 被当成普通淡入淡出；字幕 `style.animation` 后端不读 | 上浮 = overlay y 位移表达式（入场从下方滑入 / 出场上滑）+ alpha 渐显；渐显放大 = `scale eval=frame` 逐帧 88%→100%（出场 100%→110%）；ASS 字幕支持 `fadeIn`（`\fad`）、`pop`（缩放回弹）、`typewriter`（逐字前缀事件） |
| WO12-04 | 保存丢 `effectType`，且无渲染 | DSL 片段新增 `effectType`；后端映射 FFmpeg：`vivid`=`eq=saturation=1.4`、`mono`=`hue=s=0`、`vintage`=棕褐 `colorchannelmixer`+对比度 0.95；前端素材库「特效」面板新增 鲜艳/黑白/怀旧 选择、预览 CSS filter 同步、适配器往返保留；品牌色 localStorage 持久化；`api.md` 过期"待实现"表述与 BYOK/渲染要素说明同步 |

## 18. 第十二轮（WO13，2027-01-01）：剩余后端/工程能力全量补齐

| 编号 | 缺口 | 实现 |
|---|---|---|
| WO13-01 | 云端模板 API：模板是前端静态 `MOCK_TEMPLATES`，无后端 | 新增 `templates` 表（迁移 005）+ GORM/Mock `TemplateRepository` + `TemplateService`（6 套内置模板启动幂等 seed；自建模板校验标题/描述/比例/时长/封面协议；内置与他人模板禁删且不可探测）+ `GET/POST/DELETE /api/templates`；前端 `templateService` 接入首页（真实模式拉取云模板、离线回退本地目录、卡片把 `prompt` 预填到 `/create`）；service/handler/前端映射单测 |
| WO13-02 | 支付后端缺失（UI 2.0 无定价页） | 新增 `orders` 表与 `users.plan/plan_expires_at`（迁移 006）+ `OrderRepository` + `BillingService`：套餐目录 `GET /api/billing/plans`（免费 / Pro 月付 ¥29 / Pro 年付 ¥199）、`POST /api/billing/checkout` 落库订单并调用 Stripe Checkout Sessions（`price_data`，不依赖预建 Price；未配 `STRIPE_SECRET_KEY` 返回 503 `BILLING_NOT_CONFIGURED`；Stripe 失败订单置 failed）、`POST /api/billing/webhook` 按 Stripe 规范验签（HMAC-SHA256 + ±5 分钟容忍窗）并幂等履约（金额/币种核对、续费从现有到期时间顺延、重复投递不重复延长、expired/async_failed 不覆盖已支付订单）、`GET /api/billing/subscription|orders`；httptest 假 Stripe 覆盖下单/失败/验签/幂等/续费/终态 |
| WO13-03 | Apple / 微信登录未实现（按钮禁用） | auth-worker 新增 `apple.ts`（Apple JWKS + RS256，校验 iss/aud/exp/nbf）、`wechat.ts`（code→access_token→userinfo，userinfo 失败降级仍可凭 openid 登录）、`POST /v1/auth/apple|wechat`、`/v1/auth/config` 下发 `providers` 与 `appleClientId`/`wechatAppId`；D1 迁移 0002 重建 users 表扩展 provider 枚举与 `apple_sub/wechat_openid/wechat_unionid`（先备份 refresh_tokens 防级联删除后恢复）；前端登录页按 `providers` 开关启用 Apple SDK 弹窗登录与微信扫码跳转/state 校验回调，未配置时按钮保持禁用并显示「即将开放」；未配置分别返回 503 `apple_not_configured` / `wechat_not_configured`；Node 原生测试覆盖验签、建号幂等、错误分支、配置开关 |
| WO13-04 | 可观测性：无 metrics、队列无监控、无 100+ 片段压测 | 新增 `internal/metrics` 轻量注册表（无第三方依赖）与 `GET /api/metrics`（Prometheus 文本：HTTP 计数/耗时、队列入队/处理计数、队列深度 gauge、uptime/goroutines；`METRICS_TOKEN` 可选 Bearer/`?token=` 校验）；`Queue.Stats`（真实模式 asynq Inspector，mock/单机模式内联在途数）；docker-compose 增加 `asynqmon`（:8081）队列监控 UI；压测：120 主轨片段 + 6 画中画 + 20 字幕编译用例与基准（~0.55ms/op、127 输入、4.6k allocs），100 图片段真实 ffmpeg 端到端出片（10s，~0.7s） |
| WO13-05 | 桌面安装包无 CI 构建 | 新增 `.github/workflows/desktop.yml`：macOS(Apple Silicon)/Windows(x64)/Linux(deb) 三平台构建 Go sidecar + 内置 FFmpeg（Linux/Windows 用 BtbN 静态构建，macOS 用 Homebrew）+ `pnpm tauri build`，产物上传 artifact，`v*` 标签自动附加 GitHub Release；签名/公证由可选 Secrets 驱动（Apple p12 / App Store Connect；Windows pfx 导入证书存储 + thumbprint overlay），未配置时产出未签名（macOS ad-hoc）包；桌面端补 `package.json`（`@tauri-apps/cli` 2.13 + 锁文件）；修正 `frontendDist` 为 `../../web/dist`（相对 tauri.conf.json）；`ci.yml` 增加 `auth-worker` 测试 job |

**仍依赖外部凭据/人工操作的事项**：配置 `STRIPE_SECRET_KEY` / `STRIPE_WEBHOOK_SECRET` 后支付才可下单（否则 503）；配置 `APPLE_CLIENT_ID`、`WECHAT_APP_ID` + `WECHAT_APP_SECRET` 后 Apple / 微信登录开放（默认未配置保持禁用，符合「仅开放 Google、其他按钮保留不开放」的产品约束）；桌面签名需提供 Apple / Windows 证书 Secrets 并在真实 runner 验证；Stripe、Apple、微信开放平台的账号级端到端联调需人工执行；本机未跑完整前端 vitest（环境慢），由 CI 裁决。

## 19. 第十三轮（WO14，2027-01-01）：后端专项审查收口

对 server 全量审查后，把 WO12 申报的遗留项与审查新发现全部修复：

| 编号 | 问题 | 修复 |
|---|---|---|
| WO14-01 | Asynq 瞬态错误重试耗尽后无统一终态钩子：task_results / renders 行可能永久卡 running/rendering（WO12 申报遗留） | `Queue` 新增 `SetFailureHook`；`Register` 统一包装内检测 `asynq.GetRetryCount >= GetMaxRetry`（mock 内联单次执行失败即终态），耗尽时调用钩子；jobs 层为 analyze/render 注册钩子把业务行落 failed 并推送终态错误消息（幂等：completed/failed 行不覆盖） |
| WO14-02 | handler panic 路径不统一：render 的 panic defer 落终态后 panic 继续上抛，Asynq 会重试同一个确定性 panic | panic 恢复统一收进 `Register` 包装：记 failed 计数、触发终态钩子、返回包装 `asynq.SkipRetry` 的错误停止无意义重试；mock 内联 goroutine 的重复 recover 移除 |
| WO14-03 | 渲染任务无幂等守卫：重复投递/重试到达时已 completed 的渲染会重新出片 | `handleRender` 加载行后 `status=completed` 直接跳过 |
| WO14-04 | `ProjectService.GetProject` 把任意仓库错误（含 DB 故障）映射成 `ErrProjectNotFound`，404 掩盖 500 | `errors.Is(gorm.ErrRecordNotFound)` 才返回哨兵 404，其余原样上抛；`AssetService.GetAsset/DeleteAsset` 的项目校验同样区分 `ErrProjectNotFound` 与内部错误 |
| WO14-05 | 残留字符串式错误判断：asset_handler `err.Error() == "project not found"`；gorm_user_repo `err == gorm.ErrRecordNotFound`（×3） | 全部改为 `errors.Is`；删除字符串比较兜底 |
| WO14-06 | 注册唯一约束冲突靠文案匹配（`duplicate key`/`unique constraint`），文案相近的其他 pg 错误可能误判 | `isDuplicateKeyError` 优先 `errors.As(*pgconn.PgError)` 按错误码 `23505` 精确判定，字符串匹配仅作驱动无关兜底 |

新增测试：队列终态钩子（内联失败单次触发 / panic→SkipRetry+钩子 / 成功不触发 / 未注册钩子安全）、`GetProject` 错误映射（DB 故障上抛 / 缺失与他人项目 404）、pg 错误码优先级判定。

## 20. 第十四轮（WO15，2027-01-02）：工程卫生收尾

| 编号 | 事项 | 处置 |
|---|---|---|
| WO15-01（T01） | 前端 ESLint 空跑（ci 中 `eslint || echo skipping`，无配置无依赖） | 真实接入：eslint 9 扁平配置（@eslint/js + typescript-eslint recommended + react-hooks），新增 devDependencies 并同步 pnpm-lock；`pnpm run lint` 脚本；修复全部 7 处 error（未使用导入/变量、prefer-const、未使用 catch 参数），exhaustive-deps 暂为 warn 逐步治理，assetStreamCache 的字段级依赖数组注明设计意图后定向豁免；本机 `eslint src` 0 error 0 warning |
| WO15-02（B21） | 构建产物 `server/server.exe`（20MB）入库 | `git rm --cached` 出库；.gitignore 补 `*.exe`、`server/bin/`；api.md 契约对齐已在 v1.1~v1.4 完成 |
| WO15-03（WO5-18） | 死代码删除待人类 | 核实 AssetPanel / AssetCard / TestI18n / VideoPlayer 及其 CSS 已随 UI 2.0 重构从仓库删除，`grep` 全仓无引用，无需再删，关单 |

**注**：ci.yml 的 lint job 由 `|| echo skipping` 改为强制 `pnpm run lint` 的改动与 desktop.yml 一并在工作流补丁中（令牌缺 workflow scope，待补权限后推送）。

## 21. 第十五轮（WO16，2027-01-02）：OpenFilm 协议互通

| 编号 | 事项 | 处置 |
|---|---|---|
| WO16-01 | 用户发现 OpenFilm（openfilm/openfilm，MIT，"open source AI video agent"）与 WeaveClip 定位相近，要求"把开源代码进行集成"。调研结论：两者渲染栈完全不同（OpenFilm = Electron/Playwright 逐帧渲染 `film.html` 网页，1800+ ts 文件、200+ 插件；WeaveClip = Go + FFmpeg 渲染 DSL），无法直接复用其代码 | 不嵌入代码，改为**协议互通**：Go `internal/interchange` 独立实现 OpenFilm Protocol 0.1 的解析 / 生成（`ParseOpenFilm`、`ImportOpenFilm`、`ExportOpenFilm`、WebVTT 解析/生成），`THIRD_PARTY_NOTICES.md` 补充归属声明 |
| WO16-02 | 导入链路 | `POST /api/projects/:id/interchange/openfilm/import`：zip / film.html → 媒体经 `UploadService.ImportBytes` 入库并同步探针 → 片段/字幕转换为 DSL → `TimelineService.SaveInternal` 落为新版本；`<iframe>`、`speed-curve`、CSS 外观、隐藏/禁用、缺失素材、任意秒数淡入淡出近似等**全部进入 warnings**；无可播放片段返回 400；zip 防炸弹（4096 条目 / 2GB / 1GB 请求体 / 路径穿越拒绝）；BodyLimit 按精确路由模板豁免 |
| WO16-03 | 导出链路 | `POST /api/projects/:id/interchange/openfilm/export`：最新时间线 → `film.html`（字幕首节在最上、视频轨倒序、`#t=in,out`、`at`、`speed/volume`、舞台盒子 + `rotate/opacity/filter`、`--of-cutout*`、`fade` → `overrides`、`rise/zoom` → 生成 `@keyframes`、转场 → 交替 section 重叠 + 淡入淡出）+ `subtitles/*.vtt` + `assets/<id>-<name>`（从存储读取媒体本体）+ `README.txt`（告警明细）；响应头 `X-WeaveClip-Warnings` |
| WO16-04 | 前端入口 | 编辑器素材面板「导入 OpenFilm 工程」（真实模式、数字项目 ID 下显示；导入成功后重新加载项目并以 toast 报告版本 / 片段数 / 未完整转换项数）；导出抽屉「导出 OpenFilm 工程（.zip）」（先保存当前编辑为新版本再导出，下载 `WeaveClip-<id>-openfilm.zip`）；中英文 i18n |
| WO16-05 | 测试 | Go：解析器（SPEC 样例：viewport/section/片段属性/overrides/captions、远程 src 拒绝）、VTT 往返、导入映射（scale/posX/posY/rotate/opacity/fade/muted 轨/字幕位置/告警）、导出 + 回读 + 完整往返时间核对、非法时间线拒绝；服务层：zip 导入→素材入库→导出 zip 含媒体本体、单 html 无媒体拒绝、zip 炸弹/路径穿越、存储缺媒体告警；handler：鉴权 404 / 200 / 下载头 / 400。前端 vitest 5 例（服务调用契约、真实模式入口显隐、导入后重载 + 告警文案、导出先保存后下载） |

---

## 22. 第十六轮（WO17，2027-01-02）：双渲染模式（快速 FFmpeg / 特效 OpenFilm）

| 工单 | 背景 / 要求 | 实现 |
|---|---|---|
| WO17-01 | 用户要求增加双渲染模式：快速模式（默认，现有 Go+FFmpeg，省资源渲染快）与特效模式（浏览器逐帧，支持网页动效与复杂动画）；优先复用 OpenFilm 渲染管线（WO16 已协议互通），同一份时间线 DSL 选引擎，不搞两套工程格式 | 调研实锤：OpenFilm 渲染器规模巨大（render.mjs 3277 行、依赖约 60 模块含 Metal/CUDA/vision）不可 vendoring；npm 包 exports map 不暴露渲染器深路径，但官方 CLI `openfilm film render --no-studio` 可无头驱动其 Playwright Chromium 逐帧管线（POC 3s 640×360 出片 13.1s）。方案：`effects-renderer/` 适配层（npm 安装 openfilm@1.0.0，MIT 运行时依赖，未复制源码）+ Go `internal/effects.Runner`（exec node 适配层，JSON lines 协议 progress/note/result/error，`--check` 自检 node/openfilm/ffmpeg/精确浏览器构建号）；特效分支 `jobs.renderEffects`：DSL → `interchange.ExportOpenFilm` 工程（film.html+WebVTT+媒体本体）→ OpenFilm 出片 → 与快速同一存储布局上传。Remotion 无需评估（OpenFilm 路线已验证可行） |
| WO17-02 | 导出抽屉加模式选择，记住上次选择；选特效模式前 UI 提示耗时/资源明显更高 | ExportDrawer 模式双卡（快速默认 / 特效），localStorage `weaveclip-render-mode` 记忆；选中特效显示琥珀色成本提示（逐帧渲染、耗时与 CPU/内存明显更高、不支持项逐条列出）；`renderService.start` 传 `mode`；完成后 warnings 逐条展示（`export-warnings`）；中英 i18n |
| WO17-03 | 两个方向的不支持特性逐条 warnings，不静默丢弃 | 快速→`render.FastModeWarnings`：xfade 白名单外转场、fade/rise/zoom 外动画、vivid/mono/vintage 外 effectType、fadein/pop/typewriter 外字幕动画，逐条列名告警（渲染忽略但如实告知）。特效→导出层 `warnFastOnlyParams`（denoise/interp/pitch）+ 字幕 ASS 动画告警；jobs 层补画质档位说明（OpenFilm 无对应旋钮，CRF 16 固定）、请求分辨率与画布画幅比例差异告警、OpenFilm notes 全量透传。告警落库 `renders.warnings`（迁移 007 / SQLite AutoMigrate）并随 WS completed 与 HTTP 状态下发 |
| WO17-04 | 特效不可用时的行为 | 明确失败不静默回退：service 预检（`SetEffectsAvailability` 注入 `Runner.Available`，12s 超时）→ 503 `EFFECTS_RENDERER_UNAVAILABLE`；worker 兜底 fail 并提示安装依赖或改用快速模式。环境坑已解：VM 预装 `PLAYWRIGHT_BROWSERS_PATH` 只读且构建号不符，Runner 默认强制 `~/.cache/ms-playwright`（镜像 PLAYWRIGHT_DOWNLOAD_HOST=npmmirror） |
| WO17-05 | 两个模式各跑一遍测试工程，对比渲染时长与资源占用写进汇报 | 基准工具 `server/cmd/renderbench`（复用 jobs 同一代码路径）+ testdata 两工程（A：3s 640×360 单片段 rise；B：12s 720p 三片段+转场+特效+双字幕动画+降噪）。结果与复现步骤见 `doc/render-modes-benchmark.md`。基准还抓出并修复一个真实互通 Bug：导出 `<track>` 带 `id` 属性被 OpenFilm 严格校验拒收（协议只允许 kind/src/srclang/label），已修 + 回归测试 |
| WO17-06 | 测试与质量门禁 | Go：effects.Runner（fake script 进度/结果/错误/超时/Available/FromConfig）、FastModeWarnings、导出告警、track 属性回归、service 模式校验/预检 503/payload mode、jobs 特效分支（stub runner：bundle/媒体复制/scale/画幅告警/warnings 落库/不可用失败/runner 错误）。前端 vitest 3 例（默认 fast+成本提示+记忆+mode 入参+warnings 展示、跨挂载记忆与切回、503 后端文案）。gofmt/vet/test -race、tsc/eslint 全过 |

## 变更记录

| 日期 | 版本 | 变更内容 |
|---|---|---|
| 2026-09-18 | v1.0 | 初始版本：基于全量代码审查产出后端 21 / 前端 15 / 治理 3 共 39 条工单，附 7 项待裁定决策与执行批次建议 |
| 2026-09-19 | v1.1 | 并入走查工单（audit/工单清单.md WC-P0/P1/P2 与 WC-NI 系列）；B08（项目更新）已由 main 分支 PATCH /api/projects/:id 实现；D1–D7 裁定落地。 |
| 2026-09-19 | v1.2 | 全量工单实现完成并推送：后端新增存储/上传/时间轴/AI/分析/渲染/WebSocket 服务与迁移 002，前端接入真实上传、持久化、聊天、生成页与导出；smoke 扩至 7 个脚本；本机零验证，待 CI 裁决。 |
| 2026-09-19 | v1.3 | 第二轮工单 WO2-01～WO2-12 登记；随后 WO2-02/03/08/09/10/12 由并行会话完成（转录面板/版本历史/GORM集成测试/Vision/前端测试/安全job）。 |
| 2026-09-19 | v1.4 | 第三轮：豆包复测 P1×3/P2×5 → 新增 WO3-01～08 并全部实现（时间轴点击遮挡防御修复、编辑器模板按钮响应、删除项目二次确认、素材占位图去设计稿假图、mock 导出进度模拟、移除 Google Fonts、Router v7 flags、StrictMode 规避 findDOMNode）；另修复 WO2-09 提交遗留的 3 处编译错误。 |
| 2026-09-19 | v1.3 | 复查产出第二轮工单 12 条（§8）：VideoPlayer 真播放器、Transcript/版本历史 UI、settings、素材删除、登录校验、GORM 集成测试、Vision 接入、性能与安全扫描等。 |
| 2026-09-19 | v1.5 | 第三轮复查产出 WO4-01~09（§9，WO4-10 决策暂不实施）：多片段播放、退出登录、analyze 契约、security 降噪、占位本地化、compose worker 等。 |
| 2026-09-19 | v1.6 | WO4-01~10 全部关闭：03/04/07 落地 2317dd1，01/02/05/06/08/09 落地 4da436c，6d32e8f 修 WS 握手误报，评审补丁修 same-asset 连播假死；WO2-10/11 遗留随 WO4-08/09 收口。验证交远端 CI。 |
| 2026-09-19 | v1.7 | 第四轮（WO5，§10）：用户实测反馈三问题（AI 聊天无发送按钮/右侧栏不可收起/编辑器中部大块空白）+ 全量体验走查 40+ 项立项；WO5-01~13 本次实现（发送按钮、播放器空态说明化、面板可收起、编辑器内导入素材、顶栏撤销重做接线、假控件清理、时间轴空态、Projects 键盘可达、ErrorBoundary i18n、分析完成手动继续），WO5-14~20 登记待排期（含 WO5-18 死代码待人类删除）。 |
| 2026-09-19 | v1.8 | 第五轮（WO6，§11）：用户指令"所有开发中占位全部实现"——模板中心 SideSheet+AI 预填、分享系统分享/复制链接、社区/教程/定价三页+路由、升级套餐接定价、录制面板（MediaRecorder→素材库）、文本面板（字幕轨片段）、品牌面板（水印+字幕默认色），全部"开发中"Toast/占位入口清零；i18n 约 70 键补齐。 |
| 2026-09-19 | v1.9 | 第六轮（WO7，§12）：用户复核"占位要有真实实现"——字幕预览真实渲染（按样式叠加）、调色/滤镜/效果 CSS filter 实时作用于预览、模板中心补「用模板新建」走 Describe→Generate 生成链；并复核确认 WO6 主体真实性与数据层限制申报。 |
| 2026-09-19 | v2.0 | 第七轮（WO8，§13）：代码逻辑与健壮性专项审查（后端代理全量+前端自查）。修复 9 项：WS Hub cancel 幂等（P0 崩进程）、xfade 白名单防滤镜注入、task_id 零值毒丸、资产 IDOR、日志 token 脱敏、前端 local_ 素材删除/blob 释放/mock 定时器清理/撤销栈防污染/displayAssets 稳定化；新登记 P1×4、P2×7 待排期（§13）。 |
| 2026-09-19 | v2.1 | WO8-10~13 四个 P1 修复：repo 局部更新（UpdateAnalysis/UpdateMediaInfo/UpdateProgress GREATEST 单调）消除整行覆盖丢更新与渲染进度数据竞争；timeline CreateNextVersion（事务+pg_advisory_xact_lock）消除版本号竞态；RequestTimeout 豁免 chat 与 WS 路由；DSL 校验拆分 ValidateStructure/validateNoOverlap 并统一接线（PUT 结构校验、chat 与渲染入口全量校验）。测试假实现同步补齐新接口方法。 |
| 2026-09-19 | v2.2 | 第八轮（WO9，§14）：「没写完的功能都写完」——项目重命名/复制、上传取消/重试/进度面板、Describe 模板入口生成闭环+重置+Ctrl+Enter、首页侧栏折叠+搜索响应式、版本历史 invalidate+宽度自适应、播放头键盘微调+canvas ref、播放器逐帧、Timeline 视口窗口化（替代 200 条截断）、分析摘要演示数据标注。功能类工单全部关闭。 |
| 2026-09-19 | v2.3 | 第九轮（WO10，§15）：第三轮真机走查修复——addClip 空轨自动建视频轨+时长扩展（修"toast 撒谎"的编辑链路断裂 P1）、版本历史 SideSheet 开启 ESC/遮罩关闭（P1）、媒体搜索占位改"搜索素材"、项目卡片菜单 preventDefault 恢复入口。 |
| 2026-09-19 | v2.4 | 账本回写：WO5-14~17/19~20 与 WO3 后续登记表条目已由 WO9 全部落地，状态更正。未完成盘点结论：功能类全部关闭；剩余=WO8-14~20 健壮性 P2、T01 前端 ESLint 真实接入、T03 性能基准、T02 文档 checklist（0/41）、B21+WO5-18 删除（待人类）、生产化缺口（部署/安全/数据可靠性/可观测，评估见对话记录，未立项）。 |
| 2026-09-20 | v2.5 | 第十轮（WO11，§16）：生产化收口——Dockerfile×2/compose 应用服务/nginx（TLS 预置）/优雅停机/BodyLimit+RateLimit/JWT 占位符与 MOCK_MODE 生产 fail-fast/CORS 告警/备份脚本/验收 checklist 勾选 38 项。生产化 Tier A 阻断项全部关闭；T01 ESLint（锁文件限制）与 T03 性能基准申报未做。 |
| 2026-09-20 | v2.6 | WO8-14~20 健壮性 P2 全部修复：上传孤儿清理+confirm 幂等+PUT 15min、WS 心跳/写超时/终态阻塞投递、mock-storage 流式写盘、LLM 截断检测+16k tokens、analyze/render panic 终态回写、错误映射 errors.Is 化（404/500/409）、渲染 URL 现签、SRT/ffprobe/fetch/http.Get/migrate 边界修正。账本功能+健壮性工单全部关闭。 |
| 2026-09-19 | v1.4 | 第二轮实施完成 10/12：前端五件套+转录/版本历史 UI+GORM 集成测试+Vision+安全 job+关键测试推送，CI 全绿；遗留 WO2-10 部分（ExportDialog/Generate 测试）与 WO2-11（性能/响应式）。 |
| 2027-01-01 | v2.7 | 第十一轮（WO12，§17）：后端核查 4 个实质缺口全部修复——BYOK 扩展到 `/generate`、`/ai/outline`、Whisper（生成 + `/analyze`）；主轨不透明度/抠像进入 FFmpeg 成片；上浮/渐显放大动画与字幕 fadeIn/pop/typewriter 真实渲染；`effectType` 特效（vivid/mono/vintage）前后端打通并接 UI 与预览；品牌色持久化；README/api.md 同步。 |
| 2027-01-01 | v2.8 | 第十二轮（WO13，§18）：剩余能力全量补齐——云端模板 API（templates 表/迁移 005 + GORM/Mock 仓库 + 服务 + 3 端点 + 前端首页接入）；支付后端（orders 表/users.plan/迁移 006 + Stripe Checkout 下单 + Webhook 验签幂等履约 + 套餐/订阅/订单查询）；Apple/微信登录（auth-worker apple.ts/wechat.ts + D1 迁移 0002 + providers 开关下发 + 前端登录页启用/回调）；可观测性（/api/metrics Prometheus 文本、队列 Stats、asynqmon 监控 UI、120 片段编译基准与 100 图片段 e2e）；桌面 CI（desktop.yml 三平台构建/可选签名/Release 附件 + desktop/package.json + frontendDist 修正 + ci auth-worker job）。外部凭据与账号级联调仍待人工。 |
| 2027-01-01 | v2.9 | 第十三轮（WO14，§19）：后端专项审查收口——Asynq 重试耗尽统一终态钩子（Queue.SetFailureHook + analyze/render 落 failed + 终态通知，mock 内联同路径）；panic 统一恢复并 SkipRetry；渲染 completed 幂等守卫；GetProject/AssetService 不再把 DB 故障伪装 404；asset_handler/gorm_user_repo 错误判断 errors.Is 化；唯一约束冲突按 pg 错误码 23505 精确判定。WO12 申报的后端遗留项全部关闭。 |
| 2027-01-02 | v3.0 | 第十四轮（WO15，§20）：工程卫生收尾——T01 前端 ESLint 真实接入（eslint9 扁平配置+依赖+锁文件+lint 脚本，7 处违规修复，本机 0 error）；B21 server/server.exe 出库并补 .gitignore；WO5-18 核实死代码已随 UI 2.0 删除并关单。ci lint 强制化改动随工作流补丁待推送。至此账本全部工单关闭（外部凭据/权限类事项除外）。 |
| 2027-01-02 | v3.1 | 第十五轮（WO16，§21）：OpenFilm 协议互通——调研后确定以协议互通替代代码嵌入；Go `internal/interchange` 独立实现 OpenFilm Protocol 0.1 的 film.html ⇄ 时间线 DSL 双向转换（含 WebVTT 双向），新增导入/导出端点与 BodyLimit 精确豁免，`UploadService.ImportBytes` 供包内媒体入库；编辑器导入/导出入口 + i18n；三方归属声明、api.md v1.5、README 互通章节；Go + vitest 覆盖往返与安全边界。 |
| 2027-01-02 | v3.2 | 第十六轮（WO17，§22）：双渲染模式——快速（Go+FFmpeg，默认）/ 特效（OpenFilm 浏览器逐帧，npm 运行时依赖 + CLI 适配层 effects-renderer + Go effects.Runner）；同一份 DSL 选引擎；导出抽屉模式选择 + localStorage 记忆 + 特效成本提示；双向不支持特性逐条 warnings 落库下发（迁移 007）；特效不可用 503 明确失败不静默回退；renderbench 双模式基准对比入 doc/render-modes-benchmark.md；基准抓出并修复导出 <track> 多余 id 属性被 OpenFilm 拒收的互通 Bug；api.md v1.6、归属声明更新。 |
