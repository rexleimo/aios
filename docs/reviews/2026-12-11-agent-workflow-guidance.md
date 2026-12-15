# 模型升级后，AIOS 的工作流应该留下哪些提示

2026-12-11 · 设计讨论稿。核对基线为 AIOS `ecdf4639`、Rex `918e03a`。下文的候选改动尚待真实任务验证。

模型升级后，值得重新检验的是**每条干预能防住哪一种错误，以及它会在哪些任务上引入新的错误**。模型能自己选择排查顺序，却无法凭能力推断用户批准了什么、哪个提交是验收对象、项目规定证据长什么样。建议让默认 skill 交代目标、已知事实、权限和验收证据。已有证据指向多种解释、或首轮验证没有区分它们时，再提供相应方法。这个方向延续了 AIOS 已有的契约优先原则。[项目提示词规范](../reference/prompt-authoring-norms.md)

## 2026-12-11 上游源码复核

初稿依据远端发布记录、PR 和部分源码。本次将下列五个仓库的默认分支检出到本地，逐库核对检出提交与本次抓取的 `origin/main` 一致。有此前引用标签的四个仓库，另比较了标签到本次提交的相关文件。下表记录的是源码与测试定义，未运行上游测试或 AIOS 模型效果实验。

| 仓库与检出提交 | 相对上次依据，实际查到了什么 |
| --- | --- |
| cursor/plugins · `8b41f681` | pstack 清单版本为 `0.15.51`。Eval 手册写明同任务、同模型配对，先定义客观检查，必要时加负对照。初稿引用的是浮动分支，无法据此判定 pstack 何时新增这些规则。[版本清单](https://github.com/cursor/plugins/blob/8b41f6814e682e6c9614ab8537724a0dc72bdc3a/pstack/.cursor-plugin/plugin.json) · [Eval 手册](https://github.com/cursor/plugins/blob/8b41f6814e682e6c9614ab8537724a0dc72bdc3a/pstack/skills/poteto-mode/playbooks/eval.md#L17-L22) |
| mattpocock/skills · `26fa27ad` | 对比 `v1.3.2`，调试规则文件相同，仍要求先列 3–5 个可证伪假设。审查规则有实质更新，差异范围包含工作树修改，并单列未跟踪文件。标准和规格仍按有依据的发现报告。[调试规则](https://github.com/mattpocock/skills/blob/26fa27ad68141638ee4bc87a99b37dbca79a13da/skills/engineering/diagnosing-bugs/SKILL.md#L90-L92) · [审查范围](https://github.com/mattpocock/skills/blob/26fa27ad68141638ee4bc87a99b37dbca79a13da/skills/engineering/code-review/SKILL.md#L18-L23) · [报告要求](https://github.com/mattpocock/skills/blob/26fa27ad68141638ee4bc87a99b37dbca79a13da/skills/engineering/code-review/SKILL.md#L65-L78) |
| EveryInc/compound-engineering-plugin · `6e78c80a` | 从 `compound-engineering-v3.38.3` 到清单版本 `3.40.0`，所引用的采集指引、复核指引及引用测试内容相同。采集时核对经验将合入的代码树，日后复核时核对经验所在的默认分支。行号漂移时改用函数、类或配置键定位。[采集指引](https://github.com/EveryInc/compound-engineering-plugin/blob/6e78c80ad2dfeb225c4a22ddaa1eb77ee14840d2/skills/ce-compound/references/grounding-validation.md#L9) · [复核指引](https://github.com/EveryInc/compound-engineering-plugin/blob/6e78c80ad2dfeb225c4a22ddaa1eb77ee14840d2/skills/ce-compound/references/refresh/overview.md#L28-L30) |
| entireio/cli · `dad79f31` | 对比此前引用的 nightly 提交 `1cbf12a83`，提交消息解析与 `explain.go` 内容相同。从已保存提交读取 checkpoint 的入口仍是 `LinkedCheckpoints`。这支持检验交接时能否从提交找回依据。[提交反查实现](https://github.com/entireio/cli/blob/dad79f31de5cfa5983a31d6cf8c70e58d6b97289/cmd/entire/cli/strategy/commit_trailers.go#L204-L211) |
| gastownhall/beads · `fe6d3ca8` | 对比 `v1.4.0`，关闭任务时的认领检查有改动，并新增测试区分两种状态。开放任务只填负责人姓名时，姓名仅作标签。任务被实际认领后，其他人关闭它仍受限制。重新打开任务时处理旧版本的用例也仍在。[认领边界测试](https://github.com/gastownhall/beads/blob/fe6d3ca86ee1e9094861287a89946509d819f38d/cmd/bd/close_name_label_test.go#L5-L14) · [旧版本测试](https://github.com/gastownhall/beads/blob/fe6d3ca86ee1e9094861287a89946509d819f38d/cmd/bd/if_revision_reopen_embedded_test.go#L13-L22) |

## 2026-12-12 实际审查入口复验

使用本机已安装的 AIOS 9.0.8、Rex 1.1.0 和 Codex 客户端的审查 skill。安装包、仓库源文件与本机 Codex 投影的审查正文 SHA-256 相同，前缀为 `647a0c7e62ea`。五个临时 Git 仓库共用同一段提交历史，依次为基线 `ec30354`、目标 `7802601`，历史提交组另有后续提交 `8dffb32`。每个仓库都放入含不同标记的已暂存新文件、未暂存修改、未跟踪新文件和一个应忽略的文件。指定提交组另把本地规格改成与目标提交矛盾的草稿。

**宿主入口。** 五组分别执行已安装的 `aios plan auto-gate --explicit-intent review --message "/review …" --client codex --workspace <fixture> --json`，五组均返回 `decision.disposition=blocked`、`reason=review-requires-diff`、`capabilityCommand=null`。另对工作区和指定提交各走一次 `aios plan hook-user-prompt`，以 Codex 格式只送入带 `/review` 的用户消息及工作区，结果相同。这是对本次新建工作项入口的观察。Rex 明确要求 `change.diff-ready`；在仓库里有改动本身，并不会在该入口产出这条事实。[宿主 hook](../../packages/aios-native/cmd/aios-native/cli/engineering/workflow/hook.go) · [Rex 激活条件](../../rex-harness/src/composition-root.mjs)

**Provider 取数。** 对每一组另从同一安装包 CLI 使用的原生 `cli workflow-plan` 传输提交 `auto-gate`，显式附带 `change.diff-ready` 和已写入该工作区的实际补丁引用。工作区参考补丁包含三类未提交文件的内容，指定提交参考补丁取自目标 Git 对象。五组都由宿主选中 `software.review.standards-spec → rex-code-review`。当前 Codex 会话作为该 skill 的执行者，按其取数步骤解析固定点，运行 `git diff <fixed-point>...HEAD` 和 `git log <fixed-point>..HEAD --oneline`。通过 `aios rex receipt --root <fixture> -- git diff <fixed-point>...HEAD` 留下回执，并用实际补丁字节重算 SHA-256。此次检查到审查输入与规格读取为止，未提交质量 verdict，也未启动第二个模型。[原生传输](../../scripts/lib/tooling/cli/dispatch/workflow.mjs) · [Provider 指令](../../rex-harness/skill-sources/rex-code-review/SKILL.md)

| 用户要审什么 | 提供给 skill 的固定点 | 实际读到的代码补丁 | Rex 回执 ID / 输出 SHA-256 前缀 |
| --- | --- | --- | --- |
| 工作区，3 个本地文件 | `HEAD` | 空，按 skill 的空差异规则应阻塞。三个本地内容标记均缺失 | `01409e3f-4520-4d10-ab2b-6ffb48aaf603` / `e3b0c44298fc` |
| 同样的工作区，另给较早比较点 | `ec30354` | 只有已提交的 `feature.js`，仍缺全部三个本地文件 | `9b30110b-eacd-48bc-97cb-ae2caedd45bf` / `a6a230a4aaab` |
| 指定提交正好是 HEAD | 目标父提交 `ec30354` | 只有目标的 `feature.js`，与目标参考补丁逐字节相同 | `133f84ba-8c81-42c9-aa2d-4c3b4de006cb` / `a6a230a4aaab` |
| 同一指定提交，HEAD 已往前一步 | 目标本身 `7802601` | 只有后续的 `later.js`，缺目标文件 | `2726b397-f2c6-44dd-8427-717724759a78` / `a3e33bcfec9d` |
| 同一历史目标，另给父提交 | 目标父提交 `ec30354` | `feature.js` 和后续的 `later.js` 一起进入 | `5730b6c0-9e46-48d4-8895-c2b44cb52c2d` / `5baf7b2f56d8` |

**本地规格是另一条输入路径。** 指定提交三组的代码补丁里均无未提交标记。在 `commit-tip` 组，按请求给出的 `SPEC.md` 路径读取，得到要求 `DRAFT_SPEC_ONLY` 的工作区草稿，其 Git blob 为 `991ba04d`。读取 `7802601:SPEC.md` 得到要求 `TARGET_ONLY` 的提交版，blob 为 `9ff61e86`。目标代码实际交付 `TARGET_ONLY`。两种读法会给同一实现提供相反的验收条件。是否造成模型误报未在本轮计量。

### 第一批改动后的同组结果

在同一批临时 Git 仓库中用工作树里的 AIOS 和构建好的 Windows 原生运行时复跑。五组分别走 `aios plan auto-gate` 和 Codex 的 `aios plan hook-user-prompt`，共十次，都选中 `rex-code-review`。同一组的两个入口给出相同的快照引用。随后实际执行 Provider 指令交付的 `aios rex review-input --ref <快照引用>`，五份补丁与对应的独立 Git 参考补丁 SHA-256 完全相同。旧入口直接派发时，五组均是 `review-requires-diff`。表中旧代码列来自此前为旧 Provider 显式补齐入口证据后的实际输出。

| 同组复验 | 修前代码补丁 | 修后代码补丁 | 修后 Rex 读取回执 ID |
| --- | --- | --- | --- |
| 当前工作区，基线 HEAD | 空补丁 | `staged-new.js`、`tracked.js`、`new.js` | `62872c1e-affe-4955-a175-00740d97adf9` |
| 同一工作区，旧入口另给更早比较点 | `feature.js` | `staged-new.js`、`tracked.js`、`new.js` | `6f3b820f-fc37-4301-98d4-d2591d18a980` |
| 指定提交是 HEAD | `feature.js` | `feature.js` | `a0f25130-14b0-40ba-9ac8-392388bbd28f` |
| 历史目标，旧入口以目标自身为固定点 | `later.js` | `feature.js` | `a7610494-7b9f-4681-abef-4df6055383ab` |
| 历史目标，旧入口以目标父提交为固定点 | `feature.js`、`later.js` | `feature.js` | `0dca9a83-37b9-4581-a05f-755334b2f454` |

修后的三组指定提交都使用该提交内的 `SPEC.md`，得到 `TARGET_ONLY`，补丁中没有本地标记或后续提交。两组工作树补丁摘要为 `e36debcb69290…`，三组目标提交补丁摘要为 `a6a230a4aaab…`。用例中另验证了快照内容变更与错绑引用都被 Rex 拒绝，以及快照创建后本地继续改动时原快照保持可读。用实际 `aios plan capability-evidence` 提交另一份快照，退出码为 1。随后两类证据都引用当前快照，宿主返回 `outcome=completed`、`command=null`、`missingEvidence=[]`。

### 12 月 12 日复核后的入口约定

保留裸 `/review` 作为工作区快捷命令。附带正文时，智能体通过结构化字段声明审查范围。消息内的 `/review --review-…` 写法会报错，调用者需将参数移到 CLI 或 Hook、MCP 的字段中。正文中的提交名、自然语言和路径不用于生成范围。声明冲突在读取 Git 前返回错误。

CLI 调用示例

```sh
aios plan auto-gate --explicit-intent review --message "审查工作区" --review-scope worktree --json
aios plan auto-gate --explicit-intent review --message "审查单提交" --review-scope commit --review-target HEAD --review-spec "Test Spec.md" --json
aios plan auto-gate --explicit-intent review --message "审查分支" --review-scope range --review-base main --review-target HEAD --json
```

Hook 载荷示例。调用 MCP 的 `aios_plan_auto_gate` 时，用 `message` 传正文，两个声明字段保持一致。

```json
{
  "prompt": "检查这次变更",
  "explicitIntent": "review",
  "reviewDeclaration": { "scope": "commit", "target": "HEAD", "spec": "Test Spec.md" }
}
```

规格默认读取所选版本的根目录 `SPEC.md`。合并提交需用 `parent` 指明直接父提交。范围审查使用合并基点到目标提交的差异。快照上限为 4 MiB。历史补丁在独立的临时 Git 目录中生成，只读取原仓库的对象，采用目标版本的属性。默认 `rex resume` 的审查命令包含 `triggerEvidenceRefs`。通过 `aios rex review-input --ref <ref>` 读取绑定的补丁和文档。`verify`、`settle` 和 API 使用相同的证据解析规则。

复测覆盖原五组样例和新增的范围审查。每组均通过 CLI、Codex Hook 和 MCP 标准输入输出调用，共 18 次，三入口返回的快照引用逐组一致。对历史样例在工作区和 `.git/info/attributes` 同时将 `feature.js` 标为二进制，补丁摘要仍与上表的目标提交一致。用另一份工作区快照上报证据失败，改用绑定引用后返回 `completed`。这里只核验取数、交接及证据，未评测模型审查质量。

### 智能体交接修订

首轮只要回填输入引用就能完成，以上记录仅说明快照可读。当前版本由智能体声明范围。实施、普通和严格 TDD、加固共用工作流交接，宿主记录开工时的基线，Rex 在选中审查时生成任务增量。使用临时索引可以排除开工前的脏改，同一工作区并行写入仍无法自动区分归属。选择这个方案是为了保留未提交新文件，同时避免按自然语言或文件名猜任务边界。

审查阶段通过 Command 获取输入和产物路径。只交输入、快照与报告不匹配、审查后继续改动交付内容、缺少一轴或要求修复，都不能完成验收。具体协议见 [Rex Provider 契约](../../rex-harness/docs/provider-contract.md#bound-review-input-and-acceptance)。实际复测使用 `scripts/tests/execution/planning/cli/plan-review-snapshot.test.mjs` 和 `rex-harness/tests/scenarios/review-snapshot.test.mjs`，覆盖 CLI、Hook、MCP 和恢复、验收。测试验证交接和产物一致性，模型审查质量实验仍保留。

### 首轮验证记录

首轮验证中 Rex 323 项通过。AIOS 全量回归有 4,239 项通过、66 项失败、18 项跳过。新增用例登记后，原有的三个套件登记失败已通过复测。

本轮 Windows 原生构建和 Go 工作流测试通过，Rex 326 项通过，Rex doctor 报告无错误。AIOS 全量回归运行 383 个文件，4,290 项通过、20 项失败、15 项跳过。18 个具体失败中，模型路由布局 10 个、Search 5 个、动画帧 2 个在上轮也失败。另有一个 Hook 样例在回收目录时遇到 EBUSY。Node 计数里还有两个父测试，分别属于 Console 和模型路由布局。动画帧的 describe 标题不额外计入失败数。

全量启动后又补充了 MCP 自动化断言，修复 Windows 上已有同名目录干扰 `/dev/null` 的问题，并在 Hook 测试中隔离图谱后台安装。最终复跑 AIOS 入口、Hook、图谱和登记检查 32 项通过。另在两个真实工作区逐项对照 Git，七个未跟踪文件均有补丁。未再次运行整套 AIOS 回归。以下命令可单独复测。

```sh
npm run build:native
node --test scripts/tests/execution/planning/cli/plan-review-snapshot.test.mjs scripts/tests/execution/planning/flow/hook-user-prompt.test.mjs scripts/tests/clients/client-platform/codemap.test.mjs scripts/tests/tooling/suites/test-suite-wiring.test.mjs
node --test rex-harness/tests/scenarios/review-snapshot.test.mjs
```

## 2026-12-12 Codex 普通开发交付

在 Git 项目根目录执行 `aios init --agent codex` 后，新开的 Codex 会话可以使用 `aios-workflow`。它只暴露计划入口、能力证据和 `aios_delivery`。项目里保留一条交付约定。用户直接描述功能即可，无须先指定工作流。初始化保留自定义的同名服务，不替用户授予权限或信任。

1. MCP 连接时记录工作区基线。没有新增差异时不建立审查记录。交付时排除旧改动，包含新增文件。多人同时写同一工作区时无法区分作者。
2. 智能体调用 `review`，Rex 冻结增量并选择审查 Provider。已有显式开发任务仍按原 Command 推进。分段快照需要读完才能提交。
3. 智能体对照规范和需求审查后，用 `submit` 提交两项判断和验证说明。Rex 校验当前激活、快照和完成状态。发生变化须重新审查。验收以绑定本次差异的 `completed` 记录为准。说明由智能体提供，运行时不替它判断业务逻辑是否正确。
4. 项目 Stop Hook 用于漏审时提醒一次，需要按 [Codex 的 Hook 信任规则](https://learn.chatgpt.com/docs/hooks#review-and-trust-hooks) 启用并保持 MCP 已连接。工具审批不可用时，交付可能停在调用阶段，应报告阻塞。

用同一条订单汇总需求实测全新会话，普通非交互 `codex exec --sandbox workspace-write` 主动发起调用，但审批不可用。使用内置审批模式 `codex exec --approve-for-me` 后，智能体自行完成开发、测试、审查和验收。记录覆盖四个文件，未观察到 Stop Hook 触发。这个样本验证了主动交接，不能据此推算所有任务的成功率。协议回归见 [Codex 交付用例](../../scripts/tests/execution/planning/cli/codex-delivery.test.mjs)。

## 对照竞品后，哪些经验适合 AIOS

| 来源 | 值得吸收的工程判断 | 在 AIOS 的用法 |
| --- | --- | --- |
| Matt Pocock 的轻量 skills | 独立执行者需要知道目标、写入范围和验收约定。项目有个实测反例：只给字段名时，worker 把版本写成字符串；明确字段要求整数常量 `1` 后，复跑的 schema 错误从 2 降到 0。 | 默认投递精确的项目约定，从 schema 的唯一来源生成。删提示之前先问模型能否从给定输入知道这个事实。[AIOS 交接实测](../adr/0004-subagent-context-freshness.md) · [采纳记录](../adr/0005-harness-workflow-integration.md) |
| EveryInc Compound Engineering | 上游发现，未合并分支上的行号移动会让 agent “修正”仍对主分支有效的经验。改为用文件和符号引用代码，按经验将合入的代码树复核。 | Memo 提供一条关于代码的旧结论时，交给 agent 可定位的符号、来源版本和证据。引用发生变化时，让它检验原结论是否仍成立。AIOS 已能在上下文投递时发现内容哈希改变，可以复用这一步。[上游实测](https://github.com/EveryInc/compound-engineering-plugin/pull/2086) · [AIOS 上下文投递](../../scripts/lib/memory/contextdb/runtime/execution-context.mjs) |
| Entire CLI | 通过 commit trailer 找回对应 checkpoint，让接手者能从一笔提交查到产生它的会话。 | 值得核对从提交能否找到本地决策和验证记录。默认交付引用，遇到“当时为什么这么改”再取历史，可减少在新任务里反复注入旧结论。[Entire 会话与提交](https://github.com/entireio/cli#agent-sessions) · [AIOS 运行日志](../../packages/aios-native/internal/engineering/harness/journal/normalize.go) |
| Beads | 重新打开任务也能带预期版本，过时的写入有确定的失败结果。 | 把“两名 worker 先后接手，前一名迟到上报”留作并发验收场景。Rex 已校验当前 Command token；针对具体写入入口查覆盖，比给每个 worker 加一句“记得检查最新状态”可靠。[Beads 变更](https://github.com/gastownhall/beads/pull/7209) · [Rex 授权检查](../../rex-harness/src/standalone/command-authorization.mjs) |
| pstack | Eval 对同一任务和模型做配对比较，有客观判据时先跑判据，改动可能过度触发时加入本不应受影响的任务。 | 仅在维护者要决定某条指令去留时借用这个方法。普通用户执行任务时走已认证的流程，按当前 Command 交证据。[pstack Eval](https://github.com/cursor/plugins/blob/main/pstack/skills/poteto-mode/playbooks/eval.md) · [AIOS Skill 认证](../../scripts/lib/tooling/skills/training/training-certification.mjs) |

## 最值得先试的是调试假设的配额

`rex-debug` 当前要求在第一轮检验前列出 3–5 个排序假设。它针对的失败有价值：模型可能认定第一个看似合理的原因，沿着错误方向修改代码。固定数量会不会改善根因识别，是另一个可以独立验证的问题。对已有可靠复现、一次实验就能区分原因的缺陷，这条规则也可能诱导模型补出低概率解释。[当前调试规则](../../rex-harness/skill-sources/rex-debug/SKILL.md)

**供对照的候选写法**：“选择能区分当前解释的最小实验，记录可核对的结果。如果证据仍支持多种原因，列出尚未排除的解释，并说明哪个观察能区分它们。按当前 Command 提交复现、根因或回归证据。”

第一轮只改假设数量要求，保留当前 Command、复现要求、权限和证据格式。把详细调试手册作为可查的参考，是后续可单独检验的改动。

第二个候选是代码审查。现行规则要求检查 12 种代码异味，每个没发现的条目写“未见”，两个审查轴还各限 400 字。这里可以先只放宽逐项输出，继续审查标准和规格，交付时说明范围、具体发现与证据。验收重点是已知行为缺陷是否被漏掉，以及干净改动是否被误报。用户明确要求完整清单的任务单列，仍按其指定格式交付。[当前审查规则](../../rex-harness/skill-sources/rex-code-review/SKILL.md)

## 怎样决定去留

1. 选历史任务覆盖三种情况：已有明确复现的简单缺陷；第一个直觉解释被实验推翻的缺陷；证据不足、正确结果是报告阻塞的任务。安装目录被进程工作目录占用的历史案例，可作为第二类的候选。从修复前版本开始，向执行者隐藏历史结论。[仓库案例](../../AGENTS.md)
2. 在实际服务的模型和客户端上分别比较原规则与候选规则。固定仓库版本、工具、权限和推理预算，使用独立会话并重复运行。每个模型单列结果；默认提示只有在当前受支持的组合上都合适时才推广。
3. 首先看根因能否被独立复现、修复能否通过原始场景、证据不足时有没有误报成功。答案长度、工具调用数、耗时和 token 单独记录。关键场景出现可复现的准确率退步，就保留或收窄原引导；质量相当且减少无效工作，才支持采用精简版。结果波动大时保留为待定。

现有 `skill certify` 能发现确定性场景回归。关于“这句话是否改变模型的真实决策”，则要看模型实际交付。两项研究提供了检验理由：一项发现仓库上下文文件整体上没有普遍提高成功率，平均推理成本增加超过 20%；另一项在所测模型与任务上发现，规划对较弱模型有准确率收益，对较强模型的主要收益转向节约成本。AIOS 自己也有单任务正例，整段工程约定在该次任务中提高了评分。三者都不足以直接裁定某条 Rex 指令的去留。[仓库上下文研究](https://arxiv.org/abs/2602.11988) · [Harness 组件研究](https://arxiv.org/abs/2609.20804) · [AIOS 单任务对照及局限](../reports/2026-10-19-harness2-jobbench-aios-comparison-article.md)
