import React from "react";
import { Img } from "remotion";
import { botColor, botFont, wildShadow } from "../theme";

export interface CropRect {
  x: number;
  y: number;
  w: number;
  h: number;
}

export interface ShotFocus {
  /** Normalized horizontal focus [0..1] inside the cropped rect */
  cx: number;
  /** Normalized vertical focus [0..1] inside the cropped rect */
  cy: number;
  /** Camera zoom factor (>= 1) */
  zoom: number;
}

export interface ShotHighlight {
  x: number;
  y: number;
  w: number;
  h: number;
  opacity?: number;
  color?: string;
  label?: string;
  labelFg?: string;
  labelAlign?: "left" | "right";
  labelOffsetY?: number;
}

/** Pick crisp #FFFFFF or #111111 foreground ensuring >= 7:1 contrast on solid badges/tags. */
const contrastFgFor = (bg: string): string => {
  const clean = bg.replace("#", "");
  if (clean.length !== 6) return botColor.ink;
  const toLin = (v: number) => {
    const s = v / 255;
    return s <= 0.03928 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4;
  };
  const r = toLin(parseInt(clean.slice(0, 2), 16));
  const g = toLin(parseInt(clean.slice(2, 4), 16));
  const b = toLin(parseInt(clean.slice(4, 6), 16));
  const lum = 0.2126 * r + 0.7152 * g + 0.0722 * b;
  return lum < 0.25 ? "#FFFFFF" : botColor.ink;
};

/** Neo-Brutalist card: 0px radius, 2-3px black border, hard offset shadow. */
export const WildCard: React.FC<{
  children: React.ReactNode;
  bg?: string;
  borderWidth?: 2 | 3;
  shadow?: 3 | 4 | 6 | 8 | 10;
  padding?: string;
  style?: React.CSSProperties;
}> = ({ children, bg = botColor.bg, borderWidth = 3, shadow = 6, padding = "20px 24px", style }) => (
  <div
    style={{
      background: bg,
      border: `${borderWidth}px solid ${botColor.ink}`,
      borderRadius: 0,
      boxShadow: wildShadow(shadow),
      padding,
      boxSizing: "border-box",
      position: "relative",
      ...style,
    }}
  >
    {children}
  </div>
);

/** Brutalist uppercase tag / badge with 0px radius. */
export const WildTag: React.FC<{
  label: string;
  bg?: string;
  fg?: string;
  border?: boolean;
  style?: React.CSSProperties;
}> = ({ label, bg = botColor.yellow, fg, border = true, style }) => (
  <span
    style={{
      display: "inline-flex",
      alignItems: "center",
      gap: 6,
      background: bg,
      color: fg ?? contrastFgFor(bg),
      border: border ? `2px solid ${botColor.ink}` : "none",
      borderRadius: 0,
      fontFamily: botFont.mono,
      fontSize: 15,
      fontWeight: 800,
      letterSpacing: 1.1,
      padding: "5px 12px",
      lineHeight: 1.1,
      whiteSpace: "nowrap",
      ...style,
    }}
  >
    {label}
  </span>
);

/** Brutalist #181916 terminal strip/panel with zero macOS traffic-light dots. */
export const WildTerminal: React.FC<{
  title: string;
  children: React.ReactNode;
  badge?: string;
  badgeBg?: string;
  badgeFg?: string;
  shadow?: 3 | 4 | 6;
  padding?: string;
  style?: React.CSSProperties;
}> = ({ title, children, badge, badgeBg = botColor.yellow, badgeFg = botColor.ink, shadow = 6, padding = "14px 18px", style }) => (
  <div
    style={{
      background: botColor.terminalBg,
      color: botColor.terminalText,
      border: `3px solid ${botColor.ink}`,
      borderRadius: 0,
      boxShadow: wildShadow(shadow),
      boxSizing: "border-box",
      overflow: "hidden",
      ...style,
    }}
  >
    <div
      style={{
        display: "flex",
        alignItems: "center",
        justifyContent: "space-between",
        background: botColor.ink,
        padding: "7px 14px",
        borderBottom: "2px solid #2F302B",
      }}
    >
      <div style={{ display: "flex", alignItems: "center", gap: 8 }}>
        <span style={{ width: 9, height: 9, background: botColor.yellow, display: "inline-block" }} />
        <span style={{ fontFamily: botFont.mono, fontSize: 13, fontWeight: 700, color: botColor.terminalText, letterSpacing: 0.8 }}>
          {title}
        </span>
      </div>
      {badge ? (
        <span style={{ background: badgeBg, color: badgeFg, fontFamily: botFont.mono, fontSize: 12, fontWeight: 800, padding: "2px 8px", letterSpacing: 0.6 }}>
          {badge}
        </span>
      ) : null}
    </div>
    <div style={{ padding, fontFamily: botFont.mono }}>{children}</div>
  </div>
);

