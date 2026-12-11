#!/usr/bin/env python3
"""Generate The Realms effects and music with the ElevenLabs API, directly or
through simple-llm-proxy.

Effect prompts come from prompts/ELEVENLABS.md and music prompts from
prompts/ELEVENLABS-MUSIC.md, so those files stay the one place a sound is
described. Each cue or track gets several takes in assets/audio/takes/.
Listen, pick one, and `pick` imports it through import.py, which marks the
entry final in score.json.

Direct to ElevenLabs:

    export ELEVENLABS_API_KEY=...            # elevenlabs.io > Profile > API keys

Through simple-llm-proxy (https://github.com/pridkett/simple-llm-proxy), which
holds the ElevenLabs key itself and authenticates with an app key:

    export ELEVENLABS_PROXY_URL=https://proxy.example.com
    export ELEVENLABS_PROXY_KEY=...          # an app key allowed the aliases below
    export ELEVENLABS_SFX_MODEL=game-sfx     # proxy model aliases (these are the defaults)
    export ELEVENLABS_MUSIC_MODEL=game-music

Then:

    python3 assets/audio/elevenlabs.py models          # proxy aliases this key may use
    python3 assets/audio/elevenlabs.py list [--music]
    python3 assets/audio/elevenlabs.py generate ui-move ui-select
    python3 assets/audio/elevenlabs.py generate --category combat --takes 3
    python3 assets/audio/elevenlabs.py generate --all --dry-run
    python3 assets/audio/elevenlabs.py pick ui-move 2
    python3 assets/audio/elevenlabs.py generate --music title --takes 3
    python3 assets/audio/elevenlabs.py pick --music title 2 --start 6.4

Only Python 3's standard library is needed to call the API. FFmpeg with
libopus is needed to import, as for import.py. Takes are not committed.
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
MUSIC_PROMPTS = HERE / "prompts" / "ELEVENLABS-MUSIC.md"
TAKES = HERE / "takes"
DIRECT_URL = "https://api.elevenlabs.io"
KEY_ENV = "ELEVENLABS_API_KEY"
PROXY_URL_ENV = "ELEVENLABS_PROXY_URL"
PROXY_KEY_ENV = "ELEVENLABS_PROXY_KEY"
# mp3_44100_128 works on every plan; PCM and WAV at 44.1 kHz need Pro.
DEFAULT_FORMAT = "mp3_44100_128"
DEFAULT_MODEL = "eleven_text_to_sound_v2"  # direct effects; music uses the API's default model
PROXY_MODELS = {"sfx": ("ELEVENLABS_SFX_MODEL", "game-sfx"), "music": ("ELEVENLABS_MUSIC_MODEL", "game-music")}


def parse_prompts(text, source=PROMPTS):
    """Return {id: {prompt, duration, influence, loop, category}} from the
    markdown: a '# Category' heading, then '## id' sections with Prompt and
    Duration (effects) or Length (music) lines."""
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
            elif m := re.match(r"- \*\*Length:\*\* (\d+) s · \*\*Instrumental:\*\* (\w+)", line):
                current["duration"] = float(m.group(1))
                current["instrumental"] = m.group(2) == "yes"
    missing = [i for i, c in cues.items() if "prompt" not in c or "duration" not in c]
    if missing:
        raise SystemExit(f"{source.name}: no Prompt or Duration/Length line for {', '.join(missing)}")
    return cues


def load(music):
    source = MUSIC_PROMPTS if music else PROMPTS
    return parse_prompts(source.read_text(encoding="utf-8"), source)


def score_entries(music=False):
    score = json.loads((HERE / "score.json").read_text(encoding="utf-8"))
    return {c["id"]: c for c in score["music" if music else "cues"]}


def select(args, prompts, score):
    if args.ids:
        unknown = [i for i in args.ids if i not in prompts]
        if unknown:
            raise SystemExit(f"no prompt for {', '.join(unknown)} in {(MUSIC_PROMPTS if args.music else PROMPTS).name} (see `list`)")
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


class Endpoint:
    """Where requests go: ElevenLabs itself, or simple-llm-proxy in front of it."""

    def __init__(self):
        proxy = os.environ.get(PROXY_URL_ENV, "").rstrip("/")
        self.proxy = bool(proxy)
        self.base = proxy or DIRECT_URL
        self.key = os.environ.get(PROXY_KEY_ENV if self.proxy else KEY_ENV)

    def describe(self):
        return f"simple-llm-proxy at {self.base}" if self.proxy else "ElevenLabs directly"

    def require_key(self):
        if not self.key:
            if self.proxy:
                raise SystemExit(f"set ${PROXY_KEY_ENV} to an app key for the proxy at {self.base}")
            raise SystemExit(f"set ${KEY_ENV} to an ElevenLabs API key (elevenlabs.io > Profile > API keys), "
                             f"or ${PROXY_URL_ENV} and ${PROXY_KEY_ENV} to go through simple-llm-proxy")

    def headers(self):
        auth = {"Authorization": f"Bearer {self.key}"} if self.proxy else {"xi-api-key": self.key}
        return {**auth, "Content-Type": "application/json", "Accept": "audio/*"}

    def model_field(self, kind, model):
        """The proxy picks a deployment by alias in "model"; ElevenLabs takes
        "model_id". None leaves the API's default."""
        if self.proxy:
            env, default = PROXY_MODELS[kind]
            return {"model": model or os.environ.get(env, default)}
        return {"model_id": model} if model else {}

    def models(self):
        """The model aliases this proxy key may use (GET /v1/models)."""
        if getattr(self, "_models", None) is None:
            req = urllib.request.Request(f"{self.base}/v1/models", headers={"Authorization": f"Bearer {self.key}"})
            try:
                with urllib.request.urlopen(req, timeout=30) as resp:
                    self._models = [m["id"] for m in json.load(resp).get("data", [])]
            except (urllib.error.URLError, ValueError, KeyError) as err:
                raise SystemExit(f"could not list models at {self.base}/v1/models: {err}")
        return self._models

    def resolve(self, kind, model):
        """Pick the proxy alias for kind: --model, then the environment
        variable, then the default name if this key may use it, then the one
        alias whose name says sfx/sound or music."""
        env, default = PROXY_MODELS[kind]
        chosen = model or os.environ.get(env)
        if chosen:
            return chosen
        available = self.models()
        if default in available:
            return default
        words = ("music",) if kind == "music" else ("sfx", "sound", "effect")
        matches = [m for m in available if any(w in m.lower() for w in words)]
        if len(matches) == 1:
            print(f"using proxy model {matches[0]!r} for {kind} (set ${env} to choose another)")
            return matches[0]
        listing = ", ".join(available) or "none"
        raise SystemExit(f"the proxy has no {default!r} model for this key. Models this key may use: {listing}. "
                         f"Set ${env} (or --model) to the {kind} alias from the proxy's config, "
                         f"and make sure the app key's allowed_models includes it.")


