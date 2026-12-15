#!/usr/bin/env -S uv run --script
# /// script
# requires-python = ">=3.11"
# dependencies = ["pillow>=11"]
# ///
"""Blend the repainted details in touchups/ onto the painted sheets.

Reads the untouched sheets from sheets/before-touchup/ (copied there on the
first run) and writes sheets/painted-RC.png, so it is safe to run again.
Only the polygons below change, with a soft edge. Run from the repo root,
then run `kit/atlas_sheets.py compose sheets atlas.png`.
"""
import shutil
from pathlib import Path

from PIL import Image, ImageChops, ImageDraw, ImageFilter

W, H, STEP_X, STEP_Y = 2048, 1536, 1808, 1296
# name (up to the dash, the file in touchups/): (take, atlas x, atlas y of the 1024 px detail, polygon in the detail)
PATCHES = {
    "delta": (1, 4304, 2300, [(425, 535), (462, 478), (560, 458), (600, 425), (650, 425), (655, 470), (615, 530),
                              (600, 575), (560, 600), (545, 625), (505, 615), (498, 570)]),
    "town": (1, 3458, 2078, [(372, 452), (405, 425), (440, 408), (530, 405), (570, 440), (615, 470), (615, 530),
                             (640, 560), (640, 620), (590, 640), (545, 640), (480, 625), (455, 560), (400, 515),
                             (372, 490)]),
    "river": (1, 2096, 1204, [(518, 372), (552, 372), (585, 440), (580, 530), (600, 620), (600, 725), (535, 725),
                              (530, 690), (552, 650), (552, 620), (530, 560), (522, 500), (535, 450), (518, 415)]),
    # the scrap of the old stream behind Westgate's north wall, from the same repaint
    "river-gate": (1, 2096, 1204, [(474, 594), (503, 594), (505, 622), (503, 636), (480, 634), (474, 620)]),
}
BLUR = 6


def main():
    sheets, before = Path("sheets"), Path("sheets/before-touchup")
    before.mkdir(exist_ok=True)
    for r in range(3):
        for c in range(3):
            name, sx, sy = f"painted-{r}{c}.png", c * STEP_X, r * STEP_Y
            hit = [k for k, (_, x, y, poly) in PATCHES.items()
                   if any(sx - 20 <= x + px < sx + W + 20 and sy - 20 <= y + py < sy + H + 20 for px, py in poly)]
            if not hit:
                continue
            if not (before / name).exists():
                shutil.copy(sheets / name, before / name)
            im = Image.open(before / name).convert("RGB")
            for k in hit:
                take, x, y, poly = PATCHES[k]
                patch = Image.open(f"touchups/{k.split('-')[0]}-take-{take}.png").convert("RGB")
                mask = Image.new("L", patch.size, 0)
                ImageDraw.Draw(mask).polygon(poly, fill=255)
                mask = mask.filter(ImageFilter.GaussianBlur(BLUR))
                if k == "town":  # cover a stray sketch mark with the grass beside it
                    spot = Image.new("L", patch.size, 0)
                    ImageDraw.Draw(spot).ellipse((511, 447, 537, 467), fill=255)
                    patch = Image.composite(ImageChops.offset(patch, 34, 8), patch, spot.filter(ImageFilter.GaussianBlur(3)))
                im.paste(patch, (x - sx, y - sy), mask)
            im.save(sheets / name)
            print(f"{name}: {', '.join(hit)}")


if __name__ == "__main__":
    main()
