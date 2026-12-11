#!/usr/bin/env -S uv run --script
# /// script
# requires-python = ">=3.11"
# dependencies = ["rich>=13"]
# ///
"""Bring a generated or recorded file into The Realms score as a delivery clip.

  music  Cut a whole number of bars from a source track, fold the tail over
         the head so the loop has no seam, level to -20 dBFS active RMS, and
         encode Ogg Opus that fits the TAP music bus (at most 60 s, 1 MiB).
  cue    Trim leading silence, cut to the score's duration (at most 2 s),
         level to -22 dBFS and write both TAP clip formats, Ogg Opus and raw
         s16le PCM.

Both mark the entry "final" in score.json. Listen in the game before you
commit (AUDIO-DIRECTION.md, Review checklist).

    assets/audio/import.py music town ~/Downloads/town.mp3 --start 8.2
    assets/audio/import.py music victory ~/Downloads/fanfare.wav --length 7.5
    assets/audio/import.py cue blade-hit ~/Downloads/blade.mp3
    assets/audio/import.py --json cue blade-hit take.opus   # one JSON document, for agents

Runs with uv (`uv run --script`, or directly thanks to the header above) or
with plain python3. It needs FFmpeg with libopus on PATH. Any source FFmpeg
reads will do; Opus or WAV at 48 kHz avoids a resample.
"""

import argparse
import json
import math
import re
import shutil
import struct
import subprocess
import sys
import tempfile
from pathlib import Path

from _console import Console, Problem

HERE = Path(__file__).resolve().parent
RATE = 48_000
MAX_MUSIC_BYTES = 1 << 20
MAX_MUSIC_SECONDS = 60
MAX_CUE_MS = 2000  # TAP clip limit


def ffmpeg(cmd, what):
    """Run FFmpeg, turning its failure into a readable Problem."""
    if not shutil.which("ffmpeg"):
        raise Problem("FFmpeg is not installed", hint="install it with libopus, e.g. `brew install ffmpeg`")
    result = subprocess.run(cmd, capture_output=True)
    if result.returncode:
        raise Problem(f"FFmpeg could not {what}", hint=result.stderr.decode(errors="replace").strip()[-400:])
    return result.stdout


def decode(source, channels, start=0.0, seconds=None):
    cmd = ["ffmpeg", "-v", "error", "-nostdin", "-ss", f"{start}", "-i", str(source)]
    if seconds:
        cmd += ["-t", f"{seconds}"]
    cmd += ["-f", "s16le", "-ac", str(channels), "-ar", str(RATE), "-"]
    if not Path(source).exists():
        raise Problem(f"no such file: {source}")
    raw = ffmpeg(cmd, f"decode {source}")
    if not raw:
        raise Problem(f"{source} decoded to no audio", hint="check --start is inside the file")
    return [s / 32768 for s in struct.unpack(f"<{len(raw) // 2}h", raw)]


def to_pcm(samples):
    return struct.pack(f"<{len(samples)}h", *(max(-32767, min(32767, round(s * 32767))) for s in samples))


def encode(samples, channels, out, bitrate, extra=()):
    with tempfile.NamedTemporaryFile(suffix=".raw") as raw:
        raw.write(to_pcm(samples))
        raw.flush()
        ffmpeg(["ffmpeg", "-v", "error", "-nostdin", "-y", "-f", "s16le", "-ar", str(RATE), "-ac", str(channels),
                "-i", raw.name, *extra, "-map_metadata", "-1", "-c:a", "libopus", "-application", "audio",
                "-b:a", bitrate, "-frame_duration", "20", str(out)], f"encode {out.name}")


def level(samples, rms_db, peak_db):
    peak = max(1e-9, max(map(abs, samples)))
    active = [s for s in samples if abs(s) >= peak * 0.035] or samples
    rms = max(1e-9, math.sqrt(sum(s * s for s in active) / len(active)))
    gain = min(10 ** (rms_db / 20) / rms, 10 ** (peak_db / 20) / peak)
    return [s * gain for s in samples]


def mark_final(kind, ident):
    """Flip the entry's status to final in place, keeping score.json's layout.
    Returns the previous status."""
    path = HERE / "score.json"
    text = path.read_text(encoding="utf-8")
    pattern = re.compile(r'(\{"id": "' + re.escape(ident) + r'".*?"status": ")placeholder(")', re.S)
    text, count = pattern.subn(r"\1final\2", text, count=1)
    if count:
        path.write_text(text, encoding="utf-8")
    return "placeholder" if count else "final"


def entry(kind, ident):
    score = json.loads((HERE / "score.json").read_text(encoding="utf-8"))
    for item in score["music" if kind == "music" else "cues"]:
        if item["id"] == ident:
            return item
    raise Problem(f"{ident!r} is not a {kind} entry in score.json", hint="add it to score.json first, or check the spelling")


