"""Draw the original 32 px signature room terrain and figures."""
import json
from pathlib import Path
from random import Random

from PIL import Image, ImageDraw

SIZE = 32
OUTPUT = Path(__file__).parent
palette = {
    "tannery": ("#4f3934", "#5f4538", "#795347", "#322a2a", "#60443c"),
    "archive": ("#2d3e39", "#365049", "#4b6352", "#222f36", "#495951"),
    "ferry": ("#394756", "#465560", "#637078", "#293644", "#4e5a66"),
    "castle": ("#635751", "#6f645b", "#8b7965", "#413b42", "#685963"),
}
tiles = {}


def tile(name, fill=None):
    image = Image.new("RGBA", (SIZE, SIZE), fill)
    tiles[name] = image
    return ImageDraw.Draw(image)


for site, (base, stone, light, mortar, face) in palette.items():
    draw = tile(site + "-floor", base)
    draw.rectangle((1, 1, 30, 30), fill=stone)
    draw.line((1, 1, 30, 1), fill=light)
    draw.line((1, 1, 1, 30), fill=light)
    rng = Random(781)
    for i in range(28):
        x, y = rng.randrange(2, 30), rng.randrange(2, 30)
        draw.point((x, y), fill=base if i % 2 == 0 else light)
    draw = tile(site + "-wall", mortar)
    for y in range(2, 31, 7):
        for x in range(-9 if y % 2 else 1, 33, 12):
            draw.rectangle((x, y, x + 10, y + 5), fill=face)
            draw.line((x, y, x + 9, y), fill=light)
    draw.rectangle((0, 28, 31, 31), fill=mortar)
    draw.line((0, 28, 31, 28), fill=base)
    draw = tile(site + "-cover")
    draw.polygon([(1, 21), (12, 15), (31, 16), (31, 22), (19, 29), (4, 29)], fill=mortar)
    draw.polygon([(2, 21), (13, 14), (31, 15), (18, 23)], fill=light)
    draw.polygon([(2, 22), (18, 24), (31, 16), (31, 21), (19, 28), (4, 28)], fill=face)

ink = "#1c2629"
troll = "#8b9856"
hide = "#58673f"
belly = "#b2aa73"
eye = "#f2bd7a"
draw = tile("vat-troll")
draw.polygon([(1, 25), (3, 13), (7, 8), (10, 7), (10, 3), (15, 1), (23, 3), (25, 8), (23, 11),
              (29, 15), (31, 24), (29, 27), (25, 27), (23, 24), (23, 31), (16, 31), (14, 25),
              (12, 30), (4, 30), (5, 24)], fill=ink)
draw.polygon([(4, 23), (6, 13), (11, 10), (20, 10), (27, 15), (29, 24), (25, 25), (22, 20),
              (21, 28), (17, 28), (15, 21), (11, 27), (6, 28), (8, 21)], fill=hide)
draw.polygon([(7, 14), (12, 11), (21, 11), (25, 15), (22, 18), (20, 21), (13, 22),
              (10, 18), (5, 22)], fill=troll)
draw.polygon([(12, 5), (15, 3), (22, 5), (23, 8), (20, 11), (14, 10), (11, 8)], fill=troll)
draw.polygon([(13, 9), (20, 9), (18, 12), (14, 11)], fill=belly)
draw.point((18, 6), fill=eye)
draw.line((20, 6, 22, 6), fill=ink)
draw.polygon([(11, 16), (14, 12), (21, 12), (19, 18), (14, 19)], fill=belly)

draw = tile("troll-fallen")
draw.polygon([(1, 25), (5, 21), (13, 18), (17, 15), (23, 18), (25, 20), (30, 21), (31, 25),
              (25, 28), (16, 28), (8, 29), (1, 28)], fill=ink)
draw.polygon([(4, 25), (8, 22), (15, 20), (19, 17), (24, 20), (25, 23), (29, 23),
              (29, 25), (20, 27), (12, 25), (8, 27)], fill=hide)
