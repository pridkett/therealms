#!/usr/bin/env -S uv run --script
# /// script
# requires-python = ">=3.11"
# dependencies = ["rich>=13"]
# ///
"""Render procedural placeholder music loops and effect cues for The Realms.

Every entry in score.json whose status is "placeholder" gets a small,
deterministic stand-in so the score can be wired and heard before real
recordings arrive. Replace them with import.py; this script never touches an
entry whose status is anything else.

    assets/audio/placeholders.py                 # every placeholder entry
    assets/audio/placeholders.py town ui-move    # just these
    assets/audio/placeholders.py --json          # one JSON document, for agents

Output is deterministic: the same Python and FFmpeg give byte-identical
files. Runs with uv (the header above) or plain python3, and needs FFmpeg
with libopus.
"""

import argparse
import json
import math
import random
import struct
import subprocess
import sys
import tempfile
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from _console import Console, Problem  # noqa: E402

HERE = Path(__file__).resolve().parent
TAU = math.tau
MUSIC_RATE = 24_000  # rendered here, resampled to 48 kHz by FFmpeg
SFX_RATE = 48_000

NOTE = {"C": 0, "C#": 1, "D-flat": 1, "D": 2, "E-flat": 3, "D#": 3, "E": 4, "F": 5, "F#": 6,
        "G": 7, "A-flat": 8, "G#": 8, "A": 9, "B-flat": 10, "A#": 10, "B": 11}
MODES = {
    "major": [0, 2, 4, 5, 7, 9, 11], "minor": [0, 2, 3, 5, 7, 8, 10],
    "dorian": [0, 2, 3, 5, 7, 9, 10], "phrygian": [0, 1, 3, 5, 7, 8, 10],
    "lydian": [0, 2, 4, 6, 7, 9, 11], "mixolydian": [0, 2, 4, 5, 7, 9, 10],
    "locrian": [0, 1, 3, 5, 6, 8, 10], "phrygian dominant": [0, 1, 4, 5, 7, 8, 10],
}


def parse_key(key):
    root, mode = key.split(" ", 1)
    root = root.replace("-sharp", "#")
    return NOTE[root], MODES[mode]


