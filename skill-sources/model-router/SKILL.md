---
name: model-router
description: "当需要调度不同模型执行子任务时使用。根据任务类型匹配模型能力，自动选择最优模型并生成调用指令。TRIGGER: 模型调度、model dispatch、选模型、分派任务、多模型协作、路由到模型"

installCatalogName: model-router
clients: [codex, claude, gemini, opencode, hermes, workbuddy, pi, zcode, qoder]
scopes: [global, project]
defaultInstall:
  global: true
  project: false
tags: [aios, model-router, orchestration, dispatch, essential]
repoTargets: [codex, claude, gemini, opencode, hermes, workbuddy, pi, zcode, qoder]
---

# Model Router

Model Router 是 AIOS 的统一模型调度层，根据任务类型、Profile 和预算约束将子任务路由到合适模型。

> 北极星原则：**程序不根据自由文本关键词猜任务类型。** 由模型语义判断后通过 `--task-type` 显式声明；无声明时程序回退到中性 `general`（确定性默认），不做隐式推断。文档不写死静态模型表，当前可用模型与能力由 `aios model-router list` 或网关注册表实时解析。

## Balanced v2 Profiles

- `balanced`（默认）：显式声明驱动升级，常规实现控制成本。
- `premium`：复杂、低置信或高风险任务更积极启用强模型。
- `budget`：优先低成本，仅在浏览器、长上下文、安全或生产恢复等硬约束下升级。

```bash
aios model-router route --task "..." --task-type code-review --profile balanced --explain
export AIOS_MODEL_ROUTER_PROFILE=premium
```

## 常用 `--task-type`

完整列表与实时绑定模型通过 `aios model-router list` 查看：

| task-type | 适用场景 |
|-----------|----------|
| `browser-automation` | 浏览器操作、页面交互、上传填写、截图抓取 |
| `security-review` | 安全审计、漏洞分析、权限与合规检查 |
| `code-review` | 代码审查、PR 质量评估 |
| `self-healing` | 线上故障、日志恢复、生产自愈 |
| `architecture` | 架构设计、技术选型、跨模块规划 |
| `research` | 长文档、多模态、第三方 API 调研 |
| `frontend` | 前端 UI、组件、落地页 |
| `implementation` | 普通实现、算法、核心逻辑 |

## 旁路低成本任务原则

对话摘要/标题、记忆抽取、常规文档草稿、非安全例行评审直接走低成本默认模型；仅当存在显式硬能力约束（浏览器、超长上下文、安全审计、生产恢复）时才升级。

## 预算声明字段

每次调度可显式声明预算字段，供运行时客观计数与熔断消费：

- `budget`：token 或费用上限（如 `200k tokens`）。
- `quota_scope`：配额归属（单任务 / DAG 分支 / 整轮 run）。
- 超支行为（显式声明）：`downgrade`（降档低成本模型继续）或 `fail-fast`（立即停并交接）。

## `--explain` 输出字段

- `profile`：实际生效策略，默认 `balanced`。
- `confidence`：显式声明 `--task-type` 时为 `1`，未声明时为 `0`。
- `matchedSignals`：恒为空数组（程序不做关键词匹配）。
- `why`：人类可读的路由解释。
- `recommendedPhases`：复合任务分阶段建议（仅报告，不自动改写 team plan）。

## Agent Team 集成

- `aios team` / `aios orchestrate --dispatch local --execute live` 默认启用 per-phase model routing，为 planner / implementer / reviewer / security-reviewer 解析模型。
- 每个 phase job 的 `launchSpec.modelRouting` 记录 `role`、`taskType`、`modelId`、`provider`、`clientId`、`cliCommand`、`reason`、`fallback` 与 v2 explain 字段。
- 完成后写入 ContextDB `kind=model.dispatch` 事件（`turn.environment=model-router`），供 `aios model-router stats` 汇总。
- 设置 `AIOS_MODEL_ROUTER=0`（或 `false`/`off`/`no`）可关闭 live 覆盖，仅用外层 `AIOS_SUBAGENT_CLIENT`。

## 命令与环境变量

```bash
aios model-router list
aios model-router route --task "审查并发改动" --task-type code-review --profile balanced --explain
aios model-router stats
```

```bash
export AIOS_MODEL_ROUTER=0                     # 关闭 live 期模型覆盖
export AIOS_MODEL_ROUTER_PROFILE=premium       # balanced | premium | budget
export AIOS_MODEL_PLANNER=<model>              # 按角色覆盖（PLANNER/IMPLEMENTER/REVIEWER/SECURITY_REVIEWER）
export AIOS_MODEL_IMPLEMENTATION=<model>       # 按任务类型覆盖
export AIOS_SUBAGENT_CODEX_UNATTENDED=0        # 关闭子进程免确认参数（默认开启）
export AIOS_SUBAGENT_CLAUDE_UNATTENDED=0
export AIOS_SUBAGENT_GEMINI_UNATTENDED=0
```

## 大脑 + 本地 Worker 切片执行

调度本地小上下文模型（如 `2048` token / `--parallel 1`）批量读代码或提取提案时，使用 `aios model-router worker`：自动探测窗口并按行切片、严格串行执行、逐条写断点并在截断/分片时标记 `reviewAlerts` 交由强模型大脑 Review：

```bash
aios model-router worker --endpoint http://127.0.0.1:18089 --probe --json
aios model-router worker --endpoint http://127.0.0.1:18089 --files a.mjs,b.mjs --task "提取接口与风险" --expect-json --out temp/worker.json
```
