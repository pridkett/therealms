#!/usr/bin/env -S uv run --script
# /// script
# requires-python = ">=3.11"
# dependencies = ["rich>=13"]
# ///
"""Bring a generated or recorded file into The Realms score as a delivery clip.

  music  Cut a source track to whole bars (by default as much of it as fits,
         up to three minutes), fold the tail over the head so the loop has
         no seam, level to -20 dBFS active RMS, and encode Ogg Opus at
         48 kbps that fits the TAP music bus (at most 180 s, 1 MiB).
         --add puts the result in the track's pool of variants instead of
         replacing its main file. The game picks a take each time the track
         starts, and that take loops to itself.
  drop   Remove a variant from a track's or an effect's pool.
  cue    Trim leading silence, cut to the score's duration (at most 2 s),
         level to -22 dBFS and write both TAP clip formats, Ogg Opus and raw
         s16le PCM.
  sync   Make one entry's committed audio match its reviewed takes. Its pool
         is its kept takes, best rated first, and the game rotates through
         them. Looping music is cut at the loop points mediagen found or you
         chose. mediagen runs this after each review (see studio.json)
         and passes the takes on stdin; `mediagen plan sync` runs it by hand.

music and cue mark the entry "final" in score.json. Listen in the game before you
commit (AUDIO-DIRECTION.md, Review checklist).

    assets/audio/import.py music town ~/Downloads/town.mp3 --start 8.2
    assets/audio/import.py music town ~/Downloads/town-2.mp3 --add   # another take for the pool
    assets/audio/import.py drop town 3                               # remove music/town.3.opus
    assets/audio/import.py music victory ~/Downloads/fanfare.wav --length 7.5
    assets/audio/import.py cue blade-hit ~/Downloads/blade.mp3
    assets/audio/import.py --json cue blade-hit take.opus   # one JSON document, for agents

Runs with uv (`uv run --script`, or directly thanks to the header above) or
with plain python3. It needs FFmpeg with libopus on PATH. Any source FFmpeg
reads will do; Opus or WAV at 48 kHz avoids a resample.
"""

import argparse
import hashlib
import importlib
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
MAX_MUSIC_SECONDS = 180  # tap.MaxMusicSeconds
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


def set_status(ident, status):
    """Set an entry's status (placeholder or final) in place, keeping score.json's layout."""
    path = HERE / "score.json"
    text = path.read_text(encoding="utf-8")
    pattern = re.compile(r'(\{"id": "' + re.escape(ident) + r'".*?"status": ")(placeholder|final)(")', re.S)
    text, count = pattern.subn(lambda m: m.group(1) + status + m.group(3), text, count=1)
    if count:
        path.write_text(text, encoding="utf-8")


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


def source_seconds(source):
    """Length of a source file in seconds, from FFprobe."""
    if not shutil.which("ffprobe"):
        raise Problem("FFprobe is not installed", hint="it comes with FFmpeg, e.g. `brew install ffmpeg`")
    out = subprocess.run(["ffprobe", "-v", "error", "-show_entries", "format=duration", "-of", "csv=p=0", str(source)],
                         capture_output=True, text=True)
    try:
        return float(out.stdout.strip())
    except ValueError:
        raise Problem(f"could not read the length of {source}", hint=out.stderr.strip()[-300:])


