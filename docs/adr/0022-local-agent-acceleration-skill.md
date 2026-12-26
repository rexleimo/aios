# ADR 0022：显式本地 Agent 加速技能与 GUI 管理

日期：2026-12-26  
状态：首切片已实现  
关联需求记录：`docs/plans/2026-12-26-local-agent-acceleration-skill-requirements.md`  
关联决定：ADR 0016、ADR 0020

## 背景

用户希望在 GPT 类模型执行慢任务时，显式调用一个 AIOS 技能，把任务交给本机配置的特定 agent 工具，例如 Qwen 所在的本地 CLI 框架，并在 AIOS GUI 中管理配置。

仓库已有可复用的基础能力。`scripts/lib/bot/worker.mjs` 支持配置型 worker、隔离 worktree、journal、diff、NDJSON 进度/结果和 `Needs you` 收件箱。`scripts/lib/bot/policy.mjs` 已有 worker 预检、权限接缝和危险参数拒绝。`apps/shell/ui` 已有 Bot 任务工作台、Agent 客户端、模型路由和资源库页面。当前 `subagent-runtime` 只接受固定客户端 ID，不能直接表示任意本地 CLI agent。资源库的 Subagents 页面目前只读，不能替代这个配置面。

## 决策

1. **触发方式**：加速策略在任务级生效。用户在 GUI 为项目/会话启用默认策略后，AIOS 在每个新任务开始时读取一次配置并注入系统提示词。普通对话和普通模型路由保持现有行为。用户通过单任务覆盖选择跟随默认、启用分析型、启用工作型或关闭策略，不需要重复输入技能名称。
2. **接入协议**：第一版只支持用户配置的本地 CLI 命令。配置包含命令、参数模板、工作目录策略、环境变量引用和输出契约。第一版不把 HTTP agent endpoint 作为该技能的执行协议。
3. **执行模式**：同一策略支持只读分析型和隔离 worktree 工作型两种模式，由 GUI 默认策略和单任务覆盖选择。分析型不得产生文件动作，工作型可在隔离 worktree 中提出文件动作和验证请求。
4. **GUI 归属**：Bot / 任务工作台负责显示默认策略、设置单任务覆盖、启动运行和查看进度、结果、diff、证据与 `Needs you`。资源库 / Skills 页面负责创建、编辑、预检、启用和停用技能配置及其 CLI 绑定。两处读取同一份配置，不各自维护副本。
5. **准入**：保存后的 CLI 配置必须先运行预检，并经用户确认后才进入可执行池。预检未通过的配置可保存为草稿，但不得执行。危险绕过参数、缺少有效权限接缝、命令不存在、输出契约不可解析都必须给出阻塞原因。
6. **变更采纳**：工作型运行保留隔离 worktree。GUI 展示完整 diff、运行日志和验证证据，用户确认后才采纳到当前项目。
7. **失败策略**：选定 CLI 不可用、启动失败、输出契约无效或运行中失败时 fail-closed。AIOS 保留 worktree、journal、日志、diff 和退出证据，创建 `Needs you` 项，由用户决定重试、修订配置或回到原 agent。运行开始工具动作后不自动切换或重放。
8. **凭据**：配置只保存环境变量引用或受控 secret handle，不保存明文密钥，不把 CLI 环境内容写入技能记录、记忆或模型上下文。

## 非目标

- 不把加速技能做成透明默认路由层。
- 不在第一版内置或捆绑某个 Qwen agent 框架，也不把 Qwen 版本写死在核心运行时。
- 不在第一版通过 HTTP endpoint 执行本地 agent。
- 不自动合并工作型变更，不在失败后静默回放或重放工具动作。
- 不允许技能 Markdown 直接绕过准入和权限门启动任意进程。
- 不把现有只读 Subagents 角色目录改造成通用 agent marketplace。

## 可行性证据

