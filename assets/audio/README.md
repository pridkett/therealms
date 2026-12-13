# The Realms sound cues

The [audio direction](../../AUDIO-DIRECTION.md) explains the whole score. It covers the music loops in `music/`, the effect cues in `sfx/`, and [score.json](score.json), which maps scenes and events to them. It also covers how [studio.py](studio.py) generates recordings from the prompts in [studio.json](studio.json), and how [import.py](import.py) replaces the procedural stand-ins made by [placeholders.py](placeholders.py). The rest of this file covers the six original pump-house and example cues in this directory.

The [cue manifest](manifest.json) lists the three Westgate pump-house effects and example cues for a hit, spell and notification. Each cue has a 48 kHz mono lossless WAV master, an Ogg Opus clip and a raw signed 16-bit little-endian PCM clip. Filenames use the cue ID. The raw clip contains the exact sample bytes from the master.

These original effects use seeded noise, filters and resonant tones. Rebuild the files from the repository root with Python 3 and FFmpeg with `libopus` support.

```sh
assets/audio/render.py
```

Rerendering with the same Python and FFmpeg/libopus versions produces identical files. The manifest sets each clip's duration. The loudness target is active-signal RMS of −22 dBFS, with a sample peak ceiling of −3 dBFS. The delivered Opus clips measured −24.4 to −22.6 dBFS RMS across the whole clip. The longest cue is 1.1 seconds. The largest Opus and PCM payloads are 6,565 and 105,600 bytes.

Use the cue that corresponds to the event visible to the caller. The [terminal audio contract](../../SERVICE.md#optional-terminal-audio) covers negotiation, timing and cleanup.

## Scripts

`studio.py`, `import.py`, `placeholders.py` and `render.py` are executable
uv scripts: run them directly (`assets/audio/import.py --help`) and uv installs
what they need. `python3 <script>` works too, with plainer output. Each one
explains itself in `--help`. Put `--json` before the command for exactly one
JSON document on stdout, `{"ok", "command", "summary", "result", "events"}`, or
`{"ok": false, "error", "hint"}` with exit status 1. This is meant for agents. On a terminal the JSON is indented and colored; piped, it is one compact line.
`studio.py` prints a shorter document, `{"ok", "summary", ...}`. The others share `_console.py`.

The game plays TAP clips, which are Ogg Opus or raw s16le PCM. It does not play
Vorbis. ElevenLabs takes are requested as Ogg Opus at 48 kHz to match.

## Generating and choosing takes

```sh
assets/audio/studio.py                       # open the page
assets/audio/studio.py generate --takes 1    # or fill every gap from the shell
```

[mediagen](https://github.com/pridkett/mediagen) makes the requests and holds
the keys. Set it up once and check it with `mediagen doctor`.

[studio.json](studio.json) lists every track and cue. Each `request` is exactly
the JSON that `mediagen music` or `mediagen sfx` takes, on top of its group's
`defaults` (model and format). `import` holds extra `import.py` options for a
track, such as `--beats 3`.

**On the page**, set how many usable takes each entry should have and press
Generate. It shows the number of takes and the length of audio before it
spends anything, then works through the queue two at a time. You can listen
and review while it runs. Each take can be kept, rejected or left
unreviewed, rated from 0 to 5 stars and, for music, given a loop start. "Settings
used" shows the request that made it. "Generate another" edits a copy of the
request, and "Save as this entry's settings" writes it back to studio.json.

**Takes** live in `takes/`, which is never committed, beside the JSON sidecar
mediagen writes. The studio adds your `review` to the sidecar. Set
`STUDIO_TAKES_DIR` to keep takes outside the working tree. Rejected takes stay
on disk.

**The game's files** follow the reviews. After each change the studio runs
`import.py sync <id>`:
- A looping track's pool is its accepted takes, best rated first.
- Effects and stingers play their best rated accepted take.
- With nothing accepted, the procedural placeholder comes back.
- Files that came from somewhere else, such as a take accepted on another
  machine, are left alone. Drop one from a pool with `import.py drop`.

`studio.py` knows nothing about The Realms. Another game needs its own
`studio.json` and an `on_change` command that installs a take.
`studio.py --help` describes the manifest.
