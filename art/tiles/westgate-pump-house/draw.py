#!/usr/bin/env python3
"""Draw the Westgate room kit on its native pixel grid."""

import json
from pathlib import Path

from PIL import Image, ImageDraw


SIZE = 32
ROOT = Path(__file__).resolve().parent
SHADE = "#15252d"
OAK_DARK = "#30292b"
OAK = "#654332"
OAK_LIT = "#ac764b"
STONE_DARK = "#3d474b"
STONE_LIT = "#929398"
BRASS = "#c58a45"
BRASS_LIT = "#f4c574"


def tile(fill=None):
    image = Image.new("RGBA", (SIZE, SIZE), fill)
    return image, ImageDraw.Draw(image)


def stone(wet=False):
    shades = ("#53666b", "#495c62", "#5c6d70") if wet else ("#666769", "#5c5e62", "#6d6c6b")
    image, draw = tile(shades[1])
    for row, edges in enumerate(((0, 13, 24, 32), (0, 8, 21, 32), (0, 16, 27, 32))):
        top = row * 11
        for i, (left, right) in enumerate(zip(edges, edges[1:])):
            bottom = min(top + 9, 30)
            draw.rectangle((left, top, right - 2, bottom), shades[(i + row) % 3])
            draw.line((left + 1, top, right - 2, top), shades[2])
            if right - left > 5:
                draw.line((right - 6, bottom - 1, right - 3, bottom - 1), shades[1])
    if wet:
        draw.line((4, 8, 11, 8), "#71838a")
        draw.line((20, 19, 27, 19), "#6b7c83")
    return image


def walls():
    image, draw = tile(SHADE)
    for row, offset in enumerate((0, -8, 0)):
        y = 3 + row * 8
        for x in range(offset, SIZE, 16):
            draw.rectangle((x, y, x + 14, y + 6), ("#777b7f", "#656e75", "#555e69")[row])
            draw.line((x + 1, y, x + 12, y), STONE_LIT if row == 0 else "#81868c")
    draw.rectangle((0, 0, 31, 2), "#abadad")
    draw.rectangle((0, 27, 31, 29), STONE_DARK)
    draw.line((0, 30, 31, 30), "#273238")
    return image


def boards(wet=False):
    image, draw = tile(OAK_DARK)
    colors = ("#666252", "#595847", "#736755", "#615c51") if wet else ("#765139", "#694835", "#80563d", "#634532")
    for k, fill in enumerate(colors):
        y = k * 8
        draw.rectangle((0, y, 31, y + 6), fill)
        draw.line((0, y, 31, y), "#8d8070" if wet else OAK_LIT)
        draw.line((3 + k, y + 4, 13 + k, y + 4), OAK if not wet else "#585549")
        draw.line((21 - k, y + 2, 28 - k, y + 2), "#878071" if wet else "#8c5e40")
        end = (12, 25, 8, 19)[k]
        draw.line((end, y + 1, end, y + 6), OAK_DARK)
    if not wet:
        for x in (1, 29):
            draw.rectangle((x, 0, x + 1, 31), OAK_DARK)
            draw.line((x + 1, 0, x + 1, 31), OAK_LIT)
    return image


def water(north):
    image, draw = tile("#243c56")
    phase = 0 if north else 5
    draw.polygon(((0, 2 + phase), (13, phase), (31, 4 + phase), (31, 15 + phase), (18, 13 + phase), (0, 17 + phase)), "#2b4c65")
    draw.polygon(((0, 21), (21, 18), (31, 20), (31, 24), (17, 25), (0, 28)), "#2e536b")
    for x, y, length in ((3, 9 + phase, 9), (18, 8 + phase, 8), (6, 19, 12), (16, 25, 14)):
        draw.line((x, y, x + length, y), "#548190")
        draw.line((x + 1, y + 1, x + length - 2, y + 1), "#3b6077")
    lip = 0 if north else 29
    draw.rectangle((0, lip, 31, lip + 2), STONE_DARK)
    draw.line((0, lip, 31, lip), "#667780")
    draw.line((5, lip + 2, 15, lip + 2), "#566e64")
    return image


def crossing():
    image = stone(wet=True)
    draw = ImageDraw.Draw(image)
    draw.line((0, 1, 0, 31), "#47707a")
    draw.line((31, 0, 31, 30), "#446375")
    draw.line((5, 8, 14, 8), "#76929a")
    draw.line((15, 19, 27, 19), "#779398")
    return image


