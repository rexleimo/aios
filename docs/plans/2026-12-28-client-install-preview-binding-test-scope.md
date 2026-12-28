# 客户端接入预览授权绑定测试范围

## 用户目标

客户端 AIOS 接入的服务端 apply 必须使用新鲜、未消费且与当前客户端完全一致的 preview ID。直接调用 apply、复用旧 preview、换客户端或篡改预览参数都必须拒绝，只有显式确认且预览匹配时才允许执行写入命令。

## 明确非目标

- 不改变安装组件本身的写入逻辑、备份逻辑或客户端注册表。
- 不改变 MCP 已有的 preview store 语义，只复用同一套短时、单次消费模型。
- 不把 preview ID 变成客户端配置文件中的持久状态。
- 不放宽 action allowlist，也不允许请求体拼接任意命令参数。

## 范围内行为与可观察断言

| 行为 | 可观察断言 | 入口 |
| --- | --- | --- |
| 客户端预览产生授权 | 成功的 `client.setup.preview` 返回一次性 preview ID 与过期时间 | actions API 测试 |
| apply 必须携带预览 | 缺少 preview ID、已消费或过期时返回 `preview-required`，子进程不启动 | actions API 测试 |
| 客户端一致性 | preview 为 codex 时 apply 传 claude 必须拒绝，预览不能被跨客户端复用 | actions API 测试 |
| 预览参数一致性 | 预览与 apply 的固定 argv/context digest 不一致时拒绝 | action preview store 测试 |
| 单次消费 | 成功或拒绝后的 preview 都不能重放 | actions API 测试 |
| UI 传递绑定 | UI 保存 preview ID，确认时回传该 ID，预览失败或无 ID 时不能执行确认 | 客户端接入组件测试或静态动作契约 |
| MCP 回归 | MCP 既有 preview、确认、revision 和重放拒绝用例继续通过 | MCP action-service focused test |

## 允许修改的测试缝

- `apps/shell/ui/src/app/api/actions/preview-store.mjs`
- `apps/shell/ui/src/app/api/actions/[id]/route.ts`
- `apps/shell/ui/src/app/api/mcp/preview-store.mjs`（仅在提取共享实现时）
- `apps/shell/ui/src/components/console/clients/client-integration.tsx`
- `scripts/tests/tooling/shell/desktop/shell-actions.test.mjs`
- 新增与 actions API 同目录的最小服务测试

## 完成判据

- 服务端 preview 和 apply 使用同一个短时、单次消费的授权存储。
- preview ID 绑定客户端、固定 argv 和运行时上下文，跨客户端或改参数不能通过。
- UI 只有在预览成功并持有 preview ID 时启用确认按钮。
- 聚焦 action、MCP、setup 和 wiring 测试通过，代码差异通过 Rex review。
