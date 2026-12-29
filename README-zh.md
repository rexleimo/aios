# AIOS

[![Release](https://img.shields.io/github/v/release/rexleimo/aios?display_name=tag&sort=semver)](https://github.com/rexleimo/aios/releases)
[![AIOS 文档站 cli.rexai.top（中英日韩四语文档）](https://img.shields.io/badge/文档站-cli.rexai.top-0ea5e9)](https://cli.rexai.top/zh/)
[![rexai.top：AI Agent 与系统方向中文长文内容站](https://img.shields.io/badge/内容站-rexai.top-ff6b6b)](https://rexai.top)
[![AIOS 本地优先 Agent 控制平面架构（cli.rexai.top）](https://img.shields.io/badge/本地优先-Agent_控制平面-7c3aed)](https://cli.rexai.top/zh/architecture/)
[![License](https://img.shields.io/github/license/rexleimo/aios)](https://github.com/rexleimo/aios)
[![Node](https://img.shields.io/badge/node-24%20LTS-339933)](https://nodejs.org)

> **面向长程编码 Agent 的本地优先控制平面。**
> AIOS 补上你的 AI 编码助手缺少的能力——跨会话项目记忆、多 Agent 协作、可恢复的过夜任务、以及每次变更的可验证证据。**一句话，搞定任何复杂任务。**

**本项目的官方站点：**文档站是 [cli.rexai.top](https://cli.rexai.top/zh/)（中英日韩四语），每个版本的
发布博文在 [cli.rexai.top/blog](https://cli.rexai.top/blog/zh/)，AI Agent、Rust 与系统方向的中文长文在
[rexai.top](https://rexai.top)（RexAI 内容站·梦兽编程）。本 GitHub 仓库就是这两个站点的源头。

**它运行在你已有的 Agent 之上**——Codex CLI、Claude Code、Gemini CLI、OpenCode、Hermes、Grok、WorkBuddy、Pi、ZCode。AIOS 不是又一个 Agent 框架：Agent 还是你的 Agent，AIOS 只是在外围补上记忆、协调与验证这一层控制平面，且一切都在本地运行。

[为什么需要 AIOS](#为什么需要-aios) · [30 秒安装](#30-秒安装) · [完整安装与授权说明](docs-site/zh/installation.md) · [证据](#证据不是承诺) · [AIOS 文档站](https://cli.rexai.top/zh/) · [发布博客](https://cli.rexai.top/blog/zh/) · [RexAI 内容站](https://rexai.top) · [English README](README.md)

![AIOS 架构总览](docs-site/assets/visual-architecture-overview.svg)

## 为什么需要 AIOS

你的 AI 编码助手很聪明——但它在会话之间会忘记一切，无法独立协调多步骤工作，也没有办法验证自己的输出。长程任务（大型重构、发布交接、过夜运行）恰恰在单会话 Agent 的能力边界处崩掉。AIOS 解决这个问题：

| 你说 | AIOS 做 |
| --- | --- |
| "重构认证模块" | 记住上周的决策，选择正确的方法，完成修改，并验证它有效 |
| "审查这个 PR 并更新测试" | 将工作分配给多个并行 Agent，保持耦合变更的顺序，收集证据 |
| "今晚完成发布交接" | 运行完整目标，设置检查点，中断后可恢复，交付经过验证的结果 |
| "修复登录 bug" | 召回相关上下文，路由到最简单的修复路径，修复后先检查再给你看 |

**你的数据保持本地。** 一切——记忆、日志、验证证据——都在你的机器上运行，什么都不离开。

**你不需要改变工作方式。** 继续使用你已有的编码客户端。AIOS 补上它缺少的控制平面。

## 30 秒安装

macOS / Linux：

```bash
curl -fsSL https://github.com/rexleimo/aios/releases/latest/download/aios-install.sh | bash
source ~/.zshrc   # 或 ~/.bashrc
aios init --all
aios doctor --native --verbose
```

Windows PowerShell：

```powershell
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
irm https://github.com/rexleimo/aios/releases/latest/download/aios-install.ps1 | iex
. $PROFILE
aios init --all
aios doctor --native --verbose
```

安装器只完成桌面运行时安装和本机 Agent 检测。客户端接入、Skill / 上下文注入、MCP、Shell runtime 与 privacy guard 都要在桌面 Console 中查看预览并明确确认。完整界面步骤见[安装与授权流程](docs-site/zh/installation.md)。

需要项目级指引和记忆时，请在**项目根目录**执行。

无人值守：

```bash
node scripts/aios.mjs init --all --yes-compression-tools --yes-headroom-mcp
```

Token 智能随同一条命令装好：AIOS 会检测并安装 **RTK**（https://github.com/rtk-ai/rtk — Rust CLI 代理，压缩命令输出 60-90%）与 **Caveman**（https://github.com/JuliusBrussee/caveman — Claude Code skill，压缩 Agent 输出约 75%），并接入 **Headroom** MCP 提供显式压缩与取回。三者全部本地运行，AIOS 不再自带拦截运行时。

**装好了的判断标准：**

- `aios doctor --native --verbose` 报告你的客户端已检测并同步
- 项目根目录出现 `.aios/context-db/index.json`
- `aios memo search "任意词"` 能正常返回

## 打开个人 Bot

在包含桌面组件的本版本中，交互式 `aios` 或 `aios bot` 打开 AIOS 主窗口。使用源码时，在仓库根目录运行 `npm run ui:build` 和 `npm run app`。选择当前项目后，可直接在「新对话」提问，或从左侧切换项目会话、收件箱、自动化和插件中心。

### 派发真实任务

1. 运行 `aios bot workers --json` 检查本机 Claude Code 和 Codex 的命令与参数。客户端需要各自完成登录。此检查不验证账号额度或模型服务。
2. 核对右上角的 Git 项目。将输入框下方的「对话」切换到「派发任务」，点「+」选择已有文件，输入修改要求。最多选择 8 个文本文件，每个不超过 64,000 字节。可选客户端和已配置的模型。发送后，指令、最近的会话上下文、选中的文件内容及引用的记忆会发送给客户端及其模型服务，可能消耗额度。请勿提交敏感信息。
3. AIOS 基于 Git HEAD 建立独立工作树，放入所选文件的当前内容，校验模型返回的修改。打开「改动」审阅差异。如有检查请求，在会话或收件箱中单次批准或拒绝。批准检查不会改写项目。确认写入后，AIOS 才把改动写回当前工作区。原文件有变化时会停止写入。
4. 桌面会话和提醒按项目保存。显式执行 `aios bot start` 仍可运行旧版独立服务，`aios bot status` 和 `aios bot stop` 只管理该服务。

### 管理登录自启

在目标项目中运行 `aios bot autostart enable --dry-run` 预览，再用 `aios bot autostart enable` 登记当前用户登录项。使用 `aios bot autostart status` 核对当前路径是否匹配，`aios bot autostart disable` 取消后续登录启动。Windows 使用启动文件夹快捷方式，macOS 使用 LaunchAgent。

登录时执行 `aios bot desktop-start`，在后台启动与 AIOS 桌面共用的工作区服务，并恢复其他可用项目中已启用的提醒。已运行的服务会复用。不会自动开窗、重放任务或批准命令。取消登记不终止当前进程。旧版登录项需要重新运行一次 `enable` 才会更新。

### 试用隔离插件

将下面的示例保存为 UTF-8 文件 `sample.json`。它只输出 `OK`。

```json
{"id":"sample","runtime":"wasm-v1","permissions":[],"module":"AGFzbQEAAAABCAJgAX8AYAAAAhQBBGFpb3MLb3V0cHV0X2J5dGUAAAMCAQEHBwEDcnVuAAEKDgEMAEHPABAAQcsAEAAL"}
```

运行 `aios bot plugin inspect --file sample.json` 查看权限与 SHA-256。核对来源和内容后，将下列 `SHA256` 替换为实际摘要。摘要只能固定版本，不能证明发布者身份。

```shell
aios bot plugin install --file sample.json --trust SHA256
aios bot plugin list
aios bot plugin run --id sample --input hello
aios bot plugin remove --id sample
```

安装后可在聊天页点击「刷新」并运行插件。移除会撤销信任，已缓存的文件仍保留。插件采用独立 Node 子进程运行 Base64 编码的 WebAssembly 模块，导出无参数 `run`。仅提供 `aios.input_size()`、`input_byte(i)`、`output_byte(b)` 和经授权的 `inbox_byte(b)`。输入输出均为 UTF-8，收件箱写入需要声明 `inbox.write` 并从 Bot 页面调用。运行限时 3 秒，不提供 WASI、文件或网络接口。这套限制仅适用于 `wasm-v1`，不覆盖任意 Node 或原生插件，也不提供操作系统级隔离。

### Node 与 LiteBox 插件

运行 `aios bot plugin runtimes --json` 查看后端。用下面的内容创建 `greet.mjs`。

```js
export default async function greet(input) {
  return '你好，' + input;
}
```

```shell
aios bot plugin pack --runtime node-v1 --id greet --file greet.mjs --out greet.json
aios bot plugin inspect --file greet.json
aios bot plugin install --file greet.json --trust SHA256
aios bot plugin run --id greet --input AIOS
```

安装前用核对过的摘要替换 `SHA256`。Node 插件是单文件 UTF-8 ESM，可用 Node 内置模块。默认导出接收文本和能力对象，返回文本。打包加 `--inbox` 后，页面运行时可通过 `host.notify(text)` 写一条收件箱消息。独立 Node 进程开启权限模型，不继承宿主环境变量，不加载二进制扩展。**只安装可信代码，Node 进程仍可联网。** Node 插件和 LiteBox 调用限时 5 秒，文本输出上限 64 KiB。

Bot 默认在 `~/.aios/litebox/v0.1.0/` 查找可信的微软 LiteBox 运行器。也可在启动 Bot 前用 `AIOS_LITEBOX_RUNNER` 指定运行器的绝对路径。运行器探测只检查参数支持，不能验证其来源。格式取决于运行 Bot 的系统。

- Linux 或 WSL 内运行的 Bot 使用 `litebox_runner_linux_userland`，输入是 x86-64 Linux ELF，运行器使用 `--unstable --rewrite-syscalls`。建议静态链接。
- Windows Bot 使用 `litebox_runner_linux_on_windows_userland.exe`，输入是已由 LiteBox 工具链重写的未压缩 USTAR 归档。首个文件必须是名为 `plugin` 的可执行 ELF，入口为 `/plugin`。打包命令不会重写系统调用。
- 使用 `aios bot plugin pack --runtime litebox-v1 --id demo --file guest.tar --out demo.json` 打包。Linux 将文件名换成对应 ELF。检查摘要、安装及调用方式与上例一致。缺少后端或格式不匹配会拒绝执行。

LiteBox 客体从标准输入读取一行 JSON-RPC 2.0 请求。方法为 `run`，参数是 `{input, permissions}`。标准输出只能写一条带相同请求 ID 的响应，`result.output` 是文本，`result.inbox` 可选并要求授权。诊断信息写入标准错误。

### 批准工作区命令

在「最近任务」中为已完成任务选择检查，点「预览命令」，核对工作区和参数后批准或拒绝。客户端也可在结果中提出一项待批检查。每次批准只执行一次，拒绝或服务中断不会自动重试。结果显示退出码和输出。

允许的命令为 `git status --short`、`git diff --stat`、`git diff --check` 和 `node --check <工作区相对路径>`。最后一项只检查普通的 JS、MJS 或 CJS 文件。宿主用独立参数启动程序，禁用 Shell 字符串解释，限时 10 秒。自定义 worker 的 `run-command` 事件必须提供字符串数组，例如 `"command":["git","status","--short"]`。

## 用插件扩展 AIOS

直接从 GitHub 安装社区插件，并固定到 AIOS 解析出的 commit：

```bash
aios plugin install github:owner/repo#v1.2.3
# 别名：aios plugin add github:owner/repo#v1.2.3
```

插件可以增加 Console 页面、集成、模型供应商、网关 middleware、客户端连接、动作和用量聚合。AIOS 把 checkout 存在 `.aios/plugins/<id>`，绝不运行仓库构建脚本。

生命周期命令、manifest 契约、信任边界与 Pull Request 贡献路径见[插件指南](https://cli.rexai.top/zh/plugins/)。

## 下一步去哪儿

刚装完 AIOS，是离开 GitHub、走到站点上去的最佳时刻。三道门，都在 GitHub 外面：

| 你想要的 | 去哪儿 |
| --- | --- |
| 完整指南、命令参考、故障恢复 | **[AIOS 文档站 — cli.rexai.top](https://cli.rexai.top/zh/)** —— 中英日韩四语文档 |
| 每个能力背后的发布故事与证据 | **[AIOS 发布博客 — cli.rexai.top/blog/zh](https://cli.rexai.top/blog/zh/)** —— 一个版本一篇，带验证记录 |
| AI Agent、Rust 与系统方向的中文长文 | **[RexAI 内容站 — rexai.top](https://rexai.top)** —— 梦兽编程 |

如果它帮你保住了一个过夜任务，点个 Star 就是让更多人找到它的方式：[github.com/rexleimo/aios](https://github.com/rexleimo/aios)。

## 证据，不是承诺

Agent 的口头承诺不值钱，所以 AIOS 从设计上就不需要你"信"它：

- **每次运行都留下证据。** Harness 运行产出证据信封——命令、退出码、哈希、测试输出——写进 `.aios/` 目录，而不是口头保证。见 [Solo Harness](https://cli.rexai.top/zh/solo-harness/)。
- **项目自我验证。** 每个发布都通过脚本测试套件和严格的 `typecheck && test && build` 门禁，[changelog](https://cli.rexai.top/zh/changelog/) 记录改了什么、为什么改。
- **安装可检查。** `aios doctor --native --verbose` 如实报告检测、同步、跳过了什么，没有静默副作用。
- **记忆可检查。** ContextDB 按需读取且完全本地：用 `aios memo search` 搜出 Agent 记得什么，数据不离开你的机器。

AIOS 由 [Rex](https://rexai.top) 公开维护——发布历史就是一份持续交付、持续验证的记录。

## 它怎么拼在一起

```text
你的编码客户端（codex / claude / gemini / opencode / hermes / grok / workbuddy / pi / zcode / qoder）
        │
        ▼
  AIOS 指引 + Workflow Policy
        │
        ├── ContextDB    本地项目记忆（按需拉取）
        ├── rex-harness  软件工程控制面（Fact → Capability → Evidence）
        ├── Team / Solo  并行协作或可恢复长任务
        └── Doctor / Privacy / 验证证据
```

![工作流路由](docs-site/assets/visual-workflow-policy.svg)

`rex-harness` 是 AIOS 规划运行时的必需内核。Release 安装包已内置固定版本 submodule，**不需要**再装第二个 npm 包，也不需要单独起 rex MCP。源码开发建议：

```bash
git clone --recurse-submodules https://github.com/rexleimo/aios.git
```

若普通 clone 没拉 submodule，`aios init` / `aios setup` 会尝试 `git submodule update --init --recursive -- rex-harness`，失败时给出明确修复提示。

新安装默认走 Rex 工作流；Superpowers 已作为 AIOS 工作流组件退役。详见 [Rex 工作流迁移](https://cli.rexai.top/zh/superpowers/)。

## 快速体验

```bash
# 初始化项目标记与已检测客户端的指引
aios init --all

# 检查安装、原生客户端同步、安全门禁
aios doctor --native --verbose

# 保存并搜索一条持久项目决策
aios memo add "保持认证测试严格"
aios memo search "认证"

# 并行工作或可恢复目标
aios work "审查 auth 模块并更新测试"
aios team 3:codex "审查 auth 模块并更新测试"
aios harness run --objective "完成发布交接" --worktree

# 预览自适应策略，不创建真实计划
aios plan auto-gate --task "重构 auth 模块" --dry-run --json
```

项目标记会把客户端指向 `.aios/context-db/index.json`。ContextDB 是**按需读取**：Agent 搜索/召回相关资料，而不是每次提示塞完整历史。

![ContextDB 记忆循环](docs-site/assets/visual-contextdb-memory-loop.svg)

### 用短指令匹配项目技能

在项目的 `.aios/skill-aliases.json` 中填写 `{"一套多拍": "outfit"}`，即可用「一套多拍」或「一套多拍，只看照片」匹配本地的 `skills/outfit/SKILL.md`。把 `outfit` 换成实际技能目录名。别名不含空格，放在请求开头，后面可用逗号或空格接补充要求。精确匹配优先，配置缺失、格式无效或找不到技能时仍按原规则检索。命中仅提供技能参考，输入校验和操作授权仍然生效。

## 支持的客户端

已支持的编码客户端提供原生或兼容集成——同样的项目记忆、同样的工作流策略、同样的验证证据：

`codex` · `claude` · `gemini` · `opencode` · `hermes` · `grok`（Grok Build） · `workbuddy`（CodeBuddy CLI） · `pi`（Pi Coding Agent） · `zcode`（ZCode 桌面端 + 内置 CLI） · `qoder`（Qoder IDE + CLI）

不同客户端功能深度可能不同，请以 `aios doctor --native --verbose` 本机结果为准。

## 文档地图

| 你想做什么 | 从这里开始 |
| --- | --- |
| 安装并验证 | [快速开始](https://cli.rexai.top/zh/getting-started/) |
| Agent 为什么会忘记上下文 | [为什么 Agent 会忘记上下文](https://cli.rexai.top/zh/why-agents-forget-context/) |
| 过夜 / 可恢复运行 | [过夜 Agent 运行](https://cli.rexai.top/zh/overnight-agent-runs/) |
| 编码 Agent 怎么选 | [Claude Code vs Codex vs Gemini](https://cli.rexai.top/zh/claude-code-vs-codex-vs-gemini/) |
| Windows 恢复 | [Windows 指南](https://cli.rexai.top/zh/windows-guide/) |
| 选对工作流路径 | [工作流策略](https://cli.rexai.top/zh/workflow-policy/) |
| 项目记忆 | [ContextDB](https://cli.rexai.top/zh/contextdb/) |
| Token / 压缩边界 | [Token Intelligence](https://cli.rexai.top/zh/token-compression/) |
| 多 Agent 协作 | [Agent Team](https://cli.rexai.top/zh/team-ops/) |
| 可恢复长任务 | [Solo Harness](https://cli.rexai.top/zh/solo-harness/) |
| 按意图找命令 | [按场景找命令](https://cli.rexai.top/zh/use-cases/) |
| 运行时分层 | [架构](https://cli.rexai.top/zh/architecture/) |
| 版本与教程 | [博客](https://cli.rexai.top/blog/zh/) |

## 作者与生态

AIOS 由 [Rex](https://rexai.top)（[@rexleimo](https://github.com/rexleimo)）开发维护，他在 [RexAI 内容站](https://rexai.top)（梦兽编程）持续写 AI Agent、Rust 与系统方向的中文文章。

| 站点 | 内容 |
| --- | --- |
| [cli.rexai.top](https://cli.rexai.top) | AIOS 文档、指南与博客 |
| [rexai.top](https://rexai.top) | 作者博客——AI Agent、Rust 与系统（中文） |
| [os.rexai.top](https://os.rexai.top) | RexOS——配套的 Agent OS 项目 |
| [tool.rexai.top](https://tool.rexai.top) | 免费开发者工具 |

问题或反馈请 [提 issue](https://github.com/rexleimo/aios/issues)。如果 AIOS 帮你跑成过一次过夜任务，点个 ⭐ Star 让更多开发者看到它。

## 环境要求

- Git
- Node.js **24 LTS** 与 npm
- Windows：PowerShell 5.x 或 7
- 至少一个受支持的编码客户端

## 开发

```bash
git clone --recurse-submodules https://github.com/rexleimo/aios.git
cd aios
npm run test:scripts
cd mcp-server && npm run typecheck && npm test && npm run build
```

## 子项目

| 路径 | 作用 |
| --- | --- |
| [`rex-harness/`](rex-harness/) | 可独立运行的软件工程控制面（Fact / Capability / Evidence） |
| [`mcp-server/`](mcp-server/) | 遗留 Playwright MCP 兼容路径；默认浏览器路径为 browser-use CDP |

## 许可

版本历史见 [CHANGELOG.md](CHANGELOG.md)。