def staircase():
    image, draw = tile(SHADE)
    draw.rectangle((3, 0, 28, 31), STONE_DARK)
    for y in range(0, 32, 8):
        draw.rectangle((6, y, 25, y + 6), "#7e8086")
        draw.line((6, y, 25, y), "#aaabac")
        draw.line((7, y + 6, 24, y + 6), "#575f68")
    for x in (3, 26):
        draw.rectangle((x, 0, x + 2, 31), "#666f76")
        draw.line((x, 0, x, 31), STONE_LIT)
    return image


def door_jamb():
    image, draw = tile()
    for y in (0, 26):
        draw.rectangle((0, y, 15, y + 5), OAK_DARK)
        draw.rectangle((0, y, 11, y + 3), OAK)
        draw.line((0, y, 13, y), OAK_LIT)
        draw.point((12, y + 2), BRASS)
    return image


def door_leaf(opened):
    image, draw = tile()
    if opened:
        draw.polygon(((1, 4), (18, 5), (22, 7), (3, 8)), OAK_DARK)
        draw.line((2, 4, 18, 5), OAK_LIT)
        draw.line((7, 6, 17, 6), OAK)
        return image
    draw.rectangle((2, 5, 13, 26), OAK_DARK)
    for y in range(5, 26, 5):
        draw.rectangle((3, y, 12, min(y + 3, 25)), OAK)
        draw.line((4, y, 11, y), OAK_LIT)
    for x in (4, 10):
        draw.line((x, 5, x, 25), "#42454a")
    draw.point((9, 18), BRASS_LIT)
    return image


def rail():
    image, draw = tile()
    draw.rectangle((0, 25, 31, 29), OAK_DARK)
    draw.line((0, 25, 31, 25), OAK_LIT)
    draw.line((0, 27, 31, 27), OAK)
    for x in (4, 24):
        draw.rectangle((x, 22, x + 3, 31), OAK_DARK)
        draw.line((x, 22, x, 29), OAK_LIT)
        draw.point((x + 1, 26), BRASS)
    return image


def bollard():
    image, draw = tile()
    draw.polygon(((7, 19), (10, 16), (23, 16), (27, 20), (24, 27), (8, 27)), SHADE)
    draw.rectangle((11, 9, 21, 23), "#53525a")
    draw.line((11, 9, 11, 21), STONE_LIT, width=2)
    draw.rectangle((12, 7, 20, 10), "#8d9396")
    draw.line((12, 14, 21, 14), OAK_DARK, width=2)
    draw.arc((11, 11, 24, 18), 10, 175, BRASS)
    return image


def winch(turned):
    image, draw = tile()
    draw.rectangle((4, 20, 28, 27), OAK_DARK)
    draw.rectangle((6, 10, 9, 23), OAK)
    draw.rectangle((22, 10, 25, 23), OAK)
    draw.ellipse((8, 8, 24, 23), OAK_DARK)
    draw.ellipse((9, 8, 22, 21), BRASS)
    draw.arc((9, 8, 22, 21), 185, 298, BRASS_LIT, width=2)
    for x in (12, 15, 18):
        draw.arc((x - 3, 10, x + 5, 20), 40, 150, "#745138")
    handle = ((18, 15), (26, 23), (30, 23)) if turned else ((18, 15), (24, 8), (29, 8))
    draw.line(handle, OAK_DARK, width=3)
    draw.line(handle, BRASS_LIT)
    return image


def pin(free):
    image, draw = tile()
    draw.rectangle((9, 11, 21, 24), OAK_DARK)
    draw.rectangle((9, 11, 19, 21), "#64575a")
    draw.line((9, 11, 19, 11), STONE_LIT)
    draw.ellipse((13, 14, 17, 18), SHADE)
    points = ((18, 8), (24, 12), (24, 18)) if free else ((15, 16), (19, 9), (24, 9))
    draw.line(points, OAK_DARK, width=4)
    draw.line(points, BRASS_LIT, width=2)
    draw.point(points[-1], "#ffe3a1")
    return image


def work_container(locker):
    image, draw = tile()
    body, lit = (OAK, OAK_LIT) if locker else (STONE_DARK, STONE_LIT)
    draw.rectangle((6, 11, 27, 26), SHADE)
    draw.rectangle((5, 9, 25, 23), body)
    draw.rectangle((5, 9, 25, 14), lit)
    draw.rectangle((8, 11, 22, 13), "#6c664f" if locker else "#626f77")
    draw.line((8, 21, 23, 21), "#9b734e" if locker else "#6e797f")
    if locker:
        draw.rectangle((14, 14, 17, 20), OAK_DARK)
        draw.rectangle((15, 14, 16, 17), BRASS_LIT)
        draw.polygon(((20, 10), (24, 8), (26, 16), (22, 18)), "#8c8f73")
    return image


