#!/usr/bin/env python3
"""Draw and register the Westgate tactical pieces at party-map resolution."""

import json
from pathlib import Path

from PIL import Image, ImageDraw


ROOT = Path(__file__).resolve().parent
SIZE = 32
COLUMNS = 8
INK = "#211d29"
STEEL = "#bfc9cc"
STEEL_LIGHT = "#e8ebd7"
GOLD = "#d2a458"
SKIN = "#c88764"
SKIN_LIGHT = "#efad77"
MULBERRY = "#874968"
TEAL = "#417c78"
LEATHER = "#835944"


def layer():
    image = Image.new("RGBA", (SIZE, SIZE))
    return image, ImageDraw.Draw(image)


def shape(draw, points, color):
    draw.polygon(points, color, outline=INK)


def face(draw, x, y, skin=SKIN):
    shape(draw, ((x, y), (x + 5, y), (x + 5, y + 2), (x + 7, y + 3),
                 (x + 6, y + 5), (x + 3, y + 6), (x, y + 4)), skin)
    draw.point((x + 4, y + 2), INK)
    draw.line((x + 2, y + 1, x + 4, y + 1), SKIN_LIGHT)


def boots(draw, y, leg, left=9, right=17):
    shape(draw, ((left, y - 9), (right + 3, y - 9), (right + 3, y - 4),
                 (right + 5, y - 1), (right + 4, y), (right, y), (right - 2, y - 4),
                 (left + 3, y), (left - 1, y), (left - 1, y - 2), (left + 1, y - 5)), leg)
    draw.line((left + 1, y - 2, left + 3, y - 2), LEATHER)
    draw.line((right + 1, y - 2, right + 3, y - 2), LEATHER)


def hand(x, y, color=SKIN, off=None):
    image, draw = layer()
    for hx, hy in [(x, y)] + ([off] if off is not None else []):
        draw.line((hx - 1, hy + 1, hx + 1, hy + 1), INK)
        draw.line((hx - 1, hy, hx + 1, hy), color)
        draw.point((hx, hy - 1), SKIN_LIGHT)
    return image


def thief(bow=False, jacket=TEAL):
    image, draw = layer()
    boots(draw, 29, "#654c43", left=10, right=16)
    shape(draw, ((10, 14), (17, 14), (20, 17), (19, 23), (9, 23), (8, 20)), jacket)
    draw.line((10, 17, 10, 21), "#72a595")
    draw.line((12, 21, 17, 21), "#c59159")
    face(draw, 11, 9)
    shape(draw, ((10, 9), (11, 7), (16, 7), (18, 9), (15, 10), (14, 12),
                 (13, 13), (15, 15), (12, 16), (9, 14), (8, 11)), MULBERRY)
    draw.line((10, 9, 14, 8), "#ba6c85")
    draw.line((12, 11, 12, 13, 14, 14), "#393044")
    if bow:
        shape(draw, ((10, 16), (13, 14), (16, 13), (18, 14), (15, 17), (12, 18)), jacket)
        shape(draw, ((16, 15), (20, 13), (23, 13), (24, 15), (20, 17), (17, 18)), jacket)
        draw.point((20, 14), "#86b39c")
    else:
        shape(draw, ((15, 15), (18, 15), (21, 16), (21, 18), (18, 19), (15, 18)), jacket)
        draw.line((9, 16, 8, 19, 10, 20), "#70a090")
    return image


def fighter():
    image, draw = layer()
    shape(draw, ((10, 11), (6, 15), (5, 25), (10, 25), (13, 18)), "#844a3f")
    draw.line((7, 17, 7, 22), "#b46e56")
    boots(draw, 29, "#536273", left=10, right=17)
    shape(draw, ((9, 12), (12, 10), (18, 10), (22, 13), (23, 16), (20, 18),
                 (20, 21), (17, 23), (11, 23), (8, 20), (8, 15)), "#657b87")
    draw.line((10, 13, 14, 12, 17, 13), STEEL)
    draw.line((10, 17, 17, 17), "#344756")
    draw.line((10, 20, 17, 20), LEATHER)
    draw.point((15, 20), GOLD)
    shape(draw, ((11, 9), (10, 6), (12, 4), (17, 4), (20, 6), (20, 10),
                 (18, 12), (13, 12)), "#8b9b9d")
    draw.line((12, 6, 16, 5, 18, 6), STEEL_LIGHT)
    draw.line((15, 8, 19, 8), INK)
    draw.line((17, 9, 17, 11), GOLD)
    return image


