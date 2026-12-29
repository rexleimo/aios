# Shell runtime 与 privacy guard 授权实现记录

## 行为边界

- `setup` 与 `update` 的 Shell component 在没有 `--yes` 时于任何组件写入前拒绝。
- `internal shell install/update` 与 `internal privacy install` 同样需要 `--yes`。
- Bash 与 PowerShell 一键安装器安装 AIOS 运行包、桌面 GUI（Console UI）和运行时依赖，并运行 `detect-agents.mjs`。桌面 GUI 是安装必选项，缺失或构建失败会终止安装，不再提供 CLI-only 跳过分支。安装器不调用 Shell runtime 或 privacy guard 安装器。
- Console 提供 `runtime.setup.preview` 与 `runtime.setup.apply`。apply 的固定 argv、项目根目录和 CLI 路径绑定到一次性 preview ID，服务端拒绝缺失、过期、跨动作或参数漂移的凭据。

## 主要变更

- `scripts/lib/execution/lifecycle/setup/setup.mjs`
- `scripts/lib/execution/lifecycle/setup/update.mjs`
- `scripts/lib/tooling/cli/dispatch/internal.mjs`
- `scripts/lib/tooling/cli/parse-args/platform/internal.mjs`
- `scripts/aios-install.sh`
- `scripts/aios-install.ps1`
- `apps/shell/ui/src/lib/actions.mjs`
- `apps/shell/ui/src/app/api/actions/[id]/route.ts`
- `apps/shell/ui/src/app/api/actions/client-install-preview.mjs`
- `apps/shell/ui/src/components/console/clients/client-integration.tsx`
- `apps/shell/ui/src/components/console/clients/client-management.tsx`

## 验证入口

`node --test scripts/tests/tooling/shell/desktop/consent/runtime-install-consent.test.mjs`

该测试覆盖 setup/update/internal 的无确认拒绝、固定 runtime action argv、预览 ID 绑定以及一键安装器旁路检查。
