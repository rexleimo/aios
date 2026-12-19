# AIOS brand assets

## 桌面与官网的 A 字标

桌面端使用官网的黑底白色 A 字标，顶点为黄色方块。官网组件在
`apps/site/src/components/chrome/aios-logo.tsx`，同款 SVG 由
`apps/site/scripts/prepare-assets.mjs` 输出到 `apps/site/public/assets/media/aios/mark.svg`。
侧栏和 Bot 头像共用 `apps/shell/ui/public/aios-mark.png`，发布时需同时更新该静态文件。

## 保留的「记忆核心」吉祥物

`aios-mark-flat.png` —— 把最初的 3D 吉祥物**扁平化**后的版本：一只微笑的青色软胶生物在
玻璃罩里，周围是记忆晶体（碎片）与证据盾牌（对勾）。用纯色填充 + 简洁几何重画，匹配 UI
里那套 24×24 扁平图标的风格（Claude / OpenAI 那种），无渐变无光泽无 3D，缩到小尺寸仍
保留角色辨识度。

含义（沿用吉祥物设定）：
- **玻璃罩 / 本地容器** —— 数据留在你的机器上；
- **发光核心生物 / 跨会话记忆** —— 记忆在会话之间延续；
- **证据盾牌 / 可验证证据** —— 每次改动都有 evidence envelope。

配色只有两色：青 `#22D3EE` / 近黑 `#06070D`，白色用于眼睛和对勾，克制、工程师向。

吉祥物另有透明底版本 `aios-mark-transparent.png`。两款均保留供使用吉祥物的其他素材引用。

## 桌面图标

A 字标的打包图标落在 `apps/shell/src-tauri/icons/`：

| 文件 | 用途 |
| --- | --- |
| `16x16.png` / `32x32.png` | Windows 小图标 / Tauri 默认 |
| `128x128.png` / `128x128@2x.png` | Linux / 高分屏 |
| `256x256.png` / `512x512.png` | 商店 / 安装器 |
| `icon.ico` | Windows（内嵌 6 个尺寸） |
| `icon.icns` | macOS |

页签图标 `apps/shell/ui/src/app/icon.png` 同样采用 A 字标。Tauri 要求打包用的 PNG 为 RGBA。

所有图标都是**不签名**的（S2-3 已知边界）。

## 历史（legacy，不再用于产品）

- `legacy/aios-mascot.png` / `legacy/aios-app-icon.png`：第一版的 3D 发光软胶吉祥物
  （「胶囊里的记忆核心生物」）。用户反馈过于复杂，扁平化后成为上面的扁平吉祥物；
  这两张原图保留作风格参考。
- `ref-square-legacy.png` / `ref-circle-legacy.png`：更早仓库里并存的两套旧 logo 参考
  （主站方块标志 / 文档站薄荷绿圆形 A），仅作溯源。

## 重新生成

用官网的 `mark.svg` 导出 128×128 的 UI 标志和 64×64 的页签图标。打包图标可用 Tauri CLI 的
`icon` 命令从同一图形生成，按上表保留对应尺寸并核对 `tauri.conf.json`。更新后重新构建 UI 和桌面壳。
