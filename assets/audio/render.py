#!/usr/bin/env -S uv run --script
# /// script
# requires-python = ">=3.11"
# dependencies = ["rich>=13"]
# ///
"""Render the Westgate pump-house cues and example cues from manifest.json.

Each cue gets a 48 kHz mono WAV master, an Ogg Opus clip and a raw s16le PCM
clip (the two TAP formats), all named by cue id, next to this script. Output
is byte-identical for the same Python and FFmpeg.

    assets/audio/render.py
    assets/audio/render.py --json     # one JSON document, for agents
"""

import argparse
import json
import sys
import math
import random
import struct
import subprocess
import wave
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from _console import Console  # noqa: E402


SAMPLE_RATE = 48_000
TAU = math.tau
OUTPUT = Path(__file__).resolve().parent


def noise_band(times, seed, low_hz, high_hz):
    """Color seeded white noise with a one-pole filter at each edge."""
    rng = random.Random(seed)
    low_coefficient = 1 - math.exp(-TAU * low_hz / SAMPLE_RATE)
    high_coefficient = 1 - math.exp(-TAU * high_hz / SAMPLE_RATE)
    low = high = 0.0
    band = []
    for _ in times:
        high += high_coefficient * (2 * rng.random() - 1 - high)
        low += low_coefficient * (high - low)
        band.append(high - low)
    return band


def modes(elapsed, partials):
    """Ring at each resonant frequency, with its own amplitude and decay."""
    if elapsed < 0:
        return 0.0
    return sum(
        gain * math.sin(TAU * hz * elapsed) * math.exp(-elapsed / decay)
        for hz, gain, decay in partials
    )


def pulse(elapsed, decay):
    return math.exp(-elapsed / decay) if elapsed >= 0 else 0.0


def smoothstep(value):
    x = min(1.0, max(0.0, value))
    return x * x * (3 - 2 * x)


def chain_strain(times):
    scrape = noise_band(times, 137, 440, 5_600)
    links = [(0.012, 0.46), (0.099, 0.58), (0.191, 0.65), (0.258, 0.47), (0.313, 0.86)]
    ring = [(690, 0.29, 0.033), (1_142, 0.35, 0.043), (1_936, 0.27, 0.025), (3_414, 0.18, 0.018)]
    return [
        sum(level * modes(t - when, ring) for when, level in links)
        + grit * 0.48 * smoothstep((t - 0.01) / 0.22) * (1 - smoothstep((t - 0.27) / 0.09))
        + 0.075 * math.sin(TAU * (125 * t + 205 * t * t))
        * smoothstep((t - 0.025) / 0.17) * (1 - smoothstep((t - 0.24) / 0.09))
        for t, grit in zip(times, scrape)
    ]


def locking_pin(times):
    clicks = noise_band(times, 241, 780, 6_200)
    pin = [(1_720, 0.13, 0.016), (2_491, 0.10, 0.011)]
    oak = [(340, 0.34, 0.022), (720, 0.25, 0.014), (1_240, 0.17, 0.009)]
    return [
        modes(t - 0.008, pin) + modes(t - 0.041, oak) + 0.24 * modes(t - 0.062, oak)
        + grit * (0.16 * pulse(t - 0.008, 0.006) + 0.48 * pulse(t - 0.041, 0.012))
        for t, grit in zip(times, clicks)
    ]


def gate_rush(times):
    body = noise_band(times, 857, 120, 1_350)
    surface = noise_band(times, 996, 950, 6_800)
    bubbles = [(0.166, 0.55), (0.24, 0.42), (0.408, 0.33), (0.527, 0.31), (0.736, 0.22)]
    bubble_modes = [(420, 0.11, 0.023), (615, 0.07, 0.015)]
    return [
        (0.85 * flow + 0.29 * splash) * smoothstep(t / 0.09) * (1 - smoothstep((t - 0.37) / 0.69))
        * (0.83 + 0.11 * math.sin(TAU * 9.7 * t) + 0.06 * math.sin(TAU * 17.3 * t))
        + sum(level * modes(t - when, bubble_modes) for when, level in bubbles)
        for t, flow, splash in zip(times, body, surface)
    ]


