#!/usr/bin/env -S uv run --script
# /// script
# requires-python = ">=3.11"
# dependencies = ["rich>=13"]
# ///
"""Generate The Realms effects and music with ElevenLabs, directly or through
simple-llm-proxy, and import the takes you like into the score.

How it fits together

    prompts/ELEVENLABS.md        64 effect cues   ─┐
    prompts/ELEVENLABS-MUSIC.md  17 music tracks  ─┤ generate ─▶ takes/<id>/take-N.opus
                                                    │                   │ listen
    score.json  (status: placeholder → final)  ◀────┴──── pick ◀────────┘ (runs import.py)

Takes arrive as Ogg Opus at 48 kHz, the codec and rate the game ships, so
nothing is resampled or transcoded through MP3 on the way in. TAP clients play
Ogg Opus and raw s16le PCM only (no Vorbis). import.py trims and levels the
take, then writes those delivery formats.

Where requests go

    direct        ELEVENLABS_API_KEY=...       (elevenlabs.io > Profile > API keys)
    proxy         ELEVENLABS_PROXY_URL=https://your-simple-llm-proxy
                  ELEVENLABS_PROXY_KEY=...     (an app key; the proxy holds the real one)
                  ELEVENLABS_SFX_MODEL / ELEVENLABS_MUSIC_MODEL  proxy aliases, found
                  automatically when the key has exactly one sfx or music alias

The proxy URL wins when both are set.

Commands

    assets/audio/elevenlabs.py models                    # where requests go, aliases this key may use
    assets/audio/elevenlabs.py list [--music]            # every cue or track, status, takes on disk
    assets/audio/elevenlabs.py generate ui-move ui-select
    assets/audio/elevenlabs.py generate --category combat --takes 3
    assets/audio/elevenlabs.py generate --all --dry-run  # the exact requests, nothing sent
    assets/audio/elevenlabs.py pick ui-move 2
    assets/audio/elevenlabs.py generate --music hub --takes 4
    assets/audio/elevenlabs.py reject --music hub 3       # drop the weak ones
    assets/audio/elevenlabs.py pick --music hub all       # every take left joins hub's pool
    assets/audio/elevenlabs.py ui                         # or do all of it in a browser page

Music rotates: a looping track keeps a pool of takes, and the game crossfades
from one to the next, so keep every take that is good enough. `pick --music
<id> <n> --add` adds a single take to the pool.

For agents: put --json before the command (`elevenlabs.py --json list`) to get
exactly one JSON document on stdout: {"ok", "command", "summary", "result",
"events"}, or {"ok": false, "error", "hint"} with exit status 1.

Runs with uv (directly, thanks to the header above) or plain python3; rich is
only for looks. Importing needs FFmpeg with libopus. Takes are git-ignored.
"""

from __future__ import annotations

import argparse
import importlib
import json
import os
import re
import sys
import time
import urllib.error
import urllib.request
from pathlib import Path

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
from _console import Console, Problem  # noqa: E402

PROMPTS = HERE / "prompts" / "ELEVENLABS.md"
MUSIC_PROMPTS = HERE / "prompts" / "ELEVENLABS-MUSIC.md"
TAKES = Path(os.environ.get("REALMS_TAKES_DIR") or HERE / "takes").expanduser().resolve()

DIRECT_URL = "https://api.elevenlabs.io"
KEY_ENV = "ELEVENLABS_API_KEY"
PROXY_URL_ENV = "ELEVENLABS_PROXY_URL"
PROXY_KEY_ENV = "ELEVENLABS_PROXY_KEY"

# Ogg Opus at 48 kHz is what the game ships, so takes need no resample and
# skip a lossy MP3 generation. Use --format mp3_44100_128 if a plan refuses it.
DEFAULT_FORMAT = "opus_48000_128"
FORMATS = {"opus": ".opus", "mp3": ".mp3", "wav": ".wav", "pcm": ".pcm"}
DEFAULT_SFX_MODEL = "eleven_text_to_sound_v2"  # direct only; music uses the API's default

# kind: (path, alias env var, README default alias, words that identify an alias)
KINDS = {
    "sfx": ("/v1/sound-generation", "ELEVENLABS_SFX_MODEL", "game-sfx", ("sfx", "sound", "effect")),
    "music": ("/v1/music", "ELEVENLABS_MUSIC_MODEL", "game-music", ("music", "song")),
}


# ── prompts and the score ────────────────────────────────────────────────────

