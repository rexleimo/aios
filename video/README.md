# AIOS 宣传片 · Remotion 子应用（竖版 9:16）

45 秒 / 1080x1920 / 30fps（1355 帧）的 AIOS 短视频广告，投抖音 / 小红书 / 视频号。8 个分镜全部由
React + SVG 代码绘制：零外部素材、零网络依赖、可离线复现、可在 CI 重渲染。本片是一个**独立子应用**，
不参与 AIOS 运行时，不被 `mcp-server` 或根 `scripts/` import。

```bash
cd video
npm install
npm run typecheck
npm test
npm run studio                                    # 浏览器实时预览
npm run render -- --output out/aios-promo.mp4     # 真实渲染，进度实时打印
npm run render -- --still --frame "14,75,164,250,319,420,489,570,639,700,760,814,900,999,1090,1164,1290,1345"   # 只出问题稿
npm run srt                                       # 导出 out/aios-promo.srt 配音稿，喂给剪映
```

## 为什么是竖版、配音怎么来

平台默认静音自动播放，所以**硬字幕必须自己把话说完**；配音是叠加层，不是前提。台词写在
`src/timeline.json` 里，由 `PromoVideo.tsx` 注入场景，`Captions` 组件按帧区间显示，同一时刻只出一条。

`npm run srt` 把同一份文案导成帧精确的 `out/aios-promo.srt`：剪映「导入字幕」读入后全选文本轨、
点「文本朗读」，就生成与画面同步的配音轨。渲染端仍然零音频、零网络——音频由剪映在本机生成，
离线复现这条约束不破。

代价是片长：18 句口播按 4.5 字/秒要 42.6 秒，所以每一拍都得等到旁白读完才能切。`tests/timeline.test.mjs`
里的「每拍窗口放得下该拍的旁白」就是这条约束的门禁，估算器在 `scripts/narration.mjs`，改文案或压帧数
都会先在这里红。

排版跟着这些决定走：

- 内容只放在 `layout.contentTop(250) .. contentBottom(1330)`，避开顶部搜索栏与底部文案遮挡带。
- 字幕盒宽 920、字号 52，`tests/timeline.test.mjs` 按全角 1 em / 半角 0.55 em 估算宽度，超过一行
  就红，防止中文折行留下孤字。
- 单场 4~7 秒（同一个测试断言）：下限是读完字幕，上限是滑走阈值，中间由旁白密度决定。
- 每场都有推镜（`Stage` 里 `scale 1 → 1.042`）和硬切白闪，静止画面在短视频里等于没做完。

## 配音草稿：直接生成剪映工程

`npm run srt` 是交给人工的。`scripts/jianying_draft.py` 把同一条链路自动化：读同一份 `timeline.json` 的
cue 起点，把渲染好的 mp4 铺进视频轨，逐句合成进 `VoiceOver` 轨，产出一个剪映草稿。

```bash
# 额外依赖：Python 3.12 + jianying-editor（第三方 skill，装在本仓库之外，用 JY_SKILL_ROOT 指过去）
cd video
JY_SKILL_ROOT=~/.qoder-cn/skills/jianying-editor \
  python scripts/jianying_draft.py [--draft NAME] [--speaker VOICE] [--dry-run]
```

三个有意的选择：

- **不建字幕轨**：硬字幕已经烧在 mp4 里，再加一层等于同屏两份字。
- **绕过 `add_media_safe()`**：它对 `.mp4` 的规范化滤镜写死 `scale/pad=1920:1080`，并且任何不能被 16 整除的
  宽度（1080）也会触发，会把竖版压成信箱。这里走 `_stage_local_asset` + `_add_video_safe`，是同一条路径
  去掉那次重编码，草稿 `materials/` 里的 mp4 与渲染产物字节相同。
- **ffprobe 用仓库自带的**：脚本把 `node_modules/@remotion/compositor-win32-x64-msvc` 前置到 PATH，本机没有全局 ffmpeg。

