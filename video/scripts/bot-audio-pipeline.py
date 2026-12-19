"""Audio-first pipeline for AiosBotPromo (16:9).

Flow:
1. Read video/src/components/bot-promo/script.json
2. Synthesize every line with jianying-editor universal_tts (SAMI -> edge-tts fallback)
3. Measure exact audio durations with ffprobe
4. Compute real 30fps scene frames and seamless caption windows
5. Build voiceover-full.wav with millisecond-accurate adelay offsets
6. Emit exact .srt files, audio-manifest.json, and timeline.json
"""

import argparse
import asyncio
import json
import math
import os
import shutil
import subprocess
import sys

if hasattr(sys.stdout, "reconfigure"):
    sys.stdout.reconfigure(encoding="utf-8")

VIDEO_ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
PROMO_DIR = os.path.join(VIDEO_ROOT, "src", "components", "bot-promo")
SCRIPT_PATH = os.path.join(PROMO_DIR, "script.json")
TIMELINE_PATH = os.path.join(PROMO_DIR, "timeline.json")
OUT_DIR = os.path.join(VIDEO_ROOT, "out", "bot-promo")
CLIPS_DIR = os.path.join(OUT_DIR, "audio", "clips")
FULL_WAV_PATH = os.path.join(OUT_DIR, "audio", "voiceover-full.wav")
SRT_BILINGUAL_PATH = os.path.join(OUT_DIR, "aios-bot-promo.srt")
SRT_ZH_PATH = os.path.join(OUT_DIR, "aios-bot-promo-zh.srt")
MANIFEST_PATH = os.path.join(OUT_DIR, "audio-manifest.json")


def resolve_skill_root() -> str:
    home = os.path.expanduser("~")
    candidates = [
        os.environ.get("JY_SKILL_ROOT", ""),
        os.path.join(home, ".qoder-cn", "skills", "jianying-editor"),
        os.path.join(home, ".claude", "skills", "jianying-editor"),
    ]
    for candidate in candidates:
        if candidate and os.path.exists(os.path.join(candidate, "scripts", "universal_tts.py")):
            return os.path.abspath(candidate)
    raise SystemExit("jianying-editor universal_tts.py not found; set JY_SKILL_ROOT")


def compositor_bin_dir() -> str:
    return os.path.join(VIDEO_ROOT, "node_modules", "@remotion", "compositor-win32-x64-msvc")


def probe_duration(file_path: str, ffprobe_exe: str) -> float:
    out = subprocess.check_output(
        [
            ffprobe_exe,
            "-v",
            "error",
            "-show_entries",
            "format=duration",
            "-of",
            "default=noprint_wrappers=1:nokey=1",
            file_path,
        ],
        text=True,
    ).strip()
    dur = float(out)
    if not math.isfinite(dur) or dur <= 0:
        raise RuntimeError(f"invalid probed duration ({out!r}) for {file_path}")
    return dur


def fmt_srt_ts(sec: float) -> str:
    ms_total = max(0, int(round(sec * 1000)))
    h = ms_total // 3_600_000
    ms_total %= 3_600_000
    m = ms_total // 60_000
    ms_total %= 60_000
    s = ms_total // 1000
    ms = ms_total % 1000
    return f"{h:02d}:{m:02d}:{s:02d},{ms:03d}"


def write_srt(path: str, entries: list[dict], bilingual: bool) -> None:
    blocks = []
    for idx, item in enumerate(entries, start=1):
        start_ts = fmt_srt_ts(item["audioStartSec"])
        end_ts = fmt_srt_ts(item["audioStartSec"] + item["audioSeconds"])
        body = f"{item['text']}\n{item['en']}" if bilingual else item["text"]
        blocks.append(f"{idx}\n{start_ts} --> {end_ts}\n{body}")
    with open(path, "w", encoding="utf-8", newline="\n") as handle:
        handle.write("\n\n".join(blocks) + "\n")


async def synthesize_all(script: dict, speaker: str, backend: str | None, ffprobe_exe: str) -> list[dict]:
    skill_scripts = os.path.join(resolve_skill_root(), "scripts")
    sys.path.insert(0, skill_scripts)
    from universal_tts import generate_voice_with_meta  # type: ignore

    os.makedirs(CLIPS_DIR, exist_ok=True)
    for stale in os.listdir(CLIPS_DIR):
        stale_path = os.path.join(CLIPS_DIR, stale)
        if os.path.isfile(stale_path):
            os.remove(stale_path)
    clips = []
    idx = 0
    for s_idx, scene in enumerate(script["scenes"]):
        for c_idx, cap in enumerate(scene["captions"]):
            idx += 1
            base_out = os.path.join(CLIPS_DIR, f"{idx:02d}-{scene['id']}-{c_idx + 1}.ogg")
            # Remove stale fallback artifacts before synthesis
            for ext in ("", ".mp3"):
                if os.path.exists(base_out + ext):
                    os.remove(base_out + ext)
            audio_path, used_backend = await generate_voice_with_meta(
                cap["spoken"],
                base_out,
                speaker=speaker,
                backend=backend,
                allow_fallback=(backend != "sami"),
                sami_retries=2,
            )
            if not audio_path or not os.path.exists(audio_path):
                raise SystemExit(f"TTS synthesis failed for cue {idx} ({scene['id']}): {cap['spoken']}")
            dur = probe_duration(audio_path, ffprobe_exe)
            rel_audio = os.path.relpath(audio_path, VIDEO_ROOT).replace("\\", "/")
            print(f"  [{idx:02d}] {scene['id']:<7} {dur:5.2f}s ({used_backend}) -> {rel_audio}")
            clips.append(
                {
                    "sceneIdx": s_idx,
                    "sceneId": scene["id"],
                    "cueIdx": c_idx,
                    "text": cap["text"],
                    "en": cap["en"],
                    "spoken": cap["spoken"],
                    "audioPath": os.path.abspath(audio_path),
                    "audioFile": rel_audio,
                    "backend": used_backend,
                    "audioSeconds": round(dur, 3),
                }
            )
    return clips