class Song:
    """A loop of whole bars. Notes that run past the end wrap to the start,
    so the rendered loop joins without a click."""

    def __init__(self, track, beats_per_bar=4, rate=MUSIC_RATE):
        self.rate = rate
        self.bpm = track["bpm"]
        self.bars = track["bars"]
        self.beats = beats_per_bar
        self.beat = 60 / self.bpm
        self.loop = track.get("loop", True)
        self.root, self.mode = parse_key(track["key"])
        total = self.bars * self.beats * self.beat
        self.length = int(total * rate)
        tail = 0 if self.loop else int(2.5 * rate)
        self.buf = [0.0] * (self.length + tail)
        self.rng = random.Random(track["id"])

    # Pitch -------------------------------------------------------------
    def hz(self, degree, octave=0):
        """Scale degree (1-based, may exceed 7 or go below 1) to Hz around A3."""
        d = degree - 1
        o, step = divmod(d, 7)
        semis = self.mode[step] + 12 * (o + octave) + self.root
        return 220.0 * 2 ** ((semis - 9) / 12)

    def chord(self, degree, octave=0):
        return [self.hz(degree, octave), self.hz(degree + 2, octave), self.hz(degree + 4, octave)]

    # Mixing ------------------------------------------------------------
    def at(self, bar, beat=0.0):
        return int(((bar * self.beats) + beat) * self.beat * self.rate)

    def add(self, start, samples, gain=1.0):
        n = len(self.buf)
        if self.loop:
            for i, s in enumerate(samples):
                self.buf[(start + i) % self.length] += s * gain
        else:
            for i, s in enumerate(samples):
                if start + i < n:
                    self.buf[start + i] += s * gain

    # Instruments -------------------------------------------------------
    def tone(self, hz, seconds, partials=((1, 1.0),), attack=0.01, release=0.2,
             vibrato=0.0, decay=None):
        n = int(seconds * self.rate)
        r = int(release * self.rate)
        a = max(1, int(attack * self.rate))
        out = []
        phases = [0.0] * len(partials)
        for i in range(n + r):
            t = i / self.rate
            env = min(1.0, i / a)
            if decay:
                env *= math.exp(-t / decay)
            if i >= n:
                env *= 1 - (i - n) / max(1, r)
            f = hz * (1 + vibrato * math.sin(TAU * 5.2 * t) * min(1.0, t / 0.3))
            s = 0.0
            for k, (mult, g) in enumerate(partials):
                phases[k] += TAU * f * mult / self.rate
                s += g * math.sin(phases[k])
            out.append(s * env)
        return out

    def pluck(self, hz, seconds, bright=0.5):
        period = max(2, int(self.rate / hz))
        rng = random.Random(int(hz * 1000))
        line = [rng.uniform(-1, 1) for _ in range(period)]
        out = []
        damp = 0.496 + 0.0035 * bright
        for i in range(int(seconds * self.rate)):
            j = i % period
            nxt = line[(j + 1) % period]
            v = line[j]
            line[j] = damp * (v + nxt)
            out.append(v)
        return out

    def noise(self, seconds, decay, low=0.0, seed=0):
        rng = random.Random(seed)
        out, lp = [], 0.0
        k = 1 - math.exp(-TAU * 2500 / self.rate) if low == 0 else 1 - math.exp(-TAU * low / self.rate)
        for i in range(int(seconds * self.rate)):
            lp += k * (rng.uniform(-1, 1) - lp)
            out.append(lp * math.exp(-i / self.rate / decay))
        return out

    def kick(self, gain=1.0, low=48, high=110, decay=0.25):
        out, ph = [], 0.0
        for i in range(int(0.5 * self.rate)):
            t = i / self.rate
            f = low + (high - low) * math.exp(-t / 0.04)
            ph += TAU * f / self.rate
            out.append(math.sin(ph) * math.exp(-t / decay))
        return [s * gain for s in out]

    def snare(self, gain=1.0):
        body = self.tone(185, 0.08, attack=0.001, release=0.05, decay=0.05)
        rattle = self.noise(0.25, 0.06, low=3000, seed=self.rng.randrange(1 << 30))
        return [gain * ((body[i] if i < len(body) else 0) * 0.6 + rattle[i]) for i in range(len(rattle))]

    def hat(self, gain=0.3):
        n = self.noise(0.06, 0.015, low=6000, seed=self.rng.randrange(1 << 30))
        return [s * gain for s in n]

    def taiko(self, gain=1.0):
        boom = self.kick(1.0, 55, 140, 0.45)
        slap = self.noise(0.1, 0.02, low=900, seed=self.rng.randrange(1 << 30))
        return [gain * (boom[i] + (slap[i] * 0.6 if i < len(slap) else 0)) for i in range(len(boom))]

    def drip(self, gain=0.4):
        out, ph = [], 0.0
        base = self.rng.uniform(900, 1700)
        for i in range(int(0.18 * self.rate)):
            t = i / self.rate
            ph += TAU * base * (1 + 2.5 * math.exp(-t / 0.01)) / self.rate
            out.append(math.sin(ph) * math.exp(-t / 0.04))
        return [s * gain for s in out]

    # Layers ------------------------------------------------------------
    def pad(self, degrees, octave=0, gain=0.18, partials=((1, 1), (2, 0.25), (3, 0.08)), bars_per=1):
        for bar, degree in enumerate(degrees):
            seconds = self.beats * self.beat * bars_per
            for f in self.chord(degree, octave):
                for detune in (0.997, 1.003):
                    self.add(self.at(bar * bars_per), self.tone(f * detune, seconds, partials, attack=seconds * 0.35,
                                                                release=seconds * 0.5), gain / 2)

    def drone(self, degree=1, octave=-1, gain=0.22, fifth=True):
        seconds = self.length / self.rate
        root = self.hz(degree, octave)
        layer = self.tone(root, seconds, ((1, 1), (2, 0.3), (3, 0.12)), attack=0.01, release=0.01)
        if fifth:
            five = self.tone(root * 1.5, seconds, ((1, 0.5), (2, 0.1)), attack=0.01, release=0.01)
            layer = [a + b for a, b in zip(layer, five)]
        swell = [0.7 + 0.3 * math.sin(TAU * i / len(layer) * 2) for i in range(len(layer))]
        self.add(0, [a * b for a, b in zip(layer, swell)], gain)

    def bass(self, degrees, pattern=(0,), octave=-2, gain=0.3, pluck=False):
        for bar, degree in enumerate(degrees):
            for beat in pattern:
                f = self.hz(degree, octave)
                note = self.pluck(f, self.beat * 1.5, 0.2) if pluck else self.tone(
                    f, self.beat * 0.9, ((1, 1), (2, 0.4), (3, 0.15)), attack=0.005, release=0.08, decay=0.6)
                self.add(self.at(bar, beat), note, gain)

    def arp(self, degrees, steps, octave=1, gain=0.12, kind="pluck", div=2):
        for bar, degree in enumerate(degrees):
            tones = self.chord(degree, octave)
            for i in range(self.beats * div):
                f = tones[steps[i % len(steps)] % 3] * (2 if steps[i % len(steps)] >= 3 else 1)
                if kind == "pluck":
                    note = self.pluck(f, self.beat * 1.2, 0.7)
                elif kind == "bell":
                    note = self.tone(f, 0.05, ((1, 1), (2.76, 0.4), (5.4, 0.2)), attack=0.002, release=1.2, decay=0.6)
                else:
                    note = self.tone(f, self.beat / div, ((1, 1), (2, 0.3)), attack=0.004, release=0.15, decay=0.4)
                self.add(self.at(bar, i / div), note, gain)

    def melody(self, notes, octave=0, gain=0.2, kind="horn", start_bar=0):
        """notes: (beat offset from start_bar, scale degree, beats)."""
        timbres = {
            "horn": ((1, 1), (2, 0.5), (3, 0.3), (4, 0.15), (5, 0.08)),
            "cello": ((1, 1), (2, 0.6), (3, 0.35), (4, 0.2), (5, 0.12), (6, 0.06)),
            "flute": ((1, 1), (2, 0.12), (3, 0.05)),
            "choir": ((1, 1), (2, 0.35), (3, 0.2), (5, 0.06)),
            "glass": ((1, 1), (3, 0.08)),
        }
        for beat, degree, length in notes:
            if degree is None:
                continue
            f = self.hz(degree, octave)
            note = self.tone(f, length * self.beat * 0.95, timbres[kind], attack=0.06 if kind != "glass" else 0.2,
                             release=0.25, vibrato=0.006 if kind in ("cello", "horn", "choir") else 0.002)
            self.add(self.at(start_bar, beat), note, gain)

    def drums(self, pattern, gain=1.0):
        """pattern: dict instrument -> list of beat positions within a bar."""
        makers = {"kick": lambda: self.kick(0.8), "snare": lambda: self.snare(0.5), "hat": lambda: self.hat(0.25),
                  "taiko": lambda: self.taiko(0.9), "frame": lambda: self.kick(0.45, 70, 160, 0.18),
                  "tamb": lambda: self.hat(0.35), "anvil": lambda: self.tone(1240, 0.02, ((1, 1), (2.7, 0.5), (4.1, 0.3)),
                                                                             attack=0.001, release=0.6, decay=0.15)}
        cache = {}
        for bar in range(self.bars):
            for inst, beats in pattern.items():
                for beat in beats:
                    if inst not in cache:
                        cache[inst] = makers[inst]()
                    self.add(self.at(bar, beat), cache[inst], gain * self.rng.uniform(0.85, 1.0))

    def wind(self, gain=0.08):
        seconds = self.length / self.rate
        n = self.noise(seconds, 1e9, low=500, seed=7)
        swell = [0.5 + 0.5 * math.sin(TAU * i / len(n) * 3 + 1) for i in range(len(n))]
        self.add(0, [a * b for a, b in zip(n, swell)], gain)

    def drips(self, count, gain=0.3):
        for _ in range(count):
            self.add(self.rng.randrange(self.length), self.drip(), gain * self.rng.uniform(0.4, 1))


