#!/usr/bin/env python3
"""Bring a generated or recorded file into the score as a delivery clip.

Music: cut a whole number of bars, fold the tail over the head so the loop
has no seam, level it and encode Ogg Opus that fits the TAP music bus
(at most 60 s and 1 MiB).

    python3 assets/audio/import.py music town ~/Downloads/town.mp3 --start 8.2
    python3 assets/audio/import.py music victory ~/Downloads/fanfare.wav --length 7.5

Cue: trim leading silence, cut to the score's duration (at most 2 s), level
to the cue loudness and write the Opus and raw PCM representations.

    python3 assets/audio/import.py cue blade-hit ~/Downloads/blade.mp3

Both mark the entry "final" in score.json. Listen to the result in the game
before committing (AUDIO-DIRECTION.md, Review checklist). Needs Python 3 and
FFmpeg with libopus.
"""

import argparse
import json
import math
import re
import struct
import subprocess
import tempfile
from pathlib import Path

HERE = Path(__file__).resolve().parent
RATE = 48_000
MAX_MUSIC_BYTES = 1 << 20
MAX_MUSIC_SECONDS = 60


def decode(source, channels, start=0.0, seconds=None):
    cmd = ["ffmpeg", "-v", "error", "-nostdin", "-ss", f"{start}", "-i", str(source)]
    if seconds:
        cmd += ["-t", f"{seconds}"]
    cmd += ["-f", "s16le", "-ac", str(channels), "-ar", str(RATE), "-"]
    raw = subprocess.run(cmd, check=True, capture_output=True).stdout
    return [s / 32768 for s in struct.unpack(f"<{len(raw) // 2}h", raw)]


def to_pcm(samples):
    return struct.pack(f"<{len(samples)}h", *(max(-32767, min(32767, round(s * 32767))) for s in samples))


def encode(samples, channels, out, bitrate, extra=()):
    with tempfile.NamedTemporaryFile(suffix=".raw") as raw:
        raw.write(to_pcm(samples))
        raw.flush()
        subprocess.run(
            ["ffmpeg", "-v", "error", "-nostdin", "-y", "-f", "s16le", "-ar", str(RATE), "-ac", str(channels),
             "-i", raw.name, *extra, "-map_metadata", "-1", "-c:a", "libopus", "-application", "audio",
             "-b:a", bitrate, "-frame_duration", "20", str(out)], check=True)


def level(samples, rms_db, peak_db):
    peak = max(1e-9, max(map(abs, samples)))
    active = [s for s in samples if abs(s) >= peak * 0.035] or samples
    rms = max(1e-9, math.sqrt(sum(s * s for s in active) / len(active)))
    gain = min(10 ** (rms_db / 20) / rms, 10 ** (peak_db / 20) / peak)
    return [s * gain for s in samples]


def mark_final(kind, ident):
    path = HERE / "score.json"
    text = path.read_text(encoding="utf-8")
    pattern = re.compile(r'(\{"id": "' + re.escape(ident) + r'".*?"status": ")placeholder(")', re.S)
    text, count = pattern.subn(r"\1final\2", text, count=1)
    if count:
        path.write_text(text, encoding="utf-8")


def entry(kind, ident):
    score = json.loads((HERE / "score.json").read_text(encoding="utf-8"))
    for item in score["music" if kind == "music" else "cues"]:
        if item["id"] == ident:
            return item
    raise SystemExit(f"{ident} is not a {kind} entry in score.json; add it there first")


