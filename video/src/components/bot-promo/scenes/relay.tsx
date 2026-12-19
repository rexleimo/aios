import React from "react";
import { Easing, interpolate } from "remotion";
import { botColor, botFont, wildShadow, wildSpring } from "../theme";
import type { BotSceneProps } from "../timeline";
import { BilingualCaptions } from "../ui/captions";
import { WildTag, WildTerminal, WildWindow } from "../ui/editorial";
import memoryShot from "../ui/shots/memory.png";
import toolsShot from "../ui/shots/tools.png";
import { WildStage } from "../ui/stage";

// Exact pixel crops measured on 1440x900 shots: sidebar ends at x=211, Diagnostics bar ends at y=97.
// Starting at x=224 mathematically removes the AIOS Pro card from every frame.
const TOOLS_CROP = { x: 224, y: 112, w: 1206, h: 784 };
const MEMORY_CROP = { x: 224, y: 112, w: 1216, h: 784 };

const RELAY_STEPS = ["Codex", "Claude Code", "Gemini CLI"];

export const RelayScene: React.FC<BotSceneProps> = ({ localFrame, durationInFrames, captions }) => {
  const cue2 = captions[1]?.from ?? 102;
  const cue3 = captions[2]?.from ?? 238;

  const ribbonIn = wildSpring(localFrame, 30, cue2 - 2);
  const memFocusT = interpolate(localFrame, [cue3 - 10, cue3 + 22], [0, 1], {
    extrapolateLeft: "clamp",
    extrapolateRight: "clamp",
    easing: Easing.inOut(Easing.cubic),
  });
  const toolsZoom = interpolate(localFrame, [0, cue2], [1.0, 1.07], {
    extrapolateLeft: "clamp",
    extrapolateRight: "clamp",
    easing: Easing.out(Easing.cubic),
  });
  const memZoom = interpolate(memFocusT, [0, 1], [1.0, 1.0]);
  const memCx = 0.5;
  const memCy = 0.5;

  const toolsHighlightOp = interpolate(localFrame, [cue2 - 8, cue2], [0.95, 0], {
    extrapolateLeft: "clamp",
    extrapolateRight: "clamp",
  });

  const toolsEnter = wildSpring(localFrame, 30, 0);
  const memEnter = wildSpring(localFrame, 30, 8);
  const ribbonOp = interpolate(localFrame, [cue2 - 4, cue2 + 4], [0, 1], {
    extrapolateLeft: "clamp",
    extrapolateRight: "clamp",
  });

  const activeRelayIdx =
    localFrame < cue2
      ? 0
      : Math.min(2, Math.floor(interpolate(localFrame, [cue2, cue3], [0, 2.99], { extrapolateRight: "clamp" })));

  const toolsInFront = localFrame < cue3 - 6;

  return (
    <>
      <WildStage
        localFrame={localFrame}
        durationInFrames={durationInFrames}
        index="02"
        section="ZERO-MIGRATION RELAY"
        status="10 CLIENTS SYNCED · CONTEXTDB READY"
        statusBg={botColor.highlight}
      >
        <div
          style={{
            flex: 1,
            display: "flex",
            flexDirection: "column",
            gap: 10,
            paddingTop: 2,
            boxSizing: "border-box",
          }}
        >
          {/* Compact top header row */}
          <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", gap: 24 }}>
            <div style={{ display: "flex", alignItems: "center", gap: 18 }}>
              <h2
                style={{
                  margin: 0,
                  fontFamily: botFont.display,
                  fontSize: 48,
                  fontWeight: 900,
                  color: botColor.ink,
                  lineHeight: 1.1,
                }}
              >
                不用放弃
                <span
                  style={{
                    backgroundImage: `linear-gradient(transparent 62%, ${botColor.yellow} 62%)`,
                    padding: "0 4px",
                  }}
                >
                  老工具
                </span>
              </h2>
              <WildTag label="KEEP YOUR CLIS" bg={botColor.yellow} />
            </div>

            <WildTerminal
              title="terminal · setup"
              badge="LIVE"
              badgeBg={botColor.green}
              badgeFg={botColor.bg}
              shadow={4}
              padding="8px 16px"
              style={{ width: 690 }}
            >
              <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", gap: 16 }}>
                <span style={{ fontSize: 18, fontWeight: 700, color: botColor.yellow }}>$ aios init --all</span>
                <span style={{ fontSize: 15, color: "#86EFAC", fontWeight: 700 }}>
                  ✓ 10 clients synced · ContextDB ready
                </span>
              </div>
            </WildTerminal>
          </div>

          {/* Dedicated header gap row for the animated yellow relay ribbon (never overlaps memory.png) */}
          <div
            style={{
              height: 52,
              display: "flex",
              alignItems: "center",
              justifyContent: "center",
              flexShrink: 0,
            }}
          >
            <div
              style={{
                transform: `translateY(${(1 - ribbonIn) * -18}px) scale(${0.94 + ribbonIn * 0.06})`,
                opacity: ribbonOp,
                background: botColor.yellow,
                border: `3px solid ${botColor.ink}`,
                boxShadow: wildShadow(4),
                padding: "5px 18px",
                display: "flex",
                alignItems: "center",
                gap: 12,
              }}
            >
              <span
                style={{
                  fontFamily: botFont.mono,
                  fontSize: 12,
                  fontWeight: 900,
                  background: botColor.ink,
                  color: botColor.yellow,
                  padding: "3px 8px",
                  letterSpacing: 1,
                }}
              >
                RELAY
              </span>
              {RELAY_STEPS.map((name, idx) => {
                const isActive = idx === activeRelayIdx;
                return (
                  <React.Fragment key={name}>
                    <span
                      style={{
                        fontFamily: botFont.mono,
                        fontSize: 18,
                        fontWeight: 900,
                        padding: "3px 12px",
                        border: `2px solid ${botColor.ink}`,
                        background: isActive ? botColor.ink : botColor.bg,
                        color: isActive ? botColor.yellow : botColor.ink,
                        whiteSpace: "nowrap",
                      }}
                    >
                      {name}
                    </span>
                    {idx < RELAY_STEPS.length - 1 ? (
                      <span
                        style={{
                          fontFamily: botFont.mono,
                          fontSize: 22,
                          fontWeight: 900,
                          color: botColor.ink,
                        }}
                      >
                        →
                      </span>
                    ) : null}
                  </React.Fragment>
                );
              })}
            </div>
          </div>

          {/* Two overlapping aspect-matched WildWindow frames (934x584 viewport -> ratio 1.599) */}
          <div style={{ position: "relative", flex: 1, minHeight: 626 }}>
            {/* Left window: real tools.png */}
            <div
              style={{
                position: "absolute",
                left: 0,
                top: 0,
                width: 924,
                height: 626,
                zIndex: toolsInFront ? 12 : 4,
                opacity: toolsInFront ? Math.min(1, toolsEnter * 1.4) : 0.72,
                transform: `translateY(${(1 - toolsEnter) * 24 + (toolsInFront ? 0 : 10)}px)`,
              }}
            >
              <WildWindow
                title="AIOS · Agent clients (10 synced)"
                src={toolsShot}
                srcW={1440}
                srcH={900}
                crop={TOOLS_CROP}
                focus={{ cx: 0.45, cy: 0.36, zoom: toolsZoom }}
                badge="KEEP YOUR CLIS"
                badgeBg={toolsInFront ? botColor.yellow : botColor.panel}
                shadow={toolsInFront ? 8 : 4}
                style={{ width: "100%", height: "100%" }}
                highlights={[
                  {
                    x: 0.015,
                    y: 0.176,
                    w: 0.555,
                    h: 0.251,
                    color: botColor.yellow,
                    opacity: toolsHighlightOp,
                    label: "CLAUDE · CODEX · GEMINI",
                    labelAlign: "right",
                    labelOffsetY: -21,
                  },
                ]}
              />
            </div>

            {/* Right window: real memory.png */}
            <div
              style={{
                position: "absolute",
                right: 0,
                top: 0,
                width: 924,
                height: 626,
                zIndex: toolsInFront ? 5 : 14,
                opacity: toolsInFront ? Math.min(0.84, memEnter) : 1,
                transform: `translateY(${(1 - memEnter) * 24 + (toolsInFront ? 10 : 0)}px)`,
              }}
            >
              <WildWindow
                title="AIOS · Project memory (ContextDB)"
                src={memoryShot}
                srcW={1440}
                srcH={900}
                crop={MEMORY_CROP}
                focus={{ cx: memCx, cy: memCy, zoom: memZoom }}
                badge="1,013 LOCAL MEMORIES"
                badgeBg={toolsInFront ? botColor.panel : botColor.yellow}
                shadow={toolsInFront ? 4 : 8}
                style={{ width: "100%", height: "100%" }}
                highlights={[
                  {
                    x: 0.01,
                    y: 0.052,
                    w: 0.596,
                    h: 0.116,
                    color: botColor.yellow,
                    opacity: memFocusT,
                    label: "1,013 条本地记忆 · 自动接力",
                    labelAlign: "right",
                    labelOffsetY: -25,
                  },
                ]}
              />
            </div>
          </div>
        </div>
      </WildStage>
      <BilingualCaptions cues={captions} />
    </>
  );
};
