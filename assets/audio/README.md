# The Realms sound cues

The [audio direction](../../AUDIO-DIRECTION.md) explains the whole score. It covers the music loops in `music/`, the effect cues in `sfx/`, and [score.json](score.json), which maps scenes and events to them. It also covers the [generation prompts](prompts/), [elevenlabs.py](elevenlabs.py), which generates effect takes through the ElevenLabs API, and how [import.py](import.py) replaces the procedural stand-ins made by [placeholders.py](placeholders.py). The rest of this file covers the six original pump-house and example cues in this directory.

The [cue manifest](manifest.json) lists the three Westgate pump-house effects and example cues for a hit, spell and notification. Each cue has a 48 kHz mono lossless WAV master, an Ogg Opus clip and a raw signed 16-bit little-endian PCM clip. Filenames use the cue ID. The raw clip contains the exact sample bytes from the master.

These original effects use seeded noise, filters and resonant tones. Rebuild the files from the repository root with Python 3 and FFmpeg with `libopus` support.

```sh
python3 assets/audio/render.py
```

Rerendering with the same Python and FFmpeg/libopus versions produces identical files. The manifest sets each clip's duration. The loudness target is active-signal RMS of −22 dBFS, with a sample peak ceiling of −3 dBFS. The delivered Opus clips measured −24.4 to −22.6 dBFS RMS across the whole clip. The longest cue is 1.1 seconds. The largest Opus and PCM payloads are 6,565 and 105,600 bytes.

Use the cue that corresponds to the event visible to the caller. The [terminal audio contract](../../SERVICE.md#optional-terminal-audio) covers negotiation, timing and cleanup.