def import_music(args, con):
    """Cut, seam, level and encode a music loop or stinger. Returns what was written."""
    track = entry("music", args.id)
    channels = 1 if args.mono else 2
    if args.length:
        seconds = args.length
    else:
        bpm = args.bpm or track["bpm"]
        bars = args.bars or track["bars"]
        seconds = bars * args.beats * 60 / bpm
    if seconds > MAX_MUSIC_SECONDS:
        raise Problem(f"{seconds:.1f} s is longer than the {MAX_MUSIC_SECONDS} s music limit", hint="use fewer --bars or a shorter --length")
    seam = args.seam_ms / 1000 if track["loop"] else 0
    tail = 0 if track["loop"] else args.tail
    con.step(f"cutting {seconds:.2f} s from {Path(args.source).name} at {args.start:g} s"
             + (f", {args.seam_ms} ms loop seam" if seam else f", {tail:g} s ring-out"))
    with con.working("decoding"):
        samples = decode(args.source, channels, args.start, seconds + seam + tail)
    if len(samples) < int(seconds * RATE) * channels:
        con.warn(f"the source has only {len(samples) / channels / RATE:.2f} s after --start; the loop will be short")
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
        with con.working(f"encoding Ogg Opus at {bitrate}"):
            encode(samples, channels, out, bitrate)
        if out.stat().st_size <= MAX_MUSIC_BYTES:
            break
        con.warn(f"{out.stat().st_size:,} bytes at {bitrate} is over the 1 MiB music limit; trying lower")
    else:
        raise Problem("could not fit the music bus's 1 MiB limit", hint="cut fewer --bars")
    was = mark_final("music", args.id)
    result = {"kind": "music", "id": args.id, "file": str(out.relative_to(HERE)), "seconds": round(seconds, 3),
              "channels": channels, "bytes": out.stat().st_size, "bitrate": bitrate, "loop": bool(track["loop"]),
              "status": "final", "was": was}
    con.ok(f"{result['file']}: {seconds:.2f} s, {channels} ch, {result['bytes']:,} bytes at {bitrate}", **result)
    return result


def import_cue(args, con):
    """Trim, cut, level and write both clip formats for an effect cue. Returns what was written."""
    cue = entry("cue", args.id)
    milliseconds = min(MAX_CUE_MS, args.length or cue["duration_ms"])
    con.step(f"cutting {milliseconds} ms from {Path(args.source).name}, starting at its first sound")
    with con.working("decoding"):
        trimmed = decode(args.source, 1, args.start)
    threshold = max(map(abs, trimmed)) * 0.02
    first = next((i for i, s in enumerate(trimmed) if abs(s) >= threshold), 0)
    samples = trimmed[max(0, first - RATE // 1000): max(0, first - RATE // 1000) + RATE * milliseconds // 1000]
    fade_out = RATE // 40
    n = len(samples)
    samples = [s * min(1.0, (n - 1 - i) / fade_out) for i, s in enumerate(samples)]
    samples = level(samples, -22, -3)
    base = HERE / Path(cue["file"]).with_suffix("")
    with con.working("encoding Ogg Opus and PCM"):
        encode(samples, 1, base.with_suffix(".opus"), "48k")
        base.with_suffix(".s16le").write_bytes(to_pcm(samples))
    was = mark_final("cue", args.id)
    files = [str(base.with_suffix(x).relative_to(HERE)) for x in (".opus", ".s16le")]
    result = {"kind": "cue", "id": args.id, "files": files, "milliseconds": n * 1000 // RATE,
              "onset_ms": round(first * 1000 / RATE, 1), "status": "final", "was": was}
    con.ok(f"{files[0]} and .s16le: {result['milliseconds']} ms (sound began {result['onset_ms']} ms in)", **result)
    return result


def parser():
    p = argparse.ArgumentParser(prog="import.py", description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    p.add_argument("--json", action="store_true", help="print one JSON document instead of prose (for agents)")
    sub = p.add_subparsers(dest="kind", required=True, metavar="{music,cue}")
    music = sub.add_parser("music", help="import a music loop or stinger")
    music.add_argument("id", help="track id from score.json, e.g. town")
    music.add_argument("source", help="any file FFmpeg reads")
    music.add_argument("--start", type=float, default=0.0, help="seconds into the source where the loop begins (a downbeat)")
    music.add_argument("--bpm", type=float, help="tempo of the source (default: the score's bpm)")
    music.add_argument("--bars", type=int, help="bars to keep (default: the score's bars)")
    music.add_argument("--beats", type=int, default=4, help="beats per bar (default 4)")
    music.add_argument("--length", type=float, help="seconds to keep instead of bars (stingers)")
    music.add_argument("--seam-ms", type=int, default=250, help="loop crossfade in ms (default 250)")
    music.add_argument("--tail", type=float, default=1.5, help="ring-out kept after a stinger, seconds (default 1.5)")
    music.add_argument("--mono", action="store_true", help="encode one channel")
    music.add_argument("--bitrate", default="96k", help="first Opus bitrate to try (default 96k)")
    music.add_argument("--rms", type=float, default=-20.0, help="active-signal RMS target in dBFS (default -20)")
    cue = sub.add_parser("cue", help="import an effect cue")
    cue.add_argument("id", help="cue id from score.json, e.g. blade-hit")
    cue.add_argument("source", help="any file FFmpeg reads")
    cue.add_argument("--start", type=float, default=0.0, help="seconds into the source to start looking for the sound")
    cue.add_argument("--length", type=int, help="milliseconds to keep (default: the score's duration_ms, at most 2000)")
    return p


def main(argv=None):
    args = parser().parse_args(argv)
    con = Console(f"import {args.kind}", args.json)

    def body():
        con.title(f"Importing {args.kind} {args.id}", str(args.source))
        result = (import_music if args.kind == "music" else import_cue)(args, con)
        con.done(f"{args.id} is final; listen in the game before committing.", **result)

    return con.run(body)


if __name__ == "__main__":
    sys.exit(main())