def parse_prompts(text: str, source: Path = PROMPTS) -> dict[str, dict]:
    """Read '## id' sections (under '# Category' headings for effects) with a
    Prompt line and either Duration (effects) or Length (music)."""
    entries: dict[str, dict] = {}
    category, current = None, None
    for line in text.splitlines():
        if line.startswith("# ") and not line.startswith("# ElevenLabs"):
            category, current = line[2:].strip().lower(), None
        elif line.startswith("## "):
            ident = line[3:].strip()
            current = None if " " in ident else entries.setdefault(ident, {"category": category})
        elif current is not None:
            if m := re.match(r"- \*\*Prompt:\*\* (.+)", line):
                current["prompt"] = m.group(1).strip()
            elif m := re.match(r"- \*\*Duration:\*\* ([\d.]+) s · \*\*Prompt influence:\*\* ([\d.]+) · \*\*Loop:\*\* (\w+)", line):
                current.update(duration=float(m.group(1)), influence=float(m.group(2)), loop=m.group(3) == "on")
            elif m := re.match(r"- \*\*Length:\*\* (\d+) s · \*\*Instrumental:\*\* (\w+)", line):
                current.update(duration=float(m.group(1)), instrumental=m.group(2) == "yes")
    missing = [i for i, c in entries.items() if "prompt" not in c or "duration" not in c]
    if missing:
        raise Problem(f"{source.name} has no Prompt or Duration/Length line for {', '.join(missing)}",
                      hint=f"fix those sections in {source.relative_to(HERE)}")
    return entries


def load_prompts(music: bool) -> dict[str, dict]:
    source = MUSIC_PROMPTS if music else PROMPTS
    return parse_prompts(source.read_text(encoding="utf-8"), source)


def score_entries(music: bool) -> dict[str, dict]:
    score = json.loads((HERE / "score.json").read_text(encoding="utf-8"))
    return {c["id"]: c for c in score["music" if music else "cues"]}


def select(args, prompts: dict, score: dict) -> list[str]:
    """Named ids always; --category/--all skip entries already final unless --force."""
    source = (MUSIC_PROMPTS if args.music else PROMPTS).name
    if args.ids:
        unknown = [i for i in args.ids if i not in prompts]
        if unknown:
            raise Problem(f"no prompt for {', '.join(unknown)} in {source}",
                          hint=f"`elevenlabs.py list{' --music' if args.music else ''}` shows the ids")
        return list(args.ids)
    if args.category:
        chosen = [i for i, c in prompts.items() if c["category"] == args.category.lower()]
        if not chosen:
            cats = sorted({c["category"] for c in prompts.values()})
            raise Problem(f"no cues in category {args.category!r}", hint=f"categories: {', '.join(cats)}")
    elif args.all:
        chosen = list(prompts)
    else:
        raise Problem("nothing selected", hint="name ids, or use --category NAME or --all")
    return chosen if args.force else [i for i in chosen if score.get(i, {}).get("status") != "final"]


# ── where requests go ────────────────────────────────────────────────────────

