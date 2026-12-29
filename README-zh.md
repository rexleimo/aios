# AIOS

[![Release](https://img.shields.io/github/v/release/rexleimo/aios?display_name=tag&sort=semver)](https://github.com/rexleimo/aios/releases)
[![AIOS 文档站 cli.rexai.top（中英日韩四语文档）](https://img.shields.io/badge/文档站-cli.rexai.top-0ea5e9)](https://cli.rexai.top/zh/)
[![rexai.top：AI Agent 与系统方向中文长文内容站](https://img.shields.io/badge/内容站-rexai.top-ff6b6b)](https://rexai.top)
[![AIOS 本地优先 Agent 控制平面架构（cli.rexai.top）](https://img.shields.io/badge/本地优先-Agent_控制平面-7c3aed)](https://cli.rexai.top/zh/architecture/)
[![License](https://img.shields.io/github/license/rexleimo/aios)](https://github.com/rexleimo/aios)
[![Node](https://img.shields.io/badge/node-24%20LTS-339933)](https://nodejs.org)

> **AIOS 是面向编码 Agent 的桌面优先、本地优先控制平面。**
> 它为你已经在用的编码客户端补上项目记忆、工作流路由、多 Agent 协作和可验证证据。

**本项目的官方站点：**文档站是 [cli.rexai.top](https://cli.rexai.top/zh/)，按版本发布的文章在 [cli.rexai.top/blog](https://cli.rexai.top/blog/zh/)，作者的中文 AI Agent 长文在 [rexai.top](https://rexai.top)。本 GitHub 仓库是这些站点的源文件仓库。

AIOS 支持 Codex CLI、Claude Code、Gemini CLI、OpenCode、Hermes、Grok Build、WorkBuddy、Pi、ZCode 和 Qoder。底层客户端和模型服务继续由你选择，AIOS 在项目外层提供本地控制能力。

[AIOS 是什么](#aios-是什么) · [安装桌面 Console](#安装桌面-console) · [查看授权流程](docs-site/zh/installation.md) · [AIOS 文档站](https://cli.rexai.top/zh/) · [English README](README.md)

![AIOS 架构总览](docs-site/assets/visual-architecture-overview.svg)

## AIOS 是什么

AIOS 帮助编码 Agent 跨会话继续复杂项目，并在交付前给出可核验的结果。

| 你想解决的问题 | AIOS 提供的能力 |
| --- | --- |
| 继续上一次会话的工作 | ContextDB 在本地保存项目决策、约束和进度。 |
| 选择合适的处理方式 | 工作流策略把任务分到 direct、guarded 或 planned 路径。 |
| 拆分独立工作 | Agent Team 和 Solo Harness 协调并行或可恢复任务。 |
| 判断改动是否可以交付 | 验证门禁收集命令、退出码、哈希和测试证据。 |
| 控制配置写入 | Desktop Console 先展示预览，再要求确认客户端、Skills、运行时或 MCP 写入。 |

AIOS 的项目记忆、本地回执和验证证据保存在本机。发送给模型服务的请求仍遵循你所选编码客户端和供应商的网络与隐私规则。

## 安装桌面 Console

发布版安装器会安装 AIOS Desktop 运行时并检测本机 Agent 可执行文件。它不会自动注入客户端上下文、Skills、MCP 配置，也不会自动安装 Shell runtime 或 privacy guard。

### macOS 和 Linux

~~~bash
curl -fsSL https://github.com/rexleimo/aios/releases/latest/download/aios-install.sh | bash
source ~/.zshrc
aios
~~~

### Windows PowerShell

~~~powershell
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
irm https://github.com/rexleimo/aios/releases/latest/download/aios-install.ps1 | iex
. $PROFILE
aios
~~~

aios 命令会打开桌面 Console。完整步骤请查看[安装与授权流程](docs-site/zh/installation.md)。

## 安装后会发生什么

1. AIOS 检测本机可用的 Agent 可执行文件。
2. Agent 页面显示已安装、未检测到程序和检测失败三种状态。
3. 客户端管理和 MCP 使用同一份检测结果。
4. 只有已安装且存在可写配置落点的 Agent 才会成为候选。
5. 每次写入前先显示计划写入的文件和内容。
6. 你在 Console 中明确确认操作。
7. 服务端写入前再次校验预览 ID、客户端身份和配置版本。

没有检测到 Agent 时，Console 显示空状态并保持写入入口关闭。残留配置文件不会把未安装的 Agent 变成候选。

## AIOS 为工作流增加什么

### ContextDB 项目记忆

ContextDB 是本地、按需读取的项目记忆库。任务需要历史事实时，Agent 只取相关决策和约束，不会每次都收到完整会话历史。

~~~bash
aios memo add "保持认证测试严格"
aios memo search "认证"
~~~

### 自适应工作流路由

AIOS 根据显式任务意图选择对应的控制面。

- direct 处理简单回答或检查。
- guarded 处理小范围、可逆的编辑并执行聚焦检查。
- planned 处理多步骤工作，保留工作项和证据。
- noop 记录无需执行的请求。

### 多 Agent 与可恢复任务

~~~bash
aios work "检查认证模块并补充测试"
aios team 3:codex "检查认证模块并补充测试"
aios harness run --objective "完成发布交接" --worktree
~~~

独立工作可以并行执行，耦合改动保持顺序。任务中断后会保留检查点，方便下一次继续。

### 交付前验证

AIOS 记录验证改动所用的命令、退出码、哈希和测试输出。aios doctor --native --verbose 会报告本机检测到、已同步和被阻断的状态。

## Token 智能

AIOS 使用本地社区工具处理命令输出和提示压缩。

- [RTK](https://github.com/rtk-ai/rtk) 在进程内过滤命令输出。
- [Caveman](https://github.com/JuliusBrussee/caveman) 提供提示压缩指引。
- Headroom 为支持的客户端提供显式压缩与取回控制。

这些工具在本地运行。安装或接入前先查看预览并确认范围。

## 支持的客户端

AIOS 当前识别以下编码客户端：

codex · claude · gemini · opencode · hermes · grok · workbuddy · pi · zcode · qoder

不同客户端的能力深度不同。运行 aios doctor --native --verbose 查看当前机器实际检测到的能力。

## CLI 快速参考

首次安装和配置写入请使用 Desktop Console。

~~~bash
# 查看已检测客户端和本地运行时状态
aios doctor --native --verbose

# 先预览项目初始化
aios init --dry-run

# 检查预览后再初始化项目
aios init

# 搜索本地项目记忆
aios memo search "发布交接"

# 预览自适应路由，不创建真实计划
aios plan auto-gate --task "重构认证模块" --dry-run --json
~~~

aios init --all 是自动化兼容路径。它可以处理所有指定客户端，包括未安装的客户端，所以应先执行 --dry-run，确认范围后再使用。

## 下一步去哪儿

| 你想了解 | 从这里开始 |
| --- | --- |
| 安装桌面版并授权写入 | [安装与授权流程](docs-site/zh/installation.md) |
| 一页了解 AIOS | [AIOS 文档站](https://cli.rexai.top/zh/) |
| 了解 Agent 为什么会忘记项目上下文 | [为什么 Agent 会忘记上下文](https://cli.rexai.top/zh/why-agents-forget-context/) |
| 运行过夜任务或恢复中断任务 | [过夜 Agent 运行](https://cli.rexai.top/zh/overnight-agent-runs/) |
| 对比支持的编码客户端 | [Claude Code、Codex、Gemini 对比](https://cli.rexai.top/zh/claude-code-vs-codex-vs-gemini/) |
| 排查安装问题 | [故障排查](https://cli.rexai.top/zh/troubleshooting/) |
| 阅读版本说明和教程 | [AIOS 发布博客](https://cli.rexai.top/blog/zh/) |
| 阅读中文长文 | [RexAI 内容站](https://rexai.top) |

## 证据，不是承诺

- 每次受控运行都会在 .aios/ 下留下证据。
- aios doctor 报告检测到的事实和被阻断的动作。
- 客户端和 MCP 写入使用预览、确认和版本校验。
- 发布流程会在发布前运行回归测试、打包检查和目标平台验证。

## 它怎么拼在一起

~~~text
你的编码客户端
        |
        v
AIOS Desktop Console + 工作流运行时
        |
        +-- ContextDB        本地项目记忆
        +-- Rex Harness      Fact -> Capability -> Evidence
        +-- Agent Team       并行工作
        +-- Solo Harness     可恢复长任务
        +-- Doctor           诊断与验证
~~~

## 环境要求

- Node.js 24 LTS 和 npm
- Git
- 需要接入时准备一个受支持的编码客户端
- Windows 需要 PowerShell 5.x 或 7

## 开发

~~~bash
git clone --recurse-submodules https://github.com/rexleimo/aios.git
cd aios
npm run test:scripts
cd mcp-server && npm run typecheck && npm test && npm run build
~~~

## 子项目

| 路径 | 作用 |
| --- | --- |
| [apps/shell/](apps/shell/) | AIOS Desktop Console 和本地能力进程 |
| [rex-harness/](rex-harness/) | Fact、Capability、Evidence 控制平面 |
| [mcp-server/](mcp-server/) | 遗留 Playwright MCP 兼容路径 |

## 许可

本项目使用 [MIT License](LICENSE)。

Copyright (c) 2026 Rex。