def music_length(args, track):
    """Seconds to keep: --length, else --bars, else as many whole bars of the
    score's tempo as the source holds after --start, up to the limit."""
    if args.length:
        return args.length, "--length"
    bar = args.beats * 60 / (args.bpm or track["bpm"])
    if args.bars:
        return args.bars * bar, f"{args.bars} bars"
    if not Path(args.source).exists():
        raise Problem(f"no such file: {args.source}")
    room = source_seconds(args.source) - args.start
    room -= args.seam_ms / 1000 if track["loop"] else 0
    if room < 1:
        raise Problem(f"nothing left after {args.start:g} s in {Path(args.source).name}", hint="start earlier in the take")
    room = min(room, MAX_MUSIC_SECONDS)
    bars = int(room // bar) if track["loop"] else 0
    if track["loop"] and bars >= 4:
        return bars * bar, f"{bars} whole bars at {args.bpm or track['bpm']} BPM"
    return max(1.0, room - (0 if track["loop"] else args.tail)), "the whole source"


def score_text():
    return (HERE / "score.json").read_text(encoding="utf-8")


def set_variants(ident, variants):
    """Rewrite one track's or cue's "variants" list in place, keeping score.json's layout."""
    path = HERE / "score.json"
    text = score_text()
    head = re.compile(r'(\{"id": "' + re.escape(ident) + r'", "file": "[^"]*",)( "variants": \[[^\]]*\],)?')
    listed = "" if not variants else ' "variants": [' + ", ".join(json.dumps(v) for v in variants) + "],"
    text, count = head.subn(lambda m: m.group(1) + listed, text, count=1)
    if not count:
        raise Problem(f"could not find {ident!r} in score.json to update its variants")
    path.write_text(text, encoding="utf-8")


def shown(path):
    return str(path.relative_to(HERE))


def variant_file(track, number):
    stem = Path(track["file"])
    return str(stem.with_name(f"{stem.stem}.{number}{stem.suffix}"))


def import_music(args, con):
    """Cut, seam, level and encode a music loop or stinger. Returns what was written."""
    track = entry("music", args.id)
    channels = 1 if args.mono else 2
    seconds, basis = music_length(args, track)
    if seconds > MAX_MUSIC_SECONDS:
        raise Problem(f"{seconds:.1f} s is longer than the {MAX_MUSIC_SECONDS} s music limit", hint="use fewer --bars or a shorter --length")
    seam = args.seam_ms / 1000 if track["loop"] else 0
    tail = 0 if track["loop"] else args.tail
    con.step(f"cutting {seconds:.2f} s ({basis}) from {Path(args.source).name} at {args.start:g} s"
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
    variants = list(track.get("variants", []))
    if args.to:
        out = HERE / args.to
    elif args.add:
        taken = {track["file"], *variants}
        number = next(n for n in range(2, 100) if variant_file(track, n) not in taken)
        out = HERE / variant_file(track, number)
    else:
        out = HERE / track["file"]
    for bitrate in dict.fromkeys((args.bitrate, "40k", "32k", "24k")):
        with con.working(f"encoding Ogg Opus at {bitrate}"):
            encode(samples, channels, out, bitrate)
        if out.stat().st_size <= MAX_MUSIC_BYTES:
            break
        con.warn(f"{out.stat().st_size:,} bytes at {bitrate} is over the 1 MiB music limit; trying lower")
    else:
        raise Problem("could not fit the music bus's 1 MiB limit", hint="cut fewer --bars")
    if args.add and not args.to:
        variants.append(str(out.relative_to(HERE)))
        set_variants(args.id, variants)
    was = track["status"] if args.no_score else mark_final("music", args.id)
    if not args.no_score:
        forget(shown(out))
    result = {"kind": "music", "id": args.id, "file": shown(out), "seconds": round(seconds, 3),
              "pool": [track["file"], *variants], "added": bool(args.add),
              "channels": channels, "bytes": out.stat().st_size, "bitrate": bitrate, "loop": bool(track["loop"]),
              "status": "final", "was": was}
    con.ok(f"{result['file']}: {seconds:.2f} s, {channels} ch, {result['bytes']:,} bytes at {bitrate}"
           + (f"; the pool now has {len(result['pool'])} takes" if args.add else ""), **result)
    return result


def drop_variant(args, con):
    """Remove variant N (music/<id>.N.opus or sfx/<id>.N.opus) from a pool and delete its files."""
    score = json.loads(score_text())
    track = entry("cue" if any(c["id"] == args.id for c in score["cues"]) else "music", args.id)
    file = variant_file(track, args.number)
    variants = list(track.get("variants", []))
    if file not in variants:
        raise Problem(f"{file} is not in {args.id}'s pool", hint=f"the pool is {', '.join([track['file'], *variants])}")
    variants.remove(file)
    set_variants(args.id, variants)
    (HERE / file).unlink(missing_ok=True)
    (HERE / file).with_suffix(".s16le").unlink(missing_ok=True)
    forget(file)
    result = {"kind": "drop", "id": args.id, "file": file, "pool": [track["file"], *variants]}
    con.ok(f"dropped {file}; {args.id} now has {len(result['pool'])} take(s)", **result)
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
    base = HERE / (args.to or cue["file"])  # with_suffix keeps the 2 in march.2.opus
    with con.working("encoding Ogg Opus and PCM"):
        encode(samples, 1, base.with_suffix(".opus"), "48k")
        base.with_suffix(".s16le").write_bytes(to_pcm(samples))
    was = cue["status"] if args.no_score else mark_final("cue", args.id)
    if not args.no_score:
        forget(shown(base.with_suffix(".opus")))
    files = [shown(base.with_suffix(x)) for x in (".opus", ".s16le")]
    result = {"kind": "cue", "id": args.id, "files": files, "milliseconds": n * 1000 // RATE,
              "onset_ms": round(first * 1000 / RATE, 1), "status": "final", "was": was}
    con.ok(f"{files[0]} and .s16le: {result['milliseconds']} ms (sound began {result['onset_ms']} ms in)", **result)
    return result


# ── reviewed takes ───────────────────────────────────────────────────────────
#
# `mediagen help plans` describes the document sync reads. takes.json records
# which take each generated file came from. It is in mediagen's manifest
# format, so `mediagen lib pack` can archive the originals.

RECORD = HERE / "takes.json"


def read_record():
    return json.loads(RECORD.read_text(encoding="utf-8")) if RECORD.exists() else {"clips": []}


def write_record(record):
    record["clips"].sort(key=lambda c: c["file"])
    RECORD.write_text(json.dumps(record, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")


def forget(file):
    """Drop a file's record, because something other than a take replaced it."""
    record = read_record()
    clips = [c for c in record["clips"] if c["file"] != file]
    if len(clips) != len(record["clips"]):
        write_record({**record, "clips": clips})


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest() if path.exists() else None


def sync(kind, ident, takes, options, con):
    """Make one entry's committed audio match its takes. Returns its files by take id.

    Files that none of these takes made (kept on another machine, or imported
    by hand) stay in the pool."""
    music = kind == "music"
    item = entry("music" if music else "cue", ident)
    record, name_of = read_record(), f"{kind}/{ident}"
    known = {t["id"] for t in takes}
    made = {c["id"]: c for c in record["clips"] if c["entry"] == name_of and c["id"] in known}
    current = [item["file"], *item.get("variants", [])] if item.get("status") == "final" else []
    claimed = {c["file"] for c in made.values()}
    kept = sorted((t for t in takes if t["status"] == "keep"), key=lambda t: -t["rating"])
    unclaimed = [f for f in current if f not in claimed]
    pool = [item["file"], *(variant_file(item, n) for n in range(2, len(unclaimed) + len(kept) + 1))]
    pool = pool[: len(unclaimed) + len(kept)]
    moves = dict(zip(unclaimed, pool))
    plan = list(zip(kept, pool[len(unclaimed):]))

    def reusable(take):
        # The hash catches a file that something else has replaced.
        clip = made.get(take["id"])
        return clip and all(clip.get(k, 0) == take.get(k, 0) for k in ("start", "end")) and digest(HERE / clip["file"]) == clip["sha256"]

    used = {take["id"]: name for take, name in plan}
    if (pool == current and all(a == b for a, b in moves.items()) and len(made) == len(plan)
            and all(reusable(take) and made[take["id"]]["file"] == name for take, name in plan)):
        return used

    # Encode what is new first, so a failed import leaves the game as it was.
    with tempfile.TemporaryDirectory(dir=HERE, prefix=".sync-") as tmp:
        staged = {}
        for take, name in plan:
            if not reusable(take):
                out = Path(tmp) / Path(name).name
                con.step(f"{ident}: importing {Path(take['path']).name} as {name}")
                args = ["music" if music else "cue", ident, take["path"], "--start", str(take["start"]), "--no-score",
                        "--to", str(out), *options]
                if music and item["loop"] and take.get("end"):
                    args += ["--length", str(round(take["end"] - take["start"], 3))]
                (import_music if music else import_cue)(parser().parse_args(args), con)
                staged[name] = out
        for old, name in [*moves.items(), *((made[t["id"]]["file"], n) for t, n in plan if reusable(t))]:
            staged[name] = (HERE / old).rename(Path(tmp) / f"kept-{Path(name).name}")
            if (HERE / old).with_suffix(".s16le").exists():
                (HERE / old).with_suffix(".s16le").rename(staged[name].with_suffix(".s16le"))
        for old in {*current, *claimed}:
            (HERE / old).unlink(missing_ok=True)
            (HERE / old).with_suffix(".s16le").unlink(missing_ok=True)
        for name, source in staged.items():
            source.rename(HERE / name)
            if source.with_suffix(".s16le").exists():
                source.with_suffix(".s16le").rename((HERE / name).with_suffix(".s16le"))

    clips = []
    for c in record["clips"]:
        if c["entry"] != name_of:
            clips.append(c)
        elif c["file"] in moves:  # made by a take that is not here
            clips.append({**c, "file": moves[c["file"]]})
    for take, name in plan:
        clips.append({"file": name, "entry": name_of, "id": take["id"], "sha256": digest(HERE / name), "start": take["start"], "end": take.get("end", 0),
                      "kind": kind, "tool": take["tool"], "model": take["model"], "prompt": take["prompt"],
                      "raw": f"raw/{kind}-{ident}-{Path(take['path']).name}", "raw_sha256": take["sha256"]})
    write_record({**record, "clips": clips})
    set_variants(ident, pool[1:])
    set_status(ident, "final" if pool else "placeholder")
    if not pool:
        importlib.import_module("placeholders").render_all({ident}, con)
    return used


def sync_stdin(con):
    if sys.stdin.isatty():
        raise Problem("sync reads a document from mediagen", hint="run `mediagen plan sync`, or keep a take in `mediagen serve`")
    doc = json.load(sys.stdin)
    used = sync(doc["kind"], doc["id"], doc["takes"], doc["entry"].get("import", []), con)
    item = entry("music" if doc["kind"] == "music" else "cue", doc["id"])
    files = [item["file"], *item.get("variants", [])] if item["status"] == "final" else []
    summary = f"{doc['id']} plays {', '.join(files) or 'its placeholder'}"
    if con.json:
        con.emit({"ok": True, "command": con.command, "summary": summary, "used": used, "events": con.events})
    else:
        con.done(summary)


def parser():
    p = argparse.ArgumentParser(prog="import.py", description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    p.add_argument("--json", action="store_true", help="print one JSON document instead of prose (for agents)")
    sub = p.add_subparsers(dest="kind", required=True, metavar="{music,cue,drop,sync}")
    music = sub.add_parser("music", help="import a music loop or stinger")
    music.add_argument("id", help="track id from score.json, e.g. town")
    music.add_argument("source", help="any file FFmpeg reads")
    music.add_argument("--start", type=float, default=0.0, help="seconds into the source where the loop begins (a downbeat)")
    music.add_argument("--bpm", type=float, help="tempo of the source (default: the score's bpm)")
    music.add_argument("--bars", type=int, help="bars to keep (default: as many whole bars as the source holds, up to 180 s)")
    music.add_argument("--beats", type=int, default=4, help="beats per bar (default 4)")
    music.add_argument("--length", type=float, help="seconds to keep instead of bars (stingers)")
    music.add_argument("--seam-ms", type=int, default=250, help="loop crossfade in ms (default 250)")
    music.add_argument("--tail", type=float, default=1.5, help="ring-out kept after a stinger, seconds (default 1.5)")
    music.add_argument("--mono", action="store_true", help="encode one channel")
    music.add_argument("--bitrate", default="48k", help="first Opus bitrate to try (default 48k, plenty for the period)")
    music.add_argument("--add", action="store_true", help="add to the track's pool of variants instead of replacing its main file")
    music.add_argument("--rms", type=float, default=-20.0, help="active-signal RMS target in dBFS (default -20)")
    music.add_argument("--to", help="write this file (relative to assets/audio) instead of the track's own")
    music.add_argument("--no-score", action="store_true", help="leave score.json alone (the caller manages it)")
    cue = sub.add_parser("cue", help="import an effect cue")
    cue.add_argument("id", help="cue id from score.json, e.g. blade-hit")
    cue.add_argument("source", help="any file FFmpeg reads")
    cue.add_argument("--start", type=float, default=0.0, help="seconds into the source to start looking for the sound")
    cue.add_argument("--length", type=int, help="milliseconds to keep (default: the score's duration_ms, at most 2000)")
    cue.add_argument("--to", help="write this .opus file, and its .s16le, instead of the cue's own")
    cue.add_argument("--no-score", action="store_true", help="leave score.json alone (the caller manages it)")
    drop = sub.add_parser("drop", help="remove a variant from a track's or an effect's pool")
    drop.add_argument("id", help="track or cue id, e.g. town")
    drop.add_argument("number", type=int, help="the variant's number: 3 drops music/town.3.opus")
    sub.add_parser("sync", help="make an entry's audio match its takes, read from stdin (mediagen runs this)")
    return p


def main(argv=None):
    args = parser().parse_args(argv)
    con = Console(f"import {args.kind}", args.json)

    def body():
        if args.kind == "sync":
            sync_stdin(con)
            return
        if args.kind == "drop":
            con.title(f"Dropping variant {args.number} of {args.id}")
            con.done("Pool updated.", **drop_variant(args, con))
            return
        con.title(f"Importing {args.kind} {args.id}", str(args.source))
        result = (import_music if args.kind == "music" else import_cue)(args, con)
        con.done(f"{args.id} is final; listen in the game before committing.", **result)

    return con.run(body)


if __name__ == "__main__":
    sys.exit(main())