/**
 * Brutalist desktop screenshot window with mathematically exact pixel cropping and
 * clamped camera zoom/pan so cropped-out regions (e.g. sidebar AIOS Pro card) can NEVER leak.
 */
export const WildWindow: React.FC<{
  title: string;
  src: string;
  srcW: number;
  srcH: number;
  crop?: CropRect;
  focus?: ShotFocus;
  highlights?: ShotHighlight[];
  badge?: string;
  badgeBg?: string;
  badgeFg?: string;
  shadow?: 4 | 6 | 8 | 10;
  borderWidth?: 2 | 3;
  titlebarHeight?: number;
  style?: React.CSSProperties;
}> = ({
  title,
  src,
  srcW,
  srcH,
  crop,
  focus = { cx: 0.5, cy: 0.5, zoom: 1 },
  highlights = [],
  badge,
  badgeBg = botColor.yellow,
  badgeFg,
  shadow = 8,
  borderWidth = 3,
  titlebarHeight = 36,
  style,
}) => {
  const rect: CropRect = crop ?? { x: 0, y: 0, w: srcW, h: srcH };
  const zoom = Math.max(1, focus.zoom);
  const leftPct = Math.min(0, Math.max(-(zoom - 1), -focus.cx * zoom + 0.5)) * 100;
  const topPct = Math.min(0, Math.max(-(zoom - 1), -focus.cy * zoom + 0.5)) * 100;

  return (
    <div
      style={{
        display: "flex",
        flexDirection: "column",
        background: botColor.bg,
        border: `${borderWidth}px solid ${botColor.ink}`,
        borderRadius: 0,
        boxShadow: wildShadow(shadow),
        boxSizing: "border-box",
        overflow: "hidden",
        ...style,
      }}
    >
      {/* Brutalist titlebar: sharp square glyph, zero macOS dots */}
      <div
        style={{
          height: titlebarHeight,
          flexShrink: 0,
          background: botColor.panel,
          borderBottom: `2px solid ${botColor.ink}`,
          display: "flex",
          alignItems: "center",
          justifyContent: "space-between",
          padding: "0 14px",
        }}
      >
        <div style={{ display: "flex", alignItems: "center", gap: 10 }}>
          <span style={{ width: 11, height: 11, background: botColor.yellow, border: `2px solid ${botColor.ink}`, display: "inline-block", boxSizing: "border-box" }} />
          <span style={{ fontFamily: botFont.mono, fontSize: 13, fontWeight: 800, color: botColor.ink, letterSpacing: 0.6 }}>{title}</span>
        </div>
        {badge ? (
          <span
            style={{
              background: badgeBg,
              color: badgeFg ?? contrastFgFor(badgeBg),
              border: `2px solid ${botColor.ink}`,
              fontFamily: botFont.mono,
              fontSize: 11,
              fontWeight: 800,
              padding: "2px 8px",
              letterSpacing: 0.8,
              lineHeight: 1.1,
            }}
          >
            {badge}
          </span>
        ) : null}
      </div>

      {/* Clamped crop viewport */}
      <div style={{ position: "relative", flex: 1, width: "100%", overflow: "hidden", background: botColor.bg }}>
        <div style={{ position: "absolute", left: `${leftPct}%`, top: `${topPct}%`, width: `${zoom * 100}%`, height: `${zoom * 100}%` }}>
          <div style={{ position: "relative", width: "100%", height: "100%", overflow: "hidden" }}>
            <Img
              src={src}
              style={{
                position: "absolute",
                left: `${-(rect.x / rect.w) * 100}%`,
                top: `${-(rect.y / rect.h) * 100}%`,
                width: `${(srcW / rect.w) * 100}%`,
                height: `${(srcH / rect.h) * 100}%`,
                maxWidth: "none",
                maxHeight: "none",
                display: "block",
              }}
            />
            {highlights.map((h, i) =>
              (h.opacity ?? 1) > 0.01 ? (
                <div
                  key={i}
                  style={{
                    position: "absolute",
                    left: `${h.x * 100}%`,
                    top: `${h.y * 100}%`,
                    width: `${h.w * 100}%`,
                    height: `${h.h * 100}%`,
                    border: `4px solid ${h.color ?? botColor.yellow}`,
                    boxShadow: `0 0 0 2px ${botColor.ink}`,
                    boxSizing: "border-box",
                    opacity: h.opacity ?? 1,
                    pointerEvents: "none",
                  }}
                >
                  {h.label ? (
                    <span
                      style={{
                        position: "absolute",
                        top: h.labelOffsetY ?? -28,
                        ...(h.labelAlign === "right" ? { right: -2 } : { left: -2 }),
                        background: h.color ?? botColor.yellow,
                        color: h.labelFg ?? contrastFgFor(h.color ?? botColor.yellow),
                        border: `2px solid ${botColor.ink}`,
                        fontFamily: botFont.mono,
                        fontSize: 12,
                        fontWeight: 800,
                        padding: "2px 8px",
                        lineHeight: 1.15,
                        whiteSpace: "nowrap",
                      }}
                    >
                      {h.label}
                    </span>
                  ) : null}
                </div>
              ) : null,
            )}
          </div>
        </div>
      </div>
    </div>
  );
};

