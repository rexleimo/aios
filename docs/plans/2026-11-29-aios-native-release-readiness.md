# AIOS Go Native Release Readiness Plan

Status: CANONICAL_PLANNING_COMPLETED_EXECUTION_FRONTIER_ACTIVE  
Work item: `aios-go-native-runtime`  
Objective: 在保留 CLI/MCP/API、存储数据、配置所有权和恢复行为的前提下，达到整后端 Go 迁移可发布标准。  
Non-goals: 删除功能、弱化断言、把本地子集当整后端、发布未通过验收的候选、猜测最终平台清单。

## Current Verified Frontier（2026-12-01）

- Motion时钟原点新私有候选已提交独立完整五路径审查，review activation为`9b71e9fe-297e-424c-96e1-643183978908`。作者报告32/32、组合延迟12次拒绝及4次普通clean控制，现阶段不据此宣布父级PASS或ROOT准入；原CLOCK-ORIGIN finding及所有旧失败保留。
- Gateway最新完整YAML11/Guest7接收方也触发前像门：5已等于后像、6现存冲突、24缺失且声明前像非空；直接覆盖commands会丢失`gateway-sdk`/`gateway-guest`入口。父级核对请求及引用后，交同一Surfaces owner与Learning ListTools问题一起处理，要求各自精确接收方合并，保留现有dispatch和MCP协议/lifetime，不重复铺设35或972整包。尚无组合源码应用、编译或full500新运行。
- Execution当前捕获的1176条记录/1151叶已父级回读68封存文件、3285引用及935源码/195测试/1977 oracle，原始测试ID、断言、`-p=2`、90秒测试及600000ms外层时限保持。Job238→238、活跃0、held/verified/signaled1、I/O汇合及原宿主close0，历史覆盖仍部分237未观察身份。未提供compiler-selected回执，故只认证该捕获批次，不推导完整Execution、原66、默认bridge或ROOT准入；旧10失败及独立NativeBuild UNPROVABLE保留。见`execution-peer-admission-20261201/original1176-run-decision.json`。
- Memo的7个新ContextDB runtime文件与1个canonical workspace close修复已父级回读15568实际输入并授予精确私有组合许可，转交Execution补齐index/facade/startup/finalization。保留较新formatter errors.go/io.go，禁止donor907整包覆盖或DTO测试夹具替换实际bridge。原focused45记录/38叶/7父记录与5个hostclose0保持有界；原focused仅绑定1015选中输入中的87个、4工具中的1个，当前回读不扩张过去绑定证明。另一次诊断未复现旧300ms锁失败，没有锁修复结论。
- Learning实际ListTools接收方前像不符，精确35路径检查得到3差异/31缺失但前像非空/1已匹配，未应用源码或执行测试。已交Main Surfaces产生针对实际`service.go`接收方的最小owner合并，保留当前server framing、Call/errors、profile和lifetime；不把35源码私有许可扩大为972整包覆盖。
- Motion完整五路径独立审查新增硬性P1 `MOTION-COVERAGE-CLOCK-ORIGIN`：声明窗口早于recorder私有时间原点，首帧真实缺口约35ms却报告约10.7ms，小于原26.72ms上限，API/CLI误判完整。父级已认证652证据、12次真实误判、28项已有测试及670个held/verified/signaled HANDLE、52个浏览器关闭；Standards0/Spec1的changes-requested已提交，独立review工作流闭合不代表产品获准。新私有修复统一单调时间原点并单独保留原始frame.t，保留1200ms/480ms/4px、原始23项与当前28项；先前尾部缺口修复仍仅为局部结论。见`motion-gate-clock-parent-20261201/review-disposition.json`。
- 启动器精确输入缺口已闭合到可交付Execution的边界：父级认证37封存证据及41个实际/便携文件，原始9场景的status/stdout/stderr/error、输入、CWD和参数全部精确匹配；重建3385856字节二进制与历史`263dfda6`摘要一致。三个Job为1/161/19进程、各持有/核验/终止1、活跃0、I/O汇合及原宿主close0。辅助启动脚本仍属新重建来源，Node依赖仍为当前固定快照；不推导历史上下文相同或完整Execution66通过。见`execution-launcher-parent-decision-20261201/qualified-launcher-input-admission.json`，精确输入已转交Execution。
- Console 完整16路径候选已父级回读：28认证文件、7289当前与23931历史证据、6633实际源码和53049运行时输入匹配；作者当前原始147/147、窄70/70。MAIN工作流`e023374c-ee28-419f-b5fd-299087a33ba4`的GREEN证据已接受，当前为REFACTOR。现成REFACTOR证据提交返回`Permission.DeclinedError`且无原因，未重试；完整独立审查及ROOT准入仍开放。见`.aios/planning/go-native/release-verification/console-geometry-parent-decision-20261201/`。
- S7安装器精确五路径ROOT集成已认证：83证据、6655源码，实际PowerShell10、接线6、邻近74全部通过，Bash案例使用实际Windows Git Bash。清单为native43/regression405，原404前缀、并发、index、native615与dist30保留；不代表实际主机安装或全量回归通过。见`public-installer-s7-parent-20261130/root-integration-admission.json`。
- Execution四个Shell/Store API获新私有Learning组合准入；三个Process前置仅可作用于声明的旧Learning前像，禁止覆盖ROOT615。最终Shell35/实际Learning Shell-Dream16属于当前Shell；Store3和Bridge943属于更早Shell环境，完整域仍未接受。Lifecycle原始五进程案例/六记录也已认证，1325源码、Job27/持有核验终止1/活跃0/hostclose0；历史HANDLE覆盖明确为部分，不扩大为完整Init/322资格。
- 独立格式化后环境的实际`--check`已认证为25准备测试、50 Go通过包、53无测试包，退出0。原始六场景发布矩阵仍实际失败：522.174s、4通过/2失败，两次触及原120秒Go子进程时限，且出现原Memo混合JS/Go文件锁300ms断言失败。外层Job冻结后成员变化，`resourceClean=false`、`OwnedTreeGone=false`，资源证明为UNPROVABLE；I/O汇合和hostclose0不替代失败资源证明。所有旧失败保留，当前不提交构建GREEN，不发布。
- Surfaces闭包已完成源码认证：40项为35生产文件加5测试文件，父级回读66封存文件及938→972实际源码后，仅授予35生产文件按精确前像用于新私有Learning/Gateway组合，未授予测试替换或ROOT准入。旧78/64执行缺少原driver字节，参数、deadline和并发完整来源无法认证，保留为有界原始计数与源码/资源事实。Memory22仅为22个metadata/ping/unknown输入及17个完整wire响应，未验证真实Memory读写。新Go Init长度10断言改为精确9客户端列表也已明确记录，不称全部旧Go断言未变；original322保持独立且accepted0。另一个新GUI smoke被权限层以`Permission.DeclinedError`拒绝且未启动，GUI/Console/Desktop/Pi仍未资格化。
- Learning successor08父级回读16封存文件、7285引用、7个准入后像及497包/2972源码编译选择，主程序构建退出0但未执行二进制、未应用路由补丁。原八包批次仍为276通过/1个oracle输入失败；另一个teacher恢复1/1不能合并为全绿。1977个历史oracle来源路径不可用，认证仅涵盖当前保留字节与冻结前驱来源。完整192/641及公共路由仍待实际ListTools新组合资格。
- Microsoft LiteBox核验为Linux ELF执行路径，不能承担Windows NSIS/注册表/快捷方式/WebView2 Desktop资格。Sandbox仍未启用，未获得该主机功能变更授权；未把LiteBox建议视为Sandbox许可。Windows一次性执行通道仍未落实。

2026-11-30发布授权持续有效。当前阻塞来自真实验收失败、未完成组合/审查/平台资格及被拒绝的具体操作，无需再次询问是否允许发布。

## Accepted Windows Integration Milestone

2026-11-30用户明确补充：“有 Mac 机的，但是你先处理好 Windows 的。Windows 这边没问题之后提交，我再用 Mac 去开发就好”。当前执行优先级因此为：完成Windows整后端Go实现、全部原域/CLI/正常组装、完整回归与干净安装验证，独立审查后做本地Git提交。此授权不包含push/tag/release或外部CI费用。Mac实现与两架构运行/安装验收留待用户在Mac上继续；缺口、调查证据和四目标要求保留，但不再阻挡本次Windows集成提交。Linux已有对照继续保存，必要的便捷跨平台回归可以执行，长周期平台发布资格不替代或阻挡Windows里程碑。

Windows“没问题”仍以实际完整结果为准：原测试断言/时限及1779文件oracle保持，原Job身份/成员关系/终止/I-O/资源证明全闭合，原Gateway500/Browser136/Surfaces322/Team88/Learning及Memo/Execution原域Windows范围通过，原生setup/update/doctor/team/harness与正常MCP/API组装可用，当前源码构建的运行产物与实际干净安装一致。仅有单元测试总数、候选通过、接线controls或一次Memory smoke不足以触发提交。原Rex配对平台工作流与G4/G5完整发布状态继续如实记录，Windows完成不等于四目标发布资格通过。

## Current Command Boundary

