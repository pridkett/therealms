#!/usr/bin/env python3
"""Generate The Realms sound effects with the ElevenLabs API.

Prompts, durations and prompt influence come from prompts/ELEVENLABS.md, so
that file stays the one place a cue's sound is described. Each cue gets
several takes in assets/audio/takes/<id>/. Listen, pick one, and `pick`
imports it through import.py: trim, cut to the score's duration, level to
-22 dBFS, write Opus and PCM, and mark the cue final in score.json.

    export ELEVENLABS_API_KEY=...            # from elevenlabs.io, Profile > API keys
    python3 assets/audio/elevenlabs.py list
    python3 assets/audio/elevenlabs.py generate ui-move ui-select
    python3 assets/audio/elevenlabs.py generate --category combat --takes 3
    python3 assets/audio/elevenlabs.py generate --all --dry-run   # cost estimate, no calls
    python3 assets/audio/elevenlabs.py pick ui-move 2               # import take 2
    python3 assets/audio/elevenlabs.py generate ui-move --pick 1    # unattended: import take 1

Only Python 3's standard library is needed to call the API. FFmpeg with
libopus is needed to import, as for import.py. Takes are not committed (see
takes/.gitignore); only the imported clips are.
"""

import argparse
import json
import os
import re
import subprocess
import sys
import time
import urllib.error
import urllib.request
from pathlib import Path

HERE = Path(__file__).resolve().parent
PROMPTS = HERE / "prompts" / "ELEVENLABS.md"
TAKES = HERE / "takes"
ENDPOINT = "https://api.elevenlabs.io/v1/sound-generation"
KEY_ENV = "ELEVENLABS_API_KEY"
# mp3_44100_128 works on every plan; PCM and WAV at 44.1 kHz need Pro.
DEFAULT_FORMAT = "mp3_44100_128"
DEFAULT_MODEL = "eleven_text_to_sound_v2"
MODELS = ("eleven_text_to_sound_v2", "eleven_text_to_sound_v3")


def parse_prompts(text):
    """Return {cue id: {prompt, duration, influence, loop, category}} from the
    markdown: a '# Category' heading, then '## id' sections with Prompt and
    Duration lines."""
    cues, category, current = {}, None, None
    for line in text.splitlines():
        if line.startswith("# ") and not line.startswith("# ElevenLabs"):
            category, current = line[2:].strip().lower(), None
        elif line.startswith("## "):
            ident = line[3:].strip()
            current = None if " " in ident else cues.setdefault(ident, {"category": category})
        elif current is not None:
            if m := re.match(r"- \*\*Prompt:\*\* (.+)", line):
                current["prompt"] = m.group(1).strip()
            elif m := re.match(r"- \*\*Duration:\*\* ([\d.]+) s · \*\*Prompt influence:\*\* ([\d.]+) · \*\*Loop:\*\* (\w+)", line):
                current["duration"] = float(m.group(1))
                current["influence"] = float(m.group(2))
                current["loop"] = m.group(3) == "on"
    missing = [i for i, c in cues.items() if "prompt" not in c or "duration" not in c]
    if missing:
        raise SystemExit(f"{PROMPTS.name}: no Prompt or Duration line for {', '.join(missing)}")
    return cues


def score_cues():
    score = json.loads((HERE / "score.json").read_text(encoding="utf-8"))
    return {c["id"]: c for c in score["cues"]}


def select(args, prompts, score):
    if args.ids:
        unknown = [i for i in args.ids if i not in prompts]
        if unknown:
            raise SystemExit(f"no prompt for {', '.join(unknown)} in {PROMPTS.name} (see `list`)")
        chosen = args.ids
    elif args.category:
        chosen = [i for i, c in prompts.items() if c["category"] == args.category.lower()]
        if not chosen:
            cats = sorted({c["category"] for c in prompts.values()})
            raise SystemExit(f"no cues in category {args.category!r}; categories: {', '.join(cats)}")
    elif args.all:
        chosen = list(prompts)
    else:
        raise SystemExit("name cue ids, --category NAME or --all")
    if not args.force and not args.ids:
        chosen = [i for i in chosen if score.get(i, {}).get("status") != "final"]
    return chosen


def request(key, body, fmt, retries=4):
    """POST one generation; return the audio bytes."""
    url = f"{ENDPOINT}?output_format={fmt}"
    data = json.dumps(body).encode()
    for attempt in range(retries + 1):
        req = urllib.request.Request(url, data=data, method="POST", headers={
            "xi-api-key": key, "Content-Type": "application/json", "Accept": "audio/*"})
        try:
            with urllib.request.urlopen(req, timeout=120) as resp:
                return resp.read()
        except urllib.error.HTTPError as err:
            detail = err.read().decode(errors="replace")[:500]
            if err.code in (429, 500, 502, 503, 504) and attempt < retries:
                wait = 2 ** attempt * 2
                print(f"  HTTP {err.code}, retrying in {wait}s", file=sys.stderr)
                time.sleep(wait)
                continue
            if err.code == 401:
                raise SystemExit(f"ElevenLabs refused the key (401). Check ${KEY_ENV}. {detail}")
            raise SystemExit(f"ElevenLabs HTTP {err.code}: {detail}")
        except urllib.error.URLError as err:
            if attempt < retries:
                time.sleep(2 ** attempt * 2)
                continue
            raise SystemExit(f"could not reach ElevenLabs: {err.reason}")
    raise SystemExit("ElevenLabs kept failing; try again later")


