import React from "react";
import { Composition } from "remotion";
import { BotPromoVideo } from "./components/bot-promo/BotPromoVideo";
import {
  BOT_COMPOSITION_ID,
  BOT_FPS,
  BOT_HEIGHT,
  BOT_TOTAL_FRAMES,
  BOT_WIDTH,
} from "./components/bot-promo/timeline";
import { PromoVideo } from "./PromoVideo";
import { COMPOSITION_ID, FPS, HEIGHT, TOTAL_FRAMES, WIDTH } from "./timeline";

export const RemotionRoot: React.FC = () => {
  return (
    <>
      <Composition
        id={COMPOSITION_ID}
        component={PromoVideo}
        durationInFrames={TOTAL_FRAMES}
        fps={FPS}
        width={WIDTH}
        height={HEIGHT}
      />
      <Composition
        id={BOT_COMPOSITION_ID}
        component={BotPromoVideo}
        durationInFrames={BOT_TOTAL_FRAMES}
        fps={BOT_FPS}
        width={BOT_WIDTH}
        height={BOT_HEIGHT}
      />
    </>
  );
};