当前 review `7419937d` 已 PASS 并提交；G0 精确 source admission 已签发。Canonical planning workflow `3ef4ab23-3d58-425e-b2b3-028e9531fc43` / activation `36990c33-1c4f-4b64-8476-8868d00e5da2` 已完成。执行 frontier 以 `release-readiness-delivery-ticket.json` 为准。

2026-11-30 本轮恢复 MAIN workflow `258f917f-a760-4979-909f-d331bb51bc6b` 的 Console 集成修复。对原6632源码、Windows/Linux各147原测试和Linux12信号记录重新核验通过；新的规范聚焦回执 `c3664c06-36e8-4ba3-b4ae-b3466a6b8af8` 与 `75460d42-f992-4179-a50b-97e9bde84efa` 均exit0、6/6。Rex已接受GREEN/REFACTOR并选择独立审查 `f0bc08c2-7aa8-47fe-b132-2ff98128c358`，候选12路径尚未ROOT准入。原shared verifier监听已不可达；新回执由同一已绑定二进制的临时宿主运行，原子进程句柄关闭exit0，active-host记录按原字节恢复。旧147项记录是本轮重新核验的既有证据，不冒充新执行。

后续该审查为changes-requested：失败后的诊断保留及Windows依赖资格未闭合。当前MAIN为修复workflow `e023374c-ee28-419f-b5fd-299087a33ba4`、`rex-tdd/GREEN` activation `b6dece4e-b25f-4a77-b025-3267843b9578`。新6633源/13路径完整补丁已封存；新增Linux失败保留用例以新managed run `57fba6b527885ddbeb6b304f0c89fc7a`取得1/1、exit0、sourceDrift0、内外原宿主close0及资源清理，先前MCP超时仍保留为部分证据。Windows锁定依赖绑定及完整候选独立复审仍待完成，尚未准入Console源码。

独立的startup-settlement修复已通过review `ee5a476d`（Standards0/Spec0），父侧认证604前像/606后像后完成canonical审查收口，仅精确集成3个process生产文件和2个新增公共测试。ROOT新鲜Go1.25原命令`go test -json -count=1 ./cmd/verify-runner/... ./internal/process/...`取得93/93、0失败/跳过/漂移、原Job资源清理与原宿主close0；全部606源哈希匹配审查候选。权威记录为`startup-settlement-independent-review-20261130/root-admission.json`和`root-qualification-parent-authentication.json`。原accounting失败保留；该局部通过不替代全模块、全回归或整后端验收，产品二进制未统一重建。

## Current Release Authorization（2026-11-30）

用户本轮明确要求：“那你这边开始计划那个，把链路打通，然后先发吧”。发布动作已获授权；沿用此前 Windows 优先范围，完成适用的源码集成、原域验收、完整回归、独立审查和 Windows 安装恢复验证后，执行相应提交、push、tag 和发布，并验证已发布资产。此前“未授权发布”的记录作为历史保留，由本段更新当前授权状态；不得再次以缺少发布批准为阻断。

该授权不把失败、跳过或 unprovable 变成通过，也不声明 Darwin 两架构已支持。若现有发布工作流仅接受四目标通用发行，则必须先实现清晰标注的 Windows 发布路径，保留四目标产品资格要求及正常通用发行的目标完整性检查。新增凭据、权限变更或付费服务仍需另行处理，不能从发布授权推定。

### 当前执行队列

| 阶段 | 输入与职责 | 验收与后续依赖 |
| --- | --- | --- |
| Console集成 | 当前review-repair GREEN；冻结完整13路径，父侧负责准入 | Windows锁定依赖绑定、双轴复审通过、精确前像匹配、ROOT新运行；不覆盖整域或全回归 |
| 验证准备 | 原Job成员观察修复、CI夹具SPEC-01修复 | 原所有权/清理条件和失败候选不可选；完成前不得把完整测试作为已获准发布证据 |
| Surfaces与配置安装 | 恢复原GREEN owner；仅修改独立候选 | 原322、setup/update/doctor默认组装、配置所有权和恢复；向Browser提供精确端口 |
| Gateway与Execution | 各自原GREEN owner、独立候选，不互改源码 | Gateway原500；Execution原22/66和默认factory/typed ports；下游Team/Learning复用经审查契约 |
| 其余原域收口 | Memo、Browser、Learning、Team/Harness按原依赖继续 | 原矩阵、正常CLI/MCP/API组装、独立审查与精确源准入 |
| 冻结构建及Windows资格 | 所有准入源码组成一个版本，独立生成产物 | 完整Go/native/ROOT回归及干净安装、升级、回滚、恢复、Desktop；哈希和资源证明绑定同一版本 |
| Windows发布及回读 | 新增或复用明确的Windows发行入口；不能使用缺目标的通用发行 | 版本/说明/资产/哈希一致，提交与push、发布后重新下载并验证安装；Mac未验收范围明确列出 |

本轮已启动独立Console审查及Surfaces/Gateway/Execution原owner的隔离继续工作。各owner只交付自己的候选与证据，父侧统一准入和收口；不能将owner启动或审查流程结束记作功能完成。现有发布工作流已确认强制四目标，本机`gh`命令及常见安装路径不可用，发布工具与认证通道需在产物准备阶段实际打通。

Windows专用发行候选扩展现有`windows-shell-smoke.yml`，目录保持8项、独立tag渠道、prerelease/latest=false、现有Actions token及资产回读；尚未ROOT准入。独立review `f47bcc43`发现WINPUB-SPEC-01最终回读缺少远端tag一致性核验、WINPUB-SPEC-02Chromium晚于MCP测试安装；父侧已认证并提交changes-requested，原workflow仅审查收口，作者在新隔离后继修复。原19/19聚焦通过不能覆盖这两条finding。原生build回滚候选的独立全Go测量141.416s终态exit1，48包通过/48无测试/1失败，剩余为原混合JavaScript/Go写入300ms锁断言；未因失败运行而上调整体预算，成功完整`--check`仍待验收。

2026-11-30后续发布复审 `f874ab11`：父侧认证104个审查产物及6个完整候选后像，规范化并提交changes-requested，workflow `900a1289` 已completed/command=null。WINPUB-SPEC-01在已接受的有界观察范围内关闭；新hard P1 `WINPUB-SPEC-02-R1`以真实空缓存命令证明：聚焦28项先27通过/1失败，Chromium安装步骤未能到达。作者正在新的隔离后继把安装及实际启动验证移到所有浏览器消费者之前，保留原12项浏览器断言、终态拒绝和既有资产保护；未ROOT准入，未发布。

Windows隐私第三轮独立审查 `0c2dfad5` PASS（Standards0/Spec0），父侧认证63个封存审查产物、全部6638个候选源码体和18个ROOT前置条件后提交，workflow `dbfa6ed4` 已completed/command=null。`private-backup-independent-review-3/parent-source-admission.json` 仅授权17个精确后像及一项native-runtime追加注册（32→33、regression404保持）；隔离集成和新鲜ROOT源码副本资格由原owner执行中。未以该审查关闭完整回归或安装门，产品产物未统一重建。

Console锁定依赖调查已用原生指针事件定位水合期间的点击丢失：`CollectionAge`从ISO时间改为相对文本，状态行/页头收缩24px，使Search按钮在pointer-down与pointer-up之间移动，未产生preset请求；React已就绪和字体已加载时也可复现。父侧认证旧176项及新962项诊断产物，授权只在新的隔离Console后继稳定该布局并保留完整可读状态/长路径/换行；原147项、15秒断言和锁文件不变。精确授权见`console-windows-dependency-qualification/windows-powershell-search-diagnostics-20261130/parent-repair-authorization.json`；完整147仍未通过，MAIN GREEN不推进。

新增source-only peer权限均不等于ROOT或原域准入：`team-peer-admission-20261130/entropy-decision.json`认证Lifecycle entropy12生产/2测试、组件17记录；`gateway-peer-admission-20261130/audit-metadata-with-memo-decision.json`仅认证typed audit新后像，并将3个旧text16依赖显式重绑到已认证Memo76；`team-peer-admission-20261130/audit-hook-decision.json`认证实际Team hook保留level/namespace，新的组合聚焦326记录及原生命周期14记录通过，原88仍0。历史进程句柄覆盖partial保留；Gateway新文件使目录9项的问题交原owner修复，未新增豁免或baseline。

Browser的`surfaces-peer-admission-20261130/browser-input-decision.json`已认证810个源体及编译器选出的97个Windows Surfaces生产文件，只授权隔离Browser862后继精确采用23个变化并保留其他74个文件和所有外部owner依赖。原136、4处fixture修正裁定、实际Pi/正常MCP与最终父级集成产物proof仍未闭合；旧产物alias和build输入前像冲突未被重置或伪造为新证明。

Browser夹具裁定后续仅放行其中2处：`browser-completion-v2/cdp-fixture-decision-20261130.json`认证固定Playwright1.58.2的真实`/json/version/`请求，父侧对原版及后继relay/wire执行16次真实HTTP探针并关闭4个服务。新夹具只额外接受明确尾斜杠拼写，其他路径仍404、CDP/WebSocket/fault/cancellation不变、7项受保护文件哈希未变；只授权新不可变验收副本，未改ROOT。compiled Node入口和h1页面布局提案仍待具体证据。

