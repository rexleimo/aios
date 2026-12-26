# Local Agent Acceleration Skill — Requirements Decision

日期：2026-12-26  
状态：ready  
来源：用户 `/grill` 需求澄清

## objective

AIOS 根据 GUI 中启用的任务级本地 Agent 加速策略，在新任务系统提示词中注入安全的委派规则，并将当前任务交给通过预检的本地 CLI agent，以加速 GPT 类模型的慢任务。策略支持只读分析和隔离 worktree 工作两种模式，工作型结果由用户审阅后采纳。

## alignment

- 用户选择任务级系统提示词注入。GUI 默认策略控制后续任务，单任务覆盖可以跟随默认、启用分析型、启用工作型或关闭策略，不要求重复输入技能名称。
- 用户选择本地 CLI 作为第一版接入协议。
- 用户选择分析型与工作型双模式，由 GUI 配置。
- 用户选择 Bot 工作台与资源库 / Skills 两处 GUI 管理入口。
- 用户选择预检通过并确认后才能执行。
- 用户选择隔离 worktree + diff 审阅 + 人工采纳。
- 用户选择 fail-closed，失败保留证据并进入 `Needs you`。

## decision dependencies

| id | dependsOn | status | impact | rationale | evidenceRefs |
|---|---|---|---|---|---|
| trigger-scope | — | resolved | critical | 显式技能调用才能改变执行路径 | ADR 0022 §决策 1 |
| cli-contract | trigger-scope | resolved | critical | 本地 CLI 是首版唯一执行协议 | ADR 0022 §决策 2 |
| execution-modes | cli-contract | resolved | critical | 同技能需要分析型和工作型两种验收 | ADR 0022 §决策 3 |
| gui-ownership | execution-modes | resolved | critical | Bot 负责运行，Skills 负责配置，避免双写 | ADR 0022 §决策 4 |
| admission | cli-contract | resolved | critical | 未预检的命令不得执行 | ADR 0022 §决策 5 |
| change-application | execution-modes | resolved | critical | 变更必须可审阅、可人工采纳 | ADR 0022 §决策 6 |
| failure-policy | change-application | resolved | critical | 失败保留证据并交给用户决策 | ADR 0022 §决策 7 |
| secret-boundary | cli-contract | resolved | critical | 配置与日志不得承载明文凭据 | ADR 0022 §决策 8 |

## acceptance criteria

1. 用户可以在资源库 / Skills 创建本地 CLI agent 配置，运行预检并看到通过或阻塞原因。
2. 未通过预检、包含危险绕过参数或缺少权限接缝的配置不能被策略解析或执行。
3. 用户可以在 Bot GUI 设置默认加速策略，并为单个任务选择覆盖模式。
4. 新任务会得到包含 profile、模式和委派规则的任务级系统提示词，系统提示词不包含原始 CLI 命令或凭据。
4. 分析型运行只返回结构化摘要和证据，不产生文件动作。
5. 工作型运行在隔离 worktree 中执行，GUI 能展示进度、journal、diff 和验证结果。
6. 用户确认前，工作型 diff 不改变当前项目；确认后才采纳。
7. 启动失败、非零退出、输出契约错误、越界动作和用户拒绝采纳都能进入可观察的 blocked / `Needs you` 状态，并保留证据。
8. 配置、日志、记忆和模型上下文只包含环境变量引用或 secret handle，不包含明文凭据。

## non-goals

- 透明默认路由。
- 第一版 HTTP agent endpoint。
- 内置 Qwen 或其它具体 agent 框架。
- 自动合并、静默 fallback、工具动作重放。
- 通用 agent marketplace 或可编辑的规范 Subagents 角色目录。

## first slice

首切片复用现有已准入的 `workerConfigPath` CLI fixture，完成 GUI 默认策略、单任务覆盖、任务级系统提示词注入、分析型结果、工作型隔离 diff、人工采纳和失败证据闭环。Skills 页的配置编辑、预检和确认面板已接入同一份 `local-agents.json` 配置存储，并由 Bot Host 热加载。真实 Qwen CLI 只在 fixture 闭环通过后做一次人工批准的 smoke，不作为首切片的自动化依赖。

## test design contract

- Policy seam: `scripts/lib/bot/acceleration-policy.mjs` verifies default enablement, `inherit` / `analysis` / `work` / `off` overrides, unavailable-worker fail-closed behavior, and the redacted system-prompt contract.
- Configuration seam: `scripts/lib/bot/local-agent-config.mjs` verifies CLI entry validation, environment-reference-only secrets, preflight gating, confirmation and revision checks, redacted output, and removal.
- Runtime seam: Bot `setAcceleration` and `send` actions verify that the GUI default is persisted, the task override is snapshotted, and the injected prompt contains only the approved profile and mode.
- UI seam: the Composer exposes one default selector and one per-task selector. The Skills page exposes CLI editing, preflight output, confirmation, and removal. The default selector writes through the Bot desk API, while the task selector is sent only with the current `send` request.
- Browser acceptance seam: `scripts/tests/tooling/shell/browser/bot-acceleration.test.mjs` mounts the real `BotProvider` and `Composer`, selects the GUI default, selects a per-task override, submits a task, and asserts the public Bot bridge payloads and returned task snapshot.
- Regression commands: `node --test scripts/tests/bot/acceleration-policy.test.mjs scripts/tests/bot/desk.test.mjs` and `node --test scripts/tests/tooling/shell/browser/bot-acceleration.test.mjs`.

## walkthroughs

### happyPath

GUI 保存 CLI 配置 → 预检验证命令/参数/输出/权限 → 用户确认启用默认策略 → 新任务读取策略并注入系统提示词 → 生成自包含 brief → 启动 CLI fixture → 记录 NDJSON 进度和结果 → 工作型模式返回隔离 worktree diff → 用户在 GUI 确认采纳 → 当前项目出现预期变更并保留运行证据。单任务关闭或改模式只影响该任务。

### failurePath

预检或启动失败 → 不执行或不继续执行 → 保存退出码、stderr、journal、worktree 和 diff → 任务进入 `Needs you` → 用户修订配置、重试或回原 agent。输出契约错误不通过自然语言猜测成功，越界动作沿用现有审批门。

## feasibility

status: supported  
evidence: `scripts/lib/bot/policy.mjs`、`scripts/lib/bot/worker.mjs`、`scripts/lib/bot/runtime/clients.mjs` 已提供配置 worker、准入、隔离 worktree、NDJSON、journal、diff 与 `Needs you` 基础；`apps/shell/ui` 已提供 Bot 与资源库界面；固定客户端 subagent runtime 的边界已由 `scripts/lib/execution/harness/team/subagent-runtime/run/one-shot-runner.mjs` 证实，需要新增配置型 CLI 适配层。

## readiness

status: ready  
blockingUnknowns: []  
assumptions: CLI 命名沿用 `aios skill accelerate` 作为实现期默认，事件形状复用现有 Bot NDJSON，策略字段采用 `enabled/profileId/mode/scope` 作为首切片内部契约，均不改变已确认的行为和验收边界。

## evidence labels

- acceptance-criteria-recorded
- non-goals-recorded
- first-slice-identified
- requirements-decision-recorded
