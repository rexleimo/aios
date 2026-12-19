import React from "react";
import { Easing, interpolate } from "remotion";
import { botColor, botFont, wildSpring } from "../theme";
import type { BotSceneProps } from "../timeline";
import { BilingualCaptions } from "../ui/captions";
import { WildCard, WildTag, WildTerminal, WildWindow } from "../ui/editorial";
import botApprovalShot from "../ui/shots/bot-approval.png";
import { WildStage } from "../ui/stage";

// Exact pixel crop measured on 2880x1800 bot-approval.png:
// - sidebar vertical divider ends at x=443 -> start x=446 (100% crops off left sidebar)
// - top window header ends at y=123 -> start y=124, end y=1720 (frames full Approval card + Changes diff)
const APPROVAL_CROP = { x: 446, y: 124, w: 2434, h: 1596 };

const SPEC_CARDS = [
  {
    num: "01",
    title: "独立 Git 工作树",
    sub: "Isolated worktree — 不动主分支",
    detail: "run_20261219_a · 变更只落在隔离副本",
  },
  {
    num: "02",
    title: "单次风险审批",
    sub: "Approval required — 拒绝 --yolo",
    detail: "执行测试或高危命令前强制停下确认",
  },
  {
    num: "03",
    title: "Diff 审阅后写回",
    sub: "Review real changes before apply",
    detail: "逐行核对红绿差异，满意后再合并",
  },
];