已验证的是**结构**：草稿 `version 360000` 与 11.6 自己写的草稿一致，1 视频轨 + 1 配音轨 + 0 文本轨，18 段
音频相对 `timeline.json` 偏移 0.0000s，每段实测时长都落在自己的字幕窗口内（余量 +0.07s ~ +0.99s，旁白总
跨度 44.73s / 片长 45.17s），且音频全部落在草稿目录内。未验证的是**观感**：剪映 11.6 打开会不会报「检测到
媒体丢失」、听着对不对。11.6 没有可用的自动导出（`auto_exporter.py` 只覆盖 ≤5.9），导出仍是人工一步；
剪映不会实时刷新草稿列表，生成后要重启剪映（或进出一次旧草稿）才看得到。

配音走剪映自家云端 TTS（`add_tts_intelligent` 先试 SAMI 后端，edge-tts 兜底），所以这一步需要网络；
渲染侧依然零音频、零网络，离线复现那条约束没破。

## 分镜表（storyboard）

时间轴唯一来源是 `src/timeline.json`，`src/timeline.ts` 与 `scripts/render.mjs` 都读它；
`tests/timeline.test.mjs` 断言总帧数、连续性、节奏、字幕覆盖与「每个 scene id 都有对应场景文件」。

全片跟一个真实任务走：`/implement 重构浏览器层，测试全绿`。

| 帧区间 | 秒 | 场景 id | 画面 | 字幕 |
| --- | --- | --- | --- | --- |
| 0–150 | 0–5 | `hook` | 116px 大字两行「一句话，/ 整晚交给它」+ 终端打出 `/implement 重构浏览器层，测试全绿` | 让 AI 跑一个 40 分钟的活。/ 一句话就派出去了。 |
| 150–305 | 5–10.2 | `crash` | 进度条冻在 78% 转红、画面抖一下、会话日志吐 `kernel killed the process` / `exit code 137`，下方两枚代价 chip | 第 18 分钟，进程被杀掉。/ 上下文全丢，只能从头再跑。 |
| 305–475 | 10.2–15.8 | `resume` | 竖向断点轨道：两个 `ckpt-N` 检查点 + 红色「断」+ 从最后检查点重新推进的青→绿段；右侧两张节点卡 `.aios/`、`--session` | AIOS 把每一步都落了检查点。/ 早上八点对它说：接着跑。 |
| 475–625 | 15.8–20.8 | `route` | 五枚命令 chip（`/plan /implement /review /debug /team`）+ `direct / guarded / planned` 三张处方卡 | 它不猜你想要什么。/ 命令面声明意图，流程分三档。 |
| 625–800 | 20.8–26.7 | `work` | 真实 IDE：三个文件标签 + 逐行揭开的 diff（`−` 红 / `+` 绿），下方 `$ npm test` 与滚到 128 的计数器 | 接下来它一直在干活。/ diff 一行行长出来。/ 测试也跟着跑完。 |
| 800–985 | 26.7–32.8 | `team` | 一张工作项卡扇出 4 个文件所有权节点，汇入 `merge gate`（`checking… → 4/4 merged`），两枚状态 chip | 活太大？拆成独立工作项并行跑。/ 收口有一道闸门：不合格打回。 |
| 985–1150 | 32.8–38.3 | `proof` | `Fact → Capability → Evidence` 三节点连线，下面四条主张逐条打勾 | 它说「做完了」不算数。/ 每条主张都要留下可复核的证据。 |
| 1150–1355 | 38.3–45.2 | `cta` | `A` 字标 spring 弹入 + `AIOS 6.3.0` + 10 枚客户端 chip 网格 + `$ aios init` 终端 + 三枚收束 chip | 断掉能续，干完有证据。/ 十个客户端，一套记忆。/ 一条命令，今晚就交给它。 |

## 画面主张与代码证据

屏上不再印 `file:line` 角标（那是评审产物，观众不看），证据留在本表。以下路径在 2026-10-13 逐条
打开确认；AIOS 源码重构后若行号漂移，改场景而不是改说法。

