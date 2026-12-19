# 需求决定：个人本地 bot（AIOS 为本地内核）

日期：2026-12-18　来源：`/grill`（用户显式声明 requirements）
状态：原需求决定保留。最新入口与验收补充见 [GUI host](#gui-host) 和 [GUI readiness](#gui-readiness)。需求就绪不表示功能已交付。
落为决定：ADR 0016、0017、0018 和 [0020](../adr/0020-bot-existing-gui.md)。

## GUI host

### 当天的决定如何连起来

以下按 2026-12-18 本地时间核对本项目 Claude Code 和 Codex 的用户原话、每个选项对应的问题及当时打开的程序。后续明确纠正优先于早先的建议。

| 时间 | 用户选择及其含义 |
|---|---|
| 12:22 至 13:28 | 从 Orca 为什么好用、T3 Code 为什么吸引用户，追问 AIOS 如何让人感知价值。选择拥有自己的前台，用户能看到工作进展、哪里需要自己、究竟做成了什么。 |
| 13:42 至 13:57 | 用户中止了把任务驾驶舱当首页的讨论，明确「我们想打造一个bot」。先选个人本地助手，再选 C + D，即通用个人核心和跨客户端调度。选择常驻服务与本地聊天，关窗后继续。 |
| 14:04 至 14:35 | 用户创建提醒和触发条件。后台派活可指定或接管，执行结果和证据回到对话。敏感动作等待人决定。个人、项目、任务记忆有来源，可管理，只按需提供给执行者。 |
| 14:44、14:51、15:34 | 大脑接口预留两种来源，先用 AIOS Gateway/API。已安装客户端先承担执行角色。D 解决 npm/CLI 优先分发及浏览器访问，推迟 GUI 安装器。 |
| 15:01 至 15:15 | 纯核心可扩展，用户明确希望更多开发者能贡献插件。选择完整可执行插件、能力授权、LiteBox 可选适配、Git/npm 和本地开发、版本固定及回滚。 |
| 15:36 至 16:06 | 触发器、客户端准入、动作开始后的失败处理、收件箱和桌面通知逐项确认。不能自动重放已经可能造成副作用的动作。 |
| 17:21 至 19:15 | 首次实现报告只覆盖独立 HTTP 服务和夹具测试。用户于 19:05 要求启动 GUI，实际启动 `npm run app`，接着检查了工作区顶栏和「活动记录」为何不更新。 |
| 21:18 起及本次纠正 | A 回答的是交互执行 `aios` 直达 Bot 聊天，保留原终端菜单。用户随后明确纠正另开新地址的问题，并重申目标是 AIOS 产品化。 |

### 入口判断与现状

**由上述事实得出的判断**：沿用当前 AIOS 的 `apps/shell/ui`，桌面由 `scripts/aios-app.mjs` 启动，浏览器使用同一 GUI。13:50 助手把「Bot 为主体」解释成独立新产品线，这句话没有相应的用户选项。当天对 T3 的讨论提供了项目、会话与差异的交互参照，Orca 提供了后台执行与待处理提醒的参照。采用这些可见的工作步骤，不照搬 IDE 或另一个项目的执行约束。

已有 GUI 的 `ConsoleHomePage`、`ConsoleWorkspace`、`HomeWorkspace` 和 `TaskWorkbench` 控制「开始」。工作区由 `console-facts-request.mjs` 在服务端解析。已有模型路由页提供配置入口，`proxy.ts` 保护页面和 API。现有活动记录读取 ContextDB，Bot 执行记录另存。需要能从同一工作区找到对应的真实事件，不能仅凭页面刷新推断数据已连通。

当前反例是 `scripts/aios.mjs` 直接调用 `runBot`，`scripts/aios-bot.mjs` 打开独立服务，`scripts/lib/bot/service.mjs` 在根路径返回另一份 HTML。聊天调用 `/api/chat/stream`，派发依赖另一个表单的 `/api/tasks`。这绕过了原 GUI。后台可以保留独立生命周期，但用户侧共用界面、权限检查和工作区身份。GUI 关闭时不能连带杀掉常驻任务。应用端口可配置，不能只替换端口号。

### GUI journey

在已有 GUI 选定项目，直接交代目标。Bot 使用当前项目获准的上下文，告知由谁处理，显示真实进度。用户可以切换项目或关窗。需要决定时，从收件箱回到原会话，检查具体动作及影响范围，批准后看到文件差异、检查结果与失败原因。跟进或接管仍指向原工作区。用户安装扩展后可在这条过程中使用它。首个验证场景及多会话检查见[验收表](2026-12-18-personal-local-bot-test-contract.md#gui-acceptance)。

### GUI failure

模型不可用时显示原 GUI 的配置入口并保留草稿。工作区失效时停止派发，不能悄悄换到其他项目。执行中断要保留现场并标记待处理。用户切换项目后响应审批，必须核对动作所属会话、工作区和执行。拒绝或过期不会执行。没有检查结果时不能声称检查通过。

### 验证范围

本次只核对需求。原 GUI 有服务端工作区解析、受保护的 API、网关设置和桌面入口。Bot 有独立执行与审批能力。这些事实支持复用现有界面的方向。现有会话 API 只读，桌面壳可能随关窗回收自启子进程，分发版本也需验证是否包含可用 GUI。原窗口内的跨会话回流、关窗继续和安装版首启均需实测。以下保留先前的选择与原始决定供追溯，入口解释以 ADR 0020 为准。

## 触发原话（对齐依据）

- 「你好像还是没有理解我们想要的产品化，我们想打造一个bot」
- 「这个方向吧可以让更多的开发进行插件开发」
- 「A 沙盒使用 litebox」

后续逐项选择（A/B/C）记录在「决策依赖图」；这些是已接受决定的依据，不另开批准轮次。

## 目标

打造**个人本地 bot**作为面向用户的产品主体：AIOS 从用户直接面对的 workbench/控制台退为其本地内核；用户在自己的机器上通过浏览器聊天与一个常驻、有记忆、能主动提醒并调度已安装 coding client 的 bot 协作。

核心不是再做一个 IDE 或任务控制台，而是：

1. bot 有持久身份、本地记忆、对话、任务、计划/触发、审批收件箱；
2. 重活派给用户已安装的 coding client（worker），结果、证据、diff、检查点汇回 bot；
3. 能力通过 skills/MCP/插件按需安装；插件是真正可执行扩展，能贡献 UI、工具、渠道、触发器、hooks、模型供应商和 workers；
4. 本机服务常驻，关掉浏览器不杀死 bot；入口以 npm/CLI 为先，不做首版 GUI 安装器。

## 决策依赖图

| id | 决定 | dependsOn | 状态 | 影响 |
|---|---|---|---|---|
| product-subject | 产品主体 = 个人本地单用户 bot；AIOS = 本地内核；Console/workbench 降为可选管理/诊断面 | — | resolved | critical |
| core-scope | 核心 = 身份、对话、持久记忆、任务、计划/触发、审批收件箱、跨客户端派发；能力外置，首版不捆绑大而全助手套件 | product-subject | resolved | critical |
| entry-runtime | 本机常驻服务 + 浏览器聊天；关闭窗口 bot 仍存活；IM/移动端后续 | product-subject | resolved | critical |
| distribution | 跨平台 npm/CLI（`npx`）首入 → 本地服务/登录自启 → 浏览器聊天；Windows/macOS；桌面签名打包延后 | entry-runtime | resolved | critical |
| brain-first | 大脑后端接口预留 Gateway/API 与已安装客户端订阅两条；v1 先实现 AIOS Gateway/API（含本地兼容端点）；安装的客户端默认作为 worker | core-scope | resolved | critical |
| execution-takeover | worker = 隔离工作区/worktree 中的 headless one-shot 客户端；bot 选 worker、用户可覆盖；聚合进度/检查点/证据/diff；v1 跟进开新轮，不承诺恢复同一活会话；接管打开同工作区原生客户端/终端 | core-scope | resolved | critical |
| permission-policy | 受控自治：声明工作区内读写/命令/测试/本地提交默认允许；工作区外、外部副作用、push/PR/发布/消息、不可逆删除、凭据/支付、超预算 → Needs you；后台任务仅凭显式可撤销授权 | execution-takeover | resolved | critical |
| worker-admission | 只有权限衔接经过验证的客户端可进入自动 worker 池；未验证客户端不自动调度也不宣称受控自治；不安全 bypass 默认参数不得启用 | permission-policy | resolved | critical |
| worker-failure | 启动前可在已验证 worker 间按用户顺序替换；工具动作开始后不自动换客户端，仅启动/预检失败有限重试；运行失败保留现场并转 Needs you；后台任务只用授权中允许的 worker | execution-takeover, worker-admission | resolved | critical |
| memory | bot 自有本地记忆为单一事实源；作用域个人/项目/任务；带来源/新鲜度；按任务打包相关上下文；结果回流观测；用户可查看/编辑/删除/导出；密钥排除；默认仅本地 | product-subject | resolved | critical |
| proactive-triggers | 仅用户创建的触发器；核心 v1 原生支持一次性提醒、周期计划（cron/间隔）、任务完成/失败事件、主动回报；条件监控用周期任务+技能/工具检查；文件变化/Webhook/IM 触发由插件贡献；不做自主设定目标 | core-scope | resolved | critical |
| inbox-notify | 所有等待/待决策事件进入持久化收件箱；服务进程尽力发 Windows/macOS 桌面通知，点击打开本地聊天；通知不含密钥/敏感正文；远程推送由插件渠道扩展 | proactive-triggers | resolved | critical |
| plugin-runtime | 可执行插件运行时；插件可贡献聊天面板、工具、频道、触发器、hooks、模型供应商、workers；宿主管理生命周期、RPC、manifest、权限 | core-scope | resolved | critical |
| plugin-trust-sandbox | 可信可执行插件 = 子进程隔离 + 宿主能力代理；敏感能力经 scoped host handles；manifest 权限 + pinned 来源/哈希 + 显式信任/标签；本地开发插件视为 untrusted；UI 单文件 HTML 于 sandboxed iframe（无 same-origin）；诚实声明非 OS 安全沙箱；可插拔沙箱后端：Win/macOS v1 默认进程隔离+代理，Linux/WSL 可选 Microsoft LiteBox（仅 Linux ELF worker），未来 microVM | plugin-runtime | resolved | critical |
| plugin-distribution | Git + npm 双来源 + 本地目录开发；官方静态目录（噪音/信任标签/来源）而非托管服务；固定 commit 或 tarball 完整性；不自动执行 lifecycle 安装脚本；开发 CLI `init/dev/validate/pack/inspect`；显式 update + 可回滚 | plugin-runtime | resolved | critical |
| non-goals | 首版不做工作台/IDE/控制台优先界面、多用户/SaaS、捆绑助手套件、自主目标、核心内置 IM/移动/远程推送、托管插件市场、桌面安装器/签名、未经证实的沙箱安全声明 | core-scope, entry-runtime, distribution | resolved | critical |
| plugin-sdk-language | 协议语言无关（stdio JSON-RPC）；首版官方 SDK 为 TypeScript/Node；其他语言可按协议实现；插件 UI 用单文件 HTML | plugin-runtime, plugin-distribution | assumed | low |
| budget-defaults | 每任务/后台任务有可配置资源上限（时间、并发、可测花费）；保守默认值；超限进入 Needs you；不隐藏无限花费 | permission-policy, worker-failure | assumed | low |
| secret-storage | 凭据只存本地用户可读范围并在可用的 OS 保护下保存；不得进入模型上下文/记忆/聊天/日志；插件只拿宿主 scoped handles | memory, plugin-trust-sandbox | assumed | low |

### 研究事实（非用户决定）

- 现有插件 CLI 仅 `list/install(add)/providers/models/remove/enable/disable`（`scripts/lib/clients/plugins/cli.mjs:128-134`）；注册表仅 add/remove/enable/disable（`scripts/lib/clients/plugins/core/registry.mjs:68-84`）；GitHub 来源只 clone + 固定 commit，不运行 build/prepare/install 脚本（`scripts/lib/clients/plugins/sources/github.mjs:2`）；公开文档已写 `github:owner/repo[#ref]` 与本地 `--dir`（`docs/plans/2026-11-24-document.md:15-16`）。没有发现 update/rollback/catalog 或 bot 触发/调度/通知子系统。
- 现有一次性 worker 覆盖 Claude、Gemini、OpenCode、Codex、Grok、Pi、ZCode、Qoder（`scripts/lib/execution/harness/team/subagent-clients/one-shot.mjs:26,41,56,64,86,103,113,124`）；当前默认会带绕过审批参数：Codex `--dangerously-bypass-approvals-and-sandbox`、Claude `--dangerously-skip-permissions`、Gemini `--yolo`（`scripts/lib/execution/harness/team/subagent-runtime/context/client-args.mjs:34-55`），ZCode/Qoder 也走无审批模式。这些默认值不能进入新 bot。
- 客户端能力不齐：Claude 有 `preToolRewrite`，Codex 有 `controlledShellRunner`，Gemini/OpenCode 矩阵只列 MCP 代理/紧凑包并注明 shell 拦截依赖已验证 hook/runner（`config/host-capabilities.json:10-18,36-43,62-69,86-92`）。因此「全部客户端都能受控自治」目前没有依据。
- 现有 AIOS 网关支持 `openai-chat`/`openai-response`/`claude`/`gemini` 协议（`scripts/lib/tooling/model-router/providers/protocols.mjs:4`）并有协议桥接路由（`scripts/lib/tooling/model-router/gateway/router.mjs:108-110`）；凭据用环境变量引用（`scripts/lib/tooling/model-router/providers/connections.mjs:88-96`）；后台网关只绑 `127.0.0.1` 且以 pid+端口探测为状态（`scripts/lib/tooling/model-router/lifecycle/daemon.mjs:1-8`）。
- 现有 solo loop 已有持久 journal/lease/失败回退基础（`scripts/lib/execution/harness/solo/solo-runtime/loop/loop.mjs:20`），隔离工作区有 git worktree 的 prepare/finalize 辅助（`scripts/lib/execution/harness/solo/solo-worktree.mjs:30,97`）；这些是零件，不等于 bot 产品面已存在。
- 现有插件执行基础：ADR 0012 列出宿主进程 stdio JSON-RPC 与不可信联网代码的进程隔离方向（`docs/adr/0012-magpie-style-plugin-ecosystem.md:40,50-52,65-67`）；ADR 0013 用单文件 HTML + 无 same-origin 的 sandboxed iframe（`docs/adr/0013-independent-plugin-ui-page.md:13-17`）。
- 2026-12-18 只读探针：`codex exec --help` 暴露 `--sandbox read-only|workspace-write|danger-full-access` 与 `--ask-for-approval on-request|never`；`claude --help` 暴露 `--permission-mode`、`--allowedTools`、`--disallowedTools`；`gemini --help` 暴露 `--approval-mode default|auto_edit|yolo|plan` 与 `--sandbox`。只证明存在候选权限缝，不代表任何客户端已通过准入验证。

## 第一个可验证切片

**最小核心闭环（先于插件/计划切片交付）：**

`npx`/本地 CLI 启动只绑 `127.0.0.1` 的 bot 服务 → 首次打开浏览器完成 provider/model 配置（Gateway 协议或本地兼容端点）→ 聊天并派发一个任务给一个已通过权限衔接验证的 worker → worker 在隔离 worktree 内做小改动 → 遇到一次工作区外动作时阻塞为 Needs you → 用户批准后以新轮受控执行完成 → 结果/diff/检查点返回聊天并写成 bot 记忆观测 → 关闭浏览器后服务仍在，重开仍可继续；本地服务有 start/stop/status 与登录自启入口。

独立验证方式：

1. 用本地可观察的 mock/相容端点验证 onboarding 与流式对话，不依赖付费外网模型。
2. 测试用已验证 worker 做一次真实受控 worktree 改动；服务端断言 worktree 内改动可见、工作区外动作被阻塞并进入 Needs you、没有跨客户端自动重试。
3. 沙箱/容器测试验证插件越权宿主能力被 broker 拒绝、升级失败回滚保留上一版本；Windows/macOS 平台验证服务关窗存活、桌面通知不可用时退回收件箱。
4. 验收证据必须记录实际命令、退出码/事件、文件 diff 或日志引用；mock 不能冒充真实 worker/模型验收。

## 推演

### 正常路径（happyPath）

用户启动本地服务 → 浏览器 token 聊天页 → onboarding 选择 AIOS Gateway provider/model（或 OpenAI-compatible 本地端点）并用测试请求验证连通 → 用户说「在这个仓库改 X」→ bot 读取个人/项目记忆，只打包任务相关上下文 → 按用户顺序选择已验证 worker（未验证客户端不在候选池）→ 为 git 项目创建隔离 worktree → worker 只调用工作区内工具，产生进度/检查点和最终 diff → 结果写回 bot 记忆（观测带来源）→ 聊天显示 diff、验证结果、耗时/预算、继续/接管入口；用户关闭浏览器，常驻服务存活。

### 关键失败路径（failurePath）

1. **越界动作：** worker 请求写工作区外目录、push、调用外部服务或超出预算 → 权限缝拒绝/中断，bot 不把它伪装成功；事件进入持久化收件箱，尽力发桌面通知；点击打开本地聊天 → 用户批准一次或撤销 → bot 以新轮受控执行，不假定原活会话可恢复。
2. **worker 运行中失败：** 已开始工具动作后进程崩溃/限流 → 不自动换客户端、不自动重放工具动作；保留 worktree、journal、日志、diff，任务进入 Needs you；只有未产生工具动作的启动/预检失败可在允许的已验证 worker 间有限重试。
3. **插件越权或崩溃：** 插件试图读记忆/密钥/发通知而未获授权 → 宿主 broker 拒绝并记录原因；插件进程崩溃被隔离，核心与其它插件继续；未获信任的本地插件不能被当作生产插件。
4. **升级失败：** 新版本安装/校验失败或运行时启动失败 → 保留旧版本并回滚，记录前后版本/哈希；不允许半安装状态覆盖当前可用版本。
5. **后台任务无可用 worker：** 触发器只允许的 worker 不可用 → 不越权扩大到未授权客户端，写入 Needs you，等待用户处理。

## 可行性

`feasibility.status = supported`（仅指方案所需零件与接口存在/可构建，不代表已实现或已通过验收）。

- 服务/聊天：网关已有 loopback 常驻进程与 pid/端口探针（`scripts/lib/tooling/model-router/lifecycle/daemon.mjs:1-8`）；现有 `apps/shell/ui` 是可运行的 Next.js 控制台（作为管理面可复用其 UI 栈），但新 bot 聊天面与常驻服务仍是新实现。
- 大脑：模型网关协议与 provider 引用已有（`scripts/lib/tooling/model-router/providers/protocols.mjs:4`、`scripts/lib/tooling/model-router/providers/connections.mjs:88-96`）；本地兼容端点走同一 OpenAI-compatible 路径即可验证。
- worker：现有 8 个 one-shot 策略与 worktree/journal 零件可复用，但必须先消除 `scripts/lib/execution/harness/team/subagent-runtime/context/client-args.mjs:34-55` 的绕过默认并建立权限衔接验证；目前没有任何客户端获得准入声明。
- 插件：ADR 0012/0013 提供 manifest contributions、宿主进程 JSON-RPC 与 sandboxed iframe 基础；新 bot 常驻服务、capability broker、完整生命周期/update/rollback 仍需实现。
- 权限探针（只读、无模型调用）：已确认候选 CLI 暴露 permission/sandbox/approval 开关（见「研究事实」）；具体审批暂停与恢复语义需在实现阶段做 conformance 测试，不把这些开关当成已证明的权限桥。
- 明确缺口：当前代码没有 bot 服务、对话/任务引擎、触发器/调度器、审批收件箱、系统通知、插件目录/更新回滚或已安装客户端订阅大脑适配器；全部属于后续实现范围，不在本需求阶段冒充完成。

## 假设与默认值（低影响）

- **SDK/协议：** 公开插件协议用语言无关的 stdio JSON-RPC；官方先提供 TypeScript/Node SDK；其它语言实现同一协议不受阻断；UI 面板沿用单文件 HTML sandboxed iframe。
- **预算默认值：** 每个任务/后台任务有显式可配置时间、并发和可测花费上限；默认值保守并在首启/触发器设置可见；超限一律转 Needs you。具体数值是实现配置，不改变行为契约。
- **秘密存储：** 用本地用户可读范围、可用的 OS 保护机制保存；秘密不进入记忆/聊天/模型上下文/日志；插件只拿宿主 scoped handles。存储实现细节可替换。
- **工作区：** git 项目用独立 worktree；非 git 任务使用任务自有工作区；未声明的目录不默认写入。临时 worktree 不是安全沙箱。

## 非目标

1. 首版不做以工作台/IDE/mission-control 控制台为第一屏的产品。
2. 不做多用户、团队共享、云端 SaaS、远程多设备同步。
3. 不捆绑大而全助手套件；核心保持可扩展，能力通过 skills/MCP/插件安装。
4. 不做 bot 自主设定目标或未经用户创建的触发器。
5. 首版核心不内置 IM/移动端/远程推送渠道（由插件渠道扩展）。
6. 首版不做官方托管插件市场/账号/审核服务。
7. 首版不做 GUI 安装器、桌面签名公证、自动更新或桌面打包。
8. 不把进程隔离、LiteBox 或任何未验证边界声称为跨平台 OS 安全沙箱。

## readiness

```json
{
  "schemaVersion": 1,
  "kind": "rex.requirements-decision.v1",
  "decisionRef": "artifact:docs/plans/2026-12-18-personal-local-bot-requirements.md",
  "acceptanceCriteria": [
    "npm/CLI 启动只绑 127.0.0.1 的本地 bot 服务并打开 token 保护的浏览器聊天；关闭浏览器不停止服务；Windows/macOS 提供 start/stop/status 与登录自启入口",
    "首次运行可创建 bot 身份并配置 AIOS Gateway/API provider/model（含 OpenAI-compatible 本地端点）且验证连通；大脑后端为适配器边界，v1 不要求实现订阅适配器",
    "对话与 bot 本地记忆跨会话持久化；记忆分个人/项目/任务作用域，带来源与新鲜度，上下文包只含任务相关内容，结果回流观测，用户可查看/编辑/删除/导出，密钥被排除",
    "任务派发给通过权限衔接验证的 worker，在隔离 worktree/工作区执行；聊天聚合进度、检查点、结果、证据与 diff；跟进开新轮；接管能在同工作区打开原生客户端/终端",
    "受控自治：声明工作区内操作默认允许；工作区外/external side effect/push/PR/发布/消息/不可逆删除/凭据/支付/超预算进入 Needs you；后台任务仅凭显式可撤销授权；危险 bypass 参数被移除或阻断",
    "只有已验证客户端进入自动 worker 池；未验证客户端不自动调度；启动前可有限替换，工具动作开始后不自动跨客户端切换/重放，失败保留 worktree/journal/日志/diff 并进入 Needs you",
    "核心 v1 原生支持一次性提醒、cron/间隔计划、任务完成/失败事件、主动回报；条件监控通过周期检查任务实现；所有触发器由用户创建；文件/Webhook/IM 事件触发由插件贡献",
    "等待/待决策事件进入持久化收件箱；服务进程尽力发 Windows/macOS 桌面通知（无敏感正文、点击打开聊天），不可用时退回收件箱；核心无远程推送渠道",
    "可执行插件可贡献聊天面板、工具、频道、触发器、hooks、模型供应商、workers；宿主管理安装/启停/权限/RPC/生命周期",
    "插件运行在子进程隔离 + 宿主能力代理中；敏感能力经 scoped host handles；manifest 声明权限；pinned 来源/哈希与显式信任标签；本地开发插件 untrusted；UI 在无 allow-same-origin 的 sandboxed iframe；文档诚实标注非 OS 安全沙箱",
    "沙箱后端可插拔：Win/macOS v1 默认进程隔离+broker；Linux/WSL 可选 Microsoft LiteBox 适配器仅用于 Linux ELF worker；不宣称 LiteBox 支持 Windows/macOS 原生插件或跨平台通用沙箱；未来可接入 microVM",
    "插件可从 Git、npm、本地目录安装；官方静态目录提供发现与信任标签；固定 commit/tarball 完整性；不自动执行 lifecycle 安装脚本；权限预览后确认；开发 CLI 提供 init/dev/validate/pack/inspect；显式 update 与 rollback",
    "核心不捆绑助手套件；首版无多用户/SaaS、自主目标、核心内置 IM/移动/远程推送、托管插件市场、GUI 安装器/签名/桌面打包；不把未验证边界声称为安全沙箱"
  ],
  "nonGoals": [
    "不以工作台/IDE/mission-control 控制台为第一屏产品",
    "不做多用户、团队共享、云端 SaaS 或远程多设备同步",
    "不捆绑大而全助手套件；能力由 skills/MCP/插件按需安装",
    "不做自主设定目标或非用户创建的触发器",
    "首版核心不内置 IM、移动端或远程推送渠道",
    "首版不做官方托管插件市场、账号或审核服务",
    "首版不做 GUI 安装器、桌面签名公证、自动更新或桌面打包",
    "不把进程隔离、LiteBox 或未验证边界声称为跨平台 OS 安全沙箱"
  ],
  "firstSlice": {
    "outcome": "从 npm/CLI 启动只绑 127.0.0.1 的常驻 bot 与浏览器聊天，配置 Gateway 大脑并派发一个已验证 worker 在隔离 worktree 完成任务；一次越界动作阻塞为 Needs you，批准后新轮完成并把结果/diff/证据写入聊天与记忆；关闭浏览器服务仍存活",
    "verification": "用本地 mock/兼容模型端点验证 onboarding 与流式聊天；用已验证 worker 的受控 worktree 测试验证工作区内改动、越界动作被阻断并进入 Needs you、无跨客户端自动切换；验证服务关窗存活、收件箱/桌面通知回退、插件越权被 broker 拒绝与升级失败回滚，并保留实际命令/退出码/diff/日志证据"
  },
  "observations": [
    { "kind": "change.behavior-requested", "evidenceRefs": ["artifact:docs/plans/2026-12-18-personal-local-bot-requirements.md", "intent:grill-2026-12-18-personal-bot"] },
    { "kind": "change.high-risk-boundary", "evidenceRefs": ["artifact:docs/plans/2026-12-18-personal-local-bot-requirements.md", "file:scripts/lib/execution/harness/team/subagent-runtime/context/client-args.mjs:34-55"] },
    { "kind": "change.new-construct-proposed", "evidenceRefs": ["artifact:docs/plans/2026-12-18-personal-local-bot-requirements.md", "file:docs/adr/0012-magpie-style-plugin-ecosystem.md:50-52"] }
  ],
  "readiness": {
    "status": "ready",
    "decisions": [
      { "id": "product-subject", "dependsOn": [], "status": "resolved", "impact": "critical", "rationale": "用户裁定个人本地 bot 是产品主体，AIOS 作为本地内核，控制台降为管理/诊断面", "evidenceRefs": ["artifact:docs/plans/2026-12-18-personal-local-bot-requirements.md", "intent:grill-2026-12-18-personal-bot"] },
      { "id": "core-scope", "dependsOn": ["product-subject"], "status": "resolved", "impact": "critical", "rationale": "核心限定为身份/对话/记忆/任务/触发/审批/派发；能力外置以形成插件生态", "evidenceRefs": ["artifact:docs/plans/2026-12-18-personal-local-bot-requirements.md"] },
      { "id": "entry-runtime", "dependsOn": ["product-subject"], "status": "resolved", "impact": "critical", "rationale": "本机常驻服务+浏览器聊天，关窗存活，IM/移动端后续", "evidenceRefs": ["artifact:docs/plans/2026-12-18-personal-local-bot-requirements.md"] },
      { "id": "distribution", "dependsOn": ["entry-runtime"], "status": "resolved", "impact": "critical", "rationale": "npm/CLI 与本地服务/登录自启优先，Windows/macOS，桌面签名打包延后", "evidenceRefs": ["artifact:docs/plans/2026-12-18-personal-local-bot-requirements.md"] },
      { "id": "brain-first", "dependsOn": ["core-scope"], "status": "resolved", "impact": "critical", "rationale": "双大脑后端契约保留，v1 先实现 AIOS Gateway/API；已装客户端作为 worker", "evidenceRefs": ["artifact:docs/plans/2026-12-18-personal-local-bot-requirements.md", "file:scripts/lib/tooling/model-router/providers/protocols.mjs:4"] },
      { "id": "execution-takeover", "dependsOn": ["core-scope"], "status": "resolved", "impact": "critical", "rationale": "headless one-shot worker 在隔离工作区执行；聚合结果；跟进新轮；接管同工作区原生客户端/终端", "evidenceRefs": ["artifact:docs/plans/2026-12-18-personal-local-bot-requirements.md", "file:scripts/lib/execution/harness/team/subagent-clients/one-shot.mjs:26"] },
      { "id": "permission-policy", "dependsOn": ["execution-takeover"], "status": "resolved", "impact": "critical", "rationale": "受控自治：工作区内允许，外部副作用/越界/不可逆/凭据/支付/超预算进入 Needs you；后台仅显式可撤销授权", "evidenceRefs": ["artifact:docs/plans/2026-12-18-personal-local-bot-requirements.md"] },
      { "id": "worker-admission", "dependsOn": ["permission-policy"], "status": "resolved", "impact": "critical", "rationale": "仅权限衔接已验证的 worker 自动准入；不安全 bypass 默认禁用；未验证客户端不宣称受控自治", "evidenceRefs": ["artifact:docs/plans/2026-12-18-personal-local-bot-requirements.md", "file:scripts/lib/execution/harness/team/subagent-runtime/context/client-args.mjs:34-55", "file:config/host-capabilities.json:10-18"] },
      { "id": "worker-failure", "dependsOn": ["execution-takeover", "worker-admission"], "status": "resolved", "impact": "critical", "rationale": "启动前可在允许的已验证 worker 间替换；工具动作开始后不自动切换/重放；失败保留现场并转 Needs you", "evidenceRefs": ["artifact:docs/plans/2026-12-18-personal-local-bot-requirements.md"] },
      { "id": "memory", "dependsOn": ["product-subject"], "status": "resolved", "impact": "critical", "rationale": "bot 自有本地记忆单一事实源，带作用域/来源/新鲜度，结果回流，用户可控，密钥排除", "evidenceRefs": ["artifact:docs/plans/2026-12-18-personal-local-bot-requirements.md"] },
      { "id": "proactive-triggers", "dependsOn": ["core-scope"], "status": "resolved", "impact": "critical", "rationale": "核心时间/任务事件触发；条件监控用周期检查任务；事件触发由插件贡献；仅用户创建触发器", "evidenceRefs": ["artifact:docs/plans/2026-12-18-personal-local-bot-requirements.md", "file:scripts/lib/clients/plugins/core/registry.mjs:68-84"] },
      { "id": "inbox-notify", "dependsOn": ["proactive-triggers"], "status": "resolved", "impact": "critical", "rationale": "持久化收件箱 + 尽力桌面通知；远程推送仅插件渠道", "evidenceRefs": ["artifact:docs/plans/2026-12-18-personal-local-bot-requirements.md"] },
      { "id": "plugin-runtime", "dependsOn": ["core-scope"], "status": "resolved", "impact": "critical", "rationale": "可执行插件可贡献面板/工具/频道/触发器/hooks/模型供应商/workers；宿主管理生命周期", "evidenceRefs": ["artifact:docs/plans/2026-12-18-personal-local-bot-requirements.md", "file:docs/adr/0012-magpie-style-plugin-ecosystem.md:40"] },
      { "id": "plugin-trust-sandbox", "dependsOn": ["plugin-runtime"], "status": "resolved", "impact": "critical", "rationale": "子进程隔离+宿主能力代理，pinned 来源/哈希+显式信任，UI iframe 沙箱；非 OS 安全沙箱；沙箱后端可插拔，LiteBox 仅 Linux ELF 可选", "evidenceRefs": ["artifact:docs/plans/2026-12-18-personal-local-bot-requirements.md", "file:docs/adr/0013-independent-plugin-ui-page.md:13-17"] },
      { "id": "plugin-distribution", "dependsOn": ["plugin-runtime"], "status": "resolved", "impact": "critical", "rationale": "Git+npm+本地目录，官方静态目录，固定完整性，不跑 lifecycle 安装脚本，开发 CLI，显式更新/回滚", "evidenceRefs": ["artifact:docs/plans/2026-12-18-personal-local-bot-requirements.md", "file:scripts/lib/clients/plugins/cli.mjs:128-134", "file:docs/plans/2026-11-24-document.md:15-16"] },
      { "id": "non-goals", "dependsOn": ["core-scope", "entry-runtime", "distribution"], "status": "resolved", "impact": "critical", "rationale": "明确首版不做的产品面与不提供的承诺，防范围和营销过度", "evidenceRefs": ["artifact:docs/plans/2026-12-18-personal-local-bot-requirements.md"] },
      { "id": "plugin-sdk-language", "dependsOn": ["plugin-runtime", "plugin-distribution"], "status": "assumed", "impact": "low", "rationale": "语言无关 stdio JSON-RPC，官方先 TS/Node SDK；非 Node 后来按协议接入；UI 单文件 HTML", "evidenceRefs": ["artifact:docs/plans/2026-12-18-personal-local-bot-requirements.md", "file:docs/adr/0012-magpie-style-plugin-ecosystem.md:50-52"] },
      { "id": "budget-defaults", "dependsOn": ["permission-policy", "worker-failure"], "status": "assumed", "impact": "low", "rationale": "每任务/后台任务显式可配置上限且默认保守；超限进入 Needs you", "evidenceRefs": ["artifact:docs/plans/2026-12-18-personal-local-bot-requirements.md"] },
      { "id": "secret-storage", "dependsOn": ["memory", "plugin-trust-sandbox"], "status": "assumed", "impact": "low", "rationale": "本地用户范围存储，优先 OS 保护；秘密不进入模型/记忆/聊天/日志；插件仅用宿主句柄", "evidenceRefs": ["artifact:docs/plans/2026-12-18-personal-local-bot-requirements.md"] }
    ],
    "walkthroughs": {
      "happyPath": ["artifact:docs/plans/2026-12-18-personal-local-bot-requirements.md#正常路径（happypath）"],
      "failurePath": ["artifact:docs/plans/2026-12-18-personal-local-bot-requirements.md#关键失败路径（failurepath）"]
    },
    "feasibility": {
      "status": "supported",
      "evidenceRefs": [
        "file:scripts/lib/tooling/model-router/lifecycle/daemon.mjs:1-8",
        "file:scripts/lib/tooling/model-router/providers/protocols.mjs:4",
        "file:scripts/lib/execution/harness/team/subagent-clients/one-shot.mjs:26",
        "file:scripts/lib/execution/harness/solo/solo-worktree.mjs:30",
        "file:docs/adr/0012-magpie-style-plugin-ecosystem.md:50-52",
        "probe:client-permission-flags-2026-12-18"
      ]
    },
    "alignment": {
      "status": "confirmed",
      "evidenceRefs": [
        "intent:grill-2026-12-18-personal-bot",
        "intent:grill-2026-12-18-plugin-ecosystem",
        "intent:grill-2026-12-18-bot-decisions",
        "artifact:docs/plans/2026-12-18-personal-local-bot-requirements.md#触发原话（对齐依据）"
      ]
    }
  }
}
```

## GUI readiness

这份补充只对本次 AIOS 产品入口和验收范围声明需求就绪。保留上面的历史决定，不据此宣称功能已经实现。只读探针调用 `scripts/aios-app.mjs` 的 `missingUiDependencies` 和 `resolveShellBinary`。源码树和本机已安装目录的 Next 启动依赖缺失数均为 0，前者有桌面调试二进制，后者未带该位置的二进制。因此 CLI 分发须支持以浏览器进入同一 GUI，不能以本机已编译桌面壳为前提。

```json
{
  "schemaVersion": 1,
  "kind": "rex.requirements-decision.v1",
  "decisionRef": "artifact:docs/plans/2026-12-18-personal-local-bot-requirements.md#gui-host",
  "acceptanceCriteria": ["从现有 AIOS GUI 和交互式 aios 进入同一工作区的 Bot 会话，保留原有导航、认证和模型设置，无须另开独立站点。", "用户能在对话里交代目标、发现其他会话的待处理事项、回到正确执行进行审批、查看差异和检查结果并跟进。", "常驻任务在关窗后仍可继续，重开能核对原工作区的执行与活动。拒绝、失败或失效的操作不自动重放。", "同一助手可接收用户授权的提醒和插件扩展。保留原需求对权限、执行者、记忆与插件的约束。"],
  "nonGoals": ["不迁移到 AIOS Pro，不另建任务网站或 IDE。", "不因入口调整而放宽权限、删除状态、改为订阅优先或要求新桌面安装器。"],
  "firstSlice": {
    "outcome": "在已有 AIOS 窗口从一句话发起一项真实任务，待用户决定后在原会话查到差异和检查结果。",
    "verification": "按 GUI acceptance 从 npm run app 和安装版 aios 核对同一会话。覆盖切换项目、关窗重开、批准成功、拒绝及失败。不得用接口或独立任务表代替用户操作。"
  },
  "observations": [
    {
      "kind": "change.behavior-requested",
      "evidenceRefs": ["artifact:docs/plans/2026-12-18-personal-local-bot-requirements.md#gui-host", "artifact:docs/adr/0020-bot-existing-gui.md", "artifact:docs/plans/2026-12-18-personal-local-bot-test-contract.md#gui-acceptance"]
    }
  ],
  "readiness": {
    "status": "ready",
    "decisions": [
      {
        "id": "aios-product",
        "dependsOn": [],
        "status": "resolved",
        "impact": "critical",
        "rationale": "个人本地助手是 AIOS 的日常入口，通用核心与跨客户端调度并存。",
        "evidenceRefs": ["artifact:docs/plans/2026-12-18-personal-local-bot-requirements.md#gui-host", "artifact:docs/adr/0016-personal-local-bot-product.md"]
      },
      {
        "id": "gui-host",
        "dependsOn": ["aios-product"],
        "status": "resolved",
        "impact": "critical",
        "rationale": "复用当天实际启动的 AIOS GUI，沿用 CLI 优先分发，后台服务独立于窗口。",
        "evidenceRefs": ["artifact:docs/adr/0020-bot-existing-gui.md", "artifact:docs/plans/2026-12-18-personal-local-bot-requirements.md#gui-host", "file:scripts/aios-app.mjs"]
      },
      {
        "id": "conversation-execution",
        "dependsOn": ["gui-host"],
        "status": "resolved",
        "impact": "critical",
        "rationale": "会话关联项目与真实执行。通过已有网关和获准执行者派活，在发起会话处理例外、验证与接管。",
        "evidenceRefs": ["artifact:docs/plans/2026-12-18-personal-local-bot-requirements.md#gui-host", "artifact:docs/plans/2026-12-18-personal-local-bot-test-contract.md#gui-acceptance"]
      },
      {
        "id": "gui-verification",
        "dependsOn": ["conversation-execution"],
        "status": "resolved",
        "impact": "critical",
        "rationale": "测试从真实用户入口开始，覆盖成功、失败、重开和跨会话边界。",
        "evidenceRefs": ["artifact:docs/plans/2026-12-18-personal-local-bot-test-contract.md#gui-acceptance"]
      }
    ],
    "walkthroughs": {
      "happyPath": ["artifact:docs/plans/2026-12-18-personal-local-bot-requirements.md#gui-journey", "artifact:docs/plans/2026-12-18-personal-local-bot-test-contract.md#gui-acceptance"],
      "failurePath": ["artifact:docs/plans/2026-12-18-personal-local-bot-requirements.md#gui-failure", "artifact:docs/plans/2026-12-18-personal-local-bot-test-contract.md#gui-acceptance"]
    },
    "feasibility": {
      "status": "supported",
      "evidenceRefs": ["artifact:docs/plans/2026-12-18-personal-local-bot-requirements.md#gui-host", "file:scripts/aios-app.mjs", "file:scripts/aios-ui.mjs", "file:apps/shell/ui/src/components/console/console-workspace.tsx", "file:apps/shell/ui/src/lib/console-facts-request.mjs", "file:apps/shell/ui/src/proxy.ts", "file:scripts/lib/bot/worker.mjs"]
    },
    "alignment": {
      "status": "confirmed",
      "evidenceRefs": ["artifact:docs/plans/2026-12-18-personal-local-bot-requirements.md#gui-host", "artifact:docs/adr/0020-bot-existing-gui.md", "intent:aios-productization-existing-gui"]
    }
  }
}
```