export const ApprovalScene: React.FC<BotSceneProps> = ({ localFrame, durationInFrames, captions }) => {
  const cue2 = captions[1]?.from ?? 153;
  const diffCue = cue2 + 78;

  const focusT = interpolate(localFrame, [cue2 - 8, cue2 + 28], [0, 1], {
    extrapolateLeft: "clamp",
    extrapolateRight: "clamp",
    easing: Easing.inOut(Easing.cubic),
  });
  const introLean = interpolate(localFrame, [16, 62], [0, 1], {
    extrapolateLeft: "clamp",
    extrapolateRight: "clamp",
    easing: Easing.out(Easing.cubic),
  });

  const zoom = focusT > 0.01 ? interpolate(focusT, [0, 1], [1.03, 1.05]) : interpolate(introLean, [0, 1], [1.0, 1.03]);
  const cx = focusT > 0.01 ? interpolate(focusT, [0, 1], [0.5, 0.52]) : 0.5;
  const cy = focusT > 0.01 ? interpolate(focusT, [0, 1], [0.5, 0.54]) : 0.5;

  const winEnter = wildSpring(localFrame, 30, 0);
  const activeIdx = localFrame < cue2 ? 0 : localFrame < diffCue ? 1 : 2;

  return (
    <>
      <WildStage
        localFrame={localFrame}
        durationInFrames={durationInFrames}
        index="04"
        section="ISOLATED WORKTREE & APPROVAL"
        status="NEEDS YOU · NO --YOLO BY DEFAULT"
        statusBg={botColor.yellow}
        statusFg={botColor.ink}
      >
        <div
          style={{
            flex: 1,
            display: "flex",
            alignItems: "center",
            justifyContent: "space-between",
            gap: 34,
            boxSizing: "border-box",
          }}
        >
          {/* Left hero WildWindow (~64% width, aspect-matched to APPROVAL_CROP 2434x1596 -> ratio 1.525) */}
          <div
            style={{
              width: 1148,
              height: 774,
              flexShrink: 0,
              opacity: Math.min(1, winEnter * 1.4),
              transform: `translateY(${(1 - winEnter) * 18}px)`,
            }}
          >
            <WildWindow
              title="AIOS Desktop · OAuth refresh retry · Awaiting approval"
              src={botApprovalShot}
              srcW={2880}
              srcH={1800}
              crop={APPROVAL_CROP}
              focus={{ cx, cy, zoom }}
              badge={localFrame >= cue2 ? "APPROVAL + DIFF" : "ISOLATED WORKTREE"}
              badgeBg={localFrame >= cue2 ? botColor.yellow : botColor.panel}
              shadow={8}
              style={{ width: "100%", height: "100%" }}
              highlights={[
                {
                  x: 0.06,
                  y: 0.086,
                  w: 0.584,
                  h: 0.352,
                  color: botColor.navy,
                  opacity: localFrame < cue2 ? 0.9 : 0,
                  label: "独立工作树 · Changed files · 2",
                  labelOffsetY: -25,
                },
                {
                  x: 0.062,
                  y: 0.458,
                  w: 0.582,
                  h: 0.236,
                  color: botColor.yellow,
                  opacity: focusT,
                  label: "单次审批 · Approve and run",
                  labelOffsetY: -25,
                },
                {
                  x: 0.666,
                  y: 0.326,
                  w: 0.33,
                  h: 0.668,
                  color: botColor.green,
                  opacity: interpolate(localFrame, [diffCue - 12, diffCue + 10], [0, 0.95], {
                    extrapolateLeft: "clamp",
                    extrapolateRight: "clamp",
                  }),
                  label: "Changes · 真实 Unified Diff",
                  labelOffsetY: -25,
                },
              ]}
            />
          </div>

          {/* Right brutalist vertical spec rail */}
          <div
            style={{
              flex: 1,
              height: 774,
              display: "flex",
              flexDirection: "column",
              justifyContent: "space-between",
              minWidth: 0,
            }}
          >
            <div>
              <WildTag label="SAFETY GATE · 人在回路" bg={botColor.yellow} />
              <h2
                style={{
                  margin: "16px 0 0",
                  fontFamily: botFont.display,
                  fontSize: 48,
                  fontWeight: 900,
                  lineHeight: 1.18,
                  color: botColor.ink,
                }}
              >
                先
                <span
                  style={{
                    backgroundImage: `linear-gradient(transparent 62%, ${botColor.yellow} 62%)`,
                    padding: "0 4px",
                  }}
                >
                  审批
                </span>
                ，再写回
              </h2>
            </div>

            <div style={{ display: "flex", flexDirection: "column", gap: 16 }}>
              {SPEC_CARDS.map((card, i) => {
                const isActive = i === activeIdx;
                const cardBg = isActive ? (i === 1 ? botColor.yellow : botColor.highlight) : botColor.panel;
                return (
                  <WildCard
                    key={card.num}
                    bg={cardBg}
                    borderWidth={isActive ? 3 : 2}
                    shadow={isActive ? 6 : 3}
                    padding="18px 20px"
                  >
                    <div style={{ display: "flex", alignItems: "center", gap: 12, marginBottom: 8 }}>
                      <span
                        style={{
                          background: botColor.ink,
                          color: botColor.yellow,
                          fontFamily: botFont.mono,
                          fontSize: 14,
                          fontWeight: 900,
                          padding: "4px 8px",
                        }}
                      >
                        {card.num}
                      </span>
                      <span style={{ fontSize: 25, fontWeight: 900, color: botColor.ink }}>{card.title}</span>
                    </div>
                    <div
                      style={{
                        fontFamily: botFont.mono,
                        fontSize: 15,
                        fontWeight: 700,
                        color: botColor.ink,
                      }}
                    >
                      {card.sub}
                    </div>
                    <div style={{ marginTop: 6, fontSize: 16, fontWeight: 600, color: botColor.muted }}>
                      {card.detail}
                    </div>
                  </WildCard>
                );
              })}
            </div>

            <WildTerminal
              title="pending check"
              badge="PAUSED"
              badgeBg={botColor.yellow}
              shadow={4}
              padding="12px 16px"
            >
              <div style={{ fontSize: 15, fontWeight: 700, color: botColor.yellow }}>
                $ node --test tests/auth-refresh.test.mjs
              </div>
              <div style={{ marginTop: 5, fontSize: 13, color: botColor.terminalMuted }}>
                waiting for explicit Approve and run · this run only
              </div>
            </WildTerminal>
          </div>
        </div>
      </WildStage>
      <BilingualCaptions cues={captions} />
    </>
  );
};