| 场景 | 屏上主张 | 证据 |
| --- | --- | --- |
| `hook` | `/implement` 是真实命令前缀，路由结果落 `planned` | `scripts/lib/cli/commander/specs/execution.mjs`（`/plan /implement /review /debug /team` 命令面）· `scripts/lib/planning/contract/workflow-policy.mjs:14`（`WORKFLOW_DISPOSITIONS = noop/direct/guarded/planned`） |
| `crash` | 会话交接文件按 session 落盘，进程一死上下文就没了 | `scripts/lib/contextdb/context-registry.mjs:19`（`{contextDb}/sessions/{sessionId}/handoff.json` 路径模板） |
| `resume` | 迭代检查点落盘；续跑是显式动作，不自动放行 | `scripts/lib/harness/solo/solo-runtime/checkpoint.mjs:43`（`writeSoloIterationCheckpoint`，缺 session meta 时返回 `persisted:false` 而不是伪造）· `.../solo-runtime/should-run.mjs:38`（`resolveShouldRun`）· `:50`（`operatorGateAcknowledged` 未确认时 human-gate / budget-exhausted 一律不放行） |
| `route` | 只读与否由代码硬返回，绝不从措辞猜 | `scripts/lib/planning/contract/workflow-policy.mjs:277`（`isReadOnlyMessage()` 直接 `return false`） |
| `work` | 屏上 IDE 标签是真实存在的浏览器层文件；diff 画的是 CDP attach / 本地启动那条真实分支（函数名为示意） | `mcp-server/src/browser/launcher.ts:300`（`resolveExecutablePath(profile)`）· `:322`（`chromium.connectOverCDP(cdpEndpoint)`）· `:254`（`chromium.launchPersistentContext`）· `mcp-server/src/browser/health.ts:31`（`resolveCdpEndpoint`）· `mcp-server/src/browser/actions/navigate.ts`；`npm run typecheck` = `tsc --noEmit`（`mcp-server/package.json`） |
| `team` | 合并前有一道独立性闸门；默认模拟，真实执行要环境变量 | `scripts/lib/harness/team/subagent-runtime/merge-gate.mjs:43`（`executeMergeGateJob`）· `scripts/lib/harness/orchestration/orchestrator-runtimes/simulation.mjs:69`（`status: 'simulated'`）· `.../orchestrator-runtimes/constants.mjs:5`（`LIVE_EXECUTION_ENV = 'AIOS_EXECUTE_LIVE'`） |
| `proof` | 13 个能力 ID，与 Provider 无关；证据接受后 token 轮换；证据只追加 | `rex-harness/src/domain/capability-ids.mjs:3`（`CAPABILITY` 冻结表，`Object.keys(CAPABILITY).length === 13`）· `rex-harness/src/domain/turn-contract.mjs:69`（「token 在每次接受证据后轮换，因此旧 token 派生的 effectRef 永远无法重复结算」）· `rex-harness/src/standalone/store.mjs:167`（`appendEvidence`，NDJSON Evidence Journal） |
| `cta` | 10 个已注册编码客户端；MIT；6.3.0；`aios init` 是入口 | `scripts/lib/clients/core/definitions.mjs:15`（`CLIENT_DEFINITIONS`，实测计数 10：codex, claude, gemini, opencode, hermes, grok, workbuddy, pi, zcode, qoder）· `LICENSE`（MIT）· `VERSION`（6.3.0）· `scripts/aios-init/`（`aios init` 子命令） |

**刻意没有出现的画面**：README 营销段落、模型注册表里的 benchmark 字符串、任何没在代码里落地的
路线图能力，以及上一版横片里的抽象节点示意图——观众看不出那是一台电脑在干活。本片只画能截图成
真实界面的东西：终端、diff、测试计数、文件标签。

## 可见渲染进度

`npm run render`（`scripts/render.mjs`）把 Remotion 的 `onProgress` 归一后同时输出三个通道：

1. **TTY**：单行 `\r` 进度条，实时刷新。
2. **非 TTY**（Agent / CI 捕获）：每 2.5% 打一行，保证中间过程可被日志观察到。
3. **JSON**：`out/render-progress.json` 节流写入，供外部轮询。

```
██████████░░░░░░░░░░░░░░░░░░░░░░░░   21%  frame  284/1355  crash   render 3.1MB  eta 05:32
```

字段依次是：34 格进度条、百分比、`已渲染帧/本次总帧`、当前场景 id、Remotion 透传的 `stitchStage`、
已写出的 mp4 体积、按真实渲染速率算出的 ETA（不把 bundle 耗时算进剩余时间）。

换场景时插入一行 `✔ 上一场完成 → 进入 <id> · <label>`；整体阶段为
`[1/3] bundling`（每 10% 刷一次）→ `[2/3] rendering video`（`▶ render started · 45.17s of video`）
→ `[3/3] done`（`✔ out/aios-promo.mp4  <MB>  用时 mm:ss`）。静帧模式走
`[2/3] rendering N still(s)`，每帧一行 `✔ frame <N> → out/still-<NNNN>.png`。

