# 客户端安装预览绑定实现记录

## 变更

- 抽取共享的短时预览存储，MCP 继续通过原路径复用同一实现。
- 为客户端安装增加一次性 preview ID。ID 绑定项目根目录、CLI 路径、客户端和固定安装参数。
- 客户端安装路由只在成功的 dry-run 后发放 preview ID。apply 必须携带 `confirm: true` 和匹配的未过期 ID。
- apply 会消费 ID。重复提交、跨客户端、参数变化和过期预览都会在启动 CLI 前返回 `409 preview-required`。
- 前端保存 SSE 返回的 ID 和过期时间，确认按钮只提交该 ID。过期后清除授权状态并要求重新预览。

## 验证

- `receipt:44079a11-d4fc-4524-a6f4-71ccd7d9afd3` 聚焦测试通过，38 个断言通过。
- `node --test scripts/tests/tooling/suites/test-suite-wiring.test.mjs` 通过。
- `node scripts/check-syntax.mjs` 通过，1673 个文件无语法错误。
- `git diff --check` 通过。

## 边界

预览存储保持进程内短时存储，重启或切换到另一服务进程会使旧 ID 失效。直接绕过这个 API 调用 CLI 仍由 CLI 自身权限和参数负责，本次改动约束的是 Shell 安装 API。