class Endpoint:
    """ElevenLabs itself, or simple-llm-proxy in front of it. They differ in
    auth (xi-api-key vs a bearer app key) and in how a model is named
    (model_id vs a proxy alias in "model"); paths and bodies are the same."""

    def __init__(self, con: Console):
        self.con = con
        proxy = os.environ.get(PROXY_URL_ENV, "").strip().rstrip("/")
        self.proxy = bool(proxy)
        self.base = proxy or DIRECT_URL
        self.key_env = PROXY_KEY_ENV if self.proxy else KEY_ENV
        self.key = os.environ.get(self.key_env, "").strip()
        self._models: list[str] | None = None

    def describe(self) -> str:
        return f"simple-llm-proxy at {self.base}" if self.proxy else "ElevenLabs directly"

    def require_key(self) -> None:
        if self.key:
            return
        if self.proxy:
            raise Problem(f"${PROXY_KEY_ENV} is not set", hint=f"set it to an app key for the proxy at {self.base}")
        raise Problem(f"${KEY_ENV} is not set",
                      hint=f"set it to an ElevenLabs API key, or set ${PROXY_URL_ENV} and ${PROXY_KEY_ENV} "
                           "to go through simple-llm-proxy")

    def headers(self) -> dict[str, str]:
        auth = {"Authorization": f"Bearer {self.key}"} if self.proxy else {"xi-api-key": self.key}
        return {**auth, "Content-Type": "application/json", "Accept": "audio/*", "User-Agent": "realms-audio"}

    def models(self) -> list[str]:
        """Aliases this app key may use, from the proxy's GET /v1/models."""
        if self._models is None:
            req = urllib.request.Request(f"{self.base}/v1/models", headers=self.headers())
            try:
                with urllib.request.urlopen(req, timeout=30) as resp:
                    self._models = [m["id"] for m in json.load(resp).get("data", [])]
            except urllib.error.HTTPError as err:
                raise Problem(f"the proxy refused to list models (HTTP {err.code})",
                              hint=f"check ${PROXY_KEY_ENV}: {err.read().decode(errors='replace')[:200]}")
            except (urllib.error.URLError, ValueError, KeyError) as err:
                raise Problem(f"could not list models at {self.base}/v1/models", hint=str(err))
        return self._models

    def resolve(self, kind: str, model: str | None) -> tuple[str | None, str]:
        """Pick the model and say why: --model, the alias env var, the README
        default if the key has it, or the key's one alias that names the kind."""
        _, env, default, words = KINDS[kind]
        if model:
            return model, "--model"
        if not self.proxy:
            return (DEFAULT_SFX_MODEL, "default") if kind == "sfx" else (None, "API default")
        if os.environ.get(env):
            return os.environ[env], f"${env}"
        available = self.models()
        if default in available:
            return default, "proxy default"
        matches = [m for m in available if any(w in m.lower() for w in words)]
        if len(matches) == 1:
            return matches[0], "the key's only matching alias"
        raise Problem(f"no {kind} model alias for this key",
                      hint=f"aliases this key may use: {', '.join(available) or 'none'}. "
                           f"Set ${env} (or --model) to the {kind} alias in the proxy's config, "
                           "and add it to the app key's allowed_models.",
                      available=available)

    def body(self, kind: str, entry: dict, model: str | None) -> dict:
        if kind == "music":
            body = {"prompt": entry["prompt"], "music_length_ms": int(entry["duration"] * 1000),
                    "force_instrumental": entry.get("instrumental", True)}
        else:
            body = {"text": entry["prompt"], "duration_seconds": max(0.5, min(30.0, entry["duration"])),
                    "prompt_influence": entry["influence"], "loop": entry["loop"]}
        if model:
            body["model" if self.proxy else "model_id"] = model
        return body

    def generate(self, kind: str, body: dict, fmt: str, retries: int = 4) -> tuple[bytes, dict]:
        """POST one generation. Returns the audio and what the server said about it."""
        url = f"{self.base}{KINDS[kind][0]}?output_format={fmt}"
        data = json.dumps(body).encode()
        for attempt in range(retries + 1):
            req = urllib.request.Request(url, data=data, method="POST", headers=self.headers())
            try:
                with urllib.request.urlopen(req, timeout=600) as resp:
                    meta = {k: resp.headers[h] for k, h in (("accounting_id", "X-LLM-Accounting-ID"),
                            ("character_cost", "character-cost"), ("song_id", "song-id")) if resp.headers.get(h)}
                    return resp.read(), meta
            except urllib.error.HTTPError as err:
                detail = err.read().decode(errors="replace")[:500]
                if err.code in (429, 500, 502, 503, 504) and attempt < retries:
                    wait = 2 ** attempt * 2
                    self.con.warn(f"HTTP {err.code} from {self.describe()}, retrying in {wait} s", status=err.code)
                    time.sleep(wait)
                    continue
                if err.code == 404 and self.proxy and "model_not_found" in detail:
                    raise Problem(f"the proxy has no model {body.get('model')!r}",
                                  hint=f"aliases this key may use: {', '.join(self.models()) or 'none'}. "
                                       f"Set ${KINDS[kind][1]} or --model.")
                if err.code in (401, 403):
                    raise Problem(f"{self.describe()} refused the key (HTTP {err.code})",
                                  hint=f"check ${self.key_env}. {detail}")
                if err.code == 402 or "HTTP 402" in detail:
                    raise Problem(f"ElevenLabs refused for billing reasons (HTTP 402) via {self.describe()}",
                                  hint="the account's plan does not cover this request. Music needs a paid plan; "
                                       f"{fmt} may need a higher tier than mp3_44100_128 (try --format mp3_44100_128). "
                                       f"{detail}")
                if err.code == 422 or "output_format" in detail:
                    raise Problem(f"{self.describe()} rejected the request (HTTP {err.code})",
                                  hint=f"{detail}  If it names the format, try --format mp3_44100_128.")
                raise Problem(f"{self.describe()} answered HTTP {err.code}", hint=detail)
            except urllib.error.URLError as err:
                if attempt < retries:
                    time.sleep(2 ** attempt * 2)
                    continue
                raise Problem(f"could not reach {self.describe()}", hint=str(err.reason))
        raise Problem("the API kept failing", hint="try again later")


# ── takes ────────────────────────────────────────────────────────────────────
#
# A take is an audio file in takes/<id>/ (effects) or takes/music/<id>/ with a
# JSON sidecar beside it: take-3.opus and take-3.json. The sidecar records the
# settings that made the take, and your review of it:
#
#   {"take": 3, "status": "unreviewed" | "accepted" | "rejected", "rating": 0-5,
#    "settings": {"prompt", "seconds", "model", "format", ...}, "start": 0.0,
#    "imported": "music/hub.2.opus" or null, "created": "...", "accounting_id": "..."}
#
# The takes directory is the source of truth for review and is never
# committed. sync() derives what is committed from it: a music track's pool is
# its accepted takes, best rated first (the first is the main file); an effect
# uses its best accepted take. With nothing accepted, the procedural
# placeholder comes back. Rejected takes stay on disk, just unused.

STATUSES = ("unreviewed", "accepted", "rejected")
AUDIO_SUFFIXES = (".opus", ".ogg", ".mp3", ".wav", ".pcm")