# The Realms call: rise a fifth, climb to the octave, fall back. Stated in
# full on the title; quoted, bent or fragmented elsewhere (AUDIO-DIRECTION.md).
CALL = [(0, 1, 1.5), (1.5, 5, 0.5), (2, 8, 2), (4, 7, 1), (5, 5, 1), (6, 6, 1), (7, 5, 1)]
ANSWER = [(0, 4, 1), (1, 3, 1), (2, 2, 1), (3, 1, 5)]


def shift(phrase, beats):
    return [(b + beats, d, l) for b, d, l in phrase]


def m_title(s):
    s.pad([1, 6, 3, 7, 1, 4, 5, 1], gain=0.16)
    s.drone(gain=0.14)
    s.melody(CALL + shift(ANSWER, 8), octave=0, gain=0.22, kind="horn")
    s.melody(shift(CALL, 16) + shift(ANSWER, 24), octave=1, gain=0.12, kind="choir")
    s.drums({"taiko": [0], "frame": [2, 3.5]}, 0.6)
    s.bass([1, 6, 3, 7, 1, 4, 5, 1], (0, 2))


def m_founding(s):
    prog = [1, 5, 6, 4, 1, 3, 4, 5]
    s.pad(prog, gain=0.12)
    s.arp(prog, [0, 1, 2, 3, 2, 1], octave=1, gain=0.11, kind="pluck", div=2)
    s.melody(shift(CALL, 16), octave=-1, gain=0.16, kind="cello")
    s.bass(prog, (0,), gain=0.22)


def m_hub(s):
    prog = [1, 4, 6, 5, 1, 4, 2, 5]
    s.pad(prog, gain=0.15)
    s.bass(prog, (0, 2), gain=0.25)
    s.arp(prog, [0, 2, 1, 2], octave=1, gain=0.06, kind="harpsichord", div=2)
    s.melody(shift([(0, 5, 2), (2, 6, 1), (3, 5, 1), (4, 3, 4)], 16), octave=0, gain=0.14, kind="horn")
    s.drums({"hat": [1, 3]}, 0.4)


def m_town(s):
    prog = [1, 7, 4, 1, 1, 7, 5, 1]
    s.bass(prog, (0, 1.5), gain=0.25, pluck=True)
    s.arp(prog, [0, 1, 2, 1, 2, 3], octave=1, gain=0.1, kind="harpsichord", div=2)
    jig = [(0, 5, 0.5), (0.5, 6, 0.5), (1, 8, 1), (2, 7, 0.5), (2.5, 6, 0.5), (3, 5, 1)]
    for bar in range(0, 8, 2):
        s.melody(jig, octave=1, gain=0.12, kind="flute", start_bar=bar)
    s.drums({"frame": [0, 1.5], "tamb": [0.75, 2.25, 3]}, 0.7)


def m_building(s):
    prog = [1, 1, 4, 5, 1, 6, 4, 5]
    s.bass(prog, (0, 0.5, 1, 1.5, 2, 2.5, 3, 3.5), gain=0.16)
    s.pad(prog, gain=0.1)
    s.drums({"kick": [0, 2], "anvil": [1, 3], "hat": [0.5, 1.5, 2.5, 3.5]}, 0.6)
    s.melody(shift([(0, 1, 1), (1, 5, 1), (2, 8, 2)], 16), octave=0, gain=0.12, kind="horn")


def m_market(s):
    prog = [1, 4, 1, 5, 1, 4, 7, 1]
    s.bass(prog, (0, 1, 2, 3), gain=0.2, pluck=True)
    s.arp(prog, [0, 2, 1, 2], octave=1, gain=0.09, kind="pluck", div=2)
    tune = [(0, 5, 0.5), (0.5, 4, 0.5), (1, 3, 0.5), (1.5, 4, 0.5), (2, 5, 1), (3, 8, 1)]
    for bar in (1, 3, 5, 7):
        s.melody(tune, octave=1, gain=0.1, kind="flute", start_bar=bar)
    s.drums({"tamb": [0.5, 1.5, 2.5, 3.5], "frame": [0, 2]}, 0.6)


def m_temple(s):
    prog = [1, 4, 2, 5, 1, 4]
    s.pad(prog, gain=0.18, partials=((1, 1), (2, 0.4), (3, 0.15), (4, 0.05)))
    s.drone(1, -2, gain=0.18, fifth=False)
    s.melody([(0, 5, 3), (3, 6, 1), (4, 5, 4), (8, 3, 4), (12, 2, 3), (15, 1, 5)], octave=1, gain=0.1, kind="choir")
    for bar in (0, 3):
        s.add(s.at(bar), s.tone(s.hz(8, 1), 0.05, ((1, 1), (2.76, 0.4), (5.4, 0.2)), attack=0.002, release=3,
                                decay=1.5), 0.12)


def m_wandering(s):
    prog = [1, 5, 6, 4, 1, 5, 4, 5]
    s.pad(prog, gain=0.14)
    s.bass(prog, (0, 2), gain=0.22)
    s.melody(CALL, octave=0, gain=0.2, kind="horn")
    s.melody(shift([(0, 3, 2), (2, 4, 2), (4, 5, 4), (8, 6, 2), (10, 5, 2), (12, 4, 4)], 16), octave=1, gain=0.11,
             kind="cello")
    s.drums({"frame": [0, 1, 2, 3]}, 0.5)


def m_camp(s):
    prog = [1, 6, 3, 7, 1, 4, 5, 1]
    s.drone(1, -2, gain=0.12, fifth=True)
    s.arp(prog, [0, 1, 2, 1], octave=0, gain=0.14, kind="pluck", div=1)
    s.melody(shift([(0, 5, 2), (2, 4, 1), (3, 3, 1), (4, 2, 4)], 8), octave=0, gain=0.1, kind="cello")
    for _ in range(18):  # crickets
        start = s.rng.randrange(s.length)
        chirp = s.tone(4200, 0.03, attack=0.003, release=0.01)
        for k in range(3):
            s.add(start + k * int(0.05 * s.rate), chirp, 0.015)


