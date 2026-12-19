// 16:9 AiosBotPromo 时间线不变量测试：横版画幅、实测音频窗口、双语单行与注册顺序。
import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";

const ROOT = path.resolve(import.meta.dirname, "..");
const PROMO_DIR = path.join(ROOT, "src", "components", "bot-promo");
const timeline = JSON.parse(fs.readFileSync(path.join(PROMO_DIR, "timeline.json"), "utf8"));

const WIDTH = 1920;
const HEIGHT = 1080;
const FPS = 30;
const CAPTION_MAX_PX = 1600;
const ZH_PX = 38.4;
const EN_PX = 20.2;

function emWidth(text) {
  let em = 0;
  for (const ch of text) {
    if (ch === " ") em += 0.3;
    else if (ch.codePointAt(0) > 0x2e80) em += 1;
    else em += 0.55;
  }
  return em;
}

test(`bot-promo 画幅为 ${WIDTH}x${HEIGHT} 横版 @${FPS}fps`, () => {
  assert.equal(timeline.width, WIDTH);
  assert.equal(timeline.height, HEIGHT);
  assert.equal(timeline.fps, FPS);
  assert.ok(timeline.width > timeline.height, "横版必须是宽画面");
});

test("bot-promo 总时长在 60~75 秒之间", () => {
  const frames = timeline.scenes.reduce((sum, s) => sum + s.frames, 0);
  const seconds = frames / timeline.fps;
  assert.equal(frames, timeline.totalFrames);
  assert.ok(seconds >= 60 && seconds <= 75, `总时长 ${seconds.toFixed(2)}s 超出 60~75s`);
});

test("bot-promo 场景帧区间连续、无重叠、无空洞", () => {
  let cursor = 0;
  for (const scene of timeline.scenes) {
    assert.ok(scene.frames > 0, `${scene.id} 帧数必须为正`);
    cursor += scene.frames;
  }
  assert.equal(cursor, timeline.totalFrames);
});

test("bot-promo 每句均含实测音频时长且窗口放得下", () => {
  for (const scene of timeline.scenes) {
    for (const cue of scene.captions) {
      assert.ok(typeof cue.audioSeconds === "number" && cue.audioSeconds > 0, `${scene.id} 缺少实测 audioSeconds`);
      const windowSec = (cue.to - cue.from) / timeline.fps;
      assert.ok(
        windowSec >= cue.audioSeconds,
        `${scene.id} 字幕窗口 ${windowSec.toFixed(2)}s 小于实测音频 ${cue.audioSeconds.toFixed(2)}s`,
      );
    }
  }
});

test("bot-promo 场景 id 唯一且均有对应场景文件", () => {
  const ids = timeline.scenes.map((s) => s.id);
  assert.equal(new Set(ids).size, ids.length, `重复 id: ${ids.join(",")}`);
  for (const id of ids) {
    const file = path.join(PROMO_DIR, "scenes", `${id}.tsx`);
    assert.ok(fs.existsSync(file), `缺少场景文件 ${path.relative(ROOT, file)}`);
  }
});

test("bot-promo 注册表与 timeline.json 顺序一致", () => {
  const source = fs.readFileSync(path.join(PROMO_DIR, "BotPromoVideo.tsx"), "utf8");
  const listed = [...source.matchAll(/^\s{2}([a-z]+): ([A-Z][A-Za-z]+Scene),$/gm)].map((m) => m[1]);
  assert.deepEqual(listed, timeline.scenes.map((s) => s.id));
});

test("bot-promo 字幕无缝铺满每一场", () => {
  for (const scene of timeline.scenes) {
    assert.ok(scene.captions.length >= 1, `${scene.id} 无字幕`);
    assert.equal(scene.captions[0].from, 0, `${scene.id} 字幕未从第 0 帧开始`);
    let cursor = 0;
    for (const cue of scene.captions) {
      assert.equal(cue.from, cursor, `${scene.id} 在 ${cursor} 帧处不连续`);
      assert.ok(cue.to > cue.from, `${scene.id} 无效字幕区间`);
      cursor = cue.to;
    }
    assert.equal(cursor, scene.frames, `${scene.id} 字幕未铺满 (${cursor}/${scene.frames})`);
  }
});

test("bot-promo 中英双语字幕均单行放得下", () => {
  for (const scene of timeline.scenes) {
    for (const cue of scene.captions) {
      const zhPx = Math.round(emWidth(cue.text) * ZH_PX);
      const enPx = Math.round(emWidth(cue.en) * EN_PX);
      assert.ok(zhPx <= CAPTION_MAX_PX, `${scene.id} 中文超宽(${zhPx}px): ${cue.text}`);
      assert.ok(enPx <= CAPTION_MAX_PX, `${scene.id} 英文超宽(${enPx}px): ${cue.en}`);
    }
  }
});

test("bot-promo 场景不得自带内联字幕数组", () => {
  for (const scene of timeline.scenes) {
    const source = fs.readFileSync(path.join(PROMO_DIR, "scenes", `${scene.id}.tsx`), "utf8");
    assert.ok(!/cues=\{\[/.test(source), `${scene.id}.tsx 内联了字幕数组`);
    assert.match(source, /<BilingualCaptions cues=\{captions\} \/>/, `${scene.id}.tsx 必须使用下发的 captions`);
  }
});

test("bot-promo 涵盖全部 6 个预期场景且 close 为最终 CTA 场景", () => {
  const expected = ["hook", "relay", "desktop", "approval", "stack", "close"];
  assert.deepEqual(
    timeline.scenes.map((s) => s.id),
    expected,
  );
  const last = timeline.scenes[timeline.scenes.length - 1];
  assert.equal(last.id, "close");
});
