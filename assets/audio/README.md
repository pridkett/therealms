# The Realms sound cues

The [audio direction](../../AUDIO-DIRECTION.md) explains the whole score. It covers the music loops in `music/`, the effect cues in `sfx/`, and [score.json](score.json), which maps scenes and events to them. It also covers how [mediagen](https://github.com/pridkett/mediagen) generates recordings from the prompts in [studio.json](studio.json), and how [import.py](import.py) replaces the procedural stand-ins made by [placeholders.py](placeholders.py). The rest of this file covers the six original pump-house and example cues in this directory.

The [cue manifest](manifest.json) lists the three Westgate pump-house effects and example cues for a hit, spell and notification. Each cue has a 48 kHz mono lossless WAV master, an Ogg Opus clip and a raw signed 16-bit little-endian PCM clip. Filenames use the cue ID. The raw clip contains the exact sample bytes from the master.

These original effects use seeded noise, filters and resonant tones. Rebuild the files from the repository root with Python 3 and FFmpeg with `libopus` support.

```sh
assets/audio/render.py
```

Rerendering with the same Python and FFmpeg/libopus versions produces identical files. The manifest sets each clip's duration. The loudness target is active-signal RMS of −22 dBFS, with a sample peak ceiling of −3 dBFS. The delivered Opus clips measured −24.4 to −22.6 dBFS RMS across the whole clip. The longest cue is 1.1 seconds. The largest Opus and PCM payloads are 6,565 and 105,600 bytes.

Use the cue that corresponds to the event visible to the caller. The [terminal audio contract](../../SERVICE.md#optional-terminal-audio) covers negotiation, timing and cleanup.

## Scripts

`import.py`, `placeholders.py` and `render.py` are executable
uv scripts: run them directly (`assets/audio/import.py --help`) and uv installs
what they need. `python3 <script>` works too, with plainer output. Each one
explains itself in `--help`. Put `--json` before the command for exactly one
JSON document on stdout, `{"ok", "command", "summary", "result", "events"}`, or
`{"ok": false, "error", "hint"}` with exit status 1. This is meant for agents. On a terminal the JSON is indented and colored; piped, it is one compact line.

The game plays TAP clips, which are Ogg Opus or raw s16le PCM. It does not play
Vorbis. ElevenLabs takes are requested as Ogg Opus at 48 kHz to match.

## Generating and choosing takes

[studio.json](studio.json) lists every track and cue, with the request that
makes it. It is a mediagen *plan* (`mediagen help plans` describes the format).
Tell mediagen about it once, in `~/.config/mediagen/config.toml`:

```toml
[library]
plans = ["~/Documents/workspace/doorgames/therealms/assets/audio/studio.json"]
```

Then:

```sh
mediagen serve                               # open http://127.0.0.1:8370/plan/therealms
mediagen plan generate --dry-run             # or see what filling every gap would take
mediagen plan generate --kind music          # and fill them from the shell
```

**On the page**, set how many usable takes each entry should have and press
Generate. It shows the number of takes and the length of audio before it
spends anything. You can listen and review while it runs. Each take can be
kept, rejected or left for later, and rated from 1 to 5 stars. mediagen finds
where each piece of music can loop. "Hear the loop" plays the jump back, and
"Start loop at ..." moves the beginning to where the player is. "Generate
another" edits a copy of the request, and "Save as this entry's settings"
writes it back to studio.json.

**Takes** live in the mediagen library, under `therealms/`, not in this
repository. Rejected takes stay there.

**The game's files** follow the reviews. After each change mediagen runs
`import.py sync` with the entry's takes on stdin:
- The pool of a track or an effect is its kept takes, best rated first.
- The game picks a take each time an effect plays or a track starts, never the
  same one twice in a row. A looping track then loops to itself.
- With nothing kept, the procedural placeholder comes back.
- Files that came from somewhere else, such as a take kept on another
  machine, are left alone. Drop one from a pool with `import.py drop`.

[takes.json](takes.json) records which take each generated file came from, with
its prompt and model. Commit it with the audio. `mediagen lib pack` can use it
to archive the original takes in a release. After switching branches, run
`mediagen plan sync` if you want the branch's audio to match your reviews.

An entry's `import` holds extra `import.py` options, such as `--beats 3`.