def cleric():
    image, draw = layer()
    boots(draw, 29, LEATHER, left=9, right=16)
    shape(draw, ((11, 11), (17, 11), (20, 14), (23, 15), (22, 17), (19, 18),
                 (20, 25), (18, 27), (7, 27), (9, 20), (8, 16)), "#c3ad83")
    draw.line((10, 15, 10, 22), "#ded0a3")
    draw.line((8, 25, 18, 25), GOLD)
    draw.line((10, 14, 15, 17, 17, 14), "#8b5a4c", width=2)
    draw.line((15, 17, 14, 22), "#8b5a4c", width=2)
    face(draw, 12, 7)
    shape(draw, ((10, 10), (10, 7), (12, 5), (16, 5), (19, 7), (18, 9),
                 (15, 8), (13, 10), (13, 13), (10, 13)), "#d9c899")
    draw.line((11, 7, 15, 6, 17, 7), "#f2e2b7")
    return image


def wizard():
    image, draw = layer()
    boots(draw, 29, "#594775", left=10, right=16)
    shape(draw, ((10, 12), (17, 12), (19, 14), (23, 15), (22, 17), (19, 18),
                 (20, 25), (19, 28), (7, 28), (8, 22), (8, 17)), "#68527e")
    draw.line((10, 16, 10, 23, 9, 25), "#ac86ae")
    draw.line((9, 25, 17, 25), GOLD)
    draw.line((11, 19, 18, 19), "#402e50")
    face(draw, 12, 8)
    draw.line((15, 12, 15, 15, 16, 16), "#d7c1a9")
    shape(draw, ((6, 9), (10, 8), (12, 3), (16, 1), (18, 2), (16, 4),
                 (18, 7), (21, 8), (20, 10), (8, 11)), "#59466d")
    draw.line((11, 7, 17, 6), GOLD)
    draw.line((7, 9, 15, 8), "#9b76a6")
    return image


def worker():
    image, draw = layer()
    boots(draw, 29, "#666257", left=10, right=17)
    shape(draw, ((10, 12), (15, 11), (19, 13), (21, 16), (19, 18), (17, 17),
                 (19, 24), (10, 25), (9, 21), (7, 18), (8, 15)), "#ad8050")
    draw.line((11, 14, 12, 21, 17, 21), "#e0bb79")
    draw.line((11, 17, 16, 16), "#6f5e49")
    draw.point((20, 17), SKIN)
    draw.point((8, 19), SKIN)
    face(draw, 11, 7)
    shape(draw, ((9, 7), (11, 4), (15, 4), (19, 6), (20, 7), (16, 8), (10, 8)), "#7c896d")
    draw.line((11, 5, 15, 5), "#b9b68a")
    return image