`out/render-progress.json` 的 `phase` 取值：`render`（渲染中）、`still-done`、`done`。渲染中样本：

```json
{
  "phase": "render",
  "percent": 21,
  "renderedFrames": 284,
  "totalFrames": 1355,
  "currentScene": "crash",
  "currentSceneLabel": "进程中断",
  "etaSeconds": 332,
  "elapsedSeconds": 93,
  "outputMb": 3.1,
  "stitchStage": "render",
  "compositionId": "AiosPromo",
  "outputFile": "E:\\coding\\harness-cli\\video\\out\\aios-promo.mp4",
  "concurrency": 10,
  "updatedAt": "2026-10-13T06:41:02.207Z"
}
```

JSON 写入按 350ms 节流、完成时强制落一次，所以外部轮询方（主线程监控子代理分段进度）读到的是最后
一个状态而不是中间状态。

参数：

| 参数 | 作用 |
| --- | --- |
| `--output <path>` | mp4 输出位置，默认 `out/aios-promo.mp4` |
| `--still` | 只渲染静帧，一次 bundle 出多帧，用于画面验收 |
| `--frame "45,145,255"` | 配合 `--still`，逗号分隔帧号，产出 `out/still-NNNN.png` |
| `--scene <id>` | 只渲染某个分镜的帧区间（并行派发时子代理交付分段素材） |
| `--concurrency <n>` | 默认 `min(核数-2, 10)`，下限 2 |
| `--browser <path>` | 指定本机 Chrome/Chromium；Chromium 启动失败时脚本会打印这条提示 |
| `--composition <id>` | 覆盖 `timeline.json` 里的 `compositionId` |

并行派发分镜工作项时，本文件的分镜表 + 证据表是 `promo-video-pipeline` 技能的冻结合同输入：
主线程先固定 `src/components/`、`src/theme.ts`、`src/timeline.json`、`src/PromoVideo.tsx` 的注册顺序
和 `SceneProps` 契约，子代理只认领自己的 `src/scenes/<id>.tsx`（`--scene <id>` 就是它的自验命令）。

## 目录与约束

```
video/
├── package.json          # 独立依赖：remotion 4.0.535 + react 18，不与根工程共用 node_modules
├── tsconfig.json         # strict + jsx react，npm run typecheck = tsc --noEmit
├── README.md             # 本文件：分镜表 + 证据合同
├── src/
│   ├── Root.tsx index.ts PromoVideo.tsx      # Composition 注册与场景宿主（Chrome/Rail 常驻）
│   ├── timeline.json timeline.ts theme.ts   # 单一时间轴、台词与视觉基线
│   ├── components/      # stage terminal text panel diagram ide（共享，主线程所有权）
│   └── scenes/          # 8 个分镜，各自只依赖 components
├── scripts/
│   ├── render.mjs       # 带可见进度的 bundle + renderMedia/renderStill
│   ├── narration.mjs    # 旁白音节估算器：测试门禁与 SRT 导出共用
│   ├── export-srt.mjs   # timeline.json → out/aios-promo.srt（剪映配音稿）
│   └── jianying_draft.py # timeline.json + mp4 → 剪映草稿（配音轨，需 Python + jianying-editor skill）
└── tests/timeline.test.mjs
```

- 场景组件只有一个入参契约 `SceneProps = { localFrame, durationInFrames, captions }`（`src/timeline.ts`）：
  台词由主线程下发，场景文件不自带字幕数组，`tests/timeline.test.mjs` 会直接拒绝内联 cues。
- `src/scenes/` 恰好 8 个文件，受仓库目录预算（≤8）约束；新增分镜要先做语义合并。
- 不加载 webfont：CJK 依赖渲染机字体。Windows 走 `Microsoft YaHei UI`，Linux/CI 需装 `Noto Sans SC`，
  否则中文回退字体导致画面宽度变化——画面验收以本机渲染静帧为准。
- `out/`、`node_modules/`、`remotion-out/`、`dist/`、`.cache/` 全部 gitignore：渲染产物不入库。
- 单场景文件保持一屏职责，动画一律 `localFrame` 驱动（`useVideoConfig` 只在 `cta` 的 spring 和
  `BreakTrack` 里用），因此每个分镜可独立重渲染验证。

