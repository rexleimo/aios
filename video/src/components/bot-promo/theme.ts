import { spring } from "remotion";

// 1:1 Wild-UI 2.2.0 Neo-Brutalist tokens matching apps/shell/ui/src/app/globals.css
export const botColor = {
  bg: "#FFFFFF",
  panel: "#F4F3EE",
  highlight: "#FFF9DB",
  yellow: "#FFD43B",
  ink: "#111111",
  muted: "#4A4A4A",
  line: "#D6D3C9",
  terminalBg: "#181916",
  terminalText: "#F4F3EE",
  terminalMuted: "#A8A69E",
  navy: "#1E3A5F",
  green: "#166534",
  greenSoft: "#DCFCE7",
  amber: "#92400E",
  amberSoft: "#FEF3C7",
  crimson: "#9B1C1C",
  crimsonSoft: "#FEE2E2",
} as const;

export const botFont = {
  display: '"Noto Serif CJK SC", "Source Han Serif SC", "Songti SC", Georgia, serif',
  body: '"Noto Sans CJK SC", "HarmonyOS Sans SC", "PingFang SC", "Microsoft YaHei", Inter, system-ui, sans-serif',
  mono: '"JetBrains Mono", ui-monospace, Consolas, monospace',
} as const;

export const botSize = {
  display: 68,
  headline: 50,
  title: 30,
  body: 22,
  mono: 19,
  micro: 15,
  captionZh: 36,
  captionEn: 19,
} as const;

export const botLayout = {
  width: 1920,
  height: 1080,
  padX: 64,
  eyebrowTop: 28,
  eyebrowHeight: 56,
  stageTop: 96,
  stageBottom: 888,
  stageWidth: 1792,
  stageHeight: 792,
  captionTop: 908,
  captionWidth: 1720,
} as const;

export const wildShadow = (size: 3 | 4 | 6 | 8 | 10 = 6, color: string = botColor.ink): string =>
  `${size}px ${size}px 0 ${color}`;

export const wildSpring = (frame: number, fps = 30, delay = 0): number =>
  spring({
    frame: Math.max(0, frame - delay),
    fps,
    config: { damping: 18, stiffness: 260, mass: 0.7 },
  });