def hit(times):
    scrape = noise_band(times, 397, 650, 4_700)
    impact = [(98, 0.58, 0.038), (154, 0.29, 0.029), (292, 0.17, 0.019)]
    return [
        modes(t - 0.009, impact) + grit * 0.46 * pulse(t - 0.009, 0.018)
        for t, grit in zip(times, scrape)
    ]


def spell(times):
    air = noise_band(times, 593, 1_600, 5_200)
    notes = [(0.024, 342, 0.14), (0.112, 513, 0.18), (0.205, 684, 0.23), (0.265, 914, 0.21)]
    return [
        sum(
            smoothstep((t - when) / 0.017)
            * modes(t - when, [(hz, gain, 0.105), (hz * 2.01, gain * 0.31, 0.075)])
            for when, hz, gain in notes
        )
        + breeze * 0.17 * smoothstep(t / 0.21) * (1 - smoothstep((t - 0.285) / 0.18))
        for t, breeze in zip(times, air)
    ]


def notification(times):
    notes = [(0.012, 698, 0.44), (0.155, 523, 0.34)]
    return [
        sum(
            smoothstep((t - when) / 0.004)
            * modes(t - when, [(hz, gain, 0.062), (hz * 2, gain * 0.23, 0.045)])
            for when, hz, gain in notes
        )
        for t in times
    ]


def master_pcm(samples):
    """Match active signal RMS around -22 dBFS, with a -3 dBFS peak ceiling."""
    fade_in = SAMPLE_RATE // 500
    fade_out = SAMPLE_RATE // 40
    samples = [
        sample * smoothstep(i / fade_in) * smoothstep((len(samples) - i - 1) / fade_out)
        for i, sample in enumerate(samples)
    ]
    peak = max(map(abs, samples))
    active = [i for i, sample in enumerate(samples) if abs(sample) >= peak * 0.035]
    window = samples[active[0]: active[-1] + 1]
    rms = math.sqrt(sum(sample * sample for sample in window) / len(window))
    gain = min(10 ** (-22 / 20) / rms, 10 ** (-3 / 20) / peak)
    pcm = [round(sample * gain * 32_767) for sample in samples]
    return struct.pack(f"<{len(pcm)}h", *pcm)


def render(name, milliseconds, effect):
    times = [i / SAMPLE_RATE for i in range(SAMPLE_RATE * milliseconds // 1_000)]
    pcm = master_pcm(effect(times))
    master = OUTPUT / f"{name}.wav"
    with wave.open(str(master), "wb") as wav:
        wav.setnchannels(1)
        wav.setsampwidth(2)
        wav.setframerate(SAMPLE_RATE)
        wav.writeframes(pcm)
    (OUTPUT / f"{name}.s16le").write_bytes(pcm)
    subprocess.run(
        [
            "ffmpeg", "-v", "error", "-nostdin", "-y", "-i", str(master), "-map_metadata", "-1",
            "-c:a", "libopus", "-application", "audio", "-b:a", "48k", "-frame_duration", "20",
            "-fflags", "+bitexact", "-flags:a", "+bitexact", str(OUTPUT / f"{name}.opus"),
        ],
        check=True,
    )


def main(argv=None):
    p = argparse.ArgumentParser(prog="render.py", description=__doc__,
                                formatter_class=argparse.RawDescriptionHelpFormatter)
    p.add_argument("--json", action="store_true", help="print one JSON document instead of prose (for agents)")
    args = p.parse_args(argv)
    con = Console("render", args.json)
    effects = {
        "chain-strain": chain_strain,
        "locking-pin": locking_pin,
        "gate-rush": gate_rush,
        "hit": hit,
        "spell": spell,
        "notification": notification,
    }

    def body():
        con.title("Rendering manifest cues", "manifest.json")
        manifest = json.loads((OUTPUT / "manifest.json").read_text(encoding="utf-8"))
        rendered = []
        for cue in manifest["cues"]:
            name = cue["id"]
            render(name, cue["duration_ms"], effects[name])
            rendered.append({"id": name, "milliseconds": cue["duration_ms"],
                             "files": [f"{name}{x}" for x in (".wav", ".opus", ".s16le")]})
            con.ok(f"{name}: {cue['duration_ms']} ms → .wav .opus .s16le", **rendered[-1])
        con.done(f"{len(rendered)} cues rendered.", rendered=rendered)

    return con.run(body)


if __name__ == "__main__":
    sys.exit(main())