def m_dungeon(s):
    s.drone(1, -2, gain=0.25, fifth=False)
    s.drone(2, -2, gain=0.06, fifth=False)  # the minor second rubs against the root
    s.wind(0.05)
    s.drips(14, 0.25)
    s.drums({"taiko": [0]}, 0.35)
    s.melody([(4, 1, 3), (8, 2, 2), (12, 1, 6)], octave=-1, gain=0.12, kind="cello")


def m_haunt(s):
    s.drone(1, -2, gain=0.15, fifth=False)
    s.melody([(0, 5, 3), (3, 4, 1), (4, 2, 4), (8, 5, 2), (10, 6, 2), (12, 1, 8)], octave=1, gain=0.12, kind="glass")
    box = [(i * 0.5, d, 0.5) for i, d in enumerate([1, 3, 5, 8, 7, 5, 3, 2, 1, 3, 5, 4])]
    for bar in (1, 4):
        s.melody(box, octave=2, gain=0.04, kind="glass", start_bar=bar)
    s.wind(0.07)


def m_lair(s):
    s.drone(1, -2, gain=0.22)
    s.pad([1, 2, 1, 2, 1, 2], octave=-1, gain=0.12)
    s.drums({"taiko": [0, 0.75]}, 0.55)
    s.melody([(0, 1, 1.5), (1.5, 5, 0.5), (2, 6, 4), (8, 2, 2), (10, 1, 6)], octave=-1, gain=0.16, kind="horn")


def m_battle(s):
    prog = [1, 1, 6, 7, 1, 1, 4, 5]
    s.bass(prog, (0, 0.5, 1, 1.5, 2, 2.5, 3, 3.5), gain=0.18)
    s.arp(prog, [0, 1, 2, 1], octave=0, gain=0.08, kind="harpsichord", div=4)
    s.drums({"taiko": [0, 1.5, 2], "snare": [1, 3], "hat": [0.5, 1.5, 2.5, 3.5]}, 0.75)
    s.melody(shift(CALL, 16), octave=0, gain=0.18, kind="horn")
    s.pad(prog, gain=0.08)


def m_boss(s):
    prog = [1, 2, 1, 7, 1, 2, 6, 5]
    s.bass(prog, (0, 0.5, 1, 1.5, 2, 2.5, 3, 3.5), gain=0.2)
    s.drone(1, -2, gain=0.15)
    s.pad(prog, gain=0.12, partials=((1, 1), (2, 0.5), (3, 0.3), (4, 0.2)))
    s.drums({"taiko": [0, 0.75, 1.5, 2, 3], "snare": [1, 3]}, 0.8)
    s.melody([(0, 1, 1), (1, 1, 1), (2, 2, 2), (4, 1, 4)] + shift(CALL, 16), octave=1, gain=0.12, kind="choir")


def m_war(s):
    prog = [1, 6, 7, 1, 1, 4, 5, 1]
    s.pad(prog, gain=0.12)
    s.bass(prog, (0, 1, 2, 3), gain=0.2)
    s.drums({"snare": [0, 0.25, 0.5, 1, 2, 2.5, 3], "taiko": [0, 2]}, 0.6)
    s.melody(CALL + shift(CALL, 16), octave=0, gain=0.18, kind="horn")


def m_victory(s):
    s.melody([(0, 1, 0.5), (0.5, 5, 0.5), (1, 8, 1.5), (2.5, 7, 0.5), (3, 8, 4)], octave=0, gain=0.25, kind="horn")
    s.pad([1, 4, 1], gain=0.15)
    s.drums({"taiko": [0, 3]}, 0.6)
    s.add(s.at(0, 3), s.noise(2.0, 0.8, low=5000, seed=3), 0.12)


def m_defeat(s):
    s.melody([(0, 8, 1), (1, 7, 1), (2, 5, 2), (4, 4, 1), (5, 2, 1), (6, 1, 4)], octave=-1, gain=0.22, kind="cello")
    s.drone(1, -2, gain=0.12, fifth=False)
    s.drums({"taiko": [0]}, 0.5)


MUSIC = {"title": (m_title, 4), "founding": (m_founding, 4), "hub": (m_hub, 4), "town": (m_town, 3),
         "building": (m_building, 4), "market": (m_market, 4), "temple": (m_temple, 4), "wandering": (m_wandering, 4),
         "camp": (m_camp, 4), "dungeon": (m_dungeon, 4), "haunt": (m_haunt, 4), "lair": (m_lair, 4),
         "battle": (m_battle, 4), "battle-boss": (m_boss, 4), "war": (m_war, 4), "victory": (m_victory, 4),
         "defeat": (m_defeat, 4)}


# Effects -------------------------------------------------------------------

