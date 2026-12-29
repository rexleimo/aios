---
title: 快速开始：安装 AIOS Desktop
description: "安装 AIOS 桌面运行时，检测本机编码 Agent，并通过预览和明确确认授权客户端或 MCP 写入。"
schema_type: howto
howto_steps:
  - name: "安装 AIOS Desktop"
    text: "运行 macOS/Linux Shell 安装器，或运行 Windows PowerShell 安装器。"
  - name: "打开桌面 Console"
    text: "运行 aios，查看本机 Agent 可执行文件检测结果。"
  - name: "授权可选接入"
    text: "只在需要时预览并确认运行时、客户端、Skills 或 MCP 写入。"
  - name: "验证项目"
    text: "完成 Console 设置后运行 aios doctor --native --verbose。"
---

# 快速开始

## 一句话回答

AIOS 是面向编码 Agent 的桌面优先、本地优先控制平面。它在你已经使用的编码客户端外层增加项目记忆、工作流路由、多 Agent 协作和交付前验证。

首次安装请使用桌面 Console。安装器只安装 AIOS Desktop 运行时并检测本机 Agent 可执行文件。客户端接入、Skills、Shell runtime、privacy guard 和 MCP 配置都要经过预览和明确确认。

每个界面状态和阻断条件请查看[安装与授权流程](installation.md)。

## 准备工作

- Node.js 24 LTS 和 npm
- 一个用于打开 Console 的项目目录
- 需要接入时准备一个受支持的编码客户端

## 安装桌面运行时

=== "macOS / Linux"

    ~~~bash
    curl -fsSL https://github.com/rexleimo/aios/releases/latest/download/aios-install.sh | bash
    source ~/.zshrc
    aios
    ~~~

    如果使用 bash，请重新加载实际管理 PATH 的 profile，例如 source ~/.bashrc。

=== "Windows PowerShell"

    ~~~powershell
    [Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
    irm https://github.com/rexleimo/aios/releases/latest/download/aios-install.ps1 | iex
    . $PROFILE
    aios
    ~~~

aios 命令会打开桌面 Console。安装器同时运行本机 Agent 可执行文件检测。

## 完成首次启动流程

1. 打开 Agent 客户端页面。
2. 查看已检测、未检测到程序和检测失败三种状态。
3. 需要 Shell runtime 或 privacy guard 时打开运行时设置。
4. 需要客户端或 MCP 接入时生成预览。
5. 查看计划写入的文件、配置落点和客户端身份。
6. 在对话框中确认预览。
7. 选择最终安装操作。

只有已安装且存在可写配置落点的 Agent 才会进入客户端或 MCP 候选列表。残留配置文件不会生成安装候选。

没有检测到 Agent 时，Console 显示空状态并保持写入入口关闭。检测失败时，客户端和 MCP 写入会暂停，直到刷新成功。

## 可选的项目初始化

桌面 Console 是推荐的设置入口。需要创建项目标记、本地初始化 ContextDB 或预览自动化操作时，再使用 CLI。

在项目根目录先查看计划：

~~~bash
aios init --dry-run
~~~

查看输出后，再初始化项目：

~~~bash
aios init
aios doctor --native --verbose
~~~

项目初始化会创建本地注册表 .aios/context-db/index.json，并准备项目记忆面。客户端、Skills、运行时、privacy guard 和 MCP 写入仍使用 Console 的预览与确认流程。

aios init --all 是自动化兼容路径。它可以处理未安装的指定客户端，所以应先执行 --dry-run，确认范围后再使用。

## 验证安装

完成 Console 或 CLI 设置后运行诊断：

~~~bash
aios doctor --native --verbose
ls .aios/context-db/
~~~

以 doctor 报告中的实际路径和检查项为准。配置文件可以继续用于诊断，但当对应 Agent 缺少可执行文件或无法验证时，写入入口仍会保持阻断。

## 保存并搜索项目决策

~~~bash
aios memo add "保持认证测试严格"
aios memo search "认证"
aios memo storage status
~~~

Memo 是本地项目数据。ContextDB 会在任务需要时取回相关项目事实。

## 常见恢复

~~~bash
aios doctor --native --verbose
aios doctor --native --fix
aios init --dry-run
~~~

所选客户端发生变化、配置版本发生变化或预览过期时，刷新 Console 并重新生成预览。

## 常见问题

### AIOS 会取代 Codex、Claude Code 或其他客户端吗？

不会。你仍然启动底层客户端，AIOS 在外层提供本地控制层。

### 安装会写入所有客户端吗？

桌面安装器只安装 AIOS 运行时并检测 Agent 可执行文件。客户端和 MCP 候选来自检测结果，每次写入都需要查看预览并明确确认。

### AIOS 会上传项目记忆吗？

项目注册表、Memo 记录和验证证据是本地文件。客户端供应商和可选服务仍遵循各自的网络与供应商边界。

### 所有客户端都会共享同一份记忆吗？

同一项目中的受支持客户端可以使用同一个 ContextDB 注册表。运行 aios doctor --native --verbose 查看实际可用的接入。

## 下一步

| 需求 | 页面 |
| --- | --- |
| 查看完整安装状态和确认步骤 | [安装与授权流程](installation.md) |
| 了解项目记忆和统一搜索 | [ContextDB](contextdb.md) |
| 选择 direct、guarded 或 planned | [工作流策略](workflow-policy.md) |
| 并行运行独立工作 | [Agent Team](team-ops.md) |
| 运行可恢复长任务 | [Solo Harness](solo-harness.md) |
| 诊断安装失败 | [故障排查](troubleshooting.md) |
