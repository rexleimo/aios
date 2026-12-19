import React from "react";
import { interpolate, useCurrentFrame } from "remotion";
import { botColor, botFont, botLayout, botSize } from "../theme";
import type { BotCaption } from "../timeline";

/**
 * Frameless Neo-Brutalist bilingual captions on the clean #FFFFFF bottom safe zone (y: 896..1068):
 * - Thin #FFD43B left accent bar (0px radius, zero big black box)
 * - Dark #111111 ZH (36px bold) + #4A4A4A EN (19px medium) with subtle crisp white halo
 */
export const BilingualCaptions: React.FC<{ cues: BotCaption[] }> = ({ cues }) => {
  const frame = useCurrentFrame();
  const active = cues.find((c) => frame >= c.from && frame < c.to);
  if (!active) return null;

  const t = frame - active.from;
  const dur = active.to - active.from;
  const inOp = interpolate(t, [0, 4], [0, 1], { extrapolateLeft: "clamp", extrapolateRight: "clamp" });
  const outOp = interpolate(t, [dur - 4, dur], [1, 0], { extrapolateLeft: "clamp", extrapolateRight: "clamp" });

  return (
    <div
      style={{
        position: "absolute",
        top: botLayout.captionTop,
        left: 0,
        right: 0,
        display: "flex",
        justifyContent: "center",
        pointerEvents: "none",
      }}
    >
      <div
        style={{
          display: "inline-flex",
          alignItems: "stretch",
          maxWidth: botLayout.captionWidth,
          gap: 18,
          opacity: Math.min(inOp, outOp),
        }}
      >
        <div
          style={{
            width: 7,
            background: botColor.yellow,
            border: `2px solid ${botColor.ink}`,
            borderRadius: 0,
            flexShrink: 0,
            boxSizing: "border-box",
          }}
        />
        <div style={{ textAlign: "left" }}>
          <div
            style={{
              fontFamily: botFont.body,
              fontSize: botSize.captionZh,
              fontWeight: 800,
              lineHeight: 1.24,
              letterSpacing: 0.2,
              color: botColor.ink,
              textShadow: "0 0 8px #FFFFFF, 0 1px 0 #FFFFFF",
              whiteSpace: "nowrap",
            }}
          >
            {active.text}
          </div>
          <div
            style={{
              marginTop: 5,
              fontFamily: botFont.body,
              fontSize: botSize.captionEn,
              fontWeight: 600,
              lineHeight: 1.22,
              letterSpacing: 0.1,
              color: botColor.muted,
              textShadow: "0 0 6px #FFFFFF, 0 1px 0 #FFFFFF",
              whiteSpace: "nowrap",
            }}
          >
            {active.en}
          </div>
        </div>
      </div>
    </div>
  );
};
