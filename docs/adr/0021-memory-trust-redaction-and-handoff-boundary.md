# ADR 0021：Memory & ContextDB v10.2–v10.5 的信任、脱敏、索引与交接边界

- **状态**：Accepted
- **日期**：2026-12-21
- **需求记录**：`docs/plans/2026-12-21-memory-v10.2-v10.5-requirements.md`
- **路线图**：`docs/plans/2026-12-21-memory-v10.2-v10.5-roadmap.md`

## 背景

路线图 `v10.2.0` → `v10.5.0` 提出了 TrustClass、SanitizeIngress、派生索引、分层预算、访问衰减、Claim-Once handoff、会话投影与无损配置等能力。其中若干语义在路线图中未决定，会改变产品行为、安全边界或验收。本 ADR 固定这些边界决定。

## 决定

1. **入库存量信任不可洗白**：`TrustClass` 按写入通道固定映射（CLI/操作者 = `operator_authored`；MCP `memory_write`、automatic memory、Dream = `model_generated`；工具输出 = `tool_result`），调用方不可自报高等级；`supersede` 与 Dream 汇总强制 `least_trusted` 传播；历史行缺省 `model_generated`。
2. **检索降权是评测门控的默认**：`tool_result` 候选系数 `0.85` 只有在完整 LongMemEval-S 470 题 A/B 满足 hit@5 不降、recall-all@5 严格提升 ≥1pp、无分段退化、p95 增幅 ≤10% 时才在 v10.2 默认开启；否则默认 off 并如实记录报告。
3. **脱敏语义**：`SanitizeIngress` 作为 Go 单一入库入口覆盖 Memo 与 ContextDB 全部写入通道；控制/零宽字符在不构成真实威胁时静默剥离（修复 ZWJ emoji 误杀）；凭据类（含截断无尾行 PEM/PGP 私钥、JWT、API key、URL 凭据、`KEY=value`）替换为 `[REDACTED:<kind>]` 后入库并返回 additive `redactions` 回执；prompt-injection 类继续以 `AIOS_MEMO_UNSAFE_CONTENT` 拒绝。JS 侧只做薄转发。
4. **评测数据与派生索引边界**：LongMemEval 使用官方替代 `xiaowu0162/longmemeval-cleaned` 固定 revision 并缓存于 gitignored `.aios/`，不入 Git；`.aios/memo/.derived/index.sqlite` 是可删重建的派生真相副本，schema 不匹配或损坏时从 `events.jsonl` 全量重建。
5. **向量/重排首个版本范围**：v10.3 只交付接口 + 本地 HTTP 适配器，`hash-lexical` 保持默认；不实现 Go 内 ONNX 推理、不引入 CGO。
6. **分层与老化**：L0 = 首行/标题 + 高信号 tokens（≤256B），L1 = 压缩正文（约 1KB），L2 = 完整原文；v10.4 内经 shadow 无高频误伤门后删除 30 天 TTL 硬编码；冷记忆抽取压缩覆盖非 pinned/handoff 冷记忆、默认 opt-in、可无损 `restore`。
7. **交接与会话投影**：Claim-Once handoff 在读取/注入路径自动用文件锁 CAS 认领，另提供显式 CLI；投影写入 gitignored 派生存储并提供只读查询接口；Claude Code、Codex（含 `.jsonl.zst`）、Gemini、OpenCode（SQLite 只读）四家真实样本必达。
8. **压缩后重锚与无损配置**：hook 自动重锚 + 显式 `aios context reload`；配置写入保留键顺序与注释，`aios init --all` 连续两次 diff 0 字节。

## 后果

- 所有新核心能力落在 Go 原生 `packages/aios-native/internal/{memory,contextdb}`，JS 兼容层只转发。
- 任何排序/老化默认值变更必须引用 `docs/reports/` 的 LongMemEval-S 报告。
- 派生文件全部在 `.aios/` gitignored 区域；读操作不脏 `git status`。

## 未纳入本 ADR

- LongMemEval 缓存目录与占位符 allowlist 的具体实现细节属于低影响默认值，记录在需求记录的 assumed 项。
- 后续是否启用 ONNX 本地推理、LLM Dream 默认整理，需另行决定。