def weapon(kind, grip):
    image, draw = layer()
    x, y = grip
    if kind == "dagger":
        shape(draw, ((x - 1, y), (x + 1, y - 3), (x + 9, y - 5), (x + 7, y - 2),
                     (x + 2, y + 1)), STEEL)
        draw.line((x + 3, y - 2, x + 8, y - 4), STEEL_LIGHT)
        draw.line((x + 2, y - 1, x + 2, y + 1), GOLD)
    elif kind == "bow":
        draw.line((x + 1, y - 10, x - 8, y, x + 1, y + 10), "#ede0ac")
        limbs = ((x + 1, y - 10), (x + 4, y - 7), (x + 5, y - 3), (x, y),
                 (x + 5, y + 3), (x + 4, y + 7), (x + 1, y + 10))
        draw.line(limbs, INK, width=3)
        draw.line(limbs, "#cb8b4e")
        draw.line((x - 8, y, x + 6, y), STEEL_LIGHT)
        draw.point((x + 6, y - 1), STEEL)
    elif kind == "sword":
        shape(draw, ((x, y), (x + 1, y - 4), (x + 7, y - 13), (x + 9, y - 14),
                     (x + 9, y - 11), (x + 4, y - 2), (x + 2, y + 1)), STEEL)
        draw.line((x + 4, y - 4, x + 8, y - 12), STEEL_LIGHT)
        draw.line((x, y - 4, x + 4, y - 1), GOLD, width=2)
    elif kind == "mace":
        draw.line((x - 1, y + 1, x + 4, y - 8), INK, width=3)
        draw.line((x, y, x + 4, y - 8), LEATHER)
        shape(draw, ((x + 2, y - 8), (x + 3, y - 12), (x + 8, y - 11),
                     (x + 8, y - 8), (x + 5, y - 6)), STEEL)
        draw.line((x + 4, y - 11, x + 6, y - 10), STEEL_LIGHT)
    elif kind == "staff":
        shaft = ((x - 1, y + 11), (x, y), (x + 3, y - 10))
        draw.line(shaft, INK, width=3)
        draw.line(shaft, GOLD)
        shape(draw, ((x + 2, y - 9), (x + 1, y - 12), (x + 4, y - 15),
                     (x + 7, y - 12), (x + 5, y - 9)), "#79c8c5")
        draw.point((x + 4, y - 13), "#e8f4d6")
    elif kind == "sling":
        cradle = (x + 4, y + 7) if y > 10 else (x + 7, y - 5)
        cx, cy = cradle
        draw.line((x, y, cx - 2, cy, cx + 1, cy, x, y), "#b68c5a")
        shape(draw, ((cx - 3, cy - 1), (cx + 1, cy - 1), (cx + 2, cy),
                     (cx, cy + 2), (cx - 2, cy + 1)), GOLD)
    return image


def shield():
    image, draw = layer()
    shape(draw, ((5, 16), (10, 15), (14, 18), (14, 24), (10, 28), (6, 27), (3, 24), (3, 19)), STEEL)
    shape(draw, ((5, 18), (9, 16), (13, 19), (13, 23), (10, 26), (6, 26), (4, 23), (4, 20)), LEATHER)
    draw.line((6, 18, 6, 25), "#bd905e")
    draw.line((11, 18, 11, 24), "#594637")
    draw.ellipse((7, 19, 11, 23), "#85949d", outline=INK)
    draw.point((8, 20), STEEL_LIGHT)
    return image


def slinger_body(windup):
    image, draw = layer()
    boots(draw, 29, "#725344", left=9, right=17)
    face(draw, 11, 8, skin="#ba7658")
    shape(draw, ((8, 15), (10, 13), (13, 14), (12, 16), (9, 18), (8, 19), (6, 18)), "#ba7658")
    arm = ((16, 13), (18, 12), (20, 9), (22, 9), (23, 11), (21, 13), (19, 16)) if windup else (
        (16, 14), (20, 14), (22, 12), (24, 12), (25, 14), (22, 16), (18, 17)
    )
    shape(draw, arm, "#ba7658")
    return image


def slinger_clothes(alternate, windup, palette=None):
    image, draw = layer()
    coat = "#8a554b" if alternate else "#426e72"
    trim = "#e5c18a" if alternate else "#81a494"
    hood = "#b98056" if alternate else "#af874a"
    if palette is not None:
        coat, trim, hood = palette
    hood_shape = ((8, 9), (9, 6), (14, 4), (17, 5), (19, 7), (20, 9), (16, 9),
                  (14, 11), (14, 13), (11, 13), (9, 12)) if alternate else (
        (7, 10), (8, 7), (6, 3), (11, 4), (16, 6), (19, 8), (18, 10), (16, 9), (13, 11), (12, 13), (9, 13)
    )
    shape(draw, hood_shape, hood)
    draw.line((9, 7, 13, 6, 16, 7), GOLD)
    draw.point((10, 9), "#e1b272")
    shape(draw, ((10, 13), (13, 13), (16, 12), (19, 14), (17, 18), (18, 22),
                 (10, 23), (8, 21), (9, 17), (7, 16)), coat)
    cuff = ((16, 13), (18, 11), (20, 13), (18, 16)) if windup else ((17, 14), (21, 13), (22, 16), (18, 17))
    shape(draw, cuff, coat)
    draw.line((10, 15, 12, 14), trim)
    if alternate:
        draw.line((11, 18, 17, 20), "#d8a468", width=2)
    else:
        draw.point((14, 19), GOLD)
        draw.point((12, 17), trim)
    return image


