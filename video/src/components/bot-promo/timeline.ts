import timelineData from "./timeline.json";

export interface BotCaption {
  from: number;
  to: number;
  text: string;
  en: string;
  audioStartSec: number;
  audioSeconds: number;
  audioFile: string;
}

export interface BotSceneDescriptor {
  id: string;
  label: string;
  preview: boolean;
  frames: number;
  from: number;
  captions: BotCaption[];
}

export interface BotSceneProps {
  localFrame: number;
  durationInFrames: number;
  captions: BotCaption[];
}

export const BOT_FPS = timelineData.fps;
export const BOT_WIDTH = timelineData.width;
export const BOT_HEIGHT = timelineData.height;
export const BOT_COMPOSITION_ID = timelineData.compositionId;

let offset = 0;
export const BOT_SCENES: BotSceneDescriptor[] = timelineData.scenes.map((scene) => {
  const entry: BotSceneDescriptor = {
    ...scene,
    from: offset,
  };
  offset += scene.frames;
  return entry;
});

export const BOT_TOTAL_FRAMES = offset;
