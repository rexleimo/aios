import React from "react";
import { interpolate } from "remotion";
import { botColor, botFont, wildShadow, wildSpring } from "../theme";
import type { BotSceneProps } from "../timeline";
import { BilingualCaptions } from "../ui/captions";
import { WildCard, WildTag, WildWindow } from "../ui/editorial";
import resourcesShot from "../ui/shots/resources.png";
import { WildStage } from "../ui/stage";

// Exact pixel crop measured on 1440x900 resources.png:
// - sidebar vertical border ends at x=211 -> start x=224 (100% hides AIOS Pro)
// - clipped "Installation point ve" badge starts at x=1260 -> end x=1258 (100% removes clipped text)
const RESOURCES_CROP = { x: 224, y: 116, w: 1034, h: 776 };

export const StackScene: React.FC<BotSceneProps> = ({ localFrame, durationInFrames, captions }) => {
  const cue2 = captions[1]?.from ?? 177;

  const winEnter = wildSpring(localFrame, 30, 0);
  const localPop = wildSpring(localFrame, 30, cue2 - 4);
  const zoom = 1.0;
  const cx = 0.5;
  const cy = 0.5;
  const highlightOp = interpolate(localFrame, [cue2 - 12, cue2], [0.92, 0], {
    extrapolateLeft: "clamp",
    extrapolateRight: "clamp",
  });

  const cardAIn = wildSpring(localFrame, 30, 8);
  const cardBIn = wildSpring(localFrame, 30, 18);

  return (
    <>
      <WildStage
        localFrame={localFrame}
        durationInFrames={durationInFrames}
        index="05"
        section="LOCAL CONTROL STACK"
        status="87 MCP CONFIGS · 100% ON-DISK"
        statusBg={botColor.highlight}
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
          {/* Left hero WildWindow: real resources.png cropped past sidebar & right clipped edge */}
          <div
            style={{
              width: 986,
              height: 776,
              flexShrink: 0,
              opacity: Math.min(1, winEnter * 1.4),
              transform: `translateY(${(1 - winEnter) * 20}px)`,
            }}
          >
            <WildWindow
              title="AIOS · Resources · MCP / Skills / Subagents"
              src={resourcesShot}
              srcW={1440}
              srcH={900}
              crop={RESOURCES_CROP}
              focus={{ cx, cy, zoom }}
              badge="87 MCP CONFIGS"
              badgeBg={botColor.yellow}
              shadow={8}
              style={{ width: "100%", height: "100%" }}
              highlights={[
                {
                  x: 0.006,
                  y: 0.068,
                  w: 0.988,
                  h: 0.33,
                  color: botColor.yellow,
                  opacity: highlightOp,
                  label: "MCP · Skills · 87 配置统一纳管",
                  labelAlign: "right",
                  labelOffsetY: -25,
                },
              ]}
            />
          </div>

          {/* Right asymmetric Neo-Brutalist Bento stack */}
          <div
            style={{
              flex: 1,
              height: 776,
              display: "flex",
              flexDirection: "column",
              justifyContent: "space-between",
              minWidth: 0,
            }}
          >
            <div>
              <WildTag label="EXTENSION & PRIVACY" bg={botColor.panel} />
              <h2
                style={{
                  margin: "14px 0 0",
                  fontFamily: botFont.display,
                  fontSize: 48,
                  fontWeight: 900,
                  lineHeight: 1.18,
                  color: botColor.ink,
                }}
              >
                本地统一扩展，
                <br />
                <span
                  style={{
                    backgroundImage: `linear-gradient(transparent 62%, ${botColor.yellow} 62%)`,
                    padding: "0 4px",
                  }}
                >
                  数据留在本机
                </span>
              </h2>
            </div>

            <div style={{ display: "flex", flexDirection: "column", gap: 18 }}>
              {/* Card A: permission-checked plugins */}
              <div style={{ opacity: Math.min(1, cardAIn * 1.4), transform: `translateX(${(1 - cardAIn) * 20}px)` }}>
                <WildCard bg={botColor.bg} borderWidth={3} shadow={6} padding="20px 24px">
                  <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", marginBottom: 8 }}>
                    <span style={{ fontSize: 26, fontWeight: 900, color: botColor.ink }}>插件与权限校验</span>
                    <WildTag label="SHA-256" bg={botColor.panel} style={{ fontSize: 12, padding: "4px 8px" }} />
                  </div>
                  <div style={{ fontSize: 18, fontWeight: 600, color: botColor.muted, lineHeight: 1.4 }}>
                    SHA-256 摘要固定 · 显式权限列表
                  </div>
                  <div style={{ marginTop: 6, fontFamily: botFont.mono, fontSize: 14, color: botColor.navy, fontWeight: 700 }}>
                    permission-checked plugins · opt-in grants
                  </div>
                </WildCard>
              </div>

              {/* Card B: Automations & autostart */}
              <div style={{ opacity: Math.min(1, cardBIn * 1.4), transform: `translateX(${(1 - cardBIn) * 20}px)` }}>
                <WildCard bg={botColor.panel} borderWidth={3} shadow={6} padding="20px 24px">
                  <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", marginBottom: 8 }}>
                    <span style={{ fontSize: 26, fontWeight: 900, color: botColor.ink }}>定时提醒与后台自启</span>
                    <WildTag label="AUTOSTART" bg={botColor.highlight} style={{ fontSize: 12, padding: "4px 8px" }} />
                  </div>
                  <div style={{ fontSize: 18, fontWeight: 600, color: botColor.muted, lineHeight: 1.4 }}>
                    autostart · 登录后台恢复提醒与巡检
                  </div>
                  <div style={{ marginTop: 6, fontFamily: botFont.mono, fontSize: 14, color: botColor.green, fontWeight: 700 }}>
                    local scheduler · zero cloud daemon
                  </div>
                </WildCard>
              </div>

              {/* Card C: Iconic bold solid #FFD43B 100% LOCAL card (pops hard on Cue 2) */}
              <div
                style={{
                  transform: `scale(${localFrame >= cue2 ? 0.96 + localPop * 0.04 : 0.98})`,
                }}
              >
                <WildCard
                  bg={botColor.yellow}
                  borderWidth={3}
                  shadow={localFrame >= cue2 ? 8 : 4}
                  padding="26px 28px"
                  style={{
                    boxShadow: localFrame >= cue2 ? wildShadow(10) : wildShadow(4),
                  }}
                >
                  <div
                    style={{
                      display: "flex",
                      alignItems: "center",
                      justifyContent: "space-between",
                      marginBottom: 12,
                    }}
                  >
                    <span
                      style={{
                        fontFamily: botFont.mono,
                        fontSize: 48,
                        fontWeight: 900,
                        letterSpacing: 1,
                        lineHeight: 1,
                        color: botColor.ink,
                      }}
                    >
                      100% LOCAL
                    </span>
                    <span
                      style={{
                        background: botColor.ink,
                        color: botColor.yellow,
                        fontFamily: botFont.mono,
                        fontSize: 13,
                        fontWeight: 900,
                        padding: "6px 10px",
                      }}
                    >
                      ON-DISK
                    </span>
                  </div>
                  <div style={{ fontSize: 23, fontWeight: 900, color: botColor.ink, lineHeight: 1.35 }}>
                    记忆 · 日志 · 密钥全留本机磁盘 · 零云端锁定
                  </div>
                  <div style={{ marginTop: 16, display: "flex", gap: 10 }}>
                    {["NO UPLOAD", "NO LOCK-IN", "YOUR KEYS"].map((pill) => (
                      <span
                        key={pill}
                        style={{
                          background: botColor.bg,
                          color: botColor.ink,
                          border: `2px solid ${botColor.ink}`,
                          fontFamily: botFont.mono,
                          fontSize: 13,
                          fontWeight: 800,
                          padding: "5px 10px",
                        }}
                      >
                        {pill}
                      </span>
                    ))}
                  </div>
                </WildCard>
              </div>
            </div>
          </div>
        </div>
      </WildStage>
      <BilingualCaptions cues={captions} />
    </>
  );
};
