# Shell runtime 与 privacy guard 授权测试范围

## 用户目标

安装器只部署 AIOS 运行包并检测客户端。Shell runtime 和 privacy guard 会写入用户环境，必须等用户明确确认后才执行。UI 需要提供预览与确认入口，服务端写入动作必须沿用一次性预览授权。

## 范围内行为

- 一键安装脚本不调用 Shell runtime 或 privacy guard 安装器。
- `aios setup --components shell` 没有显式 `--yes` 时拒绝写入，并且不调用组件安装器。
- `runtime.setup.preview` 只运行 dry-run，`runtime.setup.apply` 需要确认和新鲜 preview ID。
- runtime 预览与 apply 的固定参数、项目根目录和 CLI 路径必须一致。

## 非目标

- 不改变 Shell runtime、native shim、privacy guard 的写入实现。
- 不改变客户端 skills、native、agents 的既有 per-client 授权协议。
- 不把用户确认持久化为全局同意或绕过现有 MCP 预览授权。

## 完成判据

测试从真实 CLI 入口、安装脚本源码契约和 actions API 观察上述行为。任何无确认写入、旧预览复用、跨动作授权或安装器旁路都必须失败。
