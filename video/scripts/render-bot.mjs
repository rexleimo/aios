#!/usr/bin/env node
// video/scripts/render-bot.mjs — 16:9 AiosBotPromo 渲染与音画合流入口。
import { execFileSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { bundle } from "@remotion/bundler";
import { renderMedia, renderStill, selectComposition } from "@remotion/renderer";

const ROOT = path.resolve(import.meta.dirname, "..");
const ENTRY = path.join(ROOT, "src", "index.ts");
const TIMELINE = JSON.parse(fs.readFileSync(path.join(ROOT, "src", "components", "bot-promo", "timeline.json"), "utf8"));
const FFMPEG_EXE = path.join(ROOT, "node_modules", "@remotion", "compositor-win32-x64-msvc", "ffmpeg.exe");

const args = parseArgs(process.argv.slice(2));
const compositionId = args.str("composition", TIMELINE.compositionId);
const outDir = path.join(ROOT, "out", "bot-promo");
const outputFile = path.resolve(ROOT, args.str("output", "out/bot-promo/aios-bot-promo.mp4"));
const audioArg = args.str("audio", "out/bot-promo/audio/voiceover-full.wav");
const audioFile = audioArg ? path.resolve(ROOT, audioArg) : "";
const progressFile = path.join(outDir, "render-progress.json");
const cores = os.cpus().length;
const concurrency = Number(args.str("concurrency", String(Math.max(2, Math.min(cores - 2, 10)))));
const browserExecutable = args.str("browser", process.env.REMOTION_BROWSER_EXECUTABLE || "");
const still = args.flag("still");

const sceneRangeInfo = (() => {
  const scene = args.str("scene", "");
  if (!scene) return null;
  let from = 0;
  for (const sc of TIMELINE.scenes) {
    if (sc.id === scene) return { ...sc, from, to: from + sc.frames };
    from += sc.frames;
  }
  console.error(`未知场景 id: ${scene}。可选：${TIMELINE.scenes.map((s) => s.id).join(", ")}`);
  process.exit(1);
})();
const framesFlag = sceneRangeInfo ? [sceneRangeInfo.from, sceneRangeInfo.to - 1] : undefined;

function parseArgs(argv) {
  const map = new Map();
  for (let i = 0; i < argv.length; i++) {
    const token = argv[i];
    if (!token.startsWith("--")) continue;
    const key = token.slice(2);
    const next = argv[i + 1];
    if (next === undefined || next.startsWith("--")) map.set(key, true);
    else {
      map.set(key, next);
      i++;
    }
  }
  return {
    flag: (k) => map.get(k) === true,
    str: (k, d) => (typeof map.get(k) === "string" ? map.get(k) : d),
  };
}

function totalFor(flagFrames) {
  if (!flagFrames) return TIMELINE.scenes.reduce((a, s) => a + s.frames, 0);
  return flagFrames[1] - flagFrames[0] + 1;
}

const started = Date.now();
let lastJsonWrite = 0;
let lastPrintedPercent = -1;
fs.mkdirSync(outDir, { recursive: true });
fs.mkdirSync(path.dirname(outputFile), { recursive: true });

function writeProgress(state) {
  const now = Date.now();
  if (state.final || now - lastJsonWrite > 350) {
    lastJsonWrite = now;
    fs.writeFileSync(progressFile, JSON.stringify({ ...state, updatedAt: new Date(now).toISOString() }, null, 2));
  }
}

const toPercent = (v) => Math.min(100, Math.max(0, Math.round((v > 1 ? v : v * 100) * 10) / 10));
const fmtSec = (s) => (!Number.isFinite(s) || s < 0 ? "--:--" : `${String(Math.floor(s / 60)).padStart(2, "0")}:${String(Math.floor(s % 60)).padStart(2, "0")}`);

console.log(`AIOS bot-promo render: ${compositionId} (${TIMELINE.width}x${TIMELINE.height} @ ${TIMELINE.fps}fps)`);
const serveUrl = await bundle({ entryPoint: ENTRY });
const composition = await selectComposition({
  serveUrl,
  id: compositionId,
  browserExecutable: browserExecutable || null,
});

if (still) {
  const frames = args.str("frame", "14").split(",").map((f) => Number(f.trim())).filter(Number.isFinite);
  for (const frame of frames) {
    const out = path.resolve(outDir, `still-${String(frame).padStart(4, "0")}.png`);
    await renderStill({ serveUrl, composition, frame, output: out, browserExecutable: browserExecutable || null, imageFormat: "png" });
    console.log(`  ✔ frame ${frame} → ${path.relative(ROOT, out)}`);
  }
  writeProgress({ phase: "still-done", final: true, percent: 100, compositionId, frames });
  process.exit(0);
}

const useAudioMux = Boolean(audioFile && fs.existsSync(audioFile));
if (useAudioMux && !fs.existsSync(FFMPEG_EXE)) {
  console.error(`ffmpeg missing: ${FFMPEG_EXE}`);
  process.exit(1);
}
const silentFile = useAudioMux
  ? path.join(path.dirname(outputFile), `${path.basename(outputFile, path.extname(outputFile))}-silent.mp4`)
  : outputFile;

let renderStart = 0;
await renderMedia({
  serveUrl,
  composition,
  outputLocation: silentFile,
  codec: "h264",
  concurrency,
  frameRange: framesFlag ?? null,
  browserExecutable: browserExecutable || null,
  chromiumOptions: { headless: true, gl: "swangle" },
  onStart: ({ frameCount, resolvedConcurrency }) => {
    renderStart = Date.now();
    console.log(`  ▶ render started · ${frameCount} frames · concurrency ${resolvedConcurrency}`);
  },
  onProgress: (p) => {
    const total = totalFor(framesFlag);
    const rendered = p.renderedFrames ?? 0;
    const pct = toPercent(p.progress ?? 0);
    const elapsed = Math.max(1, (renderStart ? Date.now() - renderStart : 1000) / 1000);
    const etaSec = rendered / elapsed > 0 ? (total - rendered) / (rendered / elapsed) : -1;
    if (pct - lastPrintedPercent >= 5 || pct >= 100) {
      lastPrintedPercent = pct;
      console.log(`  ${String(pct).padStart(5)}%  frame ${rendered}/${total}  eta ${fmtSec(etaSec)}`);
    }
    writeProgress({
      phase: "render",
      percent: pct,
      renderedFrames: rendered,
      totalFrames: total,
      etaSeconds: Math.round(etaSec),
      elapsedSeconds: Math.round((Date.now() - started) / 1000),
      compositionId,
      outputFile,
    });
  },
});

if (useAudioMux) {
  console.log(`  ▶ muxing audio: ${path.relative(ROOT, audioFile)}`);
  const ffArgs = ["-y", "-i", silentFile];
  if (sceneRangeInfo) {
    ffArgs.push("-ss", (sceneRangeInfo.from / TIMELINE.fps).toFixed(3), "-t", (sceneRangeInfo.frames / TIMELINE.fps).toFixed(3));
  }
  ffArgs.push("-i", audioFile, "-c:v", "copy", "-c:a", "aac", "-b:a", "192k", outputFile);
  execFileSync(FFMPEG_EXE, ffArgs, { stdio: "pipe" });
}

const secs = Math.round((Date.now() - started) / 1000);
const sizeMb = Number((fs.statSync(outputFile).size / 1048576).toFixed(1));
console.log(`✔ done: ${path.relative(ROOT, outputFile)} (${sizeMb}MB, ${secs}s)`);
writeProgress({
  phase: "done",
  final: true,
  percent: 100,
  renderedFrames: totalFor(framesFlag),
  totalFrames: totalFor(framesFlag),
  compositionId,
  outputFile,
  silentFile: useAudioMux ? silentFile : null,
  audioFile: useAudioMux ? audioFile : null,
  secondsElapsed: secs,
  outputMb: sizeMb,
});