class Fx:
    """Layer primitives for a short cue at 48 kHz."""

    def __init__(self, ms, seed):
        self.rate = SFX_RATE
        self.n = SFX_RATE * ms // 1000
        self.buf = [0.0] * self.n
        self.rng = random.Random(seed)

    def put(self, at, samples, gain=1.0):
        start = int(at * self.rate)
        for i, s in enumerate(samples):
            if 0 <= start + i < self.n:
                self.buf[start + i] += s * gain

    def ring(self, at, partials, length=1.0, gain=1.0, glide=0.0):
        """partials: (hz, amp, decay seconds). glide bends pitch by a ratio."""
        out = []
        phases = [0.0] * len(partials)
        for i in range(int(length * self.rate)):
            t = i / self.rate
            s = 0.0
            for k, (hz, amp, decay) in enumerate(partials):
                phases[k] += TAU * hz * (1 + glide * t / length) / self.rate
                s += amp * math.sin(phases[k]) * math.exp(-t / decay)
            out.append(s * min(1.0, i / 48))
        self.put(at, out, gain)

    def noise(self, at, length, low, high, attack=0.002, decay=0.1, gain=1.0, sweep=1.0, shape=None):
        """Band-limited noise. sweep multiplies both edges over the length."""
        out = []
        lo = hi = 0.0
        for i in range(int(length * self.rate)):
            t = i / self.rate
            ratio = sweep ** (t / length)
            kh = 1 - math.exp(-TAU * min(high * ratio, 20000) / self.rate)
            kl = 1 - math.exp(-TAU * low * ratio / self.rate)
            hi += kh * (self.rng.uniform(-1, 1) - hi)
            lo += kl * (hi - lo)
            env = min(1.0, t / attack) * math.exp(-t / decay) if shape is None else shape(t / length)
            out.append((hi - lo) * env)
        self.put(at, out, gain)

    def thud(self, at, low=50, high=150, decay=0.12, gain=1.0):
        out, ph = [], 0.0
        for i in range(int(decay * 6 * self.rate)):
            t = i / self.rate
            ph += TAU * (low + (high - low) * math.exp(-t / 0.03)) / self.rate
            out.append(math.sin(ph) * math.exp(-t / decay))
        self.put(at, out, gain)

    def growl(self, at, length, hz=70, gain=1.0, rough=0.6, glide=0.0):
        out, ph = [], 0.0
        for i in range(int(length * self.rate)):
            t = i / self.rate
            f = hz * (1 + glide * t / length) * (1 + 0.08 * math.sin(TAU * 11 * t) + rough * 0.05 * self.rng.uniform(-1, 1))
            ph += TAU * f / self.rate
            saw = sum(math.sin(k * ph) / k for k in range(1, 9))
            env = math.sin(math.pi * min(1.0, t / length)) ** 0.6
            out.append(saw * env * (0.7 + 0.3 * self.rng.uniform(-1, 1) * rough))
        self.put(at, out, gain)

    def notes(self, at, hzs, step, decay=0.25, gain=1.0, bell=False):
        for i, hz in enumerate(hzs):
            p = [(hz, 1, decay), (hz * (2.76 if bell else 2), 0.35, decay * 0.6)]
            self.ring(at + i * step, p, length=decay * 5, gain=gain)

    def steps(self, ats, low, high, wet=False, wood=False):
        for at in ats:
            self.thud(at, 60, 140, 0.03, 0.6)
            self.noise(at, 0.12, low, high, decay=0.03, gain=0.6)
            if wet:
                self.noise(at + 0.02, 0.2, 800, 6000, decay=0.06, gain=0.5)
            if wood:
                self.ring(at, [(210, 0.4, 0.05), (480, 0.2, 0.03)], 0.2)


def hz(note, octave=4):
    return 440.0 * 2 ** ((NOTE[note] - 9) / 12 + octave - 4)


