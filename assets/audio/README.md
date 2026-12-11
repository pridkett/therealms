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

## Reviewing takes in a browser

`elevenlabs.py ui` opens a local page at 127.0.0.1:8790. It has a Music tab and
an Effects tab, and each entry shows its prompt and what the game plays now.
- **Music:** tick the takes to keep, then Save. Ticked takes join the track's
  pool and unticked ones are deleted. You can also tick pooled takes to drop
  them.
- **Effects:** choose one take, or none.
- **Generate another** asks for one more take with the same prompt and
  settings.

The page is one HTML document with stock `<audio>` players, served by the
standard library's `http.server`. It lives in `_review.py`, which knows nothing
about The Realms: it serves any object with `state`, `audio`, `generate` and
`apply` methods, so other games can reuse it.