def request(endpoint, path, body, fmt, retries=4):
    """POST one generation; return the audio bytes."""
    url = f"{endpoint.base}{path}?output_format={fmt}"
    data = json.dumps(body).encode()
    for attempt in range(retries + 1):
        req = urllib.request.Request(url, data=data, method="POST", headers=endpoint.headers())
        try:
            with urllib.request.urlopen(req, timeout=600) as resp:
                audio = resp.read()
                if ident := resp.headers.get("X-LLM-Accounting-ID"):
                    print(f"    accounting id {ident}")
                return audio
        except urllib.error.HTTPError as err:
            detail = err.read().decode(errors="replace")[:500]
            if err.code in (429, 500, 502, 503, 504) and attempt < retries:
                wait = 2 ** attempt * 2
                print(f"  HTTP {err.code}, retrying in {wait}s", file=sys.stderr)
                time.sleep(wait)
                continue
            if err.code == 404 and endpoint.proxy and "model_not_found" in detail:
                listing = ", ".join(endpoint.models()) or "none"
                raise SystemExit(f"the proxy has no model {body.get('model')!r}. Models this key may use: {listing}. "
                                 "Set $ELEVENLABS_SFX_MODEL / $ELEVENLABS_MUSIC_MODEL or --model.")
            if err.code in (401, 403):
                env = PROXY_KEY_ENV if endpoint.proxy else KEY_ENV
                raise SystemExit(f"{endpoint.describe()} refused the key (HTTP {err.code}). Check ${env}. {detail}")
            raise SystemExit(f"{endpoint.describe()} HTTP {err.code}: {detail}")
        except urllib.error.URLError as err:
            if attempt < retries:
                time.sleep(2 ** attempt * 2)
                continue
            raise SystemExit(f"could not reach {endpoint.describe()}: {err.reason}")
    raise SystemExit("the API kept failing; try again later")