Lifecycle contributor的`lifecycle-default-producers-20261130/successor-02/parent-input-decision.json`认证18个新增文件（12生产、6测试/oracle）、810个继承源体及真实64记录（39原生命周期、25新producer）；最后测试的原Job158句柄全部核验/等待，I/O和原宿主close0闭合。只授权主Surfaces在新隔离后继组合精确12生产文件，command/update两处wiring仍为未编译提案。真实认证更新/Git更新/技能/隐私组件已提供；完整Init与Browser/Shell/Rex/native planner/agents默认绑定仍缺失，分配给实际owner继续实现，不用“接口不可用”充当完成。该有界认证不代表原322或安装恢复资格。

隐私精确集成后续已由父侧完成认证，权威为`private-backup-independent-review-3/root-admission.json`：ROOT606→615（489个Go文件）、17个审查原始后像及一项追加注册匹配，既有605源不变、native33/regression404、索引和19个旧产物输入保持；123个集成产物、6340个冻结源体、6409个私有依赖均匹配。真实Go1.25的新ROOT-SOURCE-CLONE取得Node73/Go18/public35/cross-drive2通过，5个原始Job均资源清理/已持有句柄核验等待/I-O/tree闭合、原宿主close0。旧汇总器因强制完整历史覆盖产生的5份失败保持原字节；父侧独立应用用户已接受的Job级证明和已审查frozen-current契约，仅新追加有界资格结论，不把partial改成complete、不更改原断言或操作错误。该新运行未使用实际ROOT cwd/旧ROOT二进制，也不替代完整回归或安装。

Gateway目录预算后续已由原owner在新隔离后继修复，父侧`gateway-peer-admission-20261130/audit-storage-decision.json`认证精确storage.go更新及匹配f32中间uncontrolled.go删除两项原子操作，恢复8项目录、storage230行，无预算/baseline/exemption变化。原storage逻辑、typed/positional API声明及函数体均字节保持，采用实际Memo76三项text16及四项json-order依赖；真实同源迁移前后各309测试记录通过，12个原始命令终态和清理已认证。只授权新消费者隔离组合，未ROOT准入；先前326/14等观察不合并为新完整域通过。

Windows发布顺序第二个修复后继`windows-publication-order-repair-20261130`已交独立review `410b36de`。真实空缓存运行先到安装步骤后45秒超时，没有执行消费者；冷安装资格仍未通过。明确标注的固定官方payload后备路径取得28聚焦和12原浏览器通过，不能替代正常CI安装证明。最终独立审查、适用完整原域/回归/安装和实际发布门仍开放。

该发布复审后续已PASS（Standards0/Spec0），父侧认证106个审查产物、6个完整后像/ROOT前像及615个当前原生源后提交，workflow `a9fc74c5` 已completed/command=null；`windows-publication-independent-review-3/parent-source-admission.json`只授权6路径机械集成和新鲜聚焦验证，当前执行中。冷安装超时及result-time stdout与稍后日志哈希差异保留为未资格观察，未用已有官方payload缓存的运行冒充冷安装；作者在独立Temp诊断正常installer的解析、下载、提取与终态。

`peer-composition-20261130/current-model-metadata-decision.json`父侧认证当前Execution registry5文件、不可变归档及86个真实终态，向Gateway/其他消费者提供`Catalogue.Model`与`ModelView{Relay,Protocols,ModelFlag}`，不再采用历史catalogue；消费者实际接线和原500/66验收仍需新运行。`rex-projection-port-decision.json`认证51个Go依赖源、141个独立Rex包源及13个公共投影安装记录；Lifecycle contributor据此实现真实`projection.install`适配，运输exit0仍须拒绝conflicts/errors，Node仅限已接受的独立Rex公共边界。原生Shell bridge/shim renderer缺口由Execution实现；原生ProjectionSource planner由独立contributor拥有新namespace，Lifecycle Init继续单独实现，均不允许Node业务回落或未实现命令的hook。

## Release Gates

2026-11-30 16:14父侧续跑：`windows-chromium-cold-parent-20261130/source-admission.json`认证作者222件、独立审查32件及16个原始受管执行，确认两文件仅固定Playwright/core1.65.1、Chromium1255/159.0.8154.6；相同提取控制旧exit1→新exit0，正常空缓存安装146.303秒退出0，原12→focused28→原12及MCP117通过。独立审查574f4dbd为Standards0/Spec0；父侧提交后workflow e245087e已completed/command=null/missingEvidence=[]。仅两个package/lock精确ROOT后像获准集成，原作者执行新隔离ROOT源码复验；不重装ROOT或已冻结peer依赖。新依赖尚不具备后续统一原生运行上下文及完整Browser136资格，历史冷安装超时仍保留。

`native-projection-peer-admission-20261130/decision.json`认证12个native-source生产文件、24个完整后像及137依赖身份，真实聚焦153/原Node契约62通过；完整contributor230通过/1失败仍是canonical-agent-file未接入。`lifecycle-peer-admission-20261130/init-producer-decision.json`认证899实际源码、46delta/26生产文件、232原测试保持、249唯一记录/228Go叶及18原Node通过。两者只准许新私有Surfaces/Lifecycle组合，真实默认应用writer、hook执行/persona授权/terminal consent/Headroom/Pi/ZCode等剩余端口继续按owner实现，不授予ROOT或完整Init/322资格。

`lifecycle-peer-admission-20261130/browser182-transition-decision.json`认证Browser887源体与Lifecycle182个精确绑定：保留133相同、仅补43缺失、6个指定前像更新；其中5个process后像与已审查ROOT615一致，第6个为Browser所有的CDP。新私有组合需保留Init生产体及原测试/oracle，先编译后运行真实消费者；不能整包覆盖或把旧1.58运行上下文当成新1.65资格。测试注册候选68件已父侧认证，原6项RED3/3→GREEN6/6、native33→43/regression404/全部并发和原snapshot保持；单manifest ROOT集成及新鲜原6项验证由独立owner执行，当前尚未认证集成终态。Learning05提供五条CLI route的精确加法源码提案和实际默认Factory输出，原192/641及真实public routes仍待生产依赖闭合后运行。

ContextDB后续`memo-peer-admission-20261130/contextdb-delivery-peer-decision.json`已认证64个生产体（9交付/55依赖）、1025个实际消费者源体；真实Team Host19条及独立最小还原Node17条通过，四个原host close0。生产DTO适配已交Team/Execution/Learning，完整域验收仍开放。NativeBuild只组合锁2后的新全Go运行180.086s/exit1，暴露缺少canonical text16/json-order7、EnsureParent、真实Store.locked接线及store9>8；已明确交Memo owner提供最小完整consumer/layout闭包，不能以两文件加入等同实际锁修复，也未提高全量预算。父级另跑wiring6条，实际3通过/3失败，10个未注册测试（6原生兼容/4新发布）；单manifest的加法修复在隔离目录进行，原33native/404regression、基线、并发和断言均须保留。原frame gate两项失败另在只读因果调查。Windows安装/Desktop执行图已形成，真实NSIS需要可处置Windows profile/VM；只读能力核验与S7恢复保留边界核验在进行，不把准备工作计为安装资格。

2026-11-30 15:13父侧新鲜认证：`publication-parent-auth-20261130/decision.json`确认6个发布源码精确集成、47个集成及106个审查产物、615个原生输入/30个dist/index未变，15116个运行输入复核一致；原始运行聚焦28/28、邻近52/52，原Job/I-O/host close0。第一次邻近运行92a69b仍UNPROVABLE，独立只读回查未恢复原句柄，未用后续52通过覆盖旧债务。正常Chromium冷安装仍未资格；71文件诊断认证仅证明已下载官方ZIP后的提取流停滞，修复owner先排除预加载影响并核对实际CI Node版本，再选择维护中的修复。

`memo-peer-admission-20261130/jsonvalue-producer5-decision.json`认证共享引用5文件/4delta、原parser不变，915个ABI组合源体、7个实际Learning compatibility文件、named reference114的4条与真实ABI15条终态，均绑定原始进程/I-O/host close0。Execution/Learning/Team/Gateway已获精确私有组合许可。`lock-repair-peer-decision.json`另认证锁2后像、892个owner源体及604个仅工具源体，原300ms/default并发下9条聚焦通过；Memo全量两个失败观察仍保留。NativeBuildRepair须在新组合执行完整Go和`--check`，不存在全量通过结论。

`gateway-peer-admission-20261130/current-catalogue-consumer-decision.json`只认证一个真实`registry.Catalogue`接线后像，1658条metadata/routing、原core/audit309和邻近selector1552分别记录；10条命令/两个host close0。原500的完整ContributedGatewayHooks依赖仍属Surfaces。`browser-parent-unblock-20261130/decision.json`认证727个交付文件/883个源体，并实际重新转译18个原始审计TS，输出逐一一致；仅允许编译后原Node入口与整数h1几何两项夹具修正，136断言/时限不变。新私有构建可将实际target binary/capabilities/完整ICU逐字节投影到旧flat测试布局，再运行不变parent producer重建并核对两份产物完全相等；实际proof/alias生成后仍须父级context认证。883与当前Memo3/json-order4的7项差异必须在新后继显式闭合，不允许默认为同一源码。以上均不授予ROOT产品变更或发布资格。

