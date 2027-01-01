# Third-Party Notices / 第三方代码来源说明

WeaveClip 坚持“能抄就抄、抄了必须写清楚”的原则。本文件列出仓库中**直接移植或改写**了代码的第三方项目、
对应文件、许可证，以及**只参考思路、未复制代码**的项目。每个被移植的源文件头部也有同样的来源标注。

## 1. 直接移植 / 改写（代码级）

| 来源项目 | 许可证 | WeaveClip 中的文件 | 移植内容 | 主要改动 |
| --- | --- | --- | --- | --- |
| [earendil-works/pi](https://github.com/earendil-works/pi) `packages/agent/src/agent-loop.ts` | MIT | `server/internal/harness/agent.go` | Agent 循环结构：`agent_start / turn_start / message_start|end / tool_execution_start|end / turn_end / agent_end` 事件序列；“模型调用 → 工具调用 → 结果回填 → 再调用”的循环与 `maxTurns` 保护 | TypeScript → Go；事件改为回调 + 结构体；工具执行改为串行（剪辑操作需顺序应用到同一时间线） |
| [openai/codex](https://github.com/openai/codex) `codex-rs/core/src/context_manager/normalize.rs`, `codex-rs/utils/output-truncation/src/lib.rs`, `codex-rs/core/src/compact.rs`, `codex-rs/prompts/templates/compact/*.md` | Apache-2.0 | `server/internal/harness/context.go` | 工具调用/结果配对归一化（移除孤儿结果、补齐缺失结果）、工具输出按字节预算“保留首尾”截断并附说明、超出预算时的 handoff summary 压缩；`SUMMARIZATION_PROMPT` 与 `SUMMARY_PREFIX` 为原文 | Rust → Go；不做精确 token 计数，改为近似估算；摘要以 user 消息回填 |
| [google/adk-go](https://github.com/google/adk-go) `internal/toolinternal/tool.go` | Apache-2.0 | `server/internal/harness/tool.go` | 工具接口 + 注册表形态、`PanicError`（工具 panic 恢复为错误结果，不拖垮进程） | 去掉对 genai 类型的依赖，改为与厂商无关的 `ToolDeclaration`（JSON Schema） |

## 1b. 协议互通（独立实现，遵循公开协议规范）

| 来源项目 | 许可证 | WeaveClip 中的文件 | 说明 |
| --- | --- | --- | --- |
| [openfilm/openfilm](https://github.com/openfilm/openfilm)（OpenFilm Protocol 0.1，规范 `plugins/film/SPEC.md`） | MIT | `server/internal/interchange/openfilm.go`、`server/internal/interchange/convert.go` | **未复制任何 OpenFilm 源码**。WeaveClip 以 Go 独立实现该协议的解析 / 生成（`film.html` ⇄ WeaveClip 时间线 DSL 双向转换、WebVTT 字幕双向），使两边工程可互相导入导出。协议中的 `--of-*` 自定义属性、`overrides`、`data-openfilm-frame-cut` 等名称归 OpenFilm 项目所有；导出的 `film.html` 注明来源协议。**另**：`effects-renderer/` 以 npm 运行时依赖方式安装 `openfilm@1.0.0`（MIT，见其包内 LICENSE），驱动其官方 CLI 做特效模式逐帧渲染；WeaveClip 仅编写适配层 `effects-renderer/render.mjs`，未复制、未修改 OpenFilm 源码 |

## 2. 只参考设计、未复制代码

以下项目在选型与设计阶段被阅读和对比，WeaveClip **没有**从中复制代码，但其公开设计影响了我们的取舍：

| 项目 | 语言 / 许可证 | 参考点 |
| --- | --- | --- |
| [anthropics/claude-code](https://github.com/anthropics/claude-code) | 闭源（仓库仅Issue/文档） | 工具调用前后向用户展示“将要做什么 / 做了什么”的交互节奏；无源码可抄 |
| [anomalyco/opencode](https://github.com/anomalyco/opencode) | Rust / MIT | 会话（session）与消息归一化分层 |
| [xai-org/grok-build](https://github.com/xai-org/grok-build) | Rust / Apache-2.0 | `xai-agent-lifecycle` 的 turn / session 生命周期事件模型，`xai-chat-state` 的压缩模式 |
| [zai-org/ZCode](https://github.com/zai-org/ZCode) | TypeScript / Apache-2.0 | harness 可扩展性与插件化工具注册的边界 |
| [MiniMax-AI/minimax-code](https://github.com/MiniMax-AI/minimax-code) | TypeScript / MIT | “成本与注意力约束”下的上下文裁剪策略 |
| [google-gemini/gemini-cli](https://github.com/google-gemini/gemini-cli), [cline/cline](https://github.com/cline/cline), [QwenLM/qwen-code](https://github.com/QwenLM/qwen-code) | TypeScript / Apache-2.0 | 流式 tool calling 的事件粒度 |
| [openclaw/openclaw](https://github.com/openclaw/openclaw) | TypeScript / MIT | 多会话压缩与工具结果保留 |
| [tmc/langchaingo](https://github.com/tmc/langchaingo) | Go / MIT | Go 生态中工具接口的惯例命名 |
| [charmbracelet/crush](https://github.com/charmbracelet/crush) | Go / FSL（非 OSI 标准许可） | **未复制**：许可证含竞争限制，仅做 Go 实现方式参考 |

## 3. 许可证全文

OpenFilm（openfilm/openfilm）采用 MIT 许可证，正文与下方 MIT 文本相同，版权归属 `Copyright (c) 2026 OpenFilm Contributors`。

### MIT（earendil-works/pi）

```
MIT License

Copyright (c) 2026 Earendil Inc.

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

### Apache License 2.0（openai/codex, google/adk-go）

```
Apache License
                           Version 2.0, January 2004
                        http://www.apache.org/licenses/

TERMS AND CONDITIONS FOR USE, REPRODUCTION, AND DISTRIBUTION

1.  Definitions.

    "License" shall mean the terms and conditions for use, reproduction,
    and distribution as defined by Sections 1 through 9 of this document.

    "Licensor" shall mean the copyright owner or entity authorized by
    the copyright owner that is granting the License.

    "Legal Entity" shall mean the union of the acting entity and all
    other entities that control, are controlled by, or are under common
    control with that entity. For the purposes of this definition,
    "control" means (i) the power, direct or indirect, to cause the
    direction or management of such entity, whether by contract or
    otherwise, or (ii) ownership of fifty percent (50%) or more of the
    outstanding shares, or (iii) beneficial ownership of such entity.

    "You" (or "Your") shall mean an individual or Legal Entity
    exercising permissions granted by this License.

    "Source" form shall mean the preferred form for making modifications,
    including but not limited to software source code, documentation
    source, and configuration files.

    "Object" form shall mean any form resulting from mechanical
    transformation or translation of a Source form, including but
    not limited to compiled object code, generated documentation,
    and conversions to other media types.

    "Work" shall mean the work of authorship, whether in Source or
    Object form, made available under the License, as indicated by a
    copyright notice that is included in or attached to the work
    (an example is provided in the Appendix below).

    "Derivative Works" shall mean any work, whether in Source or Object
    form, that is based on (or derived from) the Work and for which the
    editorial revisions, annotations, elaborations, or other modifications
    represent, as a whole, an original work of authorship. For the purposes
    of this License, Derivative Works shall not include works that remain
    separable from, or merely link (or bind by name) to the interfaces of,
    the Work and Derivative Works thereof.

    "Contribution" shall mean any work of authorship, including
    the original version of the Work and any modifications or additions
    to that Work or Derivative Works thereof, that is intentionally
    submitted to Licensor for inclusion in the Work by the copyright owner
    or by an individual or Legal Entity authorized to submit on behalf of
    the copyright owner. For the purposes of this definition, "submitted"
    means any form of electronic, verbal, or written communication sent
    to the Licensor or its representatives, including but not limited to
    communication on electronic mailing lists, source code control systems,
    and issue tracking systems that are managed by, or on behalf of, the
    Licensor for the purpose of discussing and improving the Work, but
    excluding communication that is conspicuously marked or otherwise
    designated in writing by the copyright owner as "Not a Contribution."

    "Contributor" shall mean Licensor and any individual or Legal Entity
    on behalf of whom a Contribution has been received by Licensor and
    subsequently incorporated within the Work.

2.  Grant of Copyright License. Subject to the terms and conditions of
    this License, each Contributor hereby grants to You a perpetual,
    worldwide, non-exclusive, no-charge, royalty-free, irrevocable
    copyright license to reproduce, prepare Derivative Works of,
    publicly display, publicly perform, sublicense, and distribute the
    Work and such Derivative Works in Source or Object form.

3.  Grant of Patent License. Subject to the terms and conditions of
    this License, each Contributor hereby grants to You a perpetual,
    worldwide, non-exclusive, no-charge, royalty-free, irrevocable
    (except as stated in this section) patent license to make, have made,
    use, offer to sell, sell, import, and otherwise transfer the Work,
    where such license applies only to those patent claims licensable
    by such Contributor that are necessarily infringed by their
    Contribution(s) alone or by combination of their Contribution(s)
    with the Work to which such Contribution(s) was submitted. If You
    institute patent litigation against any entity (including a
    cross-claim or counterclaim in a lawsuit) alleging that the Work
    or a Contribution incorporated within the Work constitutes direct
    or contributory patent infringement, then any patent licenses
    granted to You under this License for that Work shall terminate
    as of the date such litigation is filed.

4.  Redistribution. You may reproduce and distribute copies of the
    Work or Derivative Works thereof in any medium, with or without
    modifications, and in Source or Object form, provided that You
    meet the following conditions:

    (a) You must give any other recipients of the Work or
    Derivative Works a copy of this License; and

    (b) You must cause any modified files to carry prominent notices
    stating that You changed the files; and

    (c) You must retain, in the Source form of any Derivative Works
    that You distribute, all copyright, patent, trademark, and
    attribution notices from the Source form of the Work,
    excluding those notices that do not pertain to any part of
    the Derivative Works; and

    (d) If the Work includes a "NOTICE" text file as part of its
    distribution, then any Derivative Works that You distribute must
    include a readable copy of the attribution notices contained
    within such NOTICE file, excluding those notices that do not
    pertain to any part of the Derivative Works, in at least one
    of the following places: within a NOTICE text file distributed
    as part of the Derivative Works; within the Source form or
    documentation, if provided along with the Derivative Works; or,
    within a display generated by the Derivative Works, if and
    wherever such third-party notices normally appear. The contents
    of the NOTICE file are for informational purposes only and
    do not modify the License. You may add Your own attribution
    notices within Derivative Works that You distribute, alongside
    or as an addendum to the NOTICE text from the Work, provided
    that such additional attribution notices cannot be construed
    as modifying the License.

    You may add Your own copyright statement to Your modifications and
    may provide additional or different license terms and conditions
    for use, reproduction, or distribution of Your modifications, or
    for any such Derivative Works as a whole, provided Your use,
    reproduction, and distribution of the Work otherwise complies with
    the conditions stated in this License.

5.  Submission of Contributions. Unless You explicitly state otherwise,
    any Contribution intentionally submitted for inclusion in the Work
    by You to the Licensor shall be under the terms and conditions of
    this License, without any additional terms or conditions.
    Notwithstanding the above, nothing herein shall supersede or modify
    the terms of any separate license agreement you may have executed
    with Licensor regarding such Contributions.

6.  Trademarks. This License does not grant permission to use the trade
    names, trademarks, service marks, or product names of the Licensor,
    except as required for reasonable and customary use in describing the
    origin of the Work and reproducing the content of the NOTICE file.

7.  Disclaimer of Warranty. Unless required by applicable law or
    agreed to in writing, Licensor provides the Work (and each
    Contributor provides its Contributions) on an "AS IS" BASIS,
    WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or
    implied, including, without limitation, any warranties or conditions
    of TITLE, NON-INFRINGEMENT, MERCHANTABILITY, or FITNESS FOR A
    PARTICULAR PURPOSE. You are solely responsible for determining the
    appropriateness of using or redistributing the Work and assume any
    risks associated with Your exercise of permissions under this License.

8.  Limitation of Liability. In no event and under no legal theory,
    whether in tort (including negligence), contract, or otherwise,
    unless required by applicable law (such as deliberate and grossly
    negligent acts) or agreed to in writing, shall any Contributor be
    liable to You for damages, including any direct, indirect, special,
    incidental, or consequential damages of any character arising as a
    result of this License or out of the use or inability to use the
    Work (including but not limited to damages for loss of goodwill,
    work stoppage, computer failure or malfunction, or any and all
    other commercial damages or losses), even if such Contributor
    has been advised of the possibility of such damages.

9.  Accepting Warranty or Additional Liability. While redistributing
    the Work or Derivative Works thereof, You may choose to offer,
    and charge a fee for, acceptance of support, warranty, indemnity,
    or other liability obligations and/or rights consistent with this
    License. However, in accepting such obligations, You may act only
    on Your own behalf and on Your sole responsibility, not on behalf
    of any other Contributor, and only if You agree to indemnify,
    defend, and hold each Contributor harmless for any liability
    incurred by, or claims asserted against, such Contributor by reason
    of your accepting any such warranty or additional liability.

END OF TERMS AND CONDITIONS

APPENDIX: How to apply the Apache License to your work.

      To apply the Apache License to your work, attach the following
      boilerplate notice, with the fields enclosed by brackets "[]"
      replaced with your own identifying information. (Don't include
      the brackets!)  The text should be enclosed in the appropriate
      comment syntax for the file format. We also recommend that a
      file or class name and description of purpose be included on the
      same "printed page" as the copyright notice for easier
      identification within third-party archives.

Copyright 2025 OpenAI

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

       http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
```

## 4. 维护约定

- 新增任何来自第三方仓库的代码，必须：① 在源文件头部注明来源路径、许可证与改动；② 在本文件第 1 节追加一行。
- 不接受 GPL / AGPL / FSL 等具传染性或竞争限制许可证的代码进入 `server/`、`web/`、`auth-worker/`。
