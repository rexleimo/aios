# AIOS 安装授权流程测试范围

## 用户目标

安装 AIOS 后只保留运行时安装和客户端检测。客户端上下文、Skill、原生增强和 MCP 注册由用户按客户端选择，并经过只读预览和显式确认后写入。

## 明确非目标

- 不改变 AIOS 运行时压缩工具、浏览器运行时和 ContextDB 的内部实现。
- 不允许“检测到客户端”直接等同于“授权写入客户端配置”。
- 不在本轮重做 MCP 服务的归属账本、外部条目保护和回读验证。
- 不把未检测到的客户端当作不存在，仍保留显式指定客户端的能力。

## 范围内行为与可观察断言

| 行为 | 可观察断言 | 入口 |
| --- | --- | --- |
| 安装脚本完成后不注入客户端 | 安装脚本不调用全量 Rex 投影，也不写客户端上下文或 Skill | `scripts/aios-install.sh` 静态断言和隔离安装测试 |
| 安装脚本输出检测结果 | 输出检测到的客户端，未检测到时给出可复制的后续命令 | 安装脚本隔离测试 |
| 客户端选择 | 预览和应用命令必须绑定一个明确客户端，不能隐式使用 `all` | CLI 解析和 UI action 测试 |
| 预览确认 | dry-run 不写配置，应用需要确认并绑定预览版本 | setup 生命周期测试和 UI action/API 测试 |
| MCP 按客户端授权 | MCP 预览和写入都带客户端与 scope，缺少确认或预览版本时拒绝 | MCP action-service 与客户端矩阵测试 |
| 外部配置保护 | 外部或发生漂移的 MCP 条目仍由现有 ownership policy 拒绝覆盖 | 现有 MCP ledger 测试回归 |

## 明确范围外行为

- 不自动重启客户端。
- 不自动连接未检测到的客户端。
- 不把一次客户端授权扩展为其他客户端或其他 scope 的授权。

## 允许修改的测试缝

- `scripts/tests/foundation/release/release-pipeline.test.mjs`
- `scripts/tests/execution/aios-setup/aios-lifecycle-plan.test.mjs`
- `scripts/tests/execution/aios-setup/aios-cli.test.mjs`
- `scripts/tests/tooling/shell/desktop/shell-actions.test.mjs`
- `scripts/tests/tooling/clients/mcp/action-service.test.mjs`
- 必要时在对应 owning domain 下新增最小测试文件

## 完成判据

- 安装脚本只安装运行时并报告检测结果，不再自动投影到所有客户端。
- 选择、预览和应用之间存在明确的客户端边界和确认边界。
- MCP 写入只能由指定客户端、指定 scope 的新鲜预览授权触发。
- 受影响的 focused tests、`npm run test:affected` 和安装相关静态检查通过。