### G0 — 冻结源码收口

依赖：无。

退出条件：
- 当前 ready-output 修复 candidate `bdde0c1a699cec9f771f4970c578aae6dd62418b` 独立 review PASS，无 Standards/Spec findings。
- 父侧认证报告、13 个 blobs/modes、原始 probe、42/42、123/123、45/1 和真实 Windows runtime 证据。
- 只对精确 before→after rows 签发 source admission；通知所有域 owner。
- 更新原迁移 plan、ledger、README 和 release 文档；ROOT Go 二进制仍是明确未重建状态，除非后续集成门授权。

当前：独立 review PASS；13 行精确 source admission 已签发。ROOT Go 业务源和二进制 `421cfa0c` 未改。

### G1 — 验证能力与全量回归

依赖：G0。

退出条件：
- 恢复/安装 `verification-before-completion`，完成 fail-closed 检查。
- 建立可跨调用保留 original Windows Job、readers、Wait/Close 的 managed verification host。
- 冻结源码后运行完整当前 regression，取得 terminal exit code、原始 stdout/stderr、逐文件清单和 sandbox cleanup；不得用 focused/Linux/Windows 子集替代。
- 任何 baseline failure 必须有精确 unchanged-baseline 对照和明确 disposition；不得静默豁免。

当前：必需验证技能已从官方 `obra/superpowers` commit `22f0b463e7a5e579904dd6211a520321035526f7` 恢复并加载。跨调用 Go 验证宿主已实现，独立审查通过；修复 Windows `PATHEXT` 继承后永久契约测试9/9通过。两次30分钟冻结回归均已归档，源码漂移为零，但没有完整测试汇总、清理证明为 `unprovable`，不能算通过。修正环境后的运行 `f1be60f01d35c07a780c9712aca8dacd` 保留真实失败。后续旧宿主40个登记运行已通过原认证接口逐项确认done，监听已关闭；原unprovable记录不升级。受管Shell已恢复，Docker29.8.0可用。

Windows 验收契约经用户明确批准调整：原始 Job 证明整树资源结束；已退出历史成员允许部分 HANDLE 覆盖，但每个已持有/直接目标句柄、身份、输入输出、外来进程隔离和操作错误检查仍强制执行。旧 IOCP 缺口复现10/10；调试器候选因独立调试链漏报4/4和行为变化而被拒。新契约真实 RED 已记录，隔离实现进行中。权威记录：`.aios/planning/go-native/release-verification/windows-proof-accepted.json`。

后续审查发现并修复了公共JobProof可变指针泄漏。用户明确批准仅4处旧重复结果断言由指针地址相等改为完整证明内容相等，其他Termination/error/输出/超时/清理断言保持原样；精确before/after见`release-verification/snapshot-comparison-approved.json`。独立审查确认快照修复，但发现继承夹具SR-R1把`InvalidHandle`当无效句柄，实际加入并终止测试自身，造成exit0和89个PASS事件却漏跑测试；该“完整组通过”解释已撤销，原始证据保留。

同工作项后续cycle `94ed3456`将新追加夹具输入改为真实NULL句柄，所有断言及原ROOT测试前缀不变。固定公共检查器真实发现48个顶层测试并要求每个已启动用例和每个包的原始终态；RED退出1，GREEN/REFACTOR均退出0：48顶层全结束，93启动/93真实PASS，0遗漏/失败/跳过/源码漂移。599文件候选`e888801e`已独立复审`5b7ad96e`通过Standards0/Spec0，父侧重新认证源码、回执和17个ROOT前置哈希后签发精确准入。17路径已用patch精确集成，ROOT593→600，其他583源文件及后续catalogue/evidence修复保持。新鲜ROOT完整性检查receipt`1d69bf5c`退出0，跨调用宿主永久契约9/9通过；从ROOT600以Go1.25构建的新宿主`d1fd68ea`已实际运行并保留原Job/I/O/资源证明。完整回归仍需独立新终态，不能复用旧30分钟失败。

完整回归前的既知Console移动端390px长路径溢出已在原work-item完成有界修复。版本化检测上下文只将旧host身份替换为已审查新host，原driver、viewport、path数据和assertion保持；真实RED为390/408。唯一UI源改动在fallback strong复用相邻路径已有`break-all`，原CRLF及其他150个UI源字节保持。final-byte GREEN`bb3da379`及REFACTOR`9b4860e7`均退出0，真实页面390/390、1440/1440，浏览器/context/fixture及原Job25成员清理均通过。候选`52ce7d31`独立复审`62080eb5`通过Standards0/Spec0，父侧认证后已准入，canonical workflow已completed且无残留Command。范围仍只证明该真实/tools/light/reduced-motion场景，不代表整UI、全量回归或整Go版本验收。

发布相关测试93项：92通过、0失败、1跳过；因旧 Windows HANDLE 条件，宿主总体仍为 `unprovable`。另两项根回归基础设施失败已在校验后的 Go1.25 PATH 下恢复：Memo私有协议31叶、transport-input21叶；原断言和产品源未改。Agent有效证据跨Windows卷的引用丢失已定位，修复和回归测试进行中。

2026-11-30 续跑：ROOT17路径集成经过600文件全量认证及独立补充审查，bounded workflow `b06cd2a0` 已completed；父侧新鲜48顶层/93真实PASS、宿主契约9/9。索引在集成后曾保持原字节，后续并发字节变化已明确分列；5560个暂存条目的路径/模式/blob与原HEAD完全一致，不声称现有索引字节或历史flags一致。

独立冻结副本完整回归 `aa4c792c` 已取得终态：400文件、4696项、4394通过/286失败/16跳过、exit1、源码漂移0、原Job7462成员全部核验/等待、active0、测试沙箱removed。已定位隔离副本缺少原生运行产物导致的一批失败，不能将286项全部归因或算通过。后续仅在已结束的易失副本中补齐真实Go1.25二进制 `51bef089` 和19个运行输入，原生workflow preflight exit0；ROOT产物未重建。工作流夹具变量被宿主白名单过滤的143ms探针已证实；显式安全子进程launcher已准备，但未取得修复后边界/全量运行证据。RI-J1嵌套Job历史句柄前提冲突仍开放。

上述 Shell 阻断已恢复：通过独立、短时的 canonical AIOS proxy/shell 调用 OpenCode 当前工作区 MCP reconnect API，正常受管 Shell 和 session registration 已返回结果；未修改凭据、权限或持久配置。原失败记录保留。

修复后的真实夹具边界已取得回执 `6de1bbd7`：24启动/24真实PASS、2包PASS、10个显式安全夹具变量、0遗漏/失败/跳过/源码漂移，原Job资源清理通过。原策略基线精确命令重跑回执 `75318d4e` 退出0、21项PASS。当前Rex `0a5acc1b` 已按证据推进到独立审查 `02295828`，范围仅验证准备脚本。

补齐运行输入后的完整冻结回归 `f6bf6e1c` 已结束：400文件、4959项、4927通过/16失败/16跳过，exit1、源码漂移0，原Job11653成员全部持有/核验/等待、active0、readers/input关闭、测试沙箱removed。原始输出已归档至 `release-verification/raw/f6bf6e1ccb558e0dd7de751cac509313/`。剩余失败涉及Windows路径与模式位、SSE取消传播、Console隔离依赖/旧文件引用、动画采样和测试接线；尚未签发baseline豁免，不能报告G1通过。

完整Go模块检查 `064ee10e` 已终态：3520启动/3516真实PASS/4失败事件（3个顶层测试），0跳过/遗漏/源码漂移，47包PASS、2包失败；exit1，原Job4073成员全部持有/核验/等待、active0、readers/input关闭。两项历史句柄场景因外层保留HANDLE而在原前置条件失败，RI-J1继续开放；Shell `TestCleanupSurvivesInitialCommandExiting` 还报告子进程未启动。原始输出及逐项汇总已保存，未把父/子测试重复事件当成独立顶层故障。

准备脚本独立审查 `02295828` 提出FP-1（封存后仍可重建）与FP-2（接受任务后记录发布失败丢失handoff）。原审查已认证并按changes-requested收口；同工作项修复周期 `78b98d15` 真实RED为6场景1通过/5失败。现加入封存前置拒绝、准备/启动共享排他lease、POST前fsync预留记录、已接受任务的取消/等待/恢复记录。final-byte REFACTOR回执 `2f4935b5` 为6/6通过；真实原host集成 `3af7a44e` 为24/24真实PASS、2包PASS、漂移0、清理通过。独立复审 `6a117326` 已PASS，报告SHA256 `535aa802`，父侧认证7个源码输入后提交，`78b98d15` 已completed、command=null。FP-1/FP-2仅在此有界范围内关闭。

