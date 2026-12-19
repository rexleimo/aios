import React from "react";
import { Easing, interpolate } from "remotion";
import { botColor, botFont, wildShadow, wildSpring } from "../theme";
import type { BotSceneProps } from "../timeline";
import { BilingualCaptions } from "../ui/captions";
import { HazardBanner, WildCard, WildStamp, WildTag, WildTerminal } from "../ui/editorial";
import { WildStage } from "../ui/stage";

interface CliCardSpec {
  id: string;
  name: string;
  plan: string;
  accent: string;
  prompt: string;
  reply: string;
  delay: number;
}

const CLI_CARDS: CliCardSpec[] = [
  {
    id: "codex",
    name: "Codex",
    plan: "SUBSCRIPTION #1",
    accent: botColor.navy,
    prompt: "$ codex \"refactor token refresh\"",
    reply: "> ctx: 4 files read · local only",
    delay: 2,
  },
  {
    id: "claude",
    name: "Claude Code",
    plan: "SUBSCRIPTION #2",
    accent: botColor.amber,
    prompt: "$ claude \"add retry tests\"",
    reply: "> ctx: ? unknown project state",
    delay: 8,
  },
  {
    id: "gemini",
    name: "Gemini CLI",
    plan: "SUBSCRIPTION #3",
    accent: botColor.green,
    prompt: "$ gemini \"review backoff diff\"",
    reply: "> ctx: ? no prior session found",
    delay: 14,
  },
];

