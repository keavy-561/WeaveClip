# WeaveClip 视觉与交互设计规范（UI 2.0）

> 当前生效版本：Deep Graphite + Weave Teal / AI Violet 深色专业剪辑体系（旧版浅色 Morandi + Semi Design 规范已废止）。

## 1. 设计理念

- **骨架学剪映专业版**：零学习成本的五区剪辑布局（顶栏 / 媒体库 / 预览台 / 检查器 + 底部多轨时间轴）。
- **灵魂是 AI 副驾**：AI 不替用户做黑盒决定，而是生成**可预览、可应用、可撤销的“剪辑修改单”**。
- **经纬编织（Weave）品牌记忆点**：经纬交错的织纹 Logo，织青与编织紫交织呼应手动创作与 AI 智能的协作。

## 2. 色彩 Token（Tailwind v4 `@theme`）

| Token / Tailwind 类 | 色值 | 用途 |
| --- | --- | --- |
| `weave-bg` | `#131417` | 全局画布与主背景 |
| `weave-panel` | `#1B1C20` | 一级面板（素材库 / AI 栏 / 检查器） |
| `weave-elev` | `#24262B` | 浮起卡片、输入框、按钮二级态 |
| `weave-elev2` | `#2A2C33` | hover 浮起态 |
| `weave-line` | `#2E3037` | 1px 分隔线 / 常规边框 |
| `weave-teal` | `#2DD4BF` | **手动功能主色**：选中框、播放头、主按钮、已应用态 |
| `weave-ai` | `#8B7CFF` | **AI 语义色**：织剪入口、修改单、AI 预览 ghost、快捷指令 |
| `weave-txt` / `txt2` / `txt3` | `#F3F4F6` / `#A3A7B0` / `#6E7380` | 三级文字层级 |

品牌库支持将自定义品牌色写入 CSS 变量 `--color-weave-teal`，编辑器内所有织青 Token 实时跟随。

## 3. 字体与数值

- 正文字体：Inter / Noto Sans SC / PingFang SC，12–13px 高密度排版。
- 时间码、时间轴刻度、倍速、尺寸参数：JetBrains Mono / ui-monospace + `tabular-nums`。

## 4. 关键交互

1. **修改单生命周期**：`pending`（预览对比 / 应用到时间轴 / 忽略）→ `applied`（展示“已应用”绿态并可一键 `撤销此次修改`）→ 支持从全局撤销栈 `⌘Z / Ctrl+Z` 回退。
2. **预览态安全**：预览只作用于 `selectDisplayedDsl` 的派生视图，时间轴以紫色虚线/光环标出受影响片段，正式 `dsl` 不变。
3. **多轨时间轴**：T1 字幕、V2 画中画、V1 主视频、A1 配乐四轨；支持 Pointer 事件拖动片段、左右边缘修剪、相邻边缘磁吸、删除后 V1 自动压实、点击刻度尺或轨道空白处定位播放头。
4. **导出**：做成编辑器右侧滑出抽屉而非独立路由，参数直接对应后端 `renderService.start(projectId, { format, resolution, fps })`。
