import React from "react";
import { Easing, interpolate } from "remotion";
import { botColor, botFont, botLayout, wildShadow } from "../theme";

const ENTER_FRAMES = 6;
const EXIT_FRAMES = 6;

/**
 * Wild-UI Neo-Brutalist drafting stage:
 * - Crisp #FFFFFF canvas + 48px drafting grid (rgba(17,17,17,0.045))
 * - Top eyebrow bar y: 28..84 (section tag + index pill + optional status)
 * - Main content stage x: 64..1856, y: 96..888 (height 792px)
 * - Pure #FFFFFF bottom safe mask y: 888..1080 reserved for BilingualCaptions
 */
export const WildStage: React.FC<{
  children: React.ReactNode;
  localFrame: number;
  durationInFrames: number;
  index: string;
  section: string;
  status?: string;
  statusBg?: string;
  statusFg?: string;
}> = ({
  children,
  localFrame,
  durationInFrames,
  index,
  section,
  status,
  statusBg = botColor.panel,
  statusFg = botColor.ink,
}) => {
  const inT = interpolate(localFrame, [0, ENTER_FRAMES], [0, 1], {
    extrapolateLeft: "clamp",
    extrapolateRight: "clamp",
    easing: Easing.out(Easing.cubic),
  });
  const outT = interpolate(localFrame, [durationInFrames - EXIT_FRAMES, durationInFrames], [0, 1], {
    extrapolateLeft: "clamp",
    extrapolateRight: "clamp",
  });
  const opacity = Math.min(inT, 1 - outT * 0.9);
  const enterY = interpolate(inT, [0, 1], [14, 0], {
    extrapolateLeft: "clamp",
    extrapolateRight: "clamp",
  });

  return (
    <div
      style={{
        position: "absolute",
        inset: 0,
        backgroundColor: botColor.bg,
        backgroundImage:
          "linear-gradient(to right, rgba(17,17,17,0.045) 1px, transparent 1px), linear-gradient(to bottom, rgba(17,17,17,0.045) 1px, transparent 1px)",
        backgroundSize: "48px 48px",
        overflow: "hidden",
        fontFamily: botFont.body,
        color: botColor.ink,
      }}
    >
      {/* Top eyebrow bar: y 28..84 */}
      <div
        style={{
          position: "absolute",
          left: botLayout.padX,
          right: botLayout.padX,
          top: botLayout.eyebrowTop,
          height: botLayout.eyebrowHeight,
          display: "flex",
          alignItems: "center",
          justifyContent: "space-between",
          borderBottom: `2px solid ${botColor.ink}`,
          paddingBottom: 10,
          boxSizing: "border-box",
          opacity,
        }}
      >
        <div style={{ display: "flex", alignItems: "center", gap: 16 }}>
          <div
            style={{
              background: botColor.ink,
              color: botColor.yellow,
              fontFamily: botFont.mono,
              fontSize: 15,
              fontWeight: 800,
              letterSpacing: 1.4,
              padding: "6px 12px",
              border: `2px solid ${botColor.ink}`,
              boxShadow: wildShadow(3),
              lineHeight: 1,
            }}
          >
            {index} / 06
          </div>
          <div
            style={{
              fontFamily: botFont.mono,
              fontSize: 17,
              fontWeight: 800,
              letterSpacing: 1.6,
              color: botColor.ink,
              textTransform: "uppercase",
              borderBottom: `5px solid ${botColor.yellow}`,
              paddingBottom: 2,
              lineHeight: 1.1,
            }}
          >
            {section}
          </div>
        </div>

        <div style={{ display: "flex", alignItems: "center", gap: 14 }}>
          {status ? (
            <div
              style={{
                background: statusBg,
                color: statusFg,
                border: `2px solid ${botColor.ink}`,
                padding: "5px 12px",
                fontFamily: botFont.mono,
                fontSize: 14,
                fontWeight: 700,
                letterSpacing: 0.6,
                lineHeight: 1,
              }}
            >
              {status}
            </div>
          ) : null}
          <div
            style={{
              fontFamily: botFont.mono,
              fontSize: 14,
              fontWeight: 800,
              letterSpacing: 1.2,
              color: botColor.muted,
            }}
          >
            AIOS · LOCAL-FIRST
          </div>
        </div>
      </div>

      {/* Main content stage: x 64..1856, y 96..888 */}
      <div
        style={{
          position: "absolute",
          left: botLayout.padX,
          top: botLayout.stageTop,
          width: botLayout.stageWidth,
          height: botLayout.stageHeight,
          overflow: "hidden",
          display: "flex",
          flexDirection: "column",
          opacity,
          transform: `translateY(${enterY}px)`,
        }}
      >
        {children}
      </div>

      {/* Pure white bottom safe mask: guarantees crisp contrast under captions */}
      <div
        style={{
          position: "absolute",
          left: 0,
          right: 0,
          top: botLayout.stageBottom,
          bottom: 0,
          background: botColor.bg,
          borderTop: `2px solid rgba(17,17,17,0.12)`,
          pointerEvents: "none",
        }}
      />
    </div>
  );
};