def extension(fmt: str) -> str:
    return FORMATS.get(fmt.split("_")[0], ".bin")


def take_dir(ident: str, music: bool) -> Path:
    return TAKES / "music" / ident if music else TAKES / ident


def takes_on_disk(ident: str, music: bool) -> list[Path]:
    folder = take_dir(ident, music)
    return sorted(f for f in folder.glob("take-*") if f.suffix in AUDIO_SUFFIXES) if folder.exists() else []


def rel(path: Path) -> str:
    """A take as takes/..., anything else relative to assets/audio."""
    for root, prefix in ((TAKES, "takes/"), (HERE, "")):
        try:
            return prefix + str(path.relative_to(root))
        except ValueError:
            continue
    return str(path)


def take_audio(ident: str, music: bool, n: int) -> Path | None:
    found = [f for f in take_dir(ident, music).glob(f"take-{n}.*") if f.suffix in AUDIO_SUFFIXES]
    return found[0] if found else None


def read_take(ident: str, music: bool, n: int) -> dict:
    audio = take_audio(ident, music, n)
    if audio is None:
        raise Problem(f"no take {n} for {ident}",
                      hint=f"run `elevenlabs.py generate{' --music' if music else ''} {ident}` first")
    record = {"take": n, "status": "unreviewed", "rating": 0, "settings": {}, "start": 0.0, "imported": None}
    side = audio.with_suffix(".json")
    if side.exists():
        try:
            record.update(json.loads(side.read_text(encoding="utf-8")))
        except ValueError:
            pass  # a hand-mangled sidecar falls back to defaults
    record["file"] = rel(audio)
    record["path"] = audio
    return record


def write_take(record: dict) -> None:
    data = {k: v for k, v in record.items() if k not in ("path", "file")}
    record["path"].with_suffix(".json").write_text(json.dumps(data, indent=2) + "\n", encoding="utf-8")


def all_takes(ident: str, music: bool) -> list[dict]:
    return [read_take(ident, music, n) for n in take_numbers(ident, music)]


def take_numbers(ident: str, music: bool) -> list[int]:
    return sorted({int(m.group(1)) for f in takes_on_disk(ident, music) if (m := re.match(r"take-(\d+)\.", f.name))})


def generation_settings(kind: str, entry: dict, body: dict, endpoint: "Endpoint", fmt: str) -> dict:
    """What made a take, in the words the review page shows and edits."""
    settings = {"prompt": entry["prompt"], "seconds": entry["duration"], "format": fmt,
                "model": body.get("model") or body.get("model_id") or "API default", "via": endpoint.describe()}
    if kind == "sfx":
        settings.update(influence=entry["influence"], loop=entry["loop"])
    else:
        settings.update(instrumental=entry.get("instrumental", True))
    return settings


def save_new_take(ident: str, music: bool, audio: bytes, fmt: str, settings: dict, meta: dict) -> dict:
    """Write audio as the next take with its sidecar. Returns the record."""
    folder = take_dir(ident, music)
    folder.mkdir(parents=True, exist_ok=True)
    TAKES.mkdir(parents=True, exist_ok=True)
    (TAKES / ".gitignore").write_text("*\n")
    n = max(take_numbers(ident, music), default=0) + 1
    out = folder / f"take-{n}{extension(fmt)}"
    out.write_bytes(audio)
    record = {"take": n, "status": "unreviewed", "rating": 0, "settings": settings, "start": 0.0, "imported": None,
              "created": time.strftime("%Y-%m-%dT%H:%M:%S%z"), **meta, "path": out, "file": rel(out)}
    write_take(record)
    return record


def importer():
    return importlib.import_module("import")


def run_import(con: Console, ident: str, music: bool, source: Path, extra: list[str]) -> dict:
    """Run import.py in this process so its result joins ours."""
    if source.suffix == ".pcm":
        raise Problem("raw PCM takes carry no header to import", hint="generate with an opus, wav or mp3 --format")
    imp = importer()
    args = imp.parser().parse_args(["music" if music else "cue", ident, str(source), *extra])
    return (imp.import_music if music else imp.import_cue)(args, con)


def restore_placeholder(con: Console, ident: str) -> None:
    importer().set_status(ident, "placeholder")
    placeholders = importlib.import_module("placeholders")
    placeholders.render_all({ident}, con)