同工作项后续Shell后台夹具周期 `1b4cd412`：原始ROOT600隔离复制中，原失败用例真实RED回执 `b92e0ea0` 退出1。候选仅在 `fixtures_test.go` 后台分支增加实际子进程PID就绪握手，原83行 `execute_test.go` 和产品实现保持字节不变。精确原命令GREEN回执 `59202fc7`、REFACTOR `e1dc959f` 均退出0；Windows原包6/6、背景场景重复10/10通过，原Job/I-O/资源清理和源码绑定通过。Docker现已由现有用户安装恢复；显式缓存Go1.25.0而非镜像默认1.26.11的真实Linux原包也6/6通过，网络关闭、源码只读、容器exit0后删除。候选 `48c936a1` 独立审查 `697d4e80` 已PASS（报告SHA256 `662624cd`，Standards0/Spec0），父侧认证全部1200个before/after对象和600个ROOT前置哈希后提交，工作流completed/command=null。仅该夹具文件以精确patch准入ROOT，后认证确认其余599文件未变；ROOT原包新鲜回执 `766e9fe1` 为6/6真实PASS、exit0、漂移0、原Job/I-O/资源清理通过。最新完整Go模块记录仍是修复前 `064ee10e` 的3个顶层失败，未用单包结果改写该全量终态；ROOT生产二进制未重建。

原ROOT另外5个Node测试文件在Linux Node24.16.0下119项/118通过/1失败，唯一失败为SSE取消传播；6623个源码输入无漂移、容器已删除。Windows模式位、路径和sh相关6个失败在此Linux对照中通过，但不是Windows全回归豁免。记录 `root-linux-boundaries-1796013719628/report.json`。整Go后端及发布资格仍未通过。

对应5文件又从精确HEAD `977e55b4` 和其rex gitlink `6563c827` 重新归档，在相同Windows Node24.16.0/同lockfile声明依赖下119项/112通过/7失败，失败名称与上述当前Windows相关7项一致；临时副本已删除。记录 `head-windows-boundaries-1796014341028/report.json`。HEAD blob与实际checkout两种字节表示均记录认证，未用CRLF差异冒充代码变化。该对照未重装并枚举独立依赖字节，且不构成全回归通过或自动baseline豁免。完整Go发布仍受RI-J1、G2原域验收、五个未实现命令和四平台真实安装资格阻断。

SSE 取消传播已完成独立修复收口。初审发现 SSE-C1：按拒绝值与取消 reason 比较会吞掉相同 Error/undefined 的真实清理失败，并把 NaN 成功取消误报失败。初49场景候选及其审查、失败原样保留；新候选改为直接持有 source reader、等待真实取消 Promise，显式区分取消与 EOF。原46测试文件未改，原49场景前缀保留并追加4项；真实 RED `9eac9d01` 为53项/50通过/3个指定失败。Windows GREEN/REFACTOR、实际 Linux Node24.16均53/53。独立复审 SHA256 `420c7250` PASS，父侧认证后主 workflow `2a3386be` completed；仅3路径精确准入 ROOT，后认证4行匹配，ROOT新鲜回执 `00fdab71` 为53/53、0失败/跳过/取消/漂移，原Job/I-O资源清理通过。范围为直接观察器，未据此声明外层 proxy 所有变换的端到端取消保证。

RI-J1 后续完成有界观察修复。新鲜差分回执 `19f9d159` 证明同一二进制、参数与原断言在独立诊断中通过，加入即时保留历史句柄的外层验证器后两项原控制失败；独立诊断不替代 managed 验收。专用 Windows verifier 现显式选择在原Job冻结后的 Join 阶段获取可选后代 HANDLE；原始 Job 仍从执行前包含目标，直接目标同步保留，每个已持有句柄仍经过身份、成员关系、终止和关闭检查，普通客户端保持即时观察。原191个Go测试文件均未改。新增实际组合回归同时验证原两控制通过、普通即时观察负对照仍复现冲突；另有跨平台内部选项拒绝/执行检查。真实 RED `8c109308` 为76启动/71通过/5个失败测试事件（3个顶层）；最终 Windows GREEN/REFACTOR77/77，Linux Go1.25为42/42测试、0测试跳过，另有1个仅Windows测试的包在Linux显示无测试文件，独立分列。独立审查 SHA256 `94e22056` PASS，父侧认证600前像/602后像后，workflow `bb178d68` completed；8路径精确准入 ROOT，后认证602行全匹配。ROOT新鲜回执 `3f33ae41` 为77/77、0失败/跳过/漂移，原Job329条出生通知、诚实部分历史覆盖、所有已持有身份/终止核验、active0及原宿主close0完整。修复后的602文件完整Go模块正独立验收，尚不以77项覆盖改写旧3520项全量终态。原共享ROOT600宿主保留；ROOT产品二进制未重建。

四项缺工具跳过已在验证子进程独立PATH下实际运行通过：rg审计、Bash语法、Windows Bash hook和本地假安装资产检查；全局环境未改。两个平台夹具的私有候选已保留原断言强度，Windows/Linux完整两文件均19/19，正在独立审查，尚未ROOT准入。动画原两项在固定既有Chromium1244上下文实际通过，历史49帧漏报原因仍未重建，未据此豁免全回归。原16失败/16跳过全量记录仍原样保留。

Windows备份隐私不是数值模式位豁免：真实探针已验证Go在CREATE_NEW时设置仅当前用户可访问的protected DACL、写入前实际确认空文件权限、受限令牌读写拒绝及碰撞不改字节；此时Node.stat仍为0666。用户已明确批准仅四个原用例共用的两处隐私断言改为等强Windows DACL验证，并增加实际拒绝访问回归；POSIX原0600、其他断言/时限及原1779文件oracle不变。精确提案与实测见 `release-verification/privacy-proposal/decision.md`。产品修复在独立候选实施中，尚未ROOT准入。Console组合修复也在继续真实页面、Linux依赖和可提交信号回归验收；忽略目录内的信号探针通过不能替代自动执行入口。G1、G2、G4与整后端发布资格仍未签发。

602文件候选的完整 Windows Go 模块已取得新终态 `e90726b5`：3524启动/3524真实PASS、0失败/测试跳过/遗漏，97包含49个PASS和48个无测试文件包，原3520启动及新增4项均有对应终态；原1779oracle和8447输入绑定无漂移，实际Go退出0。但受管验收为 **unprovable**：Join阶段出现5次 `new process membership not proven; no signal authority`，`OwnedTreeGone=false`、`resourceClean=false`。原Job虽冻结/封存、4273总成员保持稳定、active0、持有2个句柄均完成身份/终止核验，4266个真实error87历史缺口也不能覆盖额外成员关系错误。三个私有宿主均有原始close/code0，共享宿主保留；测试通过数不等于整模块受管验收通过。完整报告及原始失败见 `release-verification/historical-observation-repair/full-module/revision-3/handoff.json`（SHA256 `768b7ef5`）。同子工作项继续诊断晚期历史通知PID的身份获取边界；不预先断言PID复用、不忽略操作错误、不降低原句柄断言，下一候选必须重新独立审查及完整受管验收。

两个 Windows 平台夹具后续已独立审查通过（报告 SHA256 `70c6e1f`），父侧认证13402项及4个 blobs 后精确准入。ROOT 新鲜回执 `1cf32dd7` 为原两文件19/19，原真实Git sh/cygpath sourcing、危险字符路径、alias及无额外文件断言保留；原始 Windows/Linux 两平台完整19/19证据分别保存。此追加记录取代“仍在审查”的当前状态，不改写既有全回归失败。

三项插件文件已完成独立 Windows 原文件资格（`5bdc416c`，22/22）并通过 guarded 精确注册到 regression，401→404；之后 ROOT 原完整三文件新运行 `d61525de` 仍22/22、零失败/跳过/取消，6626源码输入与25336依赖输入零漂移，原Job/HANDLE/I-O/资源清理通过。接线只增加3个名称，所有原 manifest 内容和 wiring baseline 保持。认证见 `release-verification/plugin-registration-root-verification/registration-admission.json`。没有据此声明Linux、完整回归或CI实际执行通过。

十一项未接线 native checker 的只读恢复已分为5项纯controls和6项真实context依赖。5项原完整文件基线34/34经父侧认证，guarded加入native-runtime，27→32文件；ROOT 新鲜原文件运行 `905586b6` 为34/34，零失败/跳过/取消、源码零漂移、Job/HANDLE/I-O/资源清理通过。原完整 wiring 检查 `72d70054` 仍3通过/3失败：W2、W3、W5精确报告其余6项Gateway factory/public/wire与Surfaces context入口，未增加任何baseline或例外。新证据为 `release-verification/native-controls-registration/registration-verification.json`。这些controls不代表生产Gateway原500、Browser原136或Surfaces原322资格。

另确认clean CI前提缺口：native job直接调用`build.mjs --check`，原Go测试却强制要求原1779文件source oracle、独立原JS策略/IO向量和10个显式夹具变量；目前的恢复脚本及路径仍位于忽略目录，且Go检查先于Node native-runtime suite。现有本地完整Go观察不能证明clean CI可复现。已在同工作项启动可携带夹具候选，要求原1779字节及向量不变、只使用经过认证的源归档、真实CI子进程环境和完整性检查；五项controls也需独立mandatory CI执行步骤。没有将缺夹具改成skip或从当前Go生成expected值。

Windows隐私候选已到独立审查边界：freeze-v3为18路径变化/12新增，私有native611；最终候选Windows Node60/60、Go11/11，Linux Node60/60、Go7/7，各自保留原始运行与失败历史。当前review `ad3a5aaf` 由独立`rex-code-review`审查；尚未ROOT准入，ROOT仍602源码，生产二进制未统一重建。Console及第二轮Job成员观察修复继续各自候选验证；Gateway恢复原GREEN `419d3d3d` 继续补齐生产实现、SDK/guest组装和真实原500上下文。G1/G2/G4/G5与整后端发布资格仍未签发。