def import_music(args):
    track = entry("music", args.id)
    channels = 1 if args.mono else 2
    if args.length:
        seconds = args.length
    else:
        bpm = args.bpm or track["bpm"]
        bars = args.bars or track["bars"]
        seconds = bars * args.beats * 60 / bpm
    if seconds > MAX_MUSIC_SECONDS:
        raise SystemExit(f"{seconds:.1f} s is longer than the {MAX_MUSIC_SECONDS} s music limit; use fewer bars")
    seam = args.seam_ms / 1000 if track["loop"] else 0
    tail = 0 if track["loop"] else args.tail
    samples = decode(args.source, channels, args.start, seconds + seam + tail)
    frames = int(seconds * RATE)
    if track["loop"]:
        overlap = int(seam * RATE)
        body = samples[: frames * channels]
        extra = samples[frames * channels: (frames + overlap) * channels]
        # Equal-power fold: the audio just past the loop point fades into the
        # loop's opening, so the last sample leads straight back to the first.
        for i in range(len(extra)):
            x = (i // channels) / max(1, overlap)
            body[i] = body[i] * math.sin(math.pi / 2 * x) + extra[i] * math.cos(math.pi / 2 * x)
        samples = body
    else:
        fade = int(0.5 * RATE)
        n = len(samples) // channels
        for i in range(len(samples)):
            f = i // channels
            if f > n - fade:
                samples[i] *= (n - f) / fade
    samples = level(samples, args.rms, -1)
    out = HERE / track["file"]
    for bitrate in (args.bitrate, "64k", "48k", "32k"):
        encode(samples, channels, out, bitrate)
        if out.stat().st_size <= MAX_MUSIC_BYTES:
            break
    else:
        raise SystemExit("could not fit the music bus's 1 MiB limit; cut fewer bars")
    mark_final("music", args.id)
    print(f"{out.relative_to(HERE)}: {seconds:.2f} s, {channels} ch, {out.stat().st_size} bytes")


def import_cue(args):
    cue = entry("cue", args.id)
    milliseconds = min(2000, args.length or cue["duration_ms"])
    trimmed = decode(args.source, 1, args.start)
    threshold = max(map(abs, trimmed)) * 0.02
    first = next((i for i, s in enumerate(trimmed) if abs(s) >= threshold), 0)
    samples = trimmed[max(0, first - RATE // 1000): max(0, first - RATE // 1000) + RATE * milliseconds // 1000]
    fade_out = RATE // 40
    n = len(samples)
    samples = [s * min(1.0, (n - 1 - i) / fade_out) for i, s in enumerate(samples)]
    samples = level(samples, -22, -3)
    base = HERE / Path(cue["file"]).with_suffix("")
    encode(samples, 1, base.with_suffix(".opus"), "48k")
    base.with_suffix(".s16le").write_bytes(to_pcm(samples))
    mark_final("cue", args.id)
    print(f"{base.relative_to(HERE)}.opus and .s16le: {n * 1000 // RATE} ms")


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = parser.add_subparsers(dest="kind", required=True)
    music = sub.add_parser("music")
    music.add_argument("id")
    music.add_argument("source")
    music.add_argument("--start", type=float, default=0.0, help="seconds into the source where the loop begins (a downbeat)")
    music.add_argument("--bpm", type=float, help="tempo of the source (default: the score's bpm)")
    music.add_argument("--bars", type=int, help="bars to keep (default: the score's bars)")
    music.add_argument("--beats", type=int, default=4, help="beats per bar")
    music.add_argument("--length", type=float, help="seconds to keep instead of bars")
    music.add_argument("--seam-ms", type=int, default=250, help="loop crossfade")
    music.add_argument("--tail", type=float, default=1.5, help="ring-out kept after a stinger")
    music.add_argument("--mono", action="store_true")
    music.add_argument("--bitrate", default="96k")
    music.add_argument("--rms", type=float, default=-20.0, help="active-signal RMS target in dBFS")
    cue = sub.add_parser("cue")
    cue.add_argument("id")
    cue.add_argument("source")
    cue.add_argument("--start", type=float, default=0.0)
    cue.add_argument("--length", type=int, help="milliseconds (default: the score's duration_ms)")
    args = parser.parse_args()
    (import_music if args.kind == "music" else import_cue)(args)


if __name__ == "__main__":
    main()