def build_timeline(script: dict, clips: list[dict]) -> tuple[dict, list[dict], float]:
    fps = int(script["fps"])
    clips_by_scene: dict[int, list[dict]] = {}
    for clip in clips:
        clips_by_scene.setdefault(clip["sceneIdx"], []).append(clip)

    # First pass: natural pauses per scene
    scene_plans = []
    for s_idx, scene in enumerate(script["scenes"]):
        sc_clips = clips_by_scene[s_idx]
        lead_sec = 0.25 if s_idx == 0 else 0.20
        gap_sec = 0.22
        tail_sec = 0.85 if scene["id"] == "cta" else 0.32

        lead_frames = round(lead_sec * fps)
        gap_frames = round(gap_sec * fps)
        tail_frames = round(tail_sec * fps)
        speech_frames = [math.ceil(c["audioSeconds"] * fps) for c in sc_clips]
        total_scene_frames = lead_frames + sum(speech_frames) + gap_frames * max(0, len(sc_clips) - 1) + tail_frames
        scene_plans.append(
            {
                "scene": scene,
                "clips": sc_clips,
                "leadFrames": lead_frames,
                "gapFrames": gap_frames,
                "tailFrames": tail_frames,
                "speechFrames": speech_frames,
                "frames": total_scene_frames,
            }
        )

    total_frames = sum(p["frames"] for p in scene_plans)
    total_sec = total_frames / fps

    # Gently pad inter-scene tails if measured natural speech lands slightly under 60s
    if 52.0 <= total_sec < 60.5:
        need_frames = math.ceil((61.0 - total_sec) * fps)
        per_scene = need_frames // len(scene_plans)
        rem = need_frames % len(scene_plans)
        for idx, p in enumerate(scene_plans):
            add = per_scene + (1 if idx < rem else 0)
            p["tailFrames"] += add
            p["frames"] += add
        total_frames = sum(p["frames"] for p in scene_plans)
        total_sec = total_frames / fps

    if total_sec < 60.0 or total_sec > 75.0:
        raise SystemExit(
            f"Total duration {total_sec:.2f}s ({total_frames} frames) is outside 60.00-75.00s target; adjust script.json."
        )

    # Finalize exact seamless caption [from, to) and absolute audioStartSec
    timeline_scenes = []
    manifest_clips = []
    global_frame_offset = 0
    for p in scene_plans:
        sc = p["scene"]
        sc_clips = p["clips"]
        captions_out = []
        cursor_local = 0
        audio_cursor_local = p["leadFrames"]
        for c_idx, clip in enumerate(sc_clips):
            sp_frames = p["speechFrames"][c_idx]
            is_last = c_idx == len(sc_clips) - 1
            audio_start_local = audio_cursor_local
            next_audio_start_local = audio_start_local + sp_frames + p["gapFrames"]
            cap_to = p["frames"] if is_last else audio_start_local + sp_frames + (p["gapFrames"] // 2)
            audio_start_sec = round((global_frame_offset + audio_start_local) / fps, 3)

            captions_out.append(
                {
                    "from": cursor_local,
                    "to": cap_to,
                    "text": clip["text"],
                    "en": clip["en"],
                    "audioStartSec": audio_start_sec,
                    "audioSeconds": clip["audioSeconds"],
                    "audioFile": clip["audioFile"],
                }
            )
            manifest_clips.append(
                {
                    **clip,
                    "from": cursor_local,
                    "to": cap_to,
                    "globalFrame": global_frame_offset + audio_start_local,
                    "audioStartSec": audio_start_sec,
                }
            )
            cursor_local = cap_to
            audio_cursor_local = next_audio_start_local

        timeline_scenes.append(
            {
                "id": sc["id"],
                "label": sc["label"],
                "preview": bool(sc.get("preview", False)),
                "frames": p["frames"],
                "captions": captions_out,
            }
        )
        global_frame_offset += p["frames"]

    timeline = {
        "fps": fps,
        "width": int(script["width"]),
        "height": int(script["height"]),
        "compositionId": script["compositionId"],
        "totalFrames": total_frames,
        "totalSeconds": round(total_sec, 3),
        "scenes": timeline_scenes,
    }
    return timeline, manifest_clips, total_sec


def render_full_wav(manifest_clips: list[dict], total_seconds: float, ffmpeg_exe: str, ffprobe_exe: str) -> float:
    os.makedirs(os.path.dirname(FULL_WAV_PATH), exist_ok=True)
    base_inputs = []
    filter_parts = []
    mix_labels = []
    for i, clip in enumerate(manifest_clips):
        base_inputs.extend(["-i", clip["audioPath"]])
        delay_ms = int(round(clip["audioStartSec"] * 1000))
        label = f"a{i}"
        filter_parts.append(
            f"[{i}:a]aformat=sample_rates=48000:channel_layouts=stereo,adelay={delay_ms}|{delay_ms}[{label}]"
        )
        mix_labels.append(f"[{label}]")

    for norm_chain in (
        ",highpass=f=75,acompressor=threshold=0.17:ratio=2.1:attack=13:release=97:makeup=1.13,loudnorm=I=-14.5:LRA=8:TP=-1.6",
        ",highpass=f=75,acompressor=threshold=0.17:ratio=2.1:attack=13:release=97:makeup=1.13",
    ):
        filter_complex = (
            ";".join(filter_parts)
            + f";{''.join(mix_labels)}amix=inputs={len(manifest_clips)}:duration=longest:normalize=0{norm_chain},apad=whole_dur={total_seconds:.3f}[outa]"
        )
        cmd = [
            ffmpeg_exe,
            "-y",
            *base_inputs,
            "-filter_complex",
            filter_complex,
            "-map",
            "[outa]",
            "-t",
            f"{total_seconds:.3f}",
            "-c:a",
            "pcm_s16le",
            "-ar",
            "48000",
            "-ac",
            "2",
            FULL_WAV_PATH,
        ]
        try:
            subprocess.run(cmd, check=True, stdout=subprocess.DEVNULL, stderr=subprocess.PIPE)
            return probe_duration(FULL_WAV_PATH, ffprobe_exe)
        except subprocess.CalledProcessError:
            if not norm_chain:
                raise
    return probe_duration(FULL_WAV_PATH, ffprobe_exe)


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--speaker", default="zh_female_mizai_saturn_bigtts", help="Jianying/TTS speaker voice")
    parser.add_argument("--backend", default="sami", choices=["sami", "edge"], help="Force TTS backend")
    args = parser.parse_args()

    bin_dir = compositor_bin_dir()
    ffmpeg_exe = shutil.which("ffmpeg") or os.path.join(bin_dir, "ffmpeg.exe")
    ffprobe_exe = shutil.which("ffprobe") or os.path.join(bin_dir, "ffprobe.exe")
    if not os.path.exists(ffmpeg_exe) or not os.path.exists(ffprobe_exe):
        raise SystemExit(f"ffmpeg/ffprobe missing under {bin_dir}")

    with open(SCRIPT_PATH, encoding="utf-8") as handle:
        script = json.load(handle)

    print(f"Synthesizing {sum(len(s['captions']) for s in script['scenes'])} cues (speaker={args.speaker})...")
    clips = asyncio.run(synthesize_all(script, args.speaker, args.backend, ffprobe_exe))
    timeline, manifest_clips, total_sec = build_timeline(script, clips)

    wav_dur = render_full_wav(manifest_clips, total_sec, ffmpeg_exe, ffprobe_exe)
    write_srt(SRT_BILINGUAL_PATH, manifest_clips, bilingual=True)
    write_srt(SRT_ZH_PATH, manifest_clips, bilingual=False)

    with open(TIMELINE_PATH, "w", encoding="utf-8", newline="\n") as handle:
        json.dump(timeline, handle, ensure_ascii=False, indent=2)
        handle.write("\n")

    manifest = {
        "speaker": args.speaker,
        "speakerLabel": "真人播客女" if args.speaker == "zh_female_mizai_saturn_bigtts" else args.speaker,
        "compositionId": timeline["compositionId"],
        "fps": timeline["fps"],
        "totalFrames": timeline["totalFrames"],
        "totalSeconds": timeline["totalSeconds"],
        "wavPath": os.path.relpath(FULL_WAV_PATH, VIDEO_ROOT).replace("\\", "/"),
        "wavDurationSeconds": round(wav_dur, 3),
        "srtBilingualPath": os.path.relpath(SRT_BILINGUAL_PATH, VIDEO_ROOT).replace("\\", "/"),
        "srtZhPath": os.path.relpath(SRT_ZH_PATH, VIDEO_ROOT).replace("\\", "/"),
        "clips": [{k: v for k, v in c.items() if k != "audioPath"} for c in manifest_clips],
    }
    with open(MANIFEST_PATH, "w", encoding="utf-8", newline="\n") as handle:
        json.dump(manifest, handle, ensure_ascii=False, indent=2)
        handle.write("\n")

    print(f"\n✔ timeline.json written: {timeline['totalFrames']} frames / {timeline['totalSeconds']:.2f}s")
    print(f"✔ full voiceover wav : {manifest['wavPath']} ({wav_dur:.2f}s)")
    print(f"✔ bilingual srt      : {manifest['srtBilingualPath']}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
