# 0017 — Bot 插件：可执行运行时、信任边界、沙箱插件化与分发

- 状态：Accepted（用户经 `/grill` 于 2026-12-18 逐项选择）
- 日期：2026-12-18
- 关联：`docs/plans/2026-12-18-personal-local-bot-requirements.md`、ADR 0012（插件 ecosystem）、ADR 0013（独立插件 UI 页）、ADR 0016（个人本地 bot 产品）

## Context

用户希望 bot 的扩展能力可以让更多开发者参与插件开发。现有实现只支持 `list/install(add)/providers/models/remove/enable/disable`（`scripts/lib/clients/plugins/cli.mjs:128-134`）；注册表只有 add/remove/enable/disable（`scripts/lib/clients/plugins/core/registry.mjs:68-84`）；GitHub 来源只 clone + 固定 commit，不运行仓库 build/prepare/install 脚本（`scripts/lib/clients/plugins/sources/github.mjs:2`）；未发现 update/rollback/catalog。ADR 0012 已给出 manifest contributions 与宿主进程 stdio JSON-RPC，ADR 0013 已给出单文件 HTML + sandboxed iframe 的 UI 隔离。

用户选择了完整可执行插件运行时（不只是声明式配置），并选择 Git + npm 双来源 + 本地目录、官方静态目录、严格信任/隔离、可插拔沙箱后端。技术方向必须避免把「进程隔离」说成「安全沙箱」。

## Decision

1. **运行时广度**：可执行插件可以作为宿主管理的插件进程，贡献聊天 UI 面板、工具、频道、触发器、hooks、模型供应商和 workers。宿主拥有 manifest、安装/启停生命周期、RPC、权限与故障隔离；插件不直接获得宿主内部状态。
2. **信任模型**：插件是可执行第三方代码，但必须先被显式信任才能在生产使用。manifest 声明权限；安装/升级时显示权限预览并要求确认；来源固定到 commit 或 tarball 完整性哈希；记录来源与信任标签。本地开发目录插件默认标注为 untrusted，只用于开发与显式测试。
3. **能力边界**：敏感宿主能力（记忆、秘密、通知/收件箱、UI 槽位、模型/预算、审批、工作区访问等）通过宿主能力代理提供的 scoped host handles 暴露；插件进程崩溃或请求越权不得拖垮核心，拒绝原因要可观察、可审阅。
4. **隔离诚实性**：Windows/macOS v1 默认采用「进程隔离 + 宿主能力代理」；这不是 OS 安全沙箱，直接文件系统/网络访问仍可能逃逸，文档与 UI 不得宣称能防止全部副作用。插件 UI 沿用单文件 HTML + `<iframe sandbox="allow-scripts">`、不授予 `allow-same-origin`（`docs/adr/0013-independent-plugin-ui-page.md:13-17`）；任何宿主交互只能经显式、版本化、受权限检查的宿主桥，不允许直接访问宿主 DOM/Cookie/同源 API。
5. **可插拔沙箱后端**：定义沙箱后端接口，按宿主平台和插件产物选择：
   - Windows/macOS v1 默认：进程隔离 + 宿主能力代理（按第 4 条诚实声明）；
   - Linux/WSL 可选：Microsoft LiteBox 适配器，只面向 Linux ELF worker 执行路径；LiteBox 不覆盖 macOS，不能用来沙箱化 Windows/macOS 原生插件或任意 Node/JS 插件进程，也不得写成跨平台通用沙箱；
   - 未来可接入 microVM 等更强后端（例如 BoxLite 是与 Microsoft LiteBox 不同的项目），但不把其实为 v1 已交付。
6. **分发与开发流程**：
   - 来源：Git（`github:owner/repo[#ref]`）、npm 包、本地目录三种。公开静态目录（元数据 + 来源 + 权限 + 信任标签）用于发现，不建托管市场服务/账号/审核后台。
   - 安装：解析来源并固定 commit 或 tarball 完整性哈希；不自动执行包的 lifecycle build/prepare/install 脚本；作者交付可直接运行的构建产物。
   - 开发 CLI：提供 `init / dev / validate / pack / inspect`；`dev` 对本地插件保持 untrusted 标注并可显式加载测试。
   - 生命周期：显式 `update`，失败或手动可回滚至上一固定版本；卸载/禁用清理投影并保留用户数据边界。
   - 协议：公开插件 RPC 采用语言无关的 stdio JSON-RPC；首版官方 SDK 为 TypeScript/Node；其它语言可依协议实现，不承诺首版非 Node SDK。
7. **核心边界**：事件型触发（文件变化、Webhook、IM 等）和聊天渠道扩展由插件贡献；核心 v1 只原生负责时间/任务事件与周期检查任务（ADR 0016）。

## Consequences

- 正面：插件作者能提供真正 UI、工具、渠道、触发器和 worker；npm/Git/目录三条路径降低发布门槛；静态目录和 pinned 哈希提供发现与信任标签；能力代理让敏感操作可审计、可撤销。
- 代价：插件隔离、RPC、manifest 权限、宿主桥、更新/回滚和兼容性都需要实现与测试；本地开发插件和不可信来源默认受限；UI 面板不能直接调用宿主 API。
- 诚实边界：不宣称进程隔离/iframe/LiteBox 为任何平台提供未经验证的 OS 级安全保证；平台能力必须在实现和文档中分别注明。
- 与既有 ADR 的关系：ADR 0012 的声明式 contributions 与宿主进程 JSON-RPC 方向继续可用，但不再把进程内 `vm`/`worker_threads` 当作不可信可执行插件的安全隔离依据；ADR 0013 的 iframe 隔离原则保留，聊天面板所需的宿主交互必须按第 4 条经显式桥接，不能恢复 same-origin 权限。

## Rejected options

- **v1 上线官方托管插件市场**：需要账号、发布、审核、签名、评分、运维，拖慢首版且与静态目录目标不符。
- **仅 npm 或仅 Git 单来源**：分别牺牲开发者熟悉度或源码/预发布入口。
- **把进程内 Node VM 当作可执行插件安全边界**：不可信代码与宿主同进程，不具备隔离承诺。
- **把 Microsoft LiteBox 宣称为全平台插件沙箱**：它只覆盖 Linux ELF 执行路径，无法约束 Windows/macOS 原生或 Node 插件进程。
- **安装时自动运行 lifecycle 脚本**：绕过权限预览与显式信任，供应链风险过高。