def slinger_pouch(alternate):
    image, draw = layer()
    x = 10 if alternate else 8
    draw.line((x + 2, 18, x + 2, 22), "#a0663e")
    shape(draw, ((x - 1, 22), (x + 2, 21), (x + 4, 22), (x + 4, 25),
                 (x + 2, 26), (x - 1, 25)), "#c18b57" if alternate else "#a6744a")
    draw.line((x, 23, x + 2, 22, x + 3, 23), GOLD)
    return image


def drake(rise=0, windup=0):
    image, draw = layer()
    shape(draw, ((1, 22), (4, 22), (9, 18), (11, 15), (17, 13), (23, 15), (25, 17),
                 (29, 18), (31, 19), (31, 22), (28, 24), (24, 23), (24, 27),
                 (21, 28), (18, 27), (17, 24), (13, 24), (12, 27), (8, 27),
                 (8, 25), (4, 26), (1, 25)), "#486980")
    draw.line((3, 23, 8, 22, 11, 19), "#7595a3")
    shape(draw, ((11, 18), (15, 15), (20, 15), (24, 18), (22, 21), (17, 23), (13, 23)), "#63889c")
    draw.line((11, 21, 14, 22, 17, 21), "#385867")
    draw.line((24, 21, 29, 21, 30, 20), "#abb5a9")
    draw.line((25, 23, 30, 22), INK)
    draw.point((26, 19), "#edbd6c")
    draw.line((8, 26, 10, 26), "#d0c6a6")
    draw.line((21, 26, 23, 26), "#d0c6a6")
    if rise < 0:
        image = Image.new("RGBA", (SIZE, SIZE))
        draw = ImageDraw.Draw(image)
        shape(draw, ((10, 22), (15, 19), (20, 19), (25, 21), (30, 23), (31, 24),
                     (27, 25), (11, 25), (7, 24)), "#486980")
        draw.point((26, 22), "#edbd6c")
    for x, y in ((12, 14), (16, 12), (20, 12)):
        y += (-windup * 2) + (6 if rise < 0 else 0)
        shape(draw, ((x - 2, y + 5), (x - 2, y + 2), (x, y - 1), (x + 2, y),
                     (x + 3, y + 2), (x + 1, y + 5)), "#c4baa4")
        draw.line((x - 1, y + 2, x, y, x + 2, y + 1), "#efe2b5")
    return image


def drake_chain(windup=0):
    image, draw = layer()
    line = ((4, 18), (7, 18), (11, 17), (15, 16), (20, 15), (22, 18)) if windup == 2 else (
        (7, 21), (10, 20), (13, 19), (17, 19 - windup), (21, 17 - windup), (22, 19)
    )
    draw.line(line, INK, width=3)
    draw.line(line, "#b8895b", width=1)
    for x, y in line[1:5]:
        draw.point((x, y - 1), "#f0c278")
    draw.line((21, 17, 22, 21), "#705543")
    return image


def water_splash(rise):
    image, draw = layer()
    for x, y, width in ((2, 25, 9), (10, 28, 6), (21, 26, 7), (24, 29, 6)):
        draw.line((x, y, x + width, y), "#6c9ca7")
        draw.point((x + 1, y - 1), "#c5d3c4")
    if rise == 1:
        draw.line((5, 23, 11, 25, 24, 25, 29, 23), "#84b2b4")
    else:
        draw.point((18, 12), "#c5d3c4")
        draw.point((24, 16), "#8ebabe")
    return image