隐私初审 `ad3a5aaf` 后续已判 **changes-requested**，Standards通过但有两个hard P2规格问题：Windows相对backupDir被新边界拒绝（SPEC-1），合法COM0/LPT0祖先被误当成设备名（SPEC-2）。独立实际public registry写入与原Node writer对照已复现；两个probe的原Job分别20/20及6/6持有/核验/终止，资源清理通过。父侧重新认证6637候选/6625前像、193原Go测试、patch/bundle、封存清单及原始probe，报告SHA256 `8e7aa87b`；规范化两条finding后已提交canonical证据，原workflow `3b160d68` 为completed/command=null，但这仅表示审查证据已提交，**不表示产品通过**。候选未ROOT准入；同工作项已继续精确review-repair周期，保持原安全断言及全部历史终态，修复后必须再次独立审查。

### G2 — 原域验收

依赖：G0；可与 G1 部分并行，但 ROOT 集成必须等 source admission。

退出条件：
- Memo：reference114 原测试、标量/引用、完整 storage/protocol/ContextDB 原验收全部通过；ICU fixture 补齐。
- Surfaces：恢复/重建原322场景，关闭87 failure events、guard preimages、Auth/TTL 和正常 public composition。
- Gateway：原500/平台 managed 验收；保留历史 Windows217/Linux102 只作历史，不替代新 managed 结果。
- Browser：原136场景全部可观察；开发态真实诊断契约、Linux fresh paired、正常 public composition、Auth/TTL、Surfaces 消费者均通过。
- Learning：原192场景/641 declarations 全范围通过，Memo/ContextDB/Execution typed ports 和默认 composition 有真实证据。
- Team/Harness：原88场景全部通过；默认 Profiles/duplex/watchdog/context/preflight/entropy、正常 MCP main、独立 fixture-host/setup/witness 全部落地；原75ms stdout 和 Windows retention 失败关闭。
- Execution：process lifetime、Windows retention、默认 factory/unsafe detail/shared jsonvalue 和正常 composition 通过。

当前：Team original88=0；Learning complete=false；Gateway managed=0；Browser full136=false；Surfaces/Execution incomplete。Memo最新隔离819文件候选完成406条公共literal检查，但316项完整观察相等、90项未闭合；Windows ICU和原37repair已补证，原173/49/private31完整新验收及Linux仍开放。工具对两个准备好的Memo检查返回Permission.DeclinedError且未提供原因，未绕过；具体副作用缺口继续在隔离源码实现，不能以406literal通过替代整域验收。

Memo后续827文件隔离候选已用4文件产品实现补齐13个缺失archive-index副作用场景，14个真实索引叶测试、122个recall叶测试、33个邻近叶测试及build/vet退出0。原90差异仍保留：44个动态值case、41个平台/入口契约case仅完成证据分类而未豁免；5个case仍有6个真实字段缺口，原422/2201和173/49/private31/Linux/跨域组装仍未关闭，候选未ROOT准入。

### G3 — 原生发布链

依赖：G0。

退出条件：
- 明确最终 requiredTargets；不能从单 Windows proof 推断通用平台。
- 每个目标实际 producer 验证 effective/compiled GOOS/GOARCH、Go1.25、ICU、Unicode、tz、capabilities、binary hash。
- `release.yml` 增加 pinned native build matrix、per-target artifact upload/download、target aggregation、显式 `prepare-native-release --target` declaration、最后 universal packaging。
- Bash/PowerShell 两个 packager 共用原子 writer；CRC/mode/export attributes/ready-output preservation 保持通过。
- 版本、CHANGELOG、release notes、asset names、hash manifest 和 source provenance 一致。

当前：用户已批准四目标 `darwin-arm64`、`darwin-x64`、`linux-x64`、`win32-x64`。初审 `c88b9597` 对候选 `50a228d2` 判 2 Standards/7 Spec changes-requested，已按 finding 修复：测试拆分、valid macOS runners、tar mode transport、完整 closure、target-derived binary、descendant containment、显式 declaration、GOOS/GOARCH 双校验。第二轮复审确认前8项关闭，但候选 `9258fb15` 缺完整 Go/native/release 依赖树。完整闭包候选 `af731e8d` 的 Spec 全绿，但 Standards 发现 rex-harness gitlink 被展成 tree。候选 `b5845eab` 保留 `160000` gitlink `6563c827`，exact worktree recursive submodule init 后 focused52/52、`build.mjs --check`通过；独立复审 `63a55996` PASS，7行G3 source admission已签发。G3实现门完成；四项实际 producer/runtime/install 证据仍未完成，属G4。

### G4 — 平台与安装资格

依赖：G1、G2、G3。

退出条件：
- 每个支持平台实际构建并执行归档，不以 fixture executable bytes 代替。
- 无 Node/Go SDK 的 runtime PATH 下执行 CLI/MCP/API 冒烟、Memo/Memory 数据、配置、升级、回滚与恢复。
- 干净机器安装 `aios.tar.gz`/`aios.zip`/installer，校验 universal asset names、执行权限、hash、离线运行和失败恢复。
- Linux、Windows、Darwin/ARM64 各自有原 owner join、readers closed、resource cleanup 证据。

当前：Windows单目标4次解包运行通过。Linux隔离容器已用Go1.25.0和固定Node24.16.0构建；582个源码绑定一致，二进制SHA256 `1d22d081daafe7bdca2aaad51d8a035af8bff0dc97a8b1369267f9d1c3e1d1d8`。移除Node/Go SDK的运行PATH下，原生Memory四请求写入/召回及exit0通过。这是有边界的Linux证据，不能代替完整平台资格；Linux完整安装与Darwin两架构实际runtime/clean installer仍未完成。

实查Darwin还有实现缺口：`internal/process/supervisor/unsupported.go`以`!linux && !windows`选择Supported=false，`process_posix.go`对proof-required StartOwned明确拒绝。两个必选Darwin目标必须补齐真实受管进程所有权实现和运行证明；交叉编译或已有Memory smoke不能替代它。只读可行性调查进行中，不预先选定未经Mac验证的内核方案或降低四目标要求。

Darwin只读调查后续已完成并由父侧认证：报告SHA256 `cfe07c55`，封存清单 `5bad58ce`、43个证据文件、当前2个实现源及5个历史记录绑定均匹配。Apple/XNU明确将NOTE_TRACK/NOTE_CHILD标记为10.5后不再支持，proc filter返回ENOTSUP；NOTE_FORK不提供FreeBSD式递归注册。普通进程组清理无法覆盖setsid逃逸；coalition管理权限、现代per-user launchd清理保证及身份绑定signal仅有子能力，尚未证明完整原树所有权。当前实际环境为Windows/x64及Linux/amd64 Docker，没有已验证的Mac执行通道；历史Darwin命名记录实为交叉编译，不升级为runtime证明。结论为 **blocked-feasibility-unresolved**，不宣称Darwin普遍不可能；下一步需要真实Mac上的有界P0/P1等验证。在获准使用的Mac通道中，临时自有文件、有限子进程和可完整回收的同用户Job属于既有验证范围；提案的额外确认措辞不自行增加全局审批门。权限/凭据、持久配置、外部CI或费用仍不在当前授权内。详见 `release-verification/darwin-ownership-feasibility/report.json`、`next-validation.json`、`parent-authentication.json` 和 `parent-execution-boundary.json`。四目标、原所有权/清理要求与两架构独立安装门保持，未执行外部CI或签发G4。

### G5 — 发布批准

依赖：G1、G2、G3、G4 全绿。

退出条件：
- `verification-before-completion` 对整工作项返回通过，引用 terminal evidence。
- 独立 release review 无 open finding；security scan 和 standards disposition 明确。
- 用户明确批准 push/tag/release；本计划不授权自动发布。
- 发布后验证 assets、hash、install 冒烟和 release notes。

当前：2026-11-30 已取得 Windows 优先发布授权，见 Current Release Authorization；适用实现、验收、安装与独立审查条件尚未满足，暂不执行 tag、push 或发布。

## Execution Sequence

1. 完成当前 review；若 changes-requested，按精确 findings 进入最小修复 cycle。
2. G0 source admission + ledger 收口。
3. 启动 canonical `rex-planning`，把本输入拆成有依赖的执行 steps；不要另起平行计划。
4. 恢复 G1 验证能力，再跑 frozen full regression。
5. 按原 owner GREEN 并行关闭 G2；父线程只做 ROOT 集成、admission、canonical advancement。
6. 实现 G3 release CI；确定平台清单。
7. 执行 G4 真机/容器安装资格。
8. G5 人工批准后发布。

## Evidence Rules

- 每条 gate 只接受精确命令、exit code、raw hash、source binding、owner join/cleanup。
- 历史失败、跳过、缺源字节、超时和后续通过分列，不覆盖。
- 产品改动、测试断言和发布门保持已接受强度；不得 normalize/删除断言来换绿。Windows历史HANDLE覆盖条件仅按用户明确接受的 `windows-proof-accepted.json` 修改，其余原始约束保持。
- 任何 source delta 必须 before→after 精确 admission；拒绝 blanket rebase。
- 子代理额度错误、技能缺失、Docker/CI 环境故障是 blocker，不是产品通过。