def sync(con: Console, ident: str, music: bool) -> dict:
    """Make the committed audio for one entry match its reviewed takes."""
    records = all_takes(ident, music)
    if not records:
        return {"id": ident, "changed": False}
    imp = importer()
    entry = imp.entry("music" if music else "cue", ident)
    accepted = sorted((r for r in records if r["status"] == "accepted"), key=lambda r: (-r.get("rating", 0), r["take"]))
    if music:
        names = [entry["file"]] + [imp.variant_file(entry, k) for k in range(2, len(accepted) + 1)]
    else:
        names = [entry["file"]] if accepted else []
        accepted = accepted[:1]
    desired = {r["take"]: name for r, name in zip(accepted, names)}
    changed = False
    # Takes no longer used give up their files (a placeholder or another take may replace them).
    for r in records:
        if r.get("imported") and r["take"] not in desired:
            if r["imported"] not in desired.values():
                (HERE / r["imported"]).unlink(missing_ok=True)
                if not music:
                    (HERE / r["imported"]).with_suffix(".s16le").unlink(missing_ok=True)
            r["imported"] = None
            write_take(r)
            changed = True
    # Accepted takes whose file is right stay; ones that moved are renamed
    # through a temporary name, so two takes can swap places.
    moving = [r for r in accepted if r.get("imported") and r["imported"] != desired[r["take"]] and (HERE / r["imported"]).exists()]
    for r in moving:
        tmp = HERE / f"{r['imported']}.moving-{r['take']}"
        (HERE / r["imported"]).rename(tmp)
        r["imported"] = rel(tmp)
    for r in accepted:
        want = desired[r["take"]]
        if r.get("imported") == want and (HERE / want).exists() and r.get("imported_start") == r.get("start", 0.0):
            continue
        if r.get("imported") and (HERE / r["imported"]).exists() and r.get("imported_start") == r.get("start", 0.0):
            (HERE / r["imported"]).rename(HERE / want)
            con.step(f"{ident}: take {r['take']} becomes {want}")
        else:
            extra = ["--no-score", "--start", str(r.get("start", 0.0))]
            if music:
                extra += ["--to", want]
            con.step(f"{ident}: importing take {r['take']} as {want}")
            run_import(con, ident, music, r["path"], extra)
        r["imported"], r["imported_start"] = want, r.get("start", 0.0)
        write_take(r)
        changed = True
    if music:
        stale = [v for v in entry.get("variants", []) if v not in desired.values()]
        for v in stale:
            (HERE / v).unlink(missing_ok=True)
        imp.set_variants(ident, list(desired.values())[1:])
        changed = changed or bool(stale)
    if accepted:
        imp.set_status(ident, "final")
    elif entry.get("status") == "final" or changed:
        restore_placeholder(con, ident)
        changed = True
    pool = list(desired.values())
    if changed:
        con.ok(f"{ident}: " + (f"plays {', '.join(pool)}" if pool else "back to its placeholder"), id=ident, pool=pool)
    return {"id": ident, "changed": changed, "pool": pool}


# ── commands ─────────────────────────────────────────────────────────────────

def cmd_models(args, con: Console) -> None:
    endpoint = Endpoint(con)
    con.title("ElevenLabs routing", endpoint.describe())
    rows = []
    if endpoint.proxy:
        endpoint.require_key()
        available = endpoint.models()
        for kind in KINDS:
            try:
                model, why = endpoint.resolve(kind, None)
            except Problem:
                model, why = None, "none found"
            rows.append((kind, model or "—", why))
        con.table("Selected models", ["Kind", "Model", "Chosen by"], rows)
        con.table("Aliases this key may use", ["Alias"], [(m,) for m in available])
        con.done(f"{len(available)} alias(es) available through {endpoint.base}.",
                 endpoint=endpoint.base, proxy=True, available=available,
                 selected={r[0]: {"model": None if r[1] == "—" else r[1], "chosen_by": r[2]} for r in rows})
    else:
        rows = [("sfx", DEFAULT_SFX_MODEL, "default (or eleven_text_to_sound_v3 with --model)"),
                ("music", "API default", "ElevenLabs picks")]
        con.table("Selected models", ["Kind", "Model", "Chosen by"], rows)
        con.info(f"set ${PROXY_URL_ENV} and ${PROXY_KEY_ENV} to go through simple-llm-proxy")
        con.done("Requests go straight to ElevenLabs.", endpoint=endpoint.base, proxy=False,
                 key_set=bool(endpoint.key), selected={r[0]: r[1] for r in rows})


def cmd_list(args, con: Console) -> None:
    prompts, score = load_prompts(args.music), score_entries(args.music)
    what = "music tracks" if args.music else "effect cues"
    con.title(f"The Realms {what}", rel(MUSIC_PROMPTS if args.music else PROMPTS))
    rows = []
    for ident, c in prompts.items():
        rows.append((ident, c["category"] or "music", score.get(ident, {}).get("status", "not in score"),
                     len(takes_on_disk(ident, args.music)), c["duration"]))
    records = con.table(what.capitalize(), ["Id", "Category", "Status", "Takes", "Seconds"], rows)
    final = sum(r[2] == "final" for r in rows)
    con.done(f"{len(rows)} {what}, {final} final, {len(rows) - final} still placeholders.",
             kind="music" if args.music else "sfx", entries=records)


