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
TAKES = HERE / "takes"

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

def extension(fmt: str) -> str:
    return FORMATS.get(fmt.split("_")[0], ".bin")


def take_dir(ident: str, music: bool) -> Path:
    return TAKES / "music" / ident if music else TAKES / ident


def takes_on_disk(ident: str, music: bool) -> list[Path]:
    folder = take_dir(ident, music)
    return sorted(folder.glob("take-*")) if folder.exists() else []


def rel(path: Path) -> str:
    try:
        return str(path.relative_to(HERE))
    except ValueError:
        return str(path)


def import_take(con: Console, ident: str, n: int, music: bool, extra: list[str] = ()) -> dict:
    """Run import.py on a take, in this process so its result joins ours."""
    found = sorted(take_dir(ident, music).glob(f"take-{n}.*"))
    if not found:
        raise Problem(f"no take {n} for {ident}", hint=f"run `elevenlabs.py generate{' --music' if music else ''} {ident}` first")
    if found[0].suffix == ".pcm":
        raise Problem("raw PCM takes carry no header to import", hint="generate with an opus, wav or mp3 --format")
    importer = importlib.import_module("import")
    kind = "music" if music else "cue"
    args = importer.parser().parse_args([kind, ident, str(found[0]), *extra])
    con.step(f"importing {rel(found[0])} as {kind} {ident}")
    return (importer.import_music if music else importer.import_cue)(args, con)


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
    TAKES.mkdir(exist_ok=True)
    (TAKES / ".gitignore").write_text("*\n")
    generated, imported = [], []
    for ident in chosen:
        body = endpoint.body(kind, prompts[ident], model)
        folder = take_dir(ident, args.music)
        folder.mkdir(parents=True, exist_ok=True)
        for n in range(1, args.takes + 1):
            out = folder / f"take-{n}{extension(args.format)}"
            if out.exists() and not args.force:
                con.info(f"{ident} take {n}: kept {rel(out)}", id=ident, take=n, file=rel(out), kept=True)
                generated.append({"id": ident, "take": n, "file": rel(out), "kept": True})
                continue
            with con.working(f"{ident} take {n} of {args.takes}"):
                audio, meta = endpoint.generate(kind, body, args.format)
            out.write_bytes(audio)
            record = {"id": ident, "take": n, "file": rel(out), "bytes": len(audio), **meta}
            generated.append(record)
            con.ok(f"{ident} take {n}: {rel(out)} ({len(audio):,} bytes"
                   + (f", accounting {meta['accounting_id']}" if "accounting_id" in meta else "") + ")", **record)
        if args.pick:
            imported.append(import_take(con, ident, args.pick, args.music))
    hint = None
    if not args.pick:
        hint = (f"listen in {rel(TAKES)}/{'music/' if args.music else ''}<id>/, then "
                f"`elevenlabs.py pick{' --music' if args.music else ''} <id> <take>"
                + (" --start <downbeat seconds>`" if args.music else "`"))
        con.info(hint)
    con.done(f"{sum(not g.get('kept') for g in generated)} new take(s) for {len(chosen)} {noun}(s).",
             endpoint=endpoint.base, model=model, format=args.format, generated=generated, imported=imported, next=hint)


def take_numbers(ident: str, music: bool) -> list[int]:
    return sorted({int(m.group(1)) for f in takes_on_disk(ident, music) if (m := re.match(r"take-(\d+)\.", f.name))})


def cmd_pick(args, con: Console) -> None:
    extra = list(args.import_args)
    if extra[:1] == ["--"]:
        extra = extra[1:]
    if args.take == "all":
        if not args.music:
            raise Problem("`all` is for music pools", hint="an effect cue keeps one take: name its number")
        numbers = take_numbers(args.id, True)
        if not numbers:
            raise Problem(f"no takes for {args.id}", hint=f"run `elevenlabs.py generate --music {args.id}` first")
        con.title(f"Pooling {len(numbers)} take(s) of {args.id}", "every take still on disk; reject the weak ones first")
        status = score_entries(True).get(args.id, {}).get("status")
        results = []
        for i, n in enumerate(numbers):
            # A placeholder's first take replaces it; every other take joins the pool.
            add = [] if (i == 0 and status == "placeholder") else ["--add"]
            results.append(import_take(con, args.id, n, True, [*add, *extra]))
        pool = results[-1]["pool"]
        con.done(f"{args.id} now rotates between {len(pool)} take(s). Listen in the game before committing.",
                 id=args.id, imported=results, pool=pool)
        return
    if not args.take.isdigit():
        raise Problem(f"take must be a number or `all`, not {args.take!r}")
    con.title(f"Picking take {args.take} of {args.id}")
    result = import_take(con, args.id, int(args.take), args.music, extra)
    con.done(f"{args.id} is final. Listen in the game before committing.", **result)


def cmd_reject(args, con: Console) -> None:
    con.title(f"Rejecting takes of {args.id}")
    removed = []
    for n in args.numbers:
        found = sorted(take_dir(args.id, args.music).glob(f"take-{n}.*"))
        if not found:
            con.warn(f"no take {n} of {args.id}", id=args.id, take=n)
        for f in found:
            f.unlink()
            removed.append(rel(f))
            con.ok(f"deleted {rel(f)}", id=args.id, take=n, file=rel(f))
    left = take_numbers(args.id, args.music)
    con.done(f"{len(removed)} take(s) rejected; {len(left)} left for {args.id}.", removed=removed, left=left)


# ── command line ─────────────────────────────────────────────────────────────

# ── review page ──────────────────────────────────────────────────────────────