draw.polygon([(10, 22), (18, 18), (23, 21), (21, 24), (14, 24)], fill=troll)
draw.line((25, 25, 29, 25), fill=belly)

draw = tile("troll-rising")
draw.polygon([(3, 28), (6, 20), (10, 17), (10, 11), (15, 8), (21, 9), (25, 13), (24, 16),
              (29, 22), (29, 27), (23, 27), (19, 31), (12, 31), (12, 25), (9, 29)], fill=ink)
draw.polygon([(6, 26), (9, 22), (14, 18), (14, 13), (18, 10), (22, 12), (23, 16), (21, 18),
              (26, 22), (27, 25), (21, 24), (19, 28), (13, 28), (15, 24), (11, 23)], fill=troll)
draw.polygon([(13, 19), (20, 17), (21, 21), (18, 25), (14, 24)], fill=hide)
draw.point((21, 14), fill=eye)

draw = tile("apparition")
draw.polygon([(3, 29), (8, 20), (7, 13), (12, 9), (12, 4), (17, 1), (23, 4), (24, 8),
              (28, 13), (27, 19), (31, 27), (23, 26), (20, 31), (15, 26), (10, 30), (7, 27)], fill="#273e4f")
draw.polygon([(6, 26), (10, 19), (10, 13), (14, 10), (14, 5), (17, 3), (22, 6), (22, 10),
              (26, 14), (25, 20), (28, 24), (21, 23), (19, 28), (15, 24), (11, 27)], fill="#62948e")
draw.polygon([(14, 12), (17, 8), (21, 10), (23, 14), (23, 19), (19, 23), (18, 18), (14, 20)], fill="#a4cbc0")
draw.line((17, 7, 19, 7), fill="#f2e8b8")
draw.line((21, 7, 22, 7), fill="#f2e8b8")

draw = tile("bellwater-watch")
draw.polygon([(3, 30), (8, 22), (7, 15), (12, 12), (11, 5), (15, 1), (21, 2), (25, 6), (24, 12),
              (28, 17), (27, 24), (25, 30), (18, 30), (17, 23), (12, 29)], fill=ink)
draw.polygon([(12, 7), (15, 4), (21, 4), (24, 8), (21, 13), (15, 12)], fill="#929b85")
draw.line((15, 8, 20, 8), fill="#28363b", width=2)
draw.polygon([(10, 14), (15, 12), (20, 14), (23, 18), (21, 23), (17, 21), (14, 26), (8, 28), (11, 21)], fill="#637d77")
draw.polygon([(19, 15), (25, 14), (28, 18), (26, 23), (23, 25), (19, 21)], fill="#b6a86d")
draw.line((21, 17, 25, 23), fill="#72584d")
draw.line((4, 28, 5, 6), fill="#a77f53", width=2)
draw.polygon([(3, 7), (5, 1), (7, 7)], fill="#b8c0ac")

draw = tile("apparition-fallen")
for y, x, length in ((21, 6, 11), (24, 12, 12), (26, 4, 13), (28, 16, 8)):
    draw.line((x, y, x + length, y), fill="#658985")
draw.line((14, 23, 17, 23), fill="#a4b7ae")

draw = tile("watch-fallen")
draw.polygon([(3, 23), (9, 20), (15, 22), (22, 19), (28, 23), (26, 27), (16, 29), (6, 28)], fill=ink)
draw.polygon([(5, 24), (10, 22), (17, 24), (16, 27), (9, 26)], fill="#637d77")
draw.polygon([(17, 22), (22, 21), (25, 24), (22, 27), (17, 26)], fill="#b6a86d")
draw.line((3, 28, 27, 28), fill="#a77f53")
draw.polygon([(25, 26), (30, 28), (25, 30)], fill="#b8c0ac")