def cmd_generate(args, con: Console) -> None:
    kind = "music" if args.music else "sfx"
    prompts, score = load_prompts(args.music), score_entries(args.music)
    chosen = select(args, prompts, score)
    endpoint = Endpoint(con)
    noun = "track" if args.music else "cue"
    con.title(f"Generating {noun} takes", endpoint.describe())
    if not chosen:
        con.done("Nothing to generate: every selected entry is final (name ids or use --force).", generated=[])
        return
    if endpoint.proxy and not args.dry_run:
        endpoint.require_key()
    model, why = endpoint.resolve(kind, args.model) if endpoint.key or not endpoint.proxy else (args.model, "unchecked")
    seconds = sum(prompts[i]["duration"] for i in chosen) * args.takes
    con.info(f"{len(chosen)} {noun}(s) × {args.takes} take(s) ≈ {seconds:.0f} s of audio as {args.format}, "
             f"model {model or 'API default'} ({why})", entries=len(chosen), takes=args.takes,
             audio_seconds=seconds, format=args.format, model=model)
    if args.dry_run:
        requests = [{"id": i, "path": KINDS[kind][0], "query": {"output_format": args.format},
                     "body": endpoint.body(kind, prompts[i], model)} for i in chosen]
        con.table("Requests (not sent)", ["Id", "Seconds", "Prompt"],
                  ((r["id"], f"{prompts[r['id']]['duration']:g}", prompts[r["id"]]["prompt"][:70] + "…") for r in requests))
        con.done(f"Dry run: {len(requests) * args.takes} request(s) would be sent to {endpoint.base}.",
                 endpoint=endpoint.base, requests=requests, takes=args.takes)
        return
    endpoint.require_key()
    generated, imported = [], []
    for ident in chosen:
        body = endpoint.body(kind, prompts[ident], model)
        waiting = sum(r["status"] == "unreviewed" for r in all_takes(ident, args.music))
        wanted = args.takes if args.force else max(0, args.takes - waiting)
        if not wanted:
            con.info(f"{ident}: {waiting} take(s) already waiting for review (--force for more)", id=ident, kept=True)
        for i in range(wanted):
            with con.working(f"{ident} take {i + 1} of {wanted}"):
                audio, meta = endpoint.generate(kind, body, args.format)
            record = save_new_take(ident, args.music, audio, args.format,
                                   generation_settings(kind, prompts[ident], body, endpoint, args.format), meta)
            out = record["path"]
            record = {"id": ident, "take": record["take"], "file": rel(out), "bytes": len(audio), **meta}
            generated.append(record)
            con.ok(f"{ident} take {record['take']}: {rel(out)} ({len(audio):,} bytes"
                   + (f", accounting {meta['accounting_id']}" if "accounting_id" in meta else "") + ")", **record)
        if args.pick:
            imported.append(set_review(con, ident, args.music, [args.pick], status="accepted"))
    hint = None
    if not args.pick:
        hint = "review them with `elevenlabs.py ui`, or `pick` / `reject` here"
        con.info(hint)
    con.done(f"{sum(not g.get('kept') for g in generated)} new take(s) for {len(chosen)} {noun}(s).",
             endpoint=endpoint.base, model=model, format=args.format, generated=generated, imported=imported, next=hint)


def set_review(con: Console, ident: str, music: bool, numbers: list[int], status: str | None = None,
               rating: int | None = None, start: float | None = None) -> dict:
    """Change takes' review and bring the committed audio in line."""
    for n in numbers:
        r = read_take(ident, music, n)
        if status is not None:
            if status not in STATUSES:
                raise Problem(f"status must be one of {', '.join(STATUSES)}")
            r["status"] = status
        if rating is not None:
            r["rating"] = max(0, min(5, int(rating)))
        if start is not None:
            r["start"] = max(0.0, float(start))
        write_take(r)
    return sync(con, ident, music)


def take_list(args) -> list[int]:
    if args.take == "all":
        return [r["take"] for r in all_takes(args.id, args.music) if r["status"] == "unreviewed"]
    if not args.take.isdigit():
        raise Problem(f"take must be a number or `all`, not {args.take!r}")
    return [int(args.take)]


def cmd_pick(args, con: Console) -> None:
    numbers = take_list(args)
    if not numbers:
        raise Problem(f"no unreviewed takes of {args.id}")
    if not args.music and len(numbers) > 1:
        raise Problem("an effect plays one take", hint="accept one; the best rated accepted take is used")
    con.title(f"Accepting take(s) {', '.join(map(str, numbers))} of {args.id}")
    result = set_review(con, args.id, args.music, numbers, status="accepted", rating=args.rating, start=args.start)
    con.done(f"{args.id} plays {', '.join(result.get('pool', [])) or 'its placeholder'}. Listen in the game before committing.",
             **result)


def cmd_reject(args, con: Console) -> None:
    con.title(f"Rejecting take(s) {', '.join(map(str, args.numbers))} of {args.id}", "they stay on disk, unused")
    result = set_review(con, args.id, args.music, args.numbers, status="rejected")
    con.done(f"{len(args.numbers)} take(s) rejected; {args.id} plays {', '.join(result.get('pool', [])) or 'its placeholder'}.",
             **result)


