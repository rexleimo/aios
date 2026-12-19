import React from "react";
import { Easing, interpolate } from "remotion";
import { botColor, botFont, wildSpring } from "../theme";
import type { BotSceneProps } from "../timeline";
import { BilingualCaptions } from "../ui/captions";
import { WildCard, WildTag, WildTerminal, WildWindow } from "../ui/editorial";
import botHomeShot from "../ui/shots/bot-home.png";
import { WildStage } from "../ui/stage";

const DISPATCH_STEPS = [
  { num: "01", title: "挂上文件", desc: "src/auth/token-refresh.ts · test spec" },
  { num: "02", title: "选中执行器", desc: "Assign task · Codex / Claude Code" },
  { num: "03", title: "派发真实任务", desc: "一键发送 → 独立工作树立即开工" },
];

export const DesktopScene: React.FC<BotSceneProps> = ({ localFrame, durationInFrames, captions }) => {
  const cue2 = captions[1]?.from ?? 164;

  const railT = interpolate(localFrame, [24, 58, cue2 - 14, cue2], [0, 1, 1, 0], {
    extrapolateLeft: "clamp",
    extrapolateRight: "clamp",
    easing: Easing.inOut(Easing.cubic),
  });
  const composerT = interpolate(localFrame, [cue2 - 8, cue2 + 28], [0, 1], {
    extrapolateLeft: "clamp",
    extrapolateRight: "clamp",
    easing: Easing.inOut(Easing.cubic),
  });

  // Wide full-frame entrance -> gentle rail nod -> smooth zoom into Ask a question..composer (cleanly below headline)
  const zoom = composerT > 0.01 ? interpolate(composerT, [0, 1], [1.0, 1.6]) : interpolate(railT, [0, 1], [1.0, 1.15]);
  const cx = composerT > 0.01 ? interpolate(composerT, [0, 1], [0.5, 0.57]) : interpolate(railT, [0, 1], [0.5, 0.22]);
  const cy = composerT > 0.01 ? interpolate(composerT, [0, 1], [0.5, 0.91]) : interpolate(railT, [0, 1], [0.5, 0.31]);

  const winEnter = wildSpring(localFrame, 30, 0);
  const stepsIn = wildSpring(localFrame, 30, cue2 - 2);

  return (
    <>
      <WildStage
        localFrame={localFrame}
        durationInFrames={durationInFrames}
        index="03"
        section="AIOS DESKTOP & LOCAL BOT"
        status="BOT ONLINE · LOCAL WORKSPACE"
        statusBg={botColor.greenSoft}
        statusFg={botColor.green}
      >
        <div
          style={{
            flex: 1,
            display: "flex",
            alignItems: "center",
            justifyContent: "space-between",
            gap: 36,
            boxSizing: "border-box",
          }}
        >
          {/* Left editorial + callout column */}
          <div
            style={{
              width: 582,
              height: 758,
              display: "flex",
              flexDirection: "column",
              justifyContent: "space-between",
              flexShrink: 0,
            }}
          >
            <div style={{ display: "flex", flexDirection: "column", gap: 16 }}>
              <div style={{ display: "flex", alignItems: "center", gap: 12 }}>
                <WildTerminal
                  title="launch"
                  shadow={3}
                  padding="6px 14px"
                  style={{ display: "inline-block" }}
                >
                  <span style={{ fontSize: 18, fontWeight: 800, color: botColor.yellow }}>$ aios</span>
                </WildTerminal>
                <WildTag label="NEW DESKTOP APP" bg={botColor.yellow} />
              </div>

              <h2
                style={{
                  margin: "4px 0 0",
                  fontFamily: botFont.display,
                  fontSize: 48,
                  fontWeight: 900,
                  lineHeight: 1.2,
                  color: botColor.ink,
                }}
              >
                打开 AIOS 桌面端，
                <br />
                一个工作台
                <span
                  style={{
                    backgroundImage: `linear-gradient(transparent 62%, ${botColor.yellow} 62%)`,
                    padding: "0 4px",
                  }}
                >
                  统一调度
                </span>
              </h2>
            </div>

            {/* Cue 1 rail overview card */}
            <WildCard
              bg={localFrame < cue2 ? botColor.highlight : botColor.panel}
              borderWidth={3}
              shadow={localFrame < cue2 ? 6 : 4}
              padding="16px 20px"
            >
              <div
                style={{
                  display: "flex",
                  alignItems: "center",
                  justifyContent: "space-between",
                  marginBottom: 8,
                }}
              >
                <span style={{ fontFamily: botFont.mono, fontSize: 13, fontWeight: 900, color: botColor.ink }}>
                  LEFT RAIL · 工作台导航
                </span>
                <span
                  style={{
                    background: botColor.yellow,
                    border: `2px solid ${botColor.ink}`,
                    fontFamily: botFont.mono,
                    fontSize: 11,
                    fontWeight: 800,
                    padding: "2px 6px",
                  }}
                >
                  INBOX 3
                </span>
              </div>
              <div style={{ fontSize: 20, fontWeight: 800, color: botColor.ink }}>
                新对话 · 收件箱 · 定时提醒 · 插件
              </div>
              <div style={{ marginTop: 4, fontSize: 15, color: botColor.muted, fontFamily: botFont.mono }}>
                New chat / Inbox / Automations / Plugins
              </div>
            </WildCard>

            {/* Cue 2 dispatch steps */}
            <div
              style={{
                display: "flex",
                flexDirection: "column",
                gap: 12,
                opacity: 0.45 + Math.min(1, stepsIn) * 0.55,
              }}
            >
              {DISPATCH_STEPS.map((step, i) => {
                const isLit = localFrame >= cue2 + i * 26;
                return (
                  <WildCard
                    key={step.num}
                    bg={isLit ? (i === 2 ? botColor.yellow : botColor.bg) : botColor.panel}
                    borderWidth={isLit ? 3 : 2}
                    shadow={isLit ? 6 : 3}
                    padding="14px 18px"
                    style={{ display: "flex", alignItems: "center", gap: 16 }}
                  >
                    <span
                      style={{
                        background: botColor.ink,
                        color: botColor.yellow,
                        fontFamily: botFont.mono,
                        fontSize: 15,
                        fontWeight: 900,
                        padding: "6px 10px",
                        flexShrink: 0,
                      }}
                    >
                      {step.num}
                    </span>
                    <div>
                      <div style={{ fontSize: 22, fontWeight: 900, color: botColor.ink, lineHeight: 1.15 }}>
                        {step.title}
                      </div>
                      <div
                        style={{
                          marginTop: 4,
                          fontFamily: botFont.mono,
                          fontSize: 14,
                          color: isLit && i === 2 ? botColor.ink : botColor.muted,
                          fontWeight: 600,
                        }}
                      >
                        {step.desc}
                      </div>
                    </div>
                  </WildCard>
                );
              })}
            </div>
          </div>

          {/* Right hero WildWindow with exact 16:10 viewport (1162x726 -> 1.6005 == 2880/1800) */}
          <div
            style={{
              width: 1168,
              height: 762,
              flexShrink: 0,
              transform: `translateY(${(1 - winEnter) * 20}px)`,
              opacity: Math.min(1, winEnter * 1.4),
            }}
          >
            <WildWindow
              title="AIOS Desktop · harness-cli · New chat"
              src={botHomeShot}
              srcW={2880}
              srcH={1800}
              focus={{ cx, cy, zoom }}
              badge={localFrame >= cue2 ? "COMPOSER FOCUS" : "FULL WORKBENCH"}
              badgeBg={localFrame >= cue2 ? botColor.yellow : botColor.panel}
              shadow={8}
              style={{ width: "100%", height: "100%" }}
              highlights={[
                {
                  x: 0.008,
                  y: 0.075,
                  w: 0.141,
                  h: 0.185,
                  color: botColor.yellow,
                  opacity: railT,
                  label: "新对话 · 收件箱 · 定时 · 插件",
                },
                {
                  x: 0.322,
                  y: 0.78,
                  w: 0.515,
                  h: 0.182,
                  color: botColor.yellow,
                  opacity: composerT,
                  label: "挂文件 · 选 Codex · 直接派发",
                },
              ]}
            />
          </div>
        </div>
      </WildStage>
      <BilingualCaptions cues={captions} />
    </>
  );
};
