# bot-runtime-v1

用户目标是把 ADR 0016、0017 的真实任务、插件隔离和登录自启接入现有 Bot。type=implementation，targets 与 allowedWrites 为 scripts/aios-bot.mjs、scripts/lib/bot、scripts/tests/bot、scripts/test-suites.json、README 与本记录。failureClass=integration。

| 验收入口 | 通过判据 |
|---|---|
| aios bot workers 与浏览器任务 | 显示可用客户端，自动选择或指定，真实 headless 进程在 Git worktree 完成任务，结果和变更回流，未准入、异常、超时明确失败 |
| aios bot plugin 与浏览器 | 固定内容摘要、用户授权后独立进程执行，按权限代理能力，越权、崩溃、超时不影响宿主 |
| aios bot autostart | 当前用户显式启停、查询，复用绝对路径及项目，登录不弹聊天页，保留无关配置 |

在临时目录、隔离 Git 仓库通过 CLI、已认证 HTTP、浏览器和操作系统适配器检验正反例，保留原有断言。排除发布、后台自动授权、插件商店与任意命令自动执行。无法验证的平台保留限制说明。