for posed in (False, True):
    draw = tile("dragon-tell" if posed else "sunbreak-dragon")
    crest = [(6, 3), (11, 5), (14, 11)] if posed else [(2, 12), (7, 9), (14, 12)]
    draw.polygon(crest + [(16, 3), (20, 2), (18, 8), (22, 12), (27, 12), (31, 18), (29, 23),
                         (25, 23), (22, 27), (16, 27), (14, 31), (8, 30), (8, 25), (3, 26),
                         (1, 22), (4, 16)], fill=ink)
    draw.polygon([(4, 20), (7, 15), (12, 16), (17, 11), (23, 14), (27, 14), (29, 18),
                  (26, 22), (23, 22), (20, 26), (14, 25), (12, 29), (9, 28), (11, 23), (6, 24)], fill="#a24d44")
    draw.polygon([(10, 17), (15, 8 if posed else 11), (20, 5), (18, 11), (21, 15), (18, 21)], fill="#cf735c")
    draw.polygon([(19, 21), (24, 16), (28, 17), (26, 21), (23, 21), (20, 24)], fill="#ddb07b")
    draw.polygon([(4, 21), (8, 17), (11, 19), (7, 23)], fill="#dd9d68" if posed else "#8f6153")
    draw.line((5, 19, 7, 18), fill="#ffd969" if posed else "#f0b68a")
    draw.line((17, 18, 21, 15), fill="#6a4548")

draw = tile("rolling-bookcase")
draw.rectangle((3, 5, 28, 28), fill="#252d2e", outline="#856f55", width=2)
for y in (9, 16, 23):
    draw.line((5, y + 4, 26, y + 4), fill="#bd955e")
    for x, color in zip((7, 11, 13, 18, 22), ("#b07565", "#aaa469", "#648a82", "#bf9d61", "#677b9e")):
        draw.rectangle((x, y, x + 1, y + 3), fill=color)

draw = tile("tide-ledger")
draw.polygon([(6, 11), (16, 9), (26, 12), (26, 24), (16, 22), (6, 24)], fill="#492f32", outline="#201f2b")
draw.polygon([(8, 12), (16, 11), (24, 13), (24, 21), (16, 19), (8, 21)], fill="#e2c991")
draw.line((16, 11, 16, 20), fill="#a78a68")
for y in (14, 16, 18):
    draw.line((10, y, 14, y - 1), fill="#85755f")
    draw.line((18, y - 1, 22, y), fill="#85755f")

draw = tile("portcullis-lever")
draw.rectangle((7, 17, 25, 25), fill="#36414a", outline="#a89575")
draw.line((16, 20, 22, 8), fill="#c9b88b", width=3)
draw.rectangle((20, 7, 24, 10), fill="#b16d61")
draw = tile("lowered-portcullis")
for x in (5, 12, 19, 26):
    draw.rectangle((x, 1, x + 2, 28), fill="#596577")
    draw.line((x, 1, x, 27), fill="#9da1a0")
    draw.polygon([(x, 28), (x + 2, 28), (x + 1, 31)], fill="#e2b698")
for y in (7, 22):
    draw.line((4, y, 29, y), fill="#adb0ac", width=2)

draw = tile("window-recess")
draw.rectangle((1, 2, 30, 29), fill="#3d4153", outline="#c4a57e", width=2)
draw.rectangle((3, 4, 28, 13), fill="#48647a")
draw.line((15, 4, 15, 13), fill="#c6b783")
draw.line((16, 4, 16, 13), fill="#90775d")
draw.line((3, 12, 28, 12), fill="#8eaaae")
draw.line((4, 26, 27, 26), fill="#908180")

columns = 6
atlas = Image.new("RGBA", (columns * SIZE, ((len(tiles) + columns - 1) // columns) * SIZE))
for i, image in enumerate(tiles.values()):
    atlas.paste(image, (i % columns * SIZE, i // columns * SIZE))
atlas.save(OUTPUT / "tiles.png", optimize=True)
manifest = {
    "atlas_columns": columns,
    "atlas_tiles": list(tiles),
    "animations": {
        "troll-rise": {
            "still": "vat-troll",
            "frames": [
                {"id": "troll-rising", "duration_ms": 190},
                {"id": "vat-troll", "duration_ms": 150},
            ],
        },
    },
}
(OUTPUT / "tiles.json").write_text(json.dumps(manifest, indent=2) + "\n")