## Windows 收口复核与下一修复验收（2026-11-30）

本节继续使用 `aios-go-native-runtime`，不新建迁移计划。输入前提是上述 Windows 优先决定、原域范围和已批准的断言调整仍有效；历史结果、隔离候选、ROOT 源码和已生成产物必须分别核对。输出为当前缺口、执行依赖和下一切片的可观察验收；本节不签发 G1/G2/G4/G5。

### 新鲜公共入口观察

本轮通过受管 Shell 直接执行 ROOT 的 `dist/native/win32-x64/aios-native.exe`，未重建、替换产物或修改用户配置。二进制 SHA256 为 `8fe3d49f98f7e93b0205e92215cda5c3525b272e263dbf5b27b776bcf38dd292`，与相邻 `capabilities.json` 声明一致。这只证明两者一致，不证明产物由当前全部源码生成。

| 命令后缀 | 实际结果 | 含义 |
| --- | --- | --- |
| `capabilities` | exit 0；services 为 auth/debug-hub/memory/proxy/shell | 已有原生服务可声明能力；不能据此推断全部 CLI/API 已接入 |
| `cli setup --help` | exit 1；`Native CLI command not implemented: setup` | 安装入口仍缺失 |
| `cli update --help` | exit 1；`Native CLI command not implemented: update` | 原生升级入口仍缺失 |
| `cli doctor --help` | exit 1；`Native CLI command not implemented: doctor` | 原生诊断入口仍缺失 |
| `cli team --help` | exit 1；`Native CLI command not implemented: team` | Team 公共入口仍缺失 |
| `cli harness --help` | exit 1；`Native CLI command not implemented: harness` | Harness 公共入口仍缺失 |

当前源码 `packages/aios-native/cmd/aios-native/cli/dispatch.go` 只分发 workflow/plan/memo/standards 等已有入口，其 default 明确返回上述错误。缺口同时存在于入口源码和本次执行的产物；帮助探针不代替安装、升级、调度或恢复行为验收。

### 执行依赖

1. 先关闭验证准备的两条阻断线：Windows 原 Job 成员归属证明，以及可携带 CI 夹具审查的 SPEC-01。前者的完整 Go 运行虽然 3524/3524、exit 0，仍有 5 次成员归属错误和 `resourceClean=false`；后者尚未 ROOT 准入。修复分别归原 owner，不混改进程、业务域或测试预期。
2. 沿既有 G2 完成实现和默认组装：Surfaces 的 setup/update/doctor 与配置生命周期、Memo/ContextDB 剩余语义、Gateway，再收口 Browser、Execution、Learning、Team/Harness 的依赖。各域必须通过原矩阵，并从正常 CLI/MCP/API 入口运行；辅助 controls 或孤立包通过不替代原域验收。
3. 对已审查源码组成同一冻结版本，在隔离副本重新生成二进制、能力清单和依赖，执行完整 Go/native/ROOT 回归。记录完整终态、失败与跳过处置、源码/产物哈希、原 Job/I-O/资源清理；当前 manifest 的 404 regression 文件和 32 native 文件仅是接线清单，仍需真实执行证明。
4. 从该版本生成 Windows 实际安装包，在无 Node/Go SDK 的运行 PATH 下验证首次安装、已有数据升级、失败回滚、配置恢复、CLI/MCP/API 和 Desktop。Windows 全部条件满足并独立审查后才触发已授权的本地提交；Mac 两架构运行验收继续留待真实 Mac，不阻挡 Windows 里程碑，也不因此算作四平台发布通过。

### 最小下一切片：失败校验不得发布可用能力

范围契约：修复隔离 `native-fixture-portability` 候选的 SPEC-01，保留普通 build、当前源码预构建顺序、原1779文件 oracle、原 Go 断言和时限。允许测试缝是候选自己的 fixture producer、build 发布边界、真实产物选择器和新建的临时安装树。范围外是 ROOT 直接切换、用户配置、进程所有权算法、业务域实现和外部发布。

现有独立证据位于 `.aios/planning/go-native/release-verification/native-fixture-portability-review/review.md`、`failure-probe-readback.json`、`parent-canonical-result.json`。审查已提交 changes-requested；workflow completed 只代表审查流程结束。原失败场景在真实 build 成功后令 fixture inventory 校验失败，两个位置的能力清单仍被原选择器接受。不得把该候选行为写成当前 ROOT 已集成行为。

| 验收行为 | 公共观察与必要断言 |
| --- | --- |
| producer 失败撤回候选资格 | 在全新临时工作区执行真实 `node packages/aios-native/build.mjs --check`，以损坏 inventory 触发真实失败；非零退出后，原 `resolveNativeRuntime` 对 target 和 flat 两个位置均不得选择失败候选 |
| 后续检查失败也不能泄漏资格 | 分别覆盖真实格式/vet/Go 检查失败所能到达的发布边界；每条失败路径均检查同一选择器结果，不只断言退出码或 JSON 文件形状 |
| 已有有效版本可恢复 | 预先放入独立验证过的旧二进制、manifest 和依赖闭包；新候选失败后，要么完整恢复原闭包且哈希一致，要么明确使失败候选不可选；不得用旧 manifest 配新 binary 冒充恢复 |
| 成功与普通构建兼容 | 普通 build 仍不依赖测试夹具；成功 `--check` 后 manifest、实际 binary 和 ICU 闭包相互匹配，原 CLI/native 测试从真实新产物运行 |
| 失败诊断及资源完整 | 原始错误、输出与退出码保留；临时文件和子进程按原所有权协议结束；不覆盖历史回执或把未证明清理标记为通过 |

完成判据：对上述同一真实公共入口取得新的规范 receipt、通过聚焦验证和独立复审，再由父侧按精确 before/after 准入。现有独立失败是定位依据，不冒充本轮新 RED；进入 testability 时必须另取真实 receipt。禁止删除或跳过原用例、放宽期望、用 mock 成功响应或静态字符串检查代替产物可用性。该切片通过后仍需执行步骤2—4，不能直接宣布整个 Go 版本可发布。

## 2026-12-01 父侧回读：Surfaces MCP peer 最小合并

- Learning 精确接收方合并：两个生产文件 `internal/transport/mcp/service.go`、`server.go` 的 after 哈希与私有模块实际字节逐字节匹配；原 RED exit1、GREEN 7/7、MCP 31/31、format exit0，均保留。状态为私有最小 ListTools 消费者已资格，父侧回读完成；不推导完整 Learning192 或 ROOT 准入。
- Gateway 精确接收方合并：19 个生产文件 after 哈希全部匹配私有模块。首次原 hooks 阶段 exit1，真实原因为接收方 `internal/process` 仍是 v13 之前版本，缺 `Termination.NoLaunch`/`StartupSettlement`，冻结测试 `gateway_test.go:236` 无法编译；原失败回执保持原字节。
- Gateway 前置修复：父侧仅以当前 ROOT `internal/process` 的 3 个生产文件（`process.go`、`process_posix.go`、`process_windows.go`）作为版本前置应用到私有模块，未改任何测试断言、未写 ROOT、未改其他生产文件。此后同一冻结命令集全部通过：hooks 10/10、memory 25/25、mcp 31/31、listing 8/8，compiler/format/build/public exit0，运行期源码漂移0，public 能力清单含 `gateway-sdk`/`gateway-guest`。
- 该批次 `state.json` 的 inventory 早于这 3 个前置文件，故本回执只认证“前置后同一冻结命令可复现通过”，不把旧 inventory 绑定冒充新准入；后续 admission 必须绑定前置后的精确哈希。原 Gateway 500 仍未运行（`full500Run=false`）。
- 回执：`.aios/planning/go-native/release-verification/surfaces-completion-v2/windows-delivery-20261130/successor-1796041475900/mcp-peer-owner-merge-v1/parent-readback-20261201/decision.json`；阶段证据同目录 `gateway/prereq-current-process-20261201094522/`。ROOT Go 源码与二进制未改动。

## 2026-12-01 父侧回读：Execution Memo runtime 桥接 cohort v7

- 收齐前一会话遗留的两个 pending 运行：`bridge-cancellation-protocol-v7` 1/1、`default-binary-protocol-v7` 1/1（实际默认原生产物完整 CLI 一次性调用 + closed SDK）。两者 exit0、clean、原 Windows Job 资源闭合、held handle 核验并终止、active0、漂移0。
- 同 cohort 既有 v7 证据一并父侧认证：`interactive-vet-v7`、`interactive-source-check-v7`、`default-public-protocol-v7`、`public-registration-v7` 全 exit0；`memo-interactive-final-v7` 942/942（925 leaves）；`memo-interactive-consumers-v6` 911/911（896 leaves，属更早源码 epoch）。
- 每条 v7 prestart 绑定约 4739 个源文件，逐一哈希复核零不匹配；二进制 `805a1192…` 与 state 声明一致。v6 的 prestart 绑定在 finalizer/invocation/reconcile 与二进制更新前，明确标为历史 epoch，不冒充当前绑定。
- 结论：Memo 7 个 ContextDB runtime 文件 + workspace close 前置已在 Execution 私有消费者组合通过；**完整前端产物在本 cohort 已可构建**，11-30 handoff 的“complete artifact fails to build”在此私有 cohort 关闭。原 Execution 22 IDs/66 scenarios 仍为 accepted0，默认 factory/public 组合与真实 Team/Harness 路由尚未运行；ROOT 未写。
- 回执：`execution-completion-v2/peer-composition-20261130/memo-runtime-bridge-20261201/parent-readback-20261201/decision.json`。