## 复现验收

```bash
cd video && npm install
npm run typecheck                      # tsc --noEmit，0 错误
npm test                               # 11/11：画幅 + 时长 + 节奏 + 旁白装得下 + 字幕覆盖 + 注册顺序 + 单真源
npm run render -- --still --frame "14,75,164,250,319,420,489,570,639,700,760,814,900,999,1090,1164,1290,1345"
                                       # 人眼检查静帧：溢出、撞字、遮挡、留白空档
npm run render -- --output out/aios-promo.mp4                     # 全程可见进度
# 用仓库自带的 ffprobe（本机没有全局 ffmpeg）核对时长与分辨率
node_modules/@remotion/compositor-win32-x64-msvc/ffprobe.exe \
  -v error -show_entries format=duration:stream=width,height -of default=nw=1 out/aios-promo.mp4
node -e "const p=require('./out/render-progress.json');console.log(p.phase,p.percent)"   # done 100
```

期望：`duration` ≈ 45.17，`width=1080 / height=1920`，进度文件终态 `phase=done 1355/1355`。

静帧是主要的画面验收手段：本片所有排版问题（面板撞字、diff 出框、字幕折行留孤字、轨道压进度条）
都是在静帧里发现的，不是在读代码时发现的。改完场景先出静帧，再跑整片。

验收帧必须同时覆盖每一拍的**入场窗口**（帧号取 `场景起点+14` 与落定时刻两类）。只抽落定帧会漏掉
一整类缺陷：`team` 的 4 张卡片原本等到 local 30 才开始淡入，落定帧全都干净，而 900 帧那一版的整片
第 547 帧（local 27）中间是一整块空的——这个洞只有从成片里抽帧才看得见。同类晚到在 `resume`（右栏
local 30）和 `cta`（分层 34/50/88）上也存在，已全部提前。拉长到 1355 帧后每拍边界右移，入场帧号要用
新起点重新抽（14/164/319/489/639/814/999/1164）。

横版 60 秒的第一版已作废并归档在 `out/archive-landscape-60s.mp4`（gitignore，不入库）；被删掉的横版
场景源码留在 `out/landscape-src-archive/`，同样不入库。

---

## 16:9 个人本地 Bot 概念发布片（`AiosBotPromo` · v4）

面向官网首页 / GitHub / B站 / YouTube / X 的 **1920×1080 @ 30fps（68.97s / 2069 帧）** 带人声中英双语横版概念发布片（ADR 0019）。v4 采用与 `apps/shell/ui/src/app/globals.css` 1:1 对齐的 **Wild-UI 2.2.0 Neo-Brutalist** 视觉体系（纯白 `#FFFFFF` / 暖灰面板 `#F4F3EE` / 亮黄 `#FFD43B` / 黑墨硬阴影）、内嵌真实 `apps/shell/ui` 桌面端与 Bot 截图（`src/components/bot-promo/ui/shots/`）以及官方 `A` 字标（`ui/brand-mark.tsx`，源自 `apps/site/public/assets/media/aios/mark.svg`）。音频先行使用剪映超拟真音色「真人播客女」（`zh_female_mizai_saturn_bigtts`，`sami` 后端），源码隔离在 `src/components/bot-promo/` 以遵守仓库每目录 ≤ 8 条目的预算，并与既有 9:16 `AiosPromo` 并存。

### 声音先行制作命令面

```bash
# 1. 先由 script.json 合成 13 句剪映 SAMI 超拟真配音（真人播客女 zh_female_mizai_saturn_bigtts），ffprobe 实测时长后生成精确 .srt、voiceover-full.wav 与 timeline.json
python video/scripts/bot-audio-pipeline.py --speaker zh_female_mizai_saturn_bigtts --backend sami

# 2. 类型检查与双时间线测试（既有 11 项 + bot-promo 10 项 = 21 项）
cd video && npm run typecheck && npm test

# 3. 渲染静帧验收（输出至 out/bot-promo/still-*.png）
node video/scripts/render-bot.mjs --still --frame "14,225,450,820,1302,1520,1989"

# 4. 整片 1080p 渲染并自动合流 voiceover-full.wav 为 AAC 192kbps 有声 MP4
node video/scripts/render-bot.mjs --concurrency 2
```

