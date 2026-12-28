# Shell runtime 授权测试差异审查

## 审查结论

- RED 测试保留了 setup、update、internal 三个公共入口的无确认拒绝断言，并额外覆盖 runtime action 的固定 argv 和安装器源码旁路。
- 服务端 route 测试保留客户端 preview ID 的过期、跨客户端、参数漂移和一次性消费断言，并增加 runtime preview/apply 的同一服务端流程。
- 安装器回归从“执行 shell wrapper”改为“确认未执行 shell/privacy wrapper，且输出可复制的 dry-run 与 apply 命令”。
- 没有删除断言、跳过测试、放宽期望，也没有把 mock 调用当成用户行为证据。组件调用计数只用于证明无确认时没有发生写入。

## 验证命令

`node --test scripts/tests/tooling/shell/desktop/consent/runtime-install-consent.test.mjs scripts/tests/tooling/shell/desktop/consent/client-install-preview.test.mjs scripts/tests/tooling/shell/desktop/shell-actions.test.mjs scripts/tests/foundation/release/consent/installer-consent.test.mjs scripts/tests/execution/aios-setup/aios-wrappers.test.mjs`

该命令退出 0，覆盖 5 个受影响测试文件。