def decal(moss):
    image, draw = tile()
    if moss:
        draw.polygon(((2, 2), (6, 2), (7, 5), (15, 7), (13, 9), (5, 7)), (92, 115, 79, 140))
        draw.line((4, 2, 7, 5, 13, 6), (119, 133, 83, 120))
    else:
        draw.line((0, 17, 17, 16, 31, 13), (43, 45, 47, 155), width=2)
        draw.line((0, 24, 12, 24, 31, 20), (47, 51, 49, 145))
    return image


def outline(threatened):
    image, draw = tile()
    for x, dx in ((2, 1), (29, -1)):
        for y, dy in ((2, 1), (29, -1)):
            if threatened:
                corners = ((x, y), (x + 7 * dx, y), (x, y + 7 * dy))
                draw.polygon(corners, "#ffd2aa", outline=SHADE, width=1)
            else:
                bracket = ((x, y + 7 * dy), (x, y), (x + 7 * dx, y))
                draw.line(bracket, SHADE, width=3)
                draw.line(bracket, "#ffdf8c")
    return image


def draw_tiles():
    return {
        "stone": stone(), "stone-damp": stone(wet=True), "wall": walls(), "wet-boards": boards(wet=True),
        "water-north": water(north=True), "water-south": water(north=False), "bridge": boards(),
        "drained-stone": crossing(), "stair": staircase(), "jamb": door_jamb(),
        "door-open": door_leaf(opened=True), "door-closed": door_leaf(opened=False), "rail": rail(),
        "bollard": bollard(), "winch-rest": winch(turned=False), "winch-turned": winch(turned=True),
        "pin-set": pin(free=False), "pin-free": pin(free=True), "locker": work_container(locker=True),
        "bin": work_container(locker=False), "drag-marks": decal(moss=False), "damp-moss": decal(moss=True),
        "focus": outline(threatened=False), "threat": outline(threatened=True),
    }


def place(canvas, image, x, y):
    canvas.alpha_composite(image, ((x - 1) * SIZE, (y - 1) * SIZE))


def room_preview(manifest, tiles, state):
    rows = manifest["initial_ground"]
    room = Image.new("RGBA", (len(rows[0]) * SIZE, len(rows) * SIZE))
    for y, row in enumerate(rows, 1):
        for x, symbol in enumerate(row, 1):
            base = manifest["legend"][symbol]["tile"]
            if symbol == "." and (x * 11 + y * 7) % 9 < 2:
                base = "stone-damp"
            place(room, tiles[base], x, y)
    if state == "drained":
        opened = manifest["drained_ground"]
        for x, y in opened["cells"]:
            place(room, tiles[opened["tile"]], x, y)
    for layer in ("decals", "fixtures", "foreground"):
        for entry in manifest["layers"][layer]:
            name = entry.get(state, entry["tile"])
            for x, y in entry["cells"]:
                place(room, tiles[name], x, y)
    for entry in manifest["preview_overlays"][state]:
        for x, y in entry["cells"]:
            place(room, tiles[entry["tile"]], x, y)
    return room


def fixture_preview(tiles):
    sample = Image.new("RGBA", (5 * SIZE, 2 * SIZE))
    for row, door, pin_state, winch_state, channel in (
        (1, "door-open", "pin-set", "winch-rest", "water-north"),
        (2, "door-closed", "pin-free", "winch-turned", "drained-stone"),
    ):
        for x, layers in enumerate((
            ("stone", "jamb", door), ("wet-boards", pin_state, "focus"),
            ("wet-boards", winch_state), (channel, "focus"), ("stone", "threat"),
        ), 1):
            for layer in layers:
                place(sample, tiles[layer], x, row)
    return sample


def main():
    manifest = json.loads((ROOT / "room.json").read_text(encoding="utf-8"))
    tiles = draw_tiles()
    columns = manifest["atlas_columns"]
    order = manifest["atlas_tiles"]
    assert len(order) == len(tiles) and set(order) == set(tiles)
    atlas = Image.new("RGBA", (columns * SIZE, ((len(order) + columns - 1) // columns) * SIZE))
    for i, name in enumerate(order):
        place(atlas, tiles[name], i % columns + 1, i // columns + 1)
    atlas.save(ROOT / "tiles.png")
    for state in ("initial", "drained"):
        room_preview(manifest, tiles, state).save(ROOT / f"room-{state}.png")
    fixture_preview(tiles).save(ROOT / "fixture-states.png")


if __name__ == "__main__":
    main()