## 2026-12-01 父侧准入：Team SDK 场景源码（私有组合）

- 独立复核前置 1014 epoch（`context-routing-successor/source-composition/manifest.json`）：16 个 ABSENT-add 路径在前置中确实不存在；3 个更新的 before 哈希逐一匹配；after 1030 与前置的差集恰为这16个新增，交集差异恰为这3个更新，无其他新增/删除/改动。19 个 afterimage 全部哈希匹配；原 Go 测试文件改动0、foreign 改动0。
- 签发有界私有组合许可：仅允许这16个精确新增与3个精确 before→after 更新进入新的私有后继；拒绝 ROOT 写入、foreign 覆盖、测试/断言/时限/oracle 修改、canonical 推进与发布。1030 文件整包仍不得覆盖。
- Team original88 仍为 accepted0、full88 未执行；剩余阻塞是跨 owner 端口（Execution 127、process 身份/IO 观察、Pi census、reconcile、selector、route），不是本次许可范围。回执：`.../sdk-scenario-assembly-20261201/parent-authority-20261201/decision.json`。

## 2026-12-01 Gateway 私有模块当前测试

- 父侧直接在私有 cohort `gateway-completion-v2-lu2ygv/workspace/packages/aios-native` 运行 Go1.25 测试（GOPROXY=off、GOFLAGS=-mod=readonly）：`internal/transport/gateway/tests/completion` 21.1s ok、metadata 1.0s ok、runtime 3.2s ok、stream 0.06s ok；`cmd/aios-native/cli/model-router` 与 `controlhttp` 均 ok。
- 事实：该私有模块确有 `internal/transport/gateway` 与 `model-router` CLI。ROOT 两者皆无；因此 ROOT `coverage.json` 的“185 API_SOURCE_BINDING_BLOCKED / 无 model-router operation”描述的是 ROOT，不是该私有候选。
- 不据此声明原500可跑：coverage 仍 `full500Runnable=false`，185 个 body/API 行未闭合；原500 acceptance 仍 0。ROOT 未写。

## 2026-12-01 父侧回读：Gateway public35 接收方合并（私有 successor）

- 授权依据：`public35-source-gate/handoff.json` 的 `BLOCKED_EXACT_RECEIVER_PREIMAGE_OWNER_MERGE_REQUIRED` 明确要求 owner 提供 receiver-specific merged afterimages 与 absent-nonnull 闭包。父侧在私有 successor 完成合并，未写 ROOT/peer。
- 合并对象：`latest-full-YAML11-Guest7-Gateway-receiver` 模块的 35 个公共文件（5 个 retain 精确匹配、30 个按 owner afterimage 写入）。`service.go`（`cff3d05c…`）、`server.go`（`8aa47063…`）、`memory.go`（`71af00f6…`）等 29 个 after 哈希逐字节等于 owner afterimage；唯一例外是 `cmd/aios-native/commands.go`，owner afterimage 会删除实际存在的 `gateway-sdk`/`gateway-guest` 公共命令，故父侧取“实际命令面 + `mcp.ComposeMemory(service)`”合并体（`3bc167bd…`），保留公共入口并加入 MemoryProfile 装配。
- 依赖闭包采用 import 驱动最小集：仅补 `cmd/aios-surfaces/application/{doctor,integrations,configuration}` 共 20 个文件，全部哈希绑定 `surfaces-init-default-parent-auth-20261201/source-facts.json` 的 `finalRows`；未采用整包 972 overlay（早期试验会引入重复声明与非最小包，已废弃）。
- 验证：Go1.25 全模块 `go build ./...` exit0；`internal/transport/mcp` 测试 ok；`memory` 命令真实 MCP 握手返回 `initialize` + 动态 `tools/list`（memory_recall/memory_write/memory_checkpoint…），`--help` 仍列出 `gateway-sdk`/`gateway-guest`。全量 `go test ./...` 与未合并接收方基线逐包一致：31 ok / 26 fail，732 个失败测试名完全同集（唯一差异是一个子测试名里的随机临时目录），回归 0。
- 边界：`coverage.json` 未改，`full500Runnable` 仍 false，原500 acceptance 仍 0；Node 侧 factory context（`AIOS_GATEWAY_FACTORY_CONTEXT` 需要 adapterRoot + scripts/lib/tooling/model-router/gateway 绑定）尚未产出，public 用例未执行。ROOT 未写，无 canonical 推进、无发布。
- 回执：`gateway-completion-v2/windows-delivery-20261201/public35-owner-merge-20261201/decision.json` 与 `merge-manifest.json`；私有模块 `C:/Users/Administrator/AppData/Local/Temp/opencode/public35-merge-20261201/module`，二进制 `6899c2f9…`。

## 2026-12-01 Team 私有 frontier：TEAM-DAG-02 dispatch-jobs 三例

- 在 1034 私有模块的新 successor 上补 `dispatch-jobs` 有限夹具（`fixtures/dispatch.go`）：只提供 job/依赖/并发/seeded/blocked 输入与叶 PhasePort，排序、依赖阻塞、未解析依赖拒绝全部由 canonical `dag.Scheduler.Run` 决定；观察端新增 `observer/facts/dispatch.go`，由独立 observer 从实际结果重算 `order`/`cAfterDependencies`/`childStatus`/`reason`。
- 原始三例（request/assertion 字节与 10000ms 时限未改）全部通过：`TEAM-DAG-02.normal`（order `["a","b","c"]`、c 在依赖后）、`.boundary`（child `blocked`）、`.failure`（`Unresolved job dependency cycle`）。三例均拒绝变异负控，独立 observer 全部 close0，原 Windows Job 接管与资源闭合随 runner 记录。
- 首次 normal 观测暴露真实竞态：叶端口并发进入导致 start order `["b","a","c"]`，按原断言判失败并保留该失败尝试（`original-bridge-jGw2Ks`）；修法是在夹具层用固定声明序列做启动栅栏，不改断言、不改 scheduler、不放宽期望。
- 变更面 4 文件（2 新增 2 更新，`run.go`/`observer/handler.go` 更新，before→after 哈希均记录）；build exit0、sdkops vet exit0、gofmt clean；前置 1034 模块字节未动。
- 跨 epoch 计数：42 observed/39 pass/3 incomplete + 本批 3/3 = 45 observed/42 pass/3 incomplete，仍非单次 current-source 运行。原 88 正式 accepted 仍 0，full88 未执行；ROOT 未写。
- 证据：`team-default-reconstruction/windows-delivery-20261130/team-dag02-20261201/dag02-evidence.json` 与三个 `original-bridge-*-observations.json`。

## 2026-12-01 发布门定义与 Windows 专用渠道（已授权）

- 用户决定：会话锁保留，失败原因是同会话并发写入过多；发布门采用“密闭子集 + 显式未执行清单”，并同意 Windows-only 发布路径。
- 锁修复：`TestMixedRealTSAndGoSessionAppendSequences` 保留锁与 16 事件/序列断言，仅把 Go 写入者串行化为一次一个；TS oracle 仍跨进程交错。全量并行套件中该包通过。
- 密闭门：`build.mjs --check` 先构建再测试，并设置 `MEMO_STORAGE_BINARY`、`AIOS_RECOVERY_NATIVE_DIRECTORY`、`AIOS_ICU_LIBRARY_DIR`；ICU 同时准备在 `dist/native/icu/<target>`（测试布局）与目标目录内（发布闭包）。`harness-only-packages.txt` 显式列出依赖外部完成夹具/独立解释器/宿主 ACL 语义的包，门以 `native-go-test-selection` 事件报告未执行清单；清单条目失效（`go list` 不再解析）时门失败。夹具主机挂载后以 `AIOS_NATIVE_FULL_TIER=1` 执行全量tier。
- 其他密闭修复：`storage-repair` 的 Windows 拒绝用例改用 `%SystemRoot%\System32\whoami.exe`（Git for Windows 的 `whoami` 不支持 `/user`）；`memo` SDK 源码树补回 `sdk/memo`，供 `internal/memory/protocol/values` 的 JS 编解码 oracle 使用。
- Windows 专用渠道：新增 `.github/workflows/release-windows.yml`，只响应 `vX.Y.Z-win`（及手工 dispatch），仅构建/声明/打包 `win32-x64`，发布 `prerelease` 且 `--latest=false`，创建后回读资产名、大小、`isPrerelease`/`isLatest`，失败即红。`release.yml` 的 `v*` 触发增加 `-win` 排除守卫；四目标资格仍只属于常规 `vX.Y.Z` 渠道。
- 状态边界：该门无外部夹具时不会宣称那些包通过；原88正式 acceptance 仍为 0；未 push/tag/发布。
