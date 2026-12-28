# AGENTS.md — 前端开发协作指南（UI 2.0）

## 技术栈与布局约束

- 前端：**React 18 + TypeScript (strict) + Vite 6 + Tailwind CSS v4 + assistant-ui + Radix UI（shadcn 风格原子组件）+ Zustand/Immer**。
- 包管理器：**pnpm 9**（`packageManager: pnpm@9.15.9`），禁止提交 `package-lock.json`。
- 已全面移除 Semi Design，**禁止重新引入 `@douyinfe/semi-ui` 或 `@douyinfe/semi-icons`**。
- 核心页面：`/`（首页/草稿箱）、`/create`（AI 创作引导）、`/editor/:projectId`（专业编辑器）、`/login`。
  不再保留 Community / Pricing / Tutorials 营销页路由（统一重定向回首页）。

## UI 2.0 视觉规范

1. 骨架学剪映专业版：顶栏 48px、左侧工具轨 56px + 面板 262px、中央预览、织剪 AI 栏 356px、右侧检查器 286px、底部全宽时间轴 284px。
2. 双强调色语义必须严格区分，不得混用：
   - **织青 `#2DD4BF`（`weave-teal`）**：手动选中、播放头、主按钮、确认/已应用态。
   - **编织紫 `#8B7CFF`（`weave-ai`）**：AI 入口、织剪对话、待应用修改单、AI 预览态。
3. 深石墨背景分层：`weave-bg #131417` → `weave-panel #1B1C20` → `weave-elev #24262B` → `weave-line #2E3037`。
4. 时间码/数值统一 `font-mono` + `tabular-nums`（JetBrains Mono / ui-monospace）。
5. 交互组件复用 `src/components/ui/` 下的 Button、Input、Slider、Switch、Badge、Dialog；Slider 绑定
   使用 `updateSelectedClipTransient` + `endClipEdit`，避免拖动过程刷爆撤销栈。

## AI 织剪与修改单规则

- 对话基于 `assistant-ui` 的 `useLocalRuntime` + 自定义 `ChatModelAdapter`（`src/utils/chatAdapter.ts`）。
- AI 输出通过 `data` message part（`name: 'timeline-proposal'`）携带 `ProposalCardData` 渲染修改单卡片。
- AI 修改单必须使用原生 `EditingOperation`（`src/types/timeline.ts`），确保兼容后端
  `POST /api/projects/:id/chat` 与 `PUT /api/projects/:id/timeline`。
- 任何 AI 批量修改都必须先进入预览（`proposalPreviewId`），正式 `dsl` 仅在用户点击“应用到时间轴”后更新，
  并写入 Immer 快照撤销栈（`past`/`future`）。
- 用户可用语言中英文切换，AI 快捷指令文案在 `src/utils/aiMockPlan.ts` 中做了中英意图匹配，修改文案时同步更新正则。

## 提交前必过门禁（与 CI 完全一致）

```bash
cd web
pnpm install --frozen-lockfile
pnpm test:run
pnpm build          # 内含 check:i18n + tsc -b + vite build
pnpm run check:i18n
```

注意：
- `tsconfig.json` 开启 `noUnusedLocals` / `noUnusedParameters`，不得留未使用变量或导入。
- `scripts/check-i18n.mjs` 只识别字面量 `t('ns.key')`，所有动态 key 必须同时预置进 `src/locales/zh.json` 与 `en.json`。