### 6 幕分镜表（实测总长 2069 帧 / 68.97s）

| 帧区间 | 时长(s) | 场景 id | 画面主体（Wild-UI Neo-Brutalist + 真实截图） | 实测口播字幕（中文主行） |
| --- | --- | --- | --- | --- |
| 0–301 | 10.03s | `hook` | Codex / Claude Code / Gemini CLI 三张订阅卡并列，切换时触发「失忆」印章与重讲警告 | 你同时订阅了 Codex、Claude Code 和 Gemini CLI。 / 可每次换一个工具，它就像失忆一样，所有上下文全得重讲一遍。 |
| 301–638 | 11.23s | `relay` | 真实 `tools.png` 与 `memory.png` 裁剪视窗（去除侧栏），展示跨工具接力条与本地共享上下文 | 装上 AIOS，你完全不用放弃手头的工具。 / 在 Codex 做到一半，直接切到 Claude Code 或 Gemini CLI 继续聊， / 本地项目记忆会自动接住上一步的全部上下文。 |
| 638–1027 | 12.97s | `desktop` | 真实 `bot-home.png` 全幅入场后平滑推进至输入框与派发区，右侧配三步任务流卡片 | 当你不想自己来回切窗口，直接打开全新的 AIOS 桌面端和本地 Bot。 / 一个工作台统一调度全部编码助手，挂上文件、选中执行器，直接派发真实任务。 |
| 1027–1369 | 11.40s | `approval` | 真实 `bot-approval.png` 裁剪聚焦单次审批卡与红绿 Diff 审阅区，配合隔离工作树三卡说明 | 它不会乱改你的主分支，而是自动拉起独立 Git 工作树来写代码。 / 遇到检查命令会停下来等你单次审批；看清每一行 Diff，确认后才写回工作区。 |
| 1369–1730 | 12.03s | `stack` | 真实 `resources.png` 裁剪展示本地 MCP / Skills / 扩展管控面板 + 本机磁盘隐私卡 | 同一套本地桌面还管起了 MCP、Skills、定时提醒和权限可查的插件扩展。 / 记忆、日志、密钥全部留在你的本机磁盘，不上传、不锁死任何厂商。 |
| 1730–2069 | 11.30s | `close` | 官方 `A` 字标（`BrandMark`）+ 亮黄硬阴影收尾卡，开源免费声明与 `cli.rexai.top` CTA | 不管你是单用老工具，还是交给 AIOS 桌面统一调度，现在就能免费上手。 / 开源本地优先，立刻访问 cli.rexai.top 体验 AIOS。 |

### 画面主张与代码证据映射

| 场景 | 屏上主张 | 代码 / ADR 证据 |
| --- | --- | --- |
| `hook` | 多工具并行时新会话上下文清零，跨工具切换需重复交代背景 | `scripts/lib/memory/contextdb/registry` · `scripts/lib/memory/contextdb/index.mjs` |
| `relay` | 不用放弃 Codex / Claude Code / Gemini CLI，决策与进度落入本机共享 ContextDB 供直接接手 | `scripts/lib/memory/contextdb/` · `scripts/lib/memory/contextdb/runtime` |
| `desktop` | AIOS 桌面端与本地 Bot 提供统一工作台调度编码助手、挂文件与派发任务 | `apps/desktop` · `scripts/aios-bot.mjs` · `docs/adr/0016-personal-local-bot-product.md` · `docs/adr/0018-bot-default-entry.md` |
| `approval` | 独立 `git worktree` 隔离运行，风险命令暂停单次审批，Diff 审阅确认后写回 | `scripts/lib/bot/worker.mjs` · `scripts/lib/bot/policy.mjs` · `scripts/lib/bot/service.mjs` |
| `stack` | 统一管理 MCP、Skills、定时提醒与权限可查插件；数据与密钥留在本机磁盘 | `scripts/lib/bot/triggers.mjs` · `scripts/lib/bot/store.mjs` · `docs/adr/0017-bot-plugin-runtime-trust-and-distribution.md` |
| `close` | MIT 开源、`v10.1.3`、免费上手，官网入口 `cli.rexai.top` | `VERSION` · `LICENSE` · `apps/site` |