def cmd_sync(args, con: Console) -> None:
    con.title("Syncing the score with reviewed takes", rel(TAKES))
    results = []
    for music in (True, False):
        for ident in load_prompts(music):
            results.append(sync(con, ident, music))
    changed = [r["id"] for r in results if r["changed"]]
    con.done(f"{len(changed)} entr{'y' if len(changed) == 1 else 'ies'} changed.", changed=changed)


# ── review page ──────────────────────────────────────────────────────────────

class Library:
    """The Realms' takes, prompts and score, as _review.serve expects them."""

    def __init__(self, model_args: dict[str, str | None], fmt: str):
        self.con = Console("ui", json_mode=True)  # collects events quietly
        self.endpoint = Endpoint(self.con)
        self.model_args, self.fmt = model_args, fmt
        self.models: dict[str, str | None] = {}

    def describe(self) -> str:
        return f"new takes from {self.endpoint.describe()} · stored in {TAKES}"

    @staticmethod
    def fields(music: bool, prompt: dict) -> list[dict]:
        out = [{"name": "prompt", "label": "Prompt", "type": "textarea", "value": prompt["prompt"]},
               {"name": "seconds", "label": "Length (s)" if music else "Duration (s)", "type": "number",
                "value": prompt["duration"], "step": 1 if music else 0.1, "min": 3 if music else 0.5,
                "max": 180 if music else 30}]
        if not music:
            out.append({"name": "influence", "label": "Prompt influence", "type": "number",
                        "value": prompt["influence"], "step": 0.05, "min": 0, "max": 1})
        return out

    def entry(self, music: bool, ident: str, prompt: dict, scored: dict) -> dict:
        takes = []
        for r in all_takes(ident, music):
            takes.append({"take": r["take"], "file": r["file"], "status": r["status"], "rating": r.get("rating", 0),
                          "settings": r.get("settings", {}), "start": r.get("start", 0.0), "imported": r.get("imported"),
                          "created": r.get("created")})
        if music:
            playing = [scored.get("file", f"music/{ident}.opus"), *scored.get("variants", [])]
            detail = f"{scored.get('used_for', '')} · asks for {prompt['duration']:g} s"
        else:
            playing = [scored.get("file", f"sfx/{ident}.opus")]
            detail = f"{prompt['category']} · {prompt['duration']:g} s · {scored.get('trigger', '')}"
        return {"id": ident, "status": scored.get("status", "not in score"), "detail": detail,
                "playing": [f for f in playing if (HERE / f).is_file()], "takes": takes,
                "fields": self.fields(music, prompt), "has_start": music}

    def state(self) -> dict:
        groups = []
        for music in (True, False):
            prompts, score = load_prompts(music), score_entries(music)
            groups.append({"kind": "music" if music else "sfx", "title": "Music" if music else "Effects",
                           "single": not music,
                           "entries": [self.entry(music, i, c, score.get(i, {})) for i, c in prompts.items()]})
        return {"title": "The Realms · audio review", "groups": groups}

    def audio(self, name: str) -> Path | None:
        if name.startswith("takes/"):
            path = (TAKES / name[len("takes/"):]).resolve()
            allowed = path.is_relative_to(TAKES)
        else:
            path = (HERE / name).resolve()
            allowed = any(path.is_relative_to(HERE / d) for d in ("music", "sfx"))
        return path if allowed and path.suffix in AUDIO_SUFFIXES else None

    def generate(self, kind: str, ident: str, settings: dict | None = None) -> dict:
        music = kind == "music"
        prompts = load_prompts(music)
        if ident not in prompts:
            raise Problem(f"no prompt for {ident}")
        entry = dict(prompts[ident])
        for key, field in (("prompt", "prompt"), ("seconds", "duration"), ("influence", "influence")):
            if settings and settings.get(key) not in (None, ""):
                entry[field] = settings[key] if key == "prompt" else float(settings[key])
        self.endpoint.require_key()
        if kind not in self.models:
            self.models[kind] = self.endpoint.resolve(kind, self.model_args.get(kind))[0]
        body = self.endpoint.body(kind, entry, self.models[kind])
        audio, meta = self.endpoint.generate(kind, body, self.fmt)
        record = save_new_take(ident, music, audio, self.fmt, generation_settings(kind, entry, body, self.endpoint, self.fmt), meta)
        print(f"✓ {ident} take {record['take']}: {record['file']} ({len(audio):,} bytes)", flush=True)
        return {"take": record["take"], "file": record["file"], **meta}

    def update(self, kind: str, ident: str, take: int, changes: dict) -> dict:
        music = kind == "music"
        result = set_review(self.con, ident, music, [int(take)], status=changes.get("status"),
                            rating=changes.get("rating"), start=changes.get("start"))
        pool = result.get("pool", [])
        summary = f"{ident} plays {', '.join(pool)}" if pool else f"{ident} plays its placeholder"
        print(f"✓ {summary}", flush=True)
        return {"summary": summary, **result}