def fx(name, f):
    r = f.rng.uniform
    if name == "ui-move":
        f.ring(0.002, [(1900, 0.5, 0.006), (3100, 0.3, 0.004)], 0.04)
    elif name == "ui-select":
        f.noise(0.0, 0.03, 1500, 7000, decay=0.006, gain=0.6)
        f.ring(0.012, [(hz("A", 5), 0.5, 0.06), (hz("E", 6), 0.3, 0.05)], 0.15)
    elif name == "ui-back":
        f.thud(0.0, 90, 220, 0.025, 0.8)
        f.noise(0.0, 0.08, 300, 2500, decay=0.02, gain=0.4)
    elif name == "ui-error":
        f.ring(0.0, [(330, 0.6, 0.03), (760, 0.2, 0.02)], 0.08)
        f.ring(0.09, [(250, 0.6, 0.035), (600, 0.2, 0.02)], 0.1)
    elif name == "ui-page":
        f.noise(0.0, 0.25, 1200, 9000, attack=0.05, decay=0.2, gain=0.6, sweep=0.6)
    elif name == "step-stone":
        f.steps([0.0, 0.17], 1500, 7000)
    elif name == "step-wet":
        f.steps([0.0, 0.17], 900, 5000, wet=True)
    elif name == "step-grass":
        f.steps([0.0, 0.17], 2000, 9000)
    elif name == "step-wood":
        f.steps([0.0, 0.17], 600, 3000, wood=True)
    elif name == "march":
        f.steps([0.0, 0.12, 0.3, 0.42, 0.6, 0.72], 800, 5000)
        for at in (0.05, 0.35, 0.65):
            f.notes(at, [3200 + r(-200, 200), 4100 + r(-200, 200)], 0.02, decay=0.04, gain=0.15)
        f.noise(0.5, 0.35, 300, 2000, attack=0.05, decay=0.12, gain=0.3)
    elif name == "door-creak":
        f.growl(0.0, 0.6, hz=180, gain=0.25, rough=1.0, glide=0.6)
        f.thud(0.65, 60, 120, 0.06, 0.6)
    elif name == "blade-swing":
        f.noise(0.0, 0.25, 700, 5000, shape=lambda x: math.sin(math.pi * x) ** 2, gain=0.8, sweep=2.5)
    elif name == "blade-hit":
        f.noise(0.0, 0.12, 900, 6000, shape=lambda x: math.sin(math.pi * x) ** 2, gain=0.6, sweep=2)
        f.thud(0.1, 70, 180, 0.05, 0.8)
        f.ring(0.1, [(2350, 0.25, 0.08), (3780, 0.15, 0.05)], 0.2)
    elif name == "blunt-hit":
        f.thud(0.0, 55, 160, 0.08, 1.0)
        f.noise(0.0, 0.1, 200, 2500, decay=0.03, gain=0.5)
    elif name == "arrow-hit":
        f.ring(0.0, [(160, 0.6, 0.05), (320, 0.2, 0.03)], 0.15)
        f.noise(0.04, 0.2, 2500, 9000, shape=lambda x: x * (1 - x) * 4, gain=0.25, sweep=0.5)
        f.thud(0.26, 120, 300, 0.03, 0.8)
    elif name == "sling-hit":
        for k in range(4):
            f.noise(k * 0.07, 0.07, 400, 2500, shape=lambda x: math.sin(math.pi * x), gain=0.3)
        f.noise(0.3, 0.03, 1500, 7000, decay=0.01, gain=0.5)
        f.ring(0.38, [(1700, 0.4, 0.04), (2900, 0.2, 0.03)], 0.12)
    elif name == "claw-hit":
        for k in range(3):
            f.noise(k * 0.05, 0.09, 1500, 8000, shape=lambda x: math.sin(math.pi * x), gain=0.5, sweep=0.5)
        f.growl(0.0, 0.25, hz=140, gain=0.15)
    elif name == "bite":
        f.growl(0.0, 0.2, hz=90, gain=0.2)
        f.thud(0.2, 80, 260, 0.03, 1.0)
        f.noise(0.2, 0.2, 300, 3000, decay=0.06, gain=0.6)
    elif name == "shield-block":
        f.ring(0.0, [(520, 0.5, 0.12), (1310, 0.35, 0.09), (2470, 0.2, 0.05)], 0.3)
        f.noise(0.0, 0.08, 1500, 8000, decay=0.02, gain=0.4)
    elif name == "shield-raise":
        f.noise(0.0, 0.25, 600, 5000, shape=lambda x: math.sin(math.pi * x), gain=0.35)
        f.notes(0.05, [3300, 4200, 3600], 0.05, decay=0.03, gain=0.12)
    elif name == "shove-impact":
        f.thud(0.0, 45, 130, 0.12, 1.0)
        f.noise(0.05, 0.4, 900, 6000, shape=lambda x: (1 - x) ** 2, gain=0.35)
    elif name == "downed":
        f.thud(0.0, 60, 150, 0.08, 0.8)
        f.noise(0.0, 0.3, 2000, 9000, decay=0.08, gain=0.35)
        f.ring(0.25, [(1450, 0.3, 0.25), (3200, 0.15, 0.15)], 0.45)
    elif name == "foe-defeated":
        f.growl(0.0, 0.3, hz=110, gain=0.2, glide=-0.5)
        f.thud(0.25, 50, 130, 0.09, 0.9)
        f.noise(0.3, 0.25, 1500, 7000, decay=0.06, gain=0.3)
    elif name == "foe-fled":
        f.steps([0.0, 0.1, 0.2, 0.3, 0.4], 1500, 6000)
        for i in range(len(f.buf)):
            f.buf[i] *= 1 - i / len(f.buf)
    elif name == "battle-start":
        f.thud(0.0, 40, 110, 0.35, 1.0)
        f.growl(0.02, 0.5, hz=hz("E", 3), gain=0.15, rough=0.1)
        f.growl(0.02, 0.5, hz=hz("B", 3), gain=0.1, rough=0.1)
        f.noise(0.5, 0.4, 2500, 9000, shape=lambda x: math.sin(math.pi * x), gain=0.2, sweep=1.5)
    elif name == "ambush":
        f.growl(0.0, 0.35, hz=hz("F", 4), gain=0.15, rough=0.2)
        f.growl(0.0, 0.35, hz=hz("B", 4), gain=0.12, rough=0.2)
        f.thud(0.0, 50, 140, 0.15, 0.9)
    elif name == "bleed":
        f.ring(0.0, [(950, 0.4, 0.04)], 0.1, glide=-0.5)
        f.noise(0.1, 0.3, 400, 2000, shape=lambda x: math.sin(math.pi * x), gain=0.15)
    elif name == "spell-gather":
        f.noise(0.0, 0.85, 1500, 7000, shape=lambda x: x ** 1.5 * (1 - x) ** 0.3, gain=0.35, sweep=1.8)
        f.ring(0.0, [(hz("A", 4), 0.2, 2), (hz("E", 5), 0.15, 2)], 0.85, glide=0.5)
    elif name == "arcane-burst":
        f.noise(0.0, 0.08, 2000, 12000, decay=0.03, gain=0.6)
        f.notes(0.02, [hz("E", 6), hz("B", 6), hz("G#", 6), hz("E", 7)], 0.04, decay=0.15, gain=0.25, bell=True)
        f.noise(0.05, 0.6, 1500, 9000, decay=0.2, gain=0.25, sweep=0.5)
    elif name == "holy-light":
        f.notes(0.0, [hz("C", 5), hz("G", 5), hz("C", 6)], 0.08, decay=0.4, gain=0.3, bell=True)
        f.growl(0.05, 0.8, hz=hz("E", 4), gain=0.06, rough=0.0)
    elif name == "fire-burst":
        f.noise(0.0, 0.85, 200, 4000, shape=lambda x: min(1, x * 8) * (1 - x) ** 1.2, gain=0.9, sweep=1.5)
        for _ in range(14):
            f.noise(r(0.1, 0.8), 0.01, 3000, 9000, decay=0.003, gain=0.4)
    elif name == "heal":
        f.notes(0.0, [hz("D", 5), hz("F#", 5), hz("A", 5), hz("D", 6)], 0.09, decay=0.3, gain=0.25, bell=True)
        f.noise(0.0, 0.7, 2000, 8000, shape=lambda x: math.sin(math.pi * x), gain=0.08)
    elif name == "entangle":
        f.growl(0.0, 0.7, hz=60, gain=0.25, rough=1.0, glide=0.3)
        for _ in range(6):
            f.noise(r(0.1, 0.7), 0.02, 1500, 7000, decay=0.006, gain=0.5)
    elif name == "binding":
        f.ring(0.0, [(hz("D", 3), 0.5, 0.4), (hz("G#", 3), 0.3, 0.35), (hz("D", 5), 0.15, 0.2)], 0.7)
        f.notes(0.25, [2600, 2100, 2300], 0.04, decay=0.05, gain=0.15)
    elif name == "spell-fizzle":
        f.noise(0.0, 0.45, 1200, 8000, shape=lambda x: (1 - x) ** 2, gain=0.4, sweep=0.3)
        f.ring(0.0, [(hz("A", 5), 0.2, 0.2)], 0.45, glide=-0.6)
    elif name == "troll-roar":
        f.growl(0.0, 1.5, hz=62, gain=0.6, rough=1.0, glide=0.2)
        f.noise(0.0, 1.5, 150, 1500, shape=lambda x: math.sin(math.pi * x) ** 0.6, gain=0.35)
    elif name == "troll-stir":
        f.growl(0.1, 0.9, hz=48, gain=0.4, rough=0.8)
        f.thud(0.6, 40, 90, 0.1, 0.5)
    elif name == "heavy-fall":
        f.thud(0.0, 35, 100, 0.25, 1.0)
        f.noise(0.05, 0.8, 300, 4000, decay=0.25, gain=0.35)
    elif name == "dragon-inhale":
        f.noise(0.0, 1.4, 200, 3000, shape=lambda x: x ** 1.3 * (1 - x) ** 0.2, gain=0.7, sweep=0.5)
        for _ in range(10):
            f.noise(r(0.5, 1.4), 0.01, 3000, 9000, decay=0.003, gain=0.3)
    elif name == "dragon-breath":
        f.noise(0.0, 1.75, 120, 3500, shape=lambda x: min(1, x * 10) * (1 - x) ** 0.8, gain=1.0)
        f.growl(0.0, 1.0, hz=55, gain=0.3, rough=1.0)
    elif name == "drake-surface":
        f.noise(0.0, 0.7, 150, 1500, shape=lambda x: math.sin(math.pi * x), gain=0.7)
        f.noise(0.5, 0.9, 3000, 9000, shape=lambda x: math.sin(math.pi * x) ** 0.5, gain=0.35)
    elif name == "apparition":
        f.ring(0.0, [(hz("B", 4), 0.3, 3), (hz("C", 5), 0.2, 3)], 1.5, glide=-0.15)
        f.noise(0.0, 1.5, 800, 4000, shape=lambda x: math.sin(math.pi * x), gain=0.2)
    elif name == "trap-found":
        f.ring(0.0, [(2900, 0.4, 0.02), (4300, 0.2, 0.015)], 0.06)
        f.noise(0.1, 0.25, 2000, 7000, shape=lambda x: math.sin(math.pi * x), gain=0.12)
    elif name == "trap-disarm":
        f.notes(0.0, [3600, 4100, 3200], 0.06, decay=0.02, gain=0.2)
        f.ring(0.25, [(1300, 0.3, 0.1)], 0.2, glide=-0.3)
    elif name == "trap-spring":
        f.ring(0.0, [(900, 0.5, 0.05)], 0.1, glide=1.0)
        for k in range(3):
            f.noise(0.08 + k * 0.06, 0.15, 2500, 9000, shape=lambda x: math.sin(math.pi * x), gain=0.3, sweep=0.6)
    elif name == "search":
        for _ in range(7):
            f.noise(r(0.0, 0.55), 0.12, 500, 5000, shape=lambda x: math.sin(math.pi * x), gain=0.3)
    elif name == "lever":
        for k in range(5):
            f.ring(k * 0.08, [(1100, 0.3, 0.015), (2400, 0.15, 0.01)], 0.05)
        f.thud(0.45, 70, 200, 0.05, 0.8)
    elif name == "bookcase":
        f.growl(0.0, 1.1, hz=45, gain=0.25, rough=1.0)
        f.noise(0.0, 1.1, 150, 1500, shape=lambda x: math.sin(math.pi * x) ** 0.5, gain=0.4)
    elif name == "portcullis":
        for k in range(10):
            f.ring(k * 0.07, [(1500 + r(-200, 200), 0.25, 0.03), (2700, 0.1, 0.02)], 0.06)
        f.thud(0.8, 40, 120, 0.15, 1.0)
        f.ring(0.8, [(310, 0.3, 0.3), (760, 0.2, 0.2)], 0.6)
    elif name == "treasure":
        f.noise(0.0, 0.15, 400, 3000, decay=0.05, gain=0.3)
        f.notes(0.15, [4200, 3700, 4600, 3900], 0.05, decay=0.05, gain=0.15, bell=True)
    elif name == "rescue":
        f.notes(0.0, [hz("D", 5), hz("E", 5), hz("A", 5), hz("D", 6)], 0.12, decay=0.3, gain=0.22)
    elif name == "loss-toll":
        f.ring(0.0, [(hz("D", 3), 0.6, 1.2), (hz("D", 3) * 2.4, 0.3, 0.8), (hz("D", 3) * 3.0, 0.2, 0.6)], 1.75)
    elif name == "parley":
        f.growl(0.1, 0.5, hz=hz("A", 3), gain=0.15, rough=0.05)
    elif name == "blade-draw":
        f.noise(0.0, 0.5, 2500, 10000, shape=lambda x: math.sin(math.pi * x ** 0.7), gain=0.35, sweep=1.4)
        f.ring(0.45, [(2800, 0.2, 0.1)], 0.15)
    elif name == "drag":
        f.noise(0.0, 0.85, 200, 2500, shape=lambda x: 0.5 + 0.5 * math.sin(TAU * 3 * x), gain=0.35)
    elif name == "retreat":
        f.steps([0.0, 0.11, 0.22, 0.33, 0.44, 0.55, 0.66], 1200, 6000)
        for i in range(len(f.buf)):
            f.buf[i] *= 1 - i / len(f.buf)
    elif name == "coins":
        for _ in range(12):
            f.ring(r(0.0, 0.35), [(r(3000, 5200), 0.2, 0.04), (r(6000, 8000), 0.1, 0.03)], 0.12)
        f.thud(0.0, 120, 300, 0.02, 0.3)
    elif name == "build":
        for at in (0.0, 0.25, 0.5):
            f.thud(at, 90, 260, 0.03, 0.9)
            f.noise(at, 0.06, 800, 5000, decay=0.015, gain=0.5)
        f.noise(0.65, 0.22, 1500, 6000, shape=lambda x: math.sin(math.pi * x), gain=0.3)
    elif name == "gear":
        f.notes(0.0, [2400, 2900, 2600], 0.08, decay=0.03, gain=0.2)
        f.noise(0.2, 0.25, 2000, 9000, shape=lambda x: math.sin(math.pi * x), gain=0.3)
    elif name == "recruit":
        f.thud(0.0, 100, 220, 0.03, 0.6)
        f.growl(0.15, 0.6, hz=hz("D", 4), gain=0.12, rough=0.05)
    elif name == "level-up":
        f.notes(0.0, [hz(n, o) for n, o in (("D", 5), ("F#", 5), ("A", 5), ("D", 6), ("F#", 6), ("A", 6))],
                0.08, decay=0.35, gain=0.22, bell=True)
    elif name == "temple-heal":
        f.ring(0.0, [(hz("A", 5), 0.3, 0.8), (hz("A", 5) * 2.76, 0.15, 0.5)], 1.4)
        f.growl(0.2, 1.2, hz=hz("A", 3), gain=0.05, rough=0.0)
    elif name == "war-horn":
        f.growl(0.0, 1.7, hz=hz("D", 3), gain=0.35, rough=0.05, glide=0.02)
    elif name == "siege-bell":
        for at in (0.0, 0.55, 1.1):
            f.ring(at, [(hz("C", 4), 0.5, 0.6), (hz("C", 4) * 2.4, 0.25, 0.4)], 0.65)
    else:
        raise KeyError(name)


