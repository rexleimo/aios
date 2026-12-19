import React from "react";
import { AbsoluteFill, Sequence, useCurrentFrame } from "remotion";
import { ApprovalScene } from "./scenes/approval";
import { CloseScene } from "./scenes/close";
import { DesktopScene } from "./scenes/desktop";
import { HookScene } from "./scenes/hook";
import { RelayScene } from "./scenes/relay";
import { StackScene } from "./scenes/stack";
import { botColor } from "./theme";
import { BOT_SCENES, BOT_TOTAL_FRAMES, type BotSceneDescriptor, type BotSceneProps } from "./timeline";

// 场景注册表：顺序必须与 timeline.json 完全一致，bot-timeline.test.mjs 会校验此顺序。
const SCENE_BY_ID: Record<string, React.FC<BotSceneProps>> = {
  hook: HookScene,
  relay: RelayScene,
  desktop: DesktopScene,
  approval: ApprovalScene,
  stack: StackScene,
  close: CloseScene,
};

const SceneHost: React.FC<{ scene: BotSceneDescriptor }> = ({ scene }) => {
  const Comp = SCENE_BY_ID[scene.id];
  const localFrame = useCurrentFrame();
  return <Comp localFrame={localFrame} durationInFrames={scene.frames} captions={scene.captions} />;
};

export const BotPromoVideo: React.FC = () => {
  const frame = useCurrentFrame();
  const progress = Math.min(1, Math.max(0, frame / Math.max(1, BOT_TOTAL_FRAMES - 1)));

  return (
    <AbsoluteFill style={{ background: botColor.bg }}>
      {BOT_SCENES.map((scene) => (
        <Sequence key={scene.id} from={scene.from} durationInFrames={scene.frames} name={scene.id}>
          <SceneHost scene={scene} />
        </Sequence>
      ))}
      <div
        style={{
          position: "absolute",
          left: 0,
          right: 0,
          bottom: 0,
          height: 6,
          background: botColor.ink,
        }}
      >
        <div
          style={{
            width: `${progress * 100}%`,
            height: "100%",
            background: botColor.yellow,
          }}
        />
      </div>
    </AbsoluteFill>
  );
};