def runner(windup):
    image, draw = layer()
    if windup:
        shape(draw, ((1, 18), (3, 19), (8, 20), (11, 17), (15, 15), (18, 16),
                     (23, 18), (26, 19), (29, 21), (31, 23), (29, 25), (26, 24),
                     (24, 26), (28, 27), (25, 28), (20, 28), (18, 25), (15, 25),
                     (15, 27), (12, 28), (9, 28), (10, 24), (6, 23), (2, 21)), "#9b6b55")
        draw.line((15, 16, 17, 14, 18, 16, 20, 15, 22, 18), "#554152", width=2)
        draw.line((25, 21, 27, 23, 30, 23), "#dfbb8b")
        draw.point((27, 21), "#e3c987")
        draw.line((11, 27, 14, 27), "#be9473")
        draw.line((22, 27, 25, 27), "#be9473")
        return image
    shape(draw, ((1, 18), (3, 16), (5, 17), (4, 19), (7, 20), (10, 17), (14, 15),
                 (18, 16), (21, 15), (24, 16), (27, 19), (30, 20), (29, 22), (25, 23),
                 (25, 26), (27, 27), (26, 28), (22, 28), (21, 24), (16, 24), (14, 27),
                 (11, 28), (9, 27), (11, 23), (7, 23), (2, 21)), "#9b6b55")
    draw.line((11, 19, 14, 17, 17, 18), "#cc996b")
    draw.line((15, 16, 17, 15, 19, 16, 21, 17), "#554152", width=2)
    draw.line((24, 19, 25, 21, 28, 21), "#dfbb8b")
    draw.point((25, 19), "#e3c987")
    draw.point((28, 20), INK)
    draw.line((10, 27, 13, 27), "#be9473")
    draw.line((22, 27, 25, 27), "#be9473")
    return image


class Kit:
    def __init__(self):
        self.tiles = {}
        self.frames = {}
        self.animations = {}

    def add(self, key, image):
        self.tiles[key] = image
        return key

    def frame(self, key, layers, foot, main=None, off=None):
        self.frames[key] = {
            "layers": layers,
            "anchors": {"foot": foot, "main_hand": main, "off_hand": off},
            "footprint": [1, 1],
        }
        return key

    def animation(self, key, frames, still):
        self.animations[key] = {"frames": [{"id": name, "duration_ms": ms} for name, ms in frames], "still": still}

    def armed(self, actor, pose, kind, body, foot, main, off=None, skin=SKIN):
        held = self.add(f"{actor}.{pose}.held-{kind}", weapon(kind, main))
        grip = self.add(f"{actor}.{pose}.hands", hand(*main, color=skin, off=off))
        return self.frame(f"{actor}-{pose}", [*body, held, grip], foot, main, off)


def create_kit():
    kit = Kit()
    human_foot = (15, 29)
    for actor, kind, draw in (("fighter", "sword", fighter), ("cleric", "mace", cleric), ("wizard", "staff", wizard)):
        body = kit.add(f"{actor}.body", draw())
        kit.armed(actor, kind, kind, [body], human_foot, (22, 16), (9, 18))
    kit.frame("worker", [kit.add("worker.body", worker())], human_foot, (20, 17), (8, 19))

    thief_idle = kit.add("thief.body.idle", thief())
    thief_bow = kit.add("thief.body.bow", thief(bow=True))
    kit.frame("thief-idle", [thief_idle, kit.add("thief.idle.hands", hand(20, 17, off=(9, 19)))],
              human_foot, (20, 17), (9, 19))
    kit.armed("thief", "dagger", "dagger", [thief_idle], human_foot, (20, 17), (9, 19))
    kit.armed("thief", "bow", "bow", [thief_bow], human_foot, (23, 14), (15, 14))

    for windup in (False, True):
        pose = "windup" if windup else "idle"
        body = kit.add(f"reed-slinger.body.{pose}", slinger_body(windup))
        for variant in (0, 1):
            suffix = str(variant)
            pouch_key = f"reed-slinger.pouch.{suffix}"
            if pouch_key not in kit.tiles:
                kit.add(pouch_key, slinger_pouch(bool(variant)))
            coat = kit.add(f"reed-slinger.clothes.{suffix}.{pose}", slinger_clothes(bool(variant), windup))
            main = (22, 10) if windup else (23, 13)
            frame_key = f"{variant}-windup" if windup else suffix
            kit.armed("reed-slinger", frame_key, "sling", [body, coat, pouch_key], human_foot, main, (8, 18), skin="#ba7658")

    runner_foot = (16, 27)
    for windup, name in ((False, "idle"), (True, "tell")):
        kit.frame(f"silt-runner-{name}", [kit.add(f"silt-runner.body.{name}", runner(windup))], runner_foot)

    drake_foot = (16, 27)
    for windup, pose in ((0, "idle"), (1, "windup-1"), (2, "windup-2")):
        body = kit.add(f"mooring-drake.body.{pose}", drake(windup=windup))
        chain = kit.add(f"mooring-drake.chain.{pose}", drake_chain(windup))
        kit.frame(f"mooring-drake-{pose}", [body, chain], drake_foot)
    for step, body in ((1, kit.add("mooring-drake.body.submerged", drake(rise=-1))), (2, "mooring-drake.body.idle")):
        foam = kit.add(f"mooring-drake.foam.{step}", water_splash(step))
        layers = [body, foam] if step == 1 else [body, "mooring-drake.chain.idle", foam]
        kit.frame(f"mooring-drake-rise-{step}", layers, drake_foot)
    kit.frame("mooring-drake-rise-3", ["mooring-drake.body.idle", "mooring-drake.chain.idle"], drake_foot)
    kit.animation("mooring-drake-rise", [("mooring-drake-rise-1", 120), ("mooring-drake-rise-2", 140),
                                       ("mooring-drake-rise-3", 160)], "mooring-drake-rise-3")
    kit.animation("mooring-drake-shove", [("mooring-drake-windup-1", 130), ("mooring-drake-windup-2", 160)],
                  "mooring-drake-windup-2")
    kit.add("fighter.shield", shield())
    return kit