# Mastering -----------------------------------------------------------------

def master(samples, rms_db, peak_db, fade_in, fade_out):
    n = len(samples)
    samples = [s * min(1.0, i / max(1, fade_in)) * min(1.0, (n - 1 - i) / max(1, fade_out))
               for i, s in enumerate(samples)]
    peak = max(1e-9, max(map(abs, samples)))
    active = [s for s in samples if abs(s) >= peak * 0.035] or samples
    rms = max(1e-9, math.sqrt(sum(s * s for s in active) / len(active)))
    gain = min(10 ** (rms_db / 20) / rms, 10 ** (peak_db / 20) / peak)
    pcm = [max(-32767, min(32767, round(s * gain * 32767))) for s in samples]
    return struct.pack(f"<{len(pcm)}h", *pcm)


def encode(pcm, rate, out, bitrate):
    with tempfile.NamedTemporaryFile(suffix=".s16le") as raw:
        raw.write(pcm)
        raw.flush()
        result = subprocess.run(
            ["ffmpeg", "-v", "error", "-nostdin", "-y", "-f", "s16le", "-ar", str(rate), "-ac", "1", "-i", raw.name,
             "-ar", "48000", "-map_metadata", "-1", "-c:a", "libopus", "-application", "audio", "-b:a", bitrate,
             "-frame_duration", "20", "-fflags", "+bitexact", "-flags:a", "+bitexact", str(out)],
            capture_output=True)
        if result.returncode:
            raise Problem(f"FFmpeg could not encode {out.name}",
                          hint=result.stderr.decode(errors="replace").strip()[-400:] or "is FFmpeg built with libopus?")


