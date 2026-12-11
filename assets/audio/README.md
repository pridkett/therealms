# The Realms sound cues

The [audio direction](../../AUDIO-DIRECTION.md) explains the whole score. It covers the music loops in `music/`, the effect cues in `sfx/`, and [score.json](score.json), which maps scenes and events to them. It also covers the [generation prompts](prompts/), [elevenlabs.py](elevenlabs.py), which generates effect takes through the ElevenLabs API, and how [import.py](import.py) replaces the procedural stand-ins made by [placeholders.py](placeholders.py). The rest of this file covers the six original pump-house and example cues in this directory.

The [cue manifest](manifest.json) lists the three Westgate pump-house effects and example cues for a hit, spell and notification. Each cue has a 48 kHz mono lossless WAV master, an Ogg Opus clip and a raw signed 16-bit little-endian PCM clip. Filenames use the cue ID. The raw clip contains the exact sample bytes from the master.

These original effects use seeded noise, filters and resonant tones. Rebuild the files from the repository root with Python 3 and FFmpeg with `libopus` support.

```sh
assets/audio/render.py
```

Rerendering with the same Python and FFmpeg/libopus versions produces identical files. The manifest sets each clip's duration. The loudness target is active-signal RMS of −22 dBFS, with a sample peak ceiling of −3 dBFS. The delivered Opus clips measured −24.4 to −22.6 dBFS RMS across the whole clip. The longest cue is 1.1 seconds. The largest Opus and PCM payloads are 6,565 and 105,600 bytes.

Use the cue that corresponds to the event visible to the caller. The [terminal audio contract](../../SERVICE.md#optional-terminal-audio) covers negotiation, timing and cleanup.

## Scripts

`elevenlabs.py`, `import.py`, `placeholders.py` and `render.py` are executable
uv scripts: run them directly (`assets/audio/import.py --help`) and uv installs
what they need. `python3 <script>` works too, with plainer output. Each one
explains itself in `--help`. Put `--json` before the command for exactly one
JSON document on stdout, `{"ok", "command", "summary", "result", "events"}`, or
`{"ok": false, "error", "hint"}` with exit status 1. This is meant for agents. On a terminal the JSON is indented and colored; piped, it is one compact line.
Shared output lives in `_console.py`.

The game plays TAP clips, which are Ogg Opus or raw s16le PCM. It does not play
Vorbis. ElevenLabs takes are requested as Ogg Opus at 48 kHz to match.

## Reviewing takes

Every generated take lives in `takes/`, which is never committed, beside a
JSON sidecar (`take-3.opus` and `take-3.json`). The sidecar holds the
settings that made the take (prompt, length, model, format, influence) and
your review of it:
- a status: unreviewed, accepted or rejected
- a rating from 0 to 5
- for music, the second where the loop starts

Set `REALMS_TAKES_DIR` to keep takes somewhere safer than the working tree.

The committed audio is derived from the reviews. A music track's pool is its
accepted takes, best rated first, and the first of them becomes the main
file. An effect plays its best rated accepted take. With nothing accepted, the
procedural placeholder comes back. Rejected takes stay on disk, unused.
`elevenlabs.py sync` rebuilds every entry this way. `pick` and `reject` change
one take's status and sync that entry.

`elevenlabs.py ui` opens a local page at 127.0.0.1:8790 to do the same by ear.
Every take has a player, ? / keep / reject buttons, stars and a start offset,
and each change is saved and synced at once. "Settings used" shows what made
a take. "Generate another" asks for one more take, using a form prefilled
from the prompt file, which "Use these settings" can fill from any take
instead. A tweaked prompt that works should be copied back into
`prompts/ELEVENLABS*.md`.

The page is one HTML document with stock `<audio>` players, served by the
standard library's `http.server`. `_review.py` knows nothing about The Realms:
it serves any object with `state`, `audio`, `generate` and `update` methods.
