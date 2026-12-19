# bot-node-litebox-commands

沿用 ADR 0016/0017。type=implementation，targets/allowedWrites 为 scripts/lib/bot、scripts/aios-bot.mjs、scripts/tests/bot、README 和本文。failureClass=runtime-integration。

| 公开入口 | 可观察验收 |
|---|---|
| aios bot plugin runtimes、inspect、install、run | 已固定摘要的 Node 单文件插件在受限独立进程中运行，经 JSON-RPC 回传；无权限收件箱写入失败，不破坏 Wasm |
| LiteBox ELF 插件 | 验证 Linux ELF 格式，交给指定 Microsoft LiteBox 运行器。缺少运行器、平台不支持和非零退出均不得降级为宿主直跑 |
| 任务页或任务 API | 显示拟执行的命令、工作目录和结果；限制到固定命令与参数，逐次批准或拒绝，无自动重放、无任意字符串执行 |

保留已有测试，临时工作区正反例、回环 API 和真实可用工具验收。非目标为任意不可信 Node 代码的 OS 安全保证、自动安装内核或修改系统安全策略、任意命令解释器和脱离工作区执行。