export const HookScene: React.FC<BotSceneProps> = ({ localFrame, durationInFrames, captions }) => {
  const cue2 = captions[1]?.from ?? 138;
  const wipedT = wildSpring(localFrame, 30, cue2 - 4);
  const wipedOp = interpolate(localFrame, [cue2 - 4, cue2 + 4], [0, 1], {
    extrapolateLeft: "clamp",
    extrapolateRight: "clamp",
  });
  const cardShake =
    localFrame >= cue2 && localFrame < cue2 + 16
      ? Math.sin((localFrame - cue2) * 1.9) * interpolate(localFrame, [cue2, cue2 + 16], [7, 0])
      : 0;
  const bannerY = interpolate(wipedT, [0, 1], [34, 0], {
    extrapolateLeft: "clamp",
    extrapolateRight: "clamp",
    easing: Easing.out(Easing.cubic),
  });
  const headIn = wildSpring(localFrame, 30, 0);

  return (
    <>
      <WildStage
        localFrame={localFrame}
        durationInFrames={durationInFrames}
        index="01"
        section="THE PROBLEM · SILOED AGENTS"
        status="3 SUBSCRIPTIONS · 0 SHARED MEMORY"
        statusBg={botColor.crimsonSoft}
        statusFg={botColor.crimson}
      >
        <div
          style={{
            flex: 1,
            display: "flex",
            flexDirection: "column",
            justifyContent: "space-between",
            padding: "26px 8px 18px",
            boxSizing: "border-box",
          }}
        >
          {/* Headline */}
          <div
            style={{
              opacity: Math.min(1, headIn * 1.4),
              transform: `translateY(${(1 - headIn) * 16}px)`,
            }}
          >
            <WildTag label="EVERY AI DEVELOPER, RIGHT NOW" bg={botColor.yellow} />
            <h1
              style={{
                margin: "18px 0 0",
                fontFamily: botFont.display,
                fontSize: 64,
                fontWeight: 900,
                lineHeight: 1.15,
                letterSpacing: -0.5,
                color: botColor.ink,
              }}
            >
              三个付费订阅，
              <span
                style={{
                  backgroundImage: `linear-gradient(transparent 62%, ${botColor.yellow} 62%)`,
                  padding: "0 6px",
                }}
              >
                三个信息孤岛
              </span>
              。
            </h1>
          </div>

          {/* 3 CLI cards + broken dashed connectors */}
          <div
            style={{
              position: "relative",
              display: "flex",
              alignItems: "center",
              justifyContent: "space-between",
              gap: 0,
              marginTop: 14,
              transform: `translateX(${cardShake}px)`,
            }}
          >
            {CLI_CARDS.map((card, idx) => {
              const enter = wildSpring(localFrame, 30, card.delay);
              const isWiped = localFrame >= cue2;
              return (
                <React.Fragment key={card.id}>
                  <div
                    style={{
                      width: 520,
                      opacity: Math.min(1, enter * 1.5),
                      transform: `translateY(${(1 - enter) * 26}px)`,
                    }}
                  >
                    <WildCard
                      bg={isWiped ? botColor.panel : botColor.bg}
                      borderWidth={3}
                      shadow={8}
                      padding="22px 24px"
                    >
                      <div
                        style={{
                          display: "flex",
                          alignItems: "center",
                          justifyContent: "space-between",
                          marginBottom: 14,
                        }}
                      >
                        <div style={{ display: "flex", alignItems: "center", gap: 12 }}>
                          <span
                            style={{
                              width: 14,
                              height: 14,
                              background: card.accent,
                              border: `2px solid ${botColor.ink}`,
                              display: "inline-block",
                            }}
                          />
                          <span
                            style={{
                              fontFamily: botFont.display,
                              fontSize: 32,
                              fontWeight: 900,
                              color: botColor.ink,
                            }}
                          >
                            {card.name}
                          </span>
                        </div>
                        <span
                          style={{
                            fontFamily: botFont.mono,
                            fontSize: 12,
                            fontWeight: 800,
                            background: botColor.panel,
                            border: `2px solid ${botColor.ink}`,
                            padding: "4px 8px",
                            color: botColor.muted,
                          }}
                        >
                          {card.plan}
                        </span>
                      </div>

                      <WildTerminal
                        title={`${card.id}-session`}
                        badge={isWiped ? "WIPED" : "ISOLATED"}
                        badgeBg={isWiped ? botColor.crimson : botColor.highlight}
                        badgeFg={isWiped ? botColor.bg : botColor.ink}
                        shadow={4}
                        padding="16px 16px"
                      >
                        <div style={{ fontSize: 16, color: botColor.yellow, lineHeight: 1.55 }}>{card.prompt}</div>
                        <div
                          style={{
                            marginTop: 8,
                            fontSize: 15,
                            color: isWiped ? "#FCA5A5" : botColor.terminalMuted,
                            lineHeight: 1.5,
                          }}
                        >
                          {isWiped ? "> ! context reset — explain repo again" : card.reply}
                        </div>
                      </WildTerminal>

                      <div
                        style={{
                          marginTop: 14,
                          display: "flex",
                          alignItems: "center",
                          justifyContent: "space-between",
                          fontFamily: botFont.mono,
                          fontSize: 14,
                          fontWeight: 700,
                          color: isWiped ? botColor.crimson : botColor.muted,
                        }}
                      >
                        <span>MEMORY: LOCAL ONLY</span>
                        <span>{isWiped ? "× LOST" : "● SILOED"}</span>
                      </div>
                    </WildCard>
                  </div>

                  {idx < CLI_CARDS.length - 1 ? (
                    <div
                      style={{
                        width: 108,
                        display: "flex",
                        flexDirection: "column",
                        alignItems: "center",
                        justifyContent: "center",
                        gap: 8,
                        flexShrink: 0,
                      }}
                    >
                      <div
                        style={{
                          width: "100%",
                          borderTop: `4px dashed ${botColor.crimson}`,
                        }}
                      />
                      <div
                        style={{
                          background: botColor.crimson,
                          color: botColor.bg,
                          border: `2px solid ${botColor.ink}`,
                          boxShadow: wildShadow(3),
                          fontFamily: botFont.mono,
                          fontSize: 11,
                          fontWeight: 900,
                          letterSpacing: 0.6,
                          padding: "4px 6px",
                          textAlign: "center",
                          lineHeight: 1.2,
                        }}
                      >
                        × NO
                        <br />
                        SHARED
                        <br />
                        MEMORY
                      </div>
                      <div
                        style={{
                          width: "100%",
                          borderTop: `4px dashed ${botColor.crimson}`,
                        }}
                      />
                    </div>
                  ) : null}
                </React.Fragment>
              );
            })}

            {/* Slapped CONTEXT WIPED brutalist stamp on Cue 2 */}
            <div
              style={{
                position: "absolute",
                left: "50%",
                top: "50%",
                transform: `translate(-50%, -50%) scale(${0.7 + wipedT * 0.36})`,
                opacity: wipedOp,
                zIndex: 20,
                pointerEvents: "none",
              }}
            >
              <WildStamp
                label="CONTEXT WIPED"
                bg={botColor.crimson}
                fg={botColor.yellow}
                border={botColor.ink}
                rotate={-7}
                fontSize={56}
                style={{ padding: "18px 38px", borderWidth: 5, boxShadow: wildShadow(10) }}
              />
            </div>
          </div>

          {/* Bottom hazard banner */}
          <div
            style={{
              opacity: wipedOp,
              transform: `translateY(${bannerY}px)`,
              marginBottom: 4,
            }}
          >
            <HazardBanner>
              每次切换 = 上下文清零，从头再讲一遍
              <span
                style={{
                  marginLeft: 18,
                  fontFamily: botFont.mono,
                  fontSize: 18,
                  color: botColor.bg,
                  opacity: 0.86,
                }}
              >
                // REPEAT YOURSELF ON EVERY TOOL SWITCH
              </span>
            </HazardBanner>
          </div>
        </div>
      </WildStage>
      <BilingualCaptions cues={captions} />
    </>
  );
};