def cmd_ui(args, con: Console) -> None:
    from _review import serve
    library = Library({"sfx": args.model, "music": args.music_model}, args.format)
    con.title("Audio review", library.describe())
    con.info("mark each take accepted or rejected and rate it; accepted takes go into the score at once. "
             "“Generate” asks for one more take, with the prompt and settings in the form.")
    serve(library, port=args.port, open_browser=not args.no_browser, log=lambda m: print(m, flush=True))
    con.done("Review page closed.")


def parser() -> argparse.ArgumentParser:
    p = argparse.ArgumentParser(prog="elevenlabs.py", description=__doc__,
                                formatter_class=argparse.RawDescriptionHelpFormatter)
    p.add_argument("--json", action="store_true", help="print one JSON document instead of prose (for agents)")
    sub = p.add_subparsers(dest="command", required=True, metavar="{models,list,generate,pick,reject,sync,ui}")

    m = sub.add_parser("models", help="where requests go and which models they use")
    m.set_defaults(run=cmd_models)

    ls = sub.add_parser("list", help="every cue or track with its status and takes on disk")
    ls.add_argument("--music", action="store_true", help="music tracks instead of effect cues")
    ls.set_defaults(run=cmd_list)

    g = sub.add_parser("generate", help="request takes from ElevenLabs")
    g.add_argument("ids", nargs="*", help="cue or track ids (or use --category / --all)")
    g.add_argument("--music", action="store_true", help="music tracks from ELEVENLABS-MUSIC.md")
    g.add_argument("--category", help="every unfinished cue in a category, e.g. combat")
    g.add_argument("--all", action="store_true", help="every unfinished cue or track")
    g.add_argument("--takes", type=int, default=4, help="variations per entry (default 4)")
    g.add_argument("--model", help="model id (direct) or alias (proxy); see `models`")
    g.add_argument("--format", default=DEFAULT_FORMAT,
                   help=f"ElevenLabs output_format (default {DEFAULT_FORMAT}, the game's own codec and rate)")
    g.add_argument("--force", action="store_true", help="redo existing takes and include final entries")
    g.add_argument("--pick", type=int, metavar="N", help="import take N of each entry straight away (best for effects)")
    g.add_argument("--dry-run", action="store_true", help="show the requests without sending them")
    g.set_defaults(run=cmd_generate)

    k = sub.add_parser("pick", help="accept a take (or, for music, every unreviewed take) into the score")
    k.add_argument("--music", action="store_true", help="a music take")
    k.add_argument("id", help="cue or track id")
    k.add_argument("take", help="take number, or `all` for every unreviewed music take")
    k.add_argument("--rating", type=int, help="1-5 stars; the best rated accepted take leads")
    k.add_argument("--start", type=float, help="seconds into a music take where the loop should begin")
    k.set_defaults(run=cmd_pick)

    sy = sub.add_parser("sync", help="rebuild the committed audio and score.json from reviewed takes")
    sy.set_defaults(run=cmd_sync)

    r = sub.add_parser("reject", help="mark takes rejected: kept on disk, never used")
    r.add_argument("--music", action="store_true", help="music takes")
    r.add_argument("id", help="cue or track id")
    r.add_argument("numbers", type=int, nargs="+", metavar="take", help="take numbers")
    r.set_defaults(run=cmd_reject)

    u = sub.add_parser("ui", help="open a local web page to listen to takes, keep or reject them, and generate more")
    u.add_argument("--port", type=int, default=8790, help="local port (default 8790; 0 picks a free one)")
    u.add_argument("--no-browser", action="store_true", help="print the address instead of opening a browser")
    u.add_argument("--model", help="effects model id or proxy alias (see `models`)")
    u.add_argument("--music-model", help="music model id or proxy alias")
    u.add_argument("--format", default=DEFAULT_FORMAT, help=f"output_format for new takes (default {DEFAULT_FORMAT})")
    u.set_defaults(run=cmd_ui)
    return p


def main(argv: list[str] | None = None) -> int:
    args = parser().parse_args(argv)
    con = Console(args.command, args.json)

    def body() -> None:
        if getattr(args, "takes", 1) < 1:
            raise Problem("--takes must be at least 1")
        if getattr(args, "category", None) and args.music:
            raise Problem("--category applies to effects", hint="music has no categories; name track ids or use --all")
        fmt = getattr(args, "format", DEFAULT_FORMAT)
        if fmt.split("_")[0] not in FORMATS:
            raise Problem(f"unknown format {fmt!r}", hint="use opus_48000_128, mp3_44100_128, wav_48000 or pcm_48000")
        args.run(args, con)

    return con.run(body)


if __name__ == "__main__":
    sys.exit(main())