def body_for(c, music, endpoint, model):
    if music:
        body = {"prompt": c["prompt"], "music_length_ms": int(c["duration"] * 1000),
                "force_instrumental": c.get("instrumental", True)}
        return {**body, **endpoint.model_field("music", model)}
    body = {"text": c["prompt"], "duration_seconds": max(0.5, min(30.0, c["duration"])),
            "prompt_influence": c["influence"], "loop": c["loop"]}
    return {**body, **endpoint.model_field("sfx", model or (None if endpoint.proxy else DEFAULT_MODEL))}


def extension(fmt):
    return {"mp3": ".mp3", "opus": ".ogg", "wav": ".wav", "pcm": ".pcm"}.get(fmt.split("_")[0], ".bin")


def take_dir(ident, music):
    return TAKES / "music" / ident if music else TAKES / ident


def find_take(ident, n, music):
    found = sorted(take_dir(ident, music).glob(f"take-{n}.*"))
    if not found:
        raise SystemExit(f"no take {n} for {ident} in {take_dir(ident, music)}; run generate first")
    return found[0]


def import_take(ident, n, music, extra=()):
    path = find_take(ident, n, music)
    if path.suffix == ".pcm":
        raise SystemExit("raw PCM takes cannot be imported; generate with an mp3, opus or wav --format")
    cmd = [sys.executable, str(HERE / "import.py"), "music" if music else "cue", ident, str(path), *extra]
    subprocess.run(cmd, check=True)


def generate(args):
    prompts, score = load(args.music), score_entries(args.music)
    chosen = select(args, prompts, score)
    if not chosen:
        print("nothing to generate: every selected entry is final (use --force or name the ids)")
        return
    endpoint = Endpoint()
    seconds = sum(prompts[i]["duration"] for i in chosen) * args.takes
    kind = "track" if args.music else "cue"
    if endpoint.proxy and endpoint.key:
        args.model = endpoint.resolve("music" if args.music else "sfx", args.model)
    print(f"{len(chosen)} {kind}(s) × {args.takes} take(s), about {seconds:.1f} s of audio, {args.format}, via {endpoint.describe()}")
    if args.dry_run:
        for i in chosen:
            print(f"  {i}: {json.dumps(body_for(prompts[i], args.music, endpoint, args.model))}")
        return
    endpoint.require_key()
    path = "/v1/music" if args.music else "/v1/sound-generation"
    TAKES.mkdir(exist_ok=True)
    (TAKES / ".gitignore").write_text("*\n")
    for ident in chosen:
        body = body_for(prompts[ident], args.music, endpoint, args.model)
        folder = take_dir(ident, args.music)
        folder.mkdir(parents=True, exist_ok=True)
        for n in range(1, args.takes + 1):
            out = folder / f"take-{n}{extension(args.format)}"
            if out.exists() and not args.force:
                print(f"  {ident} take {n}: kept {out.relative_to(HERE)}")
                continue
            out.write_bytes(request(endpoint, path, body, args.format))
            print(f"  {ident} take {n}: {out.relative_to(HERE)}")
        if args.pick:
            import_take(ident, args.pick, args.music)
    if not args.pick:
        hint = " --start <downbeat seconds>" if args.music else ""
        print(f"listen in {TAKES}, then: python3 {Path(__file__).name} pick{' --music' if args.music else ''} <id> <take>{hint}")