def composite(kit, key):
    image, _ = layer()
    for name in kit.frames[key]["layers"]:
        image.alpha_composite(kit.tiles[name])
    return image


def render_atlas(kit):
    rows = (len(kit.tiles) + COLUMNS - 1) // COLUMNS
    image = Image.new("RGBA", (COLUMNS * SIZE, rows * SIZE))
    for i, tile in enumerate(kit.tiles.values()):
        image.alpha_composite(tile, (i % COLUMNS * SIZE, i // COLUMNS * SIZE))
    return image


def render_review(kit):
    examples = (
        ("fighter-sword", "thief-dagger", "thief-bow", "cleric-mace", "wizard-staff", "worker"),
        ("reed-slinger-0", "reed-slinger-1", "reed-slinger-0-windup", "reed-slinger-1-windup",
         "silt-runner-idle", "silt-runner-tell"),
        ("mooring-drake-rise-1", "mooring-drake-rise-2", "mooring-drake-rise-3", "mooring-drake-idle",
         "mooring-drake-windup-1", "mooring-drake-windup-2"),
    )
    room_kit = ROOT.parent / "westgate-pump-house" / "tiles.png"
    with Image.open(room_kit) as sheet:
        stone = sheet.crop((0, 0, 32, 32))
        boards = sheet.crop((96, 0, 128, 32))
    strip = Image.new("RGBA", (6 * SIZE, 3 * SIZE))
    for row, keys in enumerate(examples):
        for column, key in enumerate(keys):
            origin = (column * SIZE, row * SIZE)
            strip.alpha_composite(stone if (row + column) % 2 == 0 else boards, origin)
            strip.alpha_composite(composite(kit, key), origin)
    return strip


def main():
    kit = create_kit()
    manifest = {
        "format": "realms.actor-art.v1",
        "revision": 1,
        "tile_pixels": SIZE,
        "atlas_columns": COLUMNS,
        "atlas_tiles": list(kit.tiles),
        "frames": kit.frames,
        "animations": kit.animations,
        "equipment": {"shield": {"layer": "fighter.shield", "grip": [9, 18]}},
        "appearances": {
            "reed-slinger": {
                "seed_mask": 1,
                "variants": [
                    {"idle": "reed-slinger-0", "windup": "reed-slinger-0-windup"},
                    {"idle": "reed-slinger-1", "windup": "reed-slinger-1-windup"},
                ],
            }
        },
        "portraits": {actor: f"portraits/{actor}-v1.png" for actor in ("mooring-drake", "reed-slinger", "silt-runner")},
    }
    (ROOT / "pieces.json").write_text(json.dumps(manifest, indent=2) + "\n", encoding="utf-8")
    render_atlas(kit).save(ROOT / "pieces.png")
    render_review(kit).save(ROOT / "review.png")


if __name__ == "__main__":
    main()