def extension(fmt):
    return {"mp3": ".mp3", "opus": ".ogg", "wav": ".wav", "pcm": ".pcm"}.get(fmt.split("_")[0], ".bin")


def take_path(ident, n, fmt):
    return TAKES / ident / f"take-{n}{extension(fmt)}"


def find_take(ident, n):
    found = sorted((TAKES / ident).glob(f"take-{n}.*"))
    if not found:
        raise SystemExit(f"no take {n} for {ident} in {TAKES / ident}; run generate first")
    return found[0]


def import_take(ident, n, length=None):
    path = find_take(ident, n)
    if path.suffix == ".pcm":
        raise SystemExit("raw PCM takes cannot be imported; generate with an mp3, opus or wav --format")
    cmd = [sys.executable, str(HERE / "import.py"), "cue", ident, str(path)]
    if length:
        cmd += ["--length", str(length)]
    subprocess.run(cmd, check=True)


def generate(args):
    prompts, score = parse_prompts(PROMPTS.read_text(encoding="utf-8")), score_cues()
    chosen = select(args, prompts, score)
    if not chosen:
        print("nothing to generate: every selected cue is final (use --force or name the ids)")
        return
    seconds = sum(prompts[i]["duration"] for i in chosen) * args.takes
    print(f"{len(chosen)} cue(s) × {args.takes} take(s), about {seconds:.1f} s of audio with {args.model}, {args.format}")
    if args.dry_run:
        for i in chosen:
            c = prompts[i]
            print(f"  {i}: {c['duration']} s, influence {c['influence']}: {c['prompt']}")
        return
    key = os.environ.get(KEY_ENV)
    if not key:
        raise SystemExit(f"set ${KEY_ENV} to an ElevenLabs API key (elevenlabs.io > Profile > API keys)")
    TAKES.mkdir(exist_ok=True)
    (TAKES / ".gitignore").write_text("*\n")
    for ident in chosen:
        c = prompts[ident]
        body = {"text": c["prompt"], "duration_seconds": max(0.5, min(30.0, c["duration"])),
                "prompt_influence": c["influence"], "loop": c["loop"], "model_id": args.model}
        (TAKES / ident).mkdir(parents=True, exist_ok=True)
        for n in range(1, args.takes + 1):
            path = take_path(ident, n, args.format)
            if path.exists() and not args.force:
                print(f"  {ident} take {n}: kept {path.relative_to(HERE)}")
                continue
            path.write_bytes(request(key, body, args.format))
            print(f"  {ident} take {n}: {path.relative_to(HERE)}")
        if args.pick:
            import_take(ident, args.pick)
    if not args.pick:
        print(f"listen in {TAKES}, then: python3 {Path(__file__).name} pick <id> <take>")


def list_cues(args):
    prompts, score = parse_prompts(PROMPTS.read_text(encoding="utf-8")), score_cues()
    for ident, c in prompts.items():
        status = score.get(ident, {}).get("status", "not in score")
        takes = len(list((TAKES / ident).glob("take-*"))) if (TAKES / ident).exists() else 0
        print(f"{c['category']:<10} {ident:<22} {status:<12} {takes} take(s)  {c['duration']} s")


def pick(args):
    import_take(args.id, args.take, args.length)


def main():
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = p.add_subparsers(dest="command", required=True)
    sub.add_parser("list", help="cues, their status and takes").set_defaults(run=list_cues)
    g = sub.add_parser("generate", help="request takes from ElevenLabs")
    g.add_argument("ids", nargs="*", help="cue ids (default: use --category or --all)")
    g.add_argument("--category", help="every placeholder cue in a category, e.g. combat")
    g.add_argument("--all", action="store_true", help="every placeholder cue")
    g.add_argument("--takes", type=int, default=4, help="variations per cue (default 4)")
    g.add_argument("--model", default=DEFAULT_MODEL, choices=MODELS)
    g.add_argument("--format", default=DEFAULT_FORMAT, help=f"output_format (default {DEFAULT_FORMAT})")
    g.add_argument("--force", action="store_true", help="regenerate existing takes and include final cues")
    g.add_argument("--pick", type=int, help="import this take of each cue straight away")
    g.add_argument("--dry-run", action="store_true", help="show what would be requested")
    g.set_defaults(run=generate)
    k = sub.add_parser("pick", help="import a take into the score")
    k.add_argument("id")
    k.add_argument("take", type=int)
    k.add_argument("--length", type=int, help="milliseconds (default: the score's duration_ms)")
    k.set_defaults(run=pick)
    args = p.parse_args()
    if getattr(args, "takes", 1) < 1:
        raise SystemExit("--takes must be at least 1")
    args.run(args)


if __name__ == "__main__":
    main()