def render_all(only, con):
    score = json.loads((HERE / "score.json").read_text(encoding="utf-8"))
    known = {e["id"] for e in score["music"] + score["cues"]}
    if unknown := sorted(set(only) - known):
        raise Problem(f"not in score.json: {', '.join(unknown)}", hint="check the ids against score.json")
    rendered, skipped = [], []
    for track in score["music"]:
        if only and track["id"] not in only:
            continue
        if track["status"] != "placeholder":
            skipped.append(track["id"])
            con.info(f"music {track['id']}: {track['status']}, left alone", id=track["id"], status=track["status"])
            continue
        compose, beats = MUSIC[track["id"]]
        with con.working(f"composing music {track['id']}"):
            song = Song(track, beats)
            compose(song)
            pcm = master(song.buf, -20, -1, 0 if song.loop else int(0.01 * song.rate),
                         int(1.5 * song.rate) if not song.loop else 0)
            encode(pcm, song.rate, HERE / track["file"], "32k")
        seconds = round(song.length / song.rate, 2)
        rendered.append({"kind": "music", "id": track["id"], "file": track["file"], "seconds": seconds})
        con.ok(f"music {track['id']}: {seconds:.1f} s → {track['file']}", **rendered[-1])
    for cue in score["cues"]:
        if only and cue["id"] not in only:
            continue
        if cue["status"] != "placeholder":
            skipped.append(cue["id"])
            con.info(f"cue {cue['id']}: {cue['status']}, left alone", id=cue["id"], status=cue["status"])
            continue
        f = Fx(cue["duration_ms"], cue["id"])
        fx(cue["id"], f)
        encode(master(f.buf, -22, -3, SFX_RATE // 500, SFX_RATE // 40), SFX_RATE, HERE / cue["file"], "40k")
        rendered.append({"kind": "cue", "id": cue["id"], "file": cue["file"], "milliseconds": cue["duration_ms"]})
        con.ok(f"cue {cue['id']}: {cue['duration_ms']} ms → {cue['file']}", **rendered[-1])
    return rendered, skipped


def main(argv=None):
    p = argparse.ArgumentParser(prog="placeholders.py", description=__doc__,
                                formatter_class=argparse.RawDescriptionHelpFormatter)
    p.add_argument("--json", action="store_true", help="print one JSON document instead of prose (for agents)")
    p.add_argument("ids", nargs="*", help="music or cue ids (default: every placeholder)")
    args = p.parse_args(argv)
    con = Console("placeholders", args.json)

    def body():
        con.title("Rendering placeholder audio", ", ".join(args.ids) if args.ids else "every placeholder in score.json")
        rendered, skipped = render_all(set(args.ids), con)
        con.done(f"{len(rendered)} rendered, {len(skipped)} final entries left alone.", rendered=rendered, skipped=skipped)

    return con.run(body)


if __name__ == "__main__":
    sys.exit(main())