def list_cues(args):
    prompts, score = load(args.music), score_entries(args.music)
    for ident, c in prompts.items():
        status = score.get(ident, {}).get("status", "not in score")
        folder = take_dir(ident, args.music)
        takes = len(list(folder.glob("take-*"))) if folder.exists() else 0
        print(f"{c['category'] or 'music':<10} {ident:<22} {status:<12} {takes} take(s)  {c['duration']:g} s")


def list_models(args):
    endpoint = Endpoint()
    if not endpoint.proxy:
        print("direct to ElevenLabs: effects use eleven_text_to_sound_v2 (or v3 with --model); music uses the API default.")
        print(f"set ${PROXY_URL_ENV} and ${PROXY_KEY_ENV} to list a simple-llm-proxy's models")
        return
    endpoint.require_key()
    for kind in ("sfx", "music"):
        env, default = PROXY_MODELS[kind]
        print(f"{kind}: ${env} = {os.environ.get(env) or '(unset, default ' + default + ')'}")
    print("models this key may use:")
    for m in endpoint.models():
        print(f"  {m}")


def pick(args):
    extra = list(args.import_args)
    if extra[:1] == ["--"]:
        extra = extra[1:]
    import_take(args.id, args.take, args.music, extra)


def main():
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = p.add_subparsers(dest="command", required=True)
    ls = sub.add_parser("list", help="cues or tracks, their status and takes")
    ls.add_argument("--music", action="store_true", help="music tracks instead of effect cues")
    ls.set_defaults(run=list_cues)
    sub.add_parser("models", help="the proxy models this key may use, and which are selected").set_defaults(run=list_models)
    g = sub.add_parser("generate", help="request takes")
    g.add_argument("ids", nargs="*", help="cue or track ids (default: use --category or --all)")
    g.add_argument("--music", action="store_true", help="music tracks from ELEVENLABS-MUSIC.md")
    g.add_argument("--category", help="every placeholder cue in a category, e.g. combat")
    g.add_argument("--all", action="store_true", help="every placeholder cue or track")
    g.add_argument("--takes", type=int, default=4, help="variations per entry (default 4)")
    g.add_argument("--model", help="model id (direct, e.g. eleven_text_to_sound_v3) or proxy alias "
                   "(default: $ELEVENLABS_SFX_MODEL / $ELEVENLABS_MUSIC_MODEL, else game-sfx / game-music)")
    g.add_argument("--format", default=DEFAULT_FORMAT, help=f"output_format (default {DEFAULT_FORMAT})")
    g.add_argument("--force", action="store_true", help="regenerate existing takes and include final entries")
    g.add_argument("--pick", type=int, help="import this take of each entry straight away (effects; music needs --start)")
    g.add_argument("--dry-run", action="store_true", help="show the requests without sending them")
    g.set_defaults(run=generate)
    k = sub.add_parser("pick", help="import a take into the score")
    k.add_argument("--music", action="store_true", help="a music take (import.py music)")
    k.add_argument("id")
    k.add_argument("take", type=int)
    k.add_argument("import_args", nargs=argparse.REMAINDER,
                   help="passed to import.py, e.g. --start 6.4 --bars 16 for music or --length 120 for a cue")
    k.set_defaults(run=pick)
    args = p.parse_args()
    if getattr(args, "takes", 1) < 1:
        raise SystemExit("--takes must be at least 1")
    if getattr(args, "category", None) and args.music:
        raise SystemExit("--category applies to effects; music has no categories")
    args.run(args)


if __name__ == "__main__":
    main()
