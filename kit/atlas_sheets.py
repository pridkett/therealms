#!/usr/bin/env -S uv run --script
# /// script
# requires-python = ">=3.11"
# dependencies = ["pillow>=11", "rich>=13"]
# ///
"""Split the Realms atlas seed into painting sheets and join the painted sheets.

The atlas seed is one big flat-colour layout (5664 x 4128). It is cut into a
3 x 3 grid of 2048 x 1536 sheets that overlap their neighbours by 240 px, so
each sheet can go through image_edit at the size the model paints best.

Commands:
  split SEED OUTDIR          Cut SEED into OUTDIR/seed-RC.png (R row, C column, 0-2)
                             and write OUTDIR/layout.json.
  prepare DIR SHEET          Build DIR/input-SHEET.png: the seed sheet with every
                             overlap strip that a painted neighbour already covers
                             (DIR/painted-RC.png) pasted in, so the new sheet joins on.
  compose DIR OUT            Feather all nine DIR/painted-RC.png into OUT (PNG) and
                             OUT with .webp (quality 86).
  order                      Print the painting order: centre, edges, corners.

Add --json to any command for machine-readable output.
"""
import json
import sys
from pathlib import Path

from PIL import Image

W, H = 2048, 1536
OVERLAP = 240
STEP_X, STEP_Y = W - OVERLAP, H - OVERLAP
GRID = 3
TOTAL = (STEP_X * (GRID - 1) + W, STEP_Y * (GRID - 1) + H)
ORDER = ["11", "01", "10", "12", "21", "00", "02", "20", "22"]


def out(data, human):
    if "--json" in sys.argv:
        text = json.dumps(data, indent=2 if sys.stdout.isatty() else None)
        try:
            from rich import print_json
            if sys.stdout.isatty():
                print_json(text)
                return
        except ImportError:
            pass
        print(text)
    else:
        print(human)


def box(name):
    r, c = int(name[0]), int(name[1])
    return (c * STEP_X, r * STEP_Y, c * STEP_X + W, r * STEP_Y + H)


def fail(msg):
    print(f"\033[31merror:\033[0m {msg}" if sys.stderr.isatty() else f"error: {msg}", file=sys.stderr)
    sys.exit(1)


def split(seed, outdir):
    im = Image.open(seed).convert("RGB")
    if im.size != TOTAL:
        fail(f"{seed} is {im.size[0]}x{im.size[1]}; the atlas seed must be {TOTAL[0]}x{TOTAL[1]} "
             f"(therealms map guide --bare --grid=false --size {TOTAL[0]}x{TOTAL[1]})")
    outdir = Path(outdir)
    outdir.mkdir(parents=True, exist_ok=True)
    sheets = {}
    for name in ORDER:
        b = box(name)
        im.crop(b).save(outdir / f"seed-{name}.png")
        sheets[name] = {"x": b[0], "y": b[1], "width": W, "height": H}
    layout = {"atlas": {"width": TOTAL[0], "height": TOTAL[1]}, "overlap": OVERLAP, "order": ORDER, "sheets": sheets}
    (outdir / "layout.json").write_text(json.dumps(layout, indent=2) + "\n")
    out(layout, f"Cut {len(ORDER)} sheets into {outdir} (order: {' '.join(ORDER)})")


def prepare(d, name):
    d = Path(d)
    seed = d / f"seed-{name}.png"
    if not seed.exists():
        fail(f"{seed} is missing; run split first")
    im = Image.open(seed).convert("RGB")
    x0, y0, x1, y1 = box(name)
    used = []
    for other in ORDER:
        p = d / f"painted-{other}.png"
        if other == name or not p.exists():
            continue
        ox0, oy0, ox1, oy1 = box(other)
        ix0, iy0, ix1, iy1 = max(x0, ox0), max(y0, oy0), min(x1, ox1), min(y1, oy1)
        if ix0 >= ix1 or iy0 >= iy1:
            continue
        painted = Image.open(p).convert("RGB")
        if painted.size != (W, H):
            painted = painted.resize((W, H), Image.LANCZOS)
        im.paste(painted.crop((ix0 - ox0, iy0 - oy0, ix1 - ox0, iy1 - oy0)), (ix0 - x0, iy0 - y0))
        used.append(other)
    target = d / f"input-{name}.png"
    im.save(target)
    out({"sheet": name, "input": str(target), "joined_to": used},
        f"Wrote {target}" + (f", joined to painted {', '.join(used)}" if used else " (no painted neighbours yet)"))


def ramp(length, rising):
    return [int(255 * (i + 0.5) / length) if rising else 255 - int(255 * (i + 0.5) / length) for i in range(length)]


def compose(d, target):
    d = Path(d)
    missing = [n for n in ORDER if not (d / f"painted-{n}.png").exists()]
    if missing:
        fail(f"painted sheets missing in {d}: {', '.join('painted-' + n + '.png' for n in missing)}")
    atlas = Image.new("RGB", TOTAL)
    for name in sorted(ORDER):  # row by row, so left and top neighbours are laid first
        r, c = int(name[0]), int(name[1])
        sheet = Image.open(d / f"painted-{name}.png").convert("RGB")
        if sheet.size != (W, H):
            sheet = sheet.resize((W, H), Image.LANCZOS)
        # Alpha ramps up across the overlap with the sheet before it (left, top),
        # so it fades in over what is already laid.
        mask = Image.new("L", (W, H), 255)
        px = mask.load()
        if c > 0:
            for x, a in enumerate(ramp(OVERLAP, True)):
                for y in range(H):
                    px[x, y] = min(px[x, y], a)
        if r > 0:
            for y, a in enumerate(ramp(OVERLAP, True)):
                for x in range(W):
                    px[x, y] = min(px[x, y], a)
        atlas.paste(sheet, box(name)[:2], mask)
    target = Path(target)
    atlas.save(target)
    webp = target.with_suffix(".webp")
    atlas.save(webp, "WEBP", quality=86, method=6)
    out({"png": str(target), "webp": str(webp), "width": TOTAL[0], "height": TOTAL[1]},
        f"Wrote {target} and {webp} ({TOTAL[0]}x{TOTAL[1]})")


def main():
    args = [a for a in sys.argv[1:] if a != "--json"]
    if not args or args[0] in ("-h", "--help", "help"):
        print(__doc__)
        return
    cmd, rest = args[0], args[1:]
    if cmd == "split" and len(rest) == 2:
        split(*rest)
    elif cmd == "prepare" and len(rest) == 2:
        prepare(*rest)
    elif cmd == "compose" and len(rest) == 2:
        compose(*rest)
    elif cmd == "order":
        out({"order": ORDER}, " ".join(ORDER))
    else:
        fail(f"unknown command or wrong arguments: {' '.join(args)}\n\n{__doc__}")


if __name__ == "__main__":
    main()