- `scripts/lib/bot/worker.mjs:81-116,306-379` 已有配置 worker、隔离 worktree、任务状态和子进程启动路径。
- `scripts/lib/bot/policy.mjs:1-91` 已有危险参数拒绝、`verified` + `permissionSeam` 准入和工作区路径判定。
- `scripts/lib/bot/worker.mjs:217-247,350-425` 已有 `Needs you`、journal、diff、结果记录和失败保留路径。
- `apps/shell/ui/src/components/console/flows/home/bot/provider.tsx:1-180` 已有 Bot 任务工作台读取 worker、选择 worker 和轮询任务状态。
- `apps/shell/ui/src/components/console/resources/agents-panel.tsx:30-43` 明确当前 Subagents 目录只读，不能直接承载本需求的 CLI 配置写入。
- `scripts/lib/execution/harness/team/subagent-runtime/run/one-shot-runner.mjs:31-74` 证明现有 subagent runtime 的客户端集合是固定表，因此需要独立的配置型 CLI worker 适配边界。

## 正常路径

1. 用户在资源库 / Skills 中创建本地 CLI agent 配置，填写 command、args、工作目录策略、环境变量引用、输出契约和执行模式。
2. GUI 运行预检。预检通过后用户确认启用，配置获得可执行状态和版本指纹。用户在 Bot 工作台启用默认策略或为单任务设置覆盖。
3. 用户在 Bot 工作台直接提交任务。AIOS 在任务开始时把已解析的策略快照注入系统提示词，并生成自包含 brief，包含目标、允许读取/写入范围、验收方式和当前工作区引用。
4. AIOS 在需要时创建隔离 worktree，按配置启动 CLI，消费结构化 NDJSON 进度、checkpoint、action、result 事件，并记录运行证据。
5. 分析型运行返回摘要和证据。工作型运行返回摘要、diff、验证结果和采纳按钮。用户确认后才把变更采纳到当前项目。

## 失败路径

- 预检失败：配置停留在草稿或 blocked，不启动 CLI，GUI 展示客观失败原因。
- 命令不存在、启动超时或非零退出：保留运行目录、journal、stderr、退出码和 diff，创建 `Needs you`。
- 输出不符合契约：运行标记为 blocked，保留原始受限日志和解析错误，不把自然语言猜成成功结果。
- worker 请求工作区外动作：沿用现有权限判断，进入 `Needs you`，等待用户决定。
- 用户拒绝采纳：隔离 worktree 和运行证据继续可查，当前项目不发生变更。

## 首个可验证切片

实现一个 `local-agent-acceleration` 配置与任务级策略闭环，覆盖一个受控 CLI fixture：

- 首切片复用现有已准入的 `workerConfigPath` CLI 条目，完成任务策略闭环，并已接入 Skills 页的 CLI 配置编辑、预检和确认面板。面板与 Bot Host 共享 `local-agents.json`，不维护第二份配置。
- GUI 默认策略和单任务覆盖都能生成稳定的任务级系统提示词，并按配置启动 fixture CLI，区分分析型与工作型。
- 工作型运行在隔离 worktree 产生可审阅 diff，用户确认后才采纳。
- 预检失败、危险参数、输出契约错误和启动失败都有阻塞状态与证据。
- 现有 Bot 任务状态、journal、`Needs you` 和记忆写回语义保持一致。

## 首切片实现记录

- Skills 页通过 `local-agents` 管理资源读取已登记配置，可新增、编辑、预检、确认保存和移除。
- 预检输出在管理接口返回前脱敏，环境变量只接受 `${NAME}` 引用，保存时要求预检通过、确认标记和 revision 一致。
- Bot Host 以同一 `local-agents.json` 作为 worker 配置，并监听文件变化热加载后续任务可用的 worker。
- 配置变更不会改写已开始任务的策略快照，工作型运行继续沿用隔离 worktree 与人工采纳门。
- Shell browser acceptance 覆盖 Composer 中默认策略与单任务覆盖的选择器、Bot desk 请求体和任务返回快照。

首切片不需要真实 Qwen 服务或扣费调用。真实本地 agent 适配在 fixture 闭环通过后，用用户在 GUI 中登记的 CLI 做一次显式预检和人工批准的 smoke 验证。

## 低影响默认值

- 技能配置默认使用单个选定 CLI，不自动建立 fallback 链。
- CLI 事件采用现有 Bot 的 NDJSON 事件形状，至少支持 `progress`、`checkpoint`、`action` 和 `result`。
- 任务开始时固定策略快照。运行中的 GUI 配置变化只影响后续任务。
- 建议的 CLI 入口名为 `aios skill accelerate`，最终命名可在实现阶段沿用仓库 CLI 命名约定调整，不改变上述行为契约。