/** Sharp angled brutalist stamp (0px radius, thick border, hard shadow). */
export const WildStamp: React.FC<{
  label: string;
  bg?: string;
  fg?: string;
  border?: string;
  rotate?: number;
  scale?: number;
  fontSize?: number;
  style?: React.CSSProperties;
}> = ({ label, bg = botColor.yellow, fg = botColor.ink, border = botColor.ink, rotate = -4, scale = 1, fontSize = 32, style }) => (
  <div
    style={{
      display: "inline-block",
      padding: "10px 24px",
      background: bg,
      color: fg,
      border: `4px solid ${border}`,
      borderRadius: 0,
      boxShadow: wildShadow(6),
      fontFamily: botFont.mono,
      fontSize,
      fontWeight: 900,
      letterSpacing: 2,
      lineHeight: 1,
      transform: `rotate(${rotate}deg) scale(${scale})`,
      ...style,
    }}
  >
    {label}
  </div>
);

/** Black + #FFD43B diagonal hazard stripe callout bar. */
export const HazardBanner: React.FC<{
  children: React.ReactNode;
  style?: React.CSSProperties;
}> = ({ children, style }) => {
  const stripeBg = `repeating-linear-gradient(-45deg, ${botColor.yellow}, ${botColor.yellow} 10px, ${botColor.ink} 10px, ${botColor.ink} 20px)`;
  return (
    <div style={{ display: "flex", alignItems: "center", border: `3px solid ${botColor.ink}`, boxShadow: wildShadow(6), background: botColor.ink, overflow: "hidden", ...style }}>
      <div style={{ width: 44, alignSelf: "stretch", flexShrink: 0, backgroundImage: stripeBg, borderRight: `3px solid ${botColor.ink}` }} />
      <div style={{ flex: 1, padding: "14px 24px", color: botColor.yellow, fontFamily: botFont.body, fontSize: 26, fontWeight: 800, letterSpacing: 0.4 }}>
        {children}
      </div>
      <div style={{ width: 44, alignSelf: "stretch", flexShrink: 0, backgroundImage: stripeBg, borderLeft: `3px solid ${botColor.ink}` }} />
    </div>
  );
};
