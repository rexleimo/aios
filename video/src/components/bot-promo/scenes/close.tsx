import React from "react";
import { interpolate } from "remotion";
import { botColor, botFont, wildShadow, wildSpring } from "../theme";
import type { BotSceneProps } from "../timeline";
import { BrandMark } from "../ui/brand-mark";
import { BilingualCaptions } from "../ui/captions";
import { WildTag } from "../ui/editorial";
import { WildStage } from "../ui/stage";

export const CloseScene: React.FC<BotSceneProps> = ({ localFrame, durationInFrames, captions }) => {
  const cue2 = captions[1]?.from ?? 174;
  const cardIn = wildSpring(localFrame, 30, 0);
  const ctaPop = wildSpring(localFrame, 30, cue2 - 2);
  const urlGlow = interpolate(localFrame, [cue2 - 4, cue2 + 10], [0, 1], {
    extrapolateLeft: "clamp",
    extrapolateRight: "clamp",
  });

  return (
    <>
      <WildStage
        localFrame={localFrame}
        durationInFrames={durationInFrames}
        index="06"
        section="OPEN SOURCE LAUNCH"
        status="FREE · MIT LICENSE"
        statusBg={botColor.yellow}
        statusFg={botColor.ink}
      >
        <div
          style={{
            flex: 1,
            display: "flex",
            alignItems: "center",
            justifyContent: "center",
            position: "relative",
          }}
        >
          {/* Decorative brutalist yellow backdrop block */}
          <div
            style={{
              position: "absolute",
              width: 1460,
              height: 642,
              background: botColor.yellow,
              border: `3px solid ${botColor.ink}`,
              transform: "translate(22px, 22px)",
              opacity: Math.min(1, cardIn * 1.2),
            }}
          />

          {/* Centerpiece Neo-Brutalist hero card */}
          <div
            style={{
              position: "relative",
              width: 1460,
              height: 642,
              background: botColor.bg,
              border: `3px solid ${botColor.ink}`,
              boxShadow: wildShadow(10),
              padding: "52px 72px",
              boxSizing: "border-box",
              display: "flex",
              flexDirection: "column",
              alignItems: "center",
              justifyContent: "space-between",
              textAlign: "center",
              transform: `translateY(${(1 - cardIn) * 20}px)`,
              opacity: Math.min(1, cardIn * 1.4),
            }}
          >
            {/* Brand row */}
            <div style={{ display: "flex", alignItems: "center", gap: 22 }}>
              <BrandMark size={86} shadow={4} />
              <div style={{ textAlign: "left" }}>
                <div style={{ display: "flex", alignItems: "center", gap: 14 }}>
                  <span
                    style={{
                      fontFamily: botFont.display,
                      fontSize: 52,
                      fontWeight: 900,
                      letterSpacing: -0.5,
                      lineHeight: 1,
                      color: botColor.ink,
                    }}
                  >
                    AIOS
                  </span>
                  <WildTag label="v10 · MIT OPEN SOURCE" bg={botColor.yellow} style={{ fontSize: 15, padding: "6px 12px" }} />
                </div>
                <div
                  style={{
                    marginTop: 6,
                    fontFamily: botFont.mono,
                    fontSize: 15,
                    fontWeight: 700,
                    color: botColor.muted,
                    letterSpacing: 1.2,
                  }}
                >
                  LOCAL ORCHESTRATION CONTROL PLANE
                </div>
              </div>
            </div>

            {/* Main Serif headline */}
            <div>
              <h1
                style={{
                  margin: 0,
                  fontFamily: botFont.display,
                  fontSize: 60,
                  fontWeight: 900,
                  lineHeight: 1.2,
                  color: botColor.ink,
                }}
              >
                给所有 AI 编程工具，
                <br />
                装上
                <span
                  style={{
                    backgroundImage: `linear-gradient(transparent 62%, ${botColor.yellow} 62%)`,
                    padding: "0 8px",
                  }}
                >
                  本地控制平面
                </span>
              </h1>
              <div
                style={{
                  marginTop: 14,
                  fontFamily: botFont.body,
                  fontSize: 23,
                  fontWeight: 600,
                  color: botColor.muted,
                }}
              >
                Keep your CLIs — or dispatch them all from AIOS Desktop.
              </div>
            </div>

            {/* Bold #FFD43B bordered install command bar */}
            <div
              style={{
                background: botColor.yellow,
                border: `3px solid ${botColor.ink}`,
                boxShadow: wildShadow(6),
                padding: "12px 18px",
                display: "flex",
                alignItems: "center",
                gap: 18,
              }}
            >
              <span
                style={{
                  background: botColor.terminalBg,
                  color: botColor.yellow,
                  fontFamily: botFont.mono,
                  fontSize: 24,
                  fontWeight: 800,
                  padding: "12px 24px",
                  border: `2px solid ${botColor.ink}`,
                }}
              >
                $ aios init --all
              </span>
              <span
                style={{
                  fontFamily: botFont.mono,
                  fontSize: 30,
                  fontWeight: 900,
                  color: botColor.ink,
                }}
              >
                →
              </span>
              <span
                style={{
                  background: botColor.terminalBg,
                  color: botColor.terminalText,
                  fontFamily: botFont.mono,
                  fontSize: 24,
                  fontWeight: 800,
                  padding: "12px 24px",
                  border: `2px solid ${botColor.ink}`,
                }}
              >
                $ aios
              </span>
            </div>

            {/* Bottom crisp URL badges */}
            <div
              style={{
                display: "flex",
                alignItems: "center",
                gap: 20,
                transform: `scale(${localFrame >= cue2 ? 0.96 + ctaPop * 0.06 : 1})`,
              }}
            >
              <div
                style={{
                  background: urlGlow > 0.2 ? botColor.ink : botColor.bg,
                  color: urlGlow > 0.2 ? botColor.yellow : botColor.ink,
                  border: `3px solid ${botColor.ink}`,
                  boxShadow: wildShadow(4),
                  padding: "12px 28px",
                  fontFamily: botFont.mono,
                  fontSize: 24,
                  fontWeight: 900,
                  letterSpacing: 0.6,
                }}
              >
                cli.rexai.top ↗
              </div>
              <div
                style={{
                  background: botColor.panel,
                  color: botColor.ink,
                  border: `3px solid ${botColor.ink}`,
                  boxShadow: wildShadow(4),
                  padding: "12px 24px",
                  fontFamily: botFont.mono,
                  fontSize: 21,
                  fontWeight: 800,
                  letterSpacing: 0.4,
                }}
              >
                github.com/rexleimo/aios
              </div>
            </div>
          </div>
        </div>
      </WildStage>
      <BilingualCaptions cues={captions} />
    </>
  );
};