class Library:
    """The Realms' takes, prompts and score, as _review.serve expects them."""

    def __init__(self, model_args: dict[str, str | None], fmt: str):
        self.con = Console("ui", json_mode=True)  # collects events quietly
        self.endpoint = Endpoint(self.con)
        self.model_args, self.fmt = model_args, fmt
        self.models: dict[str, str | None] = {}

    def describe(self) -> str:
        return f"takes from {self.endpoint.describe()} · {rel(TAKES)}/"

    def entry(self, music: bool, ident: str, prompt: dict, scored: dict) -> dict:
        if music:
            files = [scored.get("file", f"music/{ident}.opus"), *scored.get("variants", [])]
            current = [{"file": f, "label": "main take" if i == 0 else f"take {Path(f).suffixes[0][1:]}",
                        "removable": i > 0} for i, f in enumerate(files) if (HERE / f).is_file()]
            detail = f"{scored.get('used_for', '')} · asks for {prompt['duration']:g} s"
        else:
            file = scored.get("file", f"sfx/{ident}.opus")
            current = [{"file": file, "label": "in the game", "removable": False}] if (HERE / file).is_file() else []
            detail = f"{prompt['category']} · {prompt['duration']:g} s · {scored.get('trigger', '')}"
        takes = [{"take": n, "file": rel(sorted(take_dir(ident, music).glob(f"take-{n}.*"))[0])}
                 for n in take_numbers(ident, music)]
        return {"id": ident, "status": scored.get("status", "not in score"), "prompt": prompt["prompt"],
                "detail": detail, "current": current, "takes": takes}

    def state(self) -> dict:
        groups = []
        for music in (True, False):
            prompts, score = load_prompts(music), score_entries(music)
            groups.append({"kind": "music" if music else "sfx", "title": "Music" if music else "Effects",
                           "single": not music,
                           "entries": [self.entry(music, i, c, score.get(i, {})) for i, c in prompts.items()]})
        return {"title": "The Realms · audio review", "groups": groups}

    def audio(self, name: str) -> Path | None:
        path = (HERE / name).resolve()
        allowed = any(path.is_relative_to(HERE / d) for d in ("takes", "music", "sfx"))
        return path if allowed and path.suffix in (".opus", ".ogg", ".mp3", ".wav") else None

    def generate(self, kind: str, ident: str) -> dict:
        music = kind == "music"
        prompts = load_prompts(music)
        if ident not in prompts:
            raise Problem(f"no prompt for {ident}")
        self.endpoint.require_key()
        if kind not in self.models:
            self.models[kind] = self.endpoint.resolve(kind, self.model_args.get(kind))[0]
        n = max(take_numbers(ident, music), default=0) + 1
        folder = take_dir(ident, music)
        folder.mkdir(parents=True, exist_ok=True)
        TAKES.mkdir(exist_ok=True)
        (TAKES / ".gitignore").write_text("*\n")
        audio, meta = self.endpoint.generate(kind, self.endpoint.body(kind, prompts[ident], self.models[kind]), self.fmt)
        out = folder / f"take-{n}{extension(self.fmt)}"
        out.write_bytes(audio)
        print(f"✓ {ident} take {n}: {rel(out)} ({len(audio):,} bytes)")
        return {"take": n, "file": rel(out), **meta}

    def apply(self, kind: str, ident: str, keep: list[int], drop: list[str]) -> dict:
        music = kind == "music"
        importer = importlib.import_module("import")
        if not music and len(keep) > 1:
            raise Problem("an effect cue keeps one take")
        dropped = []
        for file in drop:
            number = Path(file).suffixes[0][1:] if len(Path(file).suffixes) > 1 else ""
            if not number.isdigit():
                raise Problem(f"{file} is not a pooled take")
            importer.drop_variant(argparse.Namespace(id=ident, number=int(number)), self.con)
            dropped.append(file)
        imported = []
        status = score_entries(music).get(ident, {}).get("status")
        for i, n in enumerate(sorted(keep)):
            add = music and not (i == 0 and status == "placeholder")
            imported.append(import_take(self.con, ident, n, music, ["--add"] if add else []))
        removed = []
        for f in takes_on_disk(ident, music):  # kept takes are in the score now; the rest are rejected
            f.unlink()
            removed.append(rel(f))
        summary = f"{ident}: {len(imported)} imported, {len(removed) - len(imported)} rejected, {len(dropped)} dropped"
        print(f"✓ {summary}")
        return {"summary": summary, "imported": imported, "dropped": dropped, "removed": removed}


def cmd_ui(args, con: Console) -> None:
    from _review import serve
    library = Library({"sfx": args.model, "music": args.music_model}, args.format)
    con.title("Audio review", library.describe())
    con.info("tick the takes to keep, then Save; unticked takes are deleted. "
             "“Generate another” asks for one more take with the same prompt.")
    serve(library, port=args.port, open_browser=not args.no_browser, log=lambda m: print(m, flush=True))
    con.done("Review page closed.")


def parser() -> argparse.ArgumentParser:
    p = argparse.ArgumentParser(prog="elevenlabs.py", description=__doc__,
                                formatter_class=argparse.RawDescriptionHelpFormatter)
    p.add_argument("--json", action="store_true", help="print one JSON document instead of prose (for agents)")
    sub = p.add_subparsers(dest="command", required=True, metavar="{models,list,generate,pick,reject,ui}")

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

    k = sub.add_parser("pick", help="import a take (or, for music, every take) into the score")
    k.add_argument("--music", action="store_true", help="a music take")
    k.add_argument("id", help="cue or track id")
    k.add_argument("take", help="take number, or `all` to pool every music take still on disk")
    k.add_argument("import_args", nargs=argparse.REMAINDER,
                   help="passed to import.py: --add to join a music pool, --start 6.4, --length 120 for a cue")
    k.set_defaults(run=cmd_pick)

    r = sub.add_parser("reject", help="delete takes you will not use")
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
