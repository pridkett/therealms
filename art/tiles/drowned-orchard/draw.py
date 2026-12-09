#!/usr/bin/env python3
"""Draw the Orchard atlas at the game's 32 px tile size."""
import json
from pathlib import Path
from random import Random

from PIL import Image, ImageDraw

HERE = Path(__file__).resolve().parent
SIZE = 32
COLUMNS = 6
tiles = {}
ink = '#262f31'


def tile(name, color=None):
    art = Image.new('RGBA', (SIZE, SIZE), color or (0, 0, 0, 0))
    tiles[name] = art
    return ImageDraw.Draw(art)


def grass(name, base, seed):
    draw = tile(name, base)
    rng = Random(seed)
    for _ in range(27):
        x, y = rng.randrange(32), rng.randrange(32)
        draw.line((x, y, x + rng.choice((1, 2)), y - 1), rng.choice(('#455749', '#6a7650', '#576446')))


grass('stone', '#54634a', 3)
grass('wet-boards', '#45604d', 5)
hedge = tile('wall', '#34463b')
for x, y, radius in ((1, 5, 7), (11, 8, 8), (27, 5, 8), (1, 22, 7), (24, 21, 9), (13, 26, 8)):
    hedge.polygon(((x - radius, y), (x - 4, y - radius), (x + 3, y - radius), (x + radius, y),
                   (x + 3, y + radius - 2), (x - 4, y + radius)), '#506047')
    hedge.line((x - 4, y, x, y - 2, x + 3, y - 2), '#6d7851', width=2)

for name, offset in [('water-north', 0), ('water-south', 5)]:
    water = tile(name, '#394e4e')
    for x, y in ((3, 7), (11, 22), (20, 4), (25, 16), (29, 29)):
        y = (y + offset) % 32
        water.line((x, y, x + 1, y + 3, x + 1, y + 8), '#63756a')
        water.line((x + 2, y + 2, x + 2, y + 8), '#4a5e55')

bridge = tile('bridge', '#797051')
for y in range(0, 32, 5):
    bridge.line((0, y, 31, y), '#49443a')
    bridge.line((2, y + 1, 26, y + 1), '#9b8860')
for y in [2, 28]:
    bridge.rectangle((0, y, 31, y + 2), '#574c36')
    bridge.line((0, y, 31, y), '#a39166')

for name in ('stair', 'drained-stone'):
    stair = tile(name, '#6b6d5d')
    for x in range(0, 32, 7):
        stair.rectangle((x, 2, x + 3, 29), '#53584f')
        stair.line((x + 1, 3, x + 1, 28), '#929382')
        stair.point((x + 2, 7 + x // 2), '#79815b')

barricade = tile('gate-closed')
barricade.rectangle((11, 1, 19, 30), ink)
for y in (4, 13, 22):
    barricade.rectangle((12, y, 18, y + 6), '#8a7954')
    barricade.line((12, y, 18, y), '#af9764')

rubble = tile('stair-rubble')
for x, y, r in ((7, 13, 4), (12, 18, 5), (22, 12, 7), (20, 21, 6), (9, 24, 5)):
    rubble.polygon(((x - r, y + 2), (x - r + 1, y - 3), (x + 1, y - r), (x + r, y), (x + r - 1, y + 4)), ink)
    rubble.line((x - 1, y - 2, x + 2, y - 3, x + r - 1, y), '#88917c', width=2)
rubble.line((5, 8, 21, 26, 28, 29), '#a29473', width=2)

for name, handle in [('spillway-set', (25, 7)), ('spillway-open', (6, 8))]:
    lever = tile(name)
    lever.rectangle((7, 16, 25, 26), ink)
    lever.rectangle((8, 16, 24, 19), '#9da190')
    lever.rectangle((10, 20, 23, 24), '#716f5b')
    lever.line((16, 20, *handle), '#96825b', width=3)
    lever.point(handle, '#edc782')

shelter = tile('shelter')
shelter.polygon(((4, 18), (15, 6), (28, 17), (24, 20), (14, 12), (7, 21)), ink)
shelter.line((6, 17, 15, 8, 26, 17), '#bdab73', width=2)
shelter.rectangle((10, 19, 20, 26), '#8a7c5f')
shelter.rectangle((13, 20, 18, 26), '#383d39')

basket = tile('salvage')
basket.rounded_rectangle((8, 11, 24, 23), radius=3, fill='#796448', outline=ink, width=2)
basket.line((10, 14, 22, 14), '#b29561', width=2)
basket.point((17, 18), '#e1b477')

for name, threatened in [('focus', False), ('threat', True)]:
    draw = tile(name)
    for x, dx in ((2, 1), (29, -1)):
        for y, dy in ((2, 1), (29, -1)):
            points = ((x, y + 7 * dy), (x, y), (x + 7 * dx, y))
            if threatened:
                draw.polygon(points, fill='#ffd3ab', outline=ink)
            else:
                draw.line(points, ink, width=3)
                draw.line(points, '#ffdf8c')


for name, coat in [('keeper', '#7b6b71'), ('pruner', '#a09a61')]:
    draw = tile(name)
    draw.polygon(((11, 13), (20, 12), (21, 18), (22, 25), (18, 26), (17, 29),
                  (14, 29), (14, 25), (10, 27), (7, 25), (9, 18)), ink)
    draw.polygon(((11, 14), (18, 13), (19, 19), (20, 23), (10, 25), (10, 19)), coat)
    draw.rectangle((12, 6, 18, 13), '#ba936f', outline=ink)
    draw.polygon(((10, 7), (14, 4), (18, 4), (20, 8), (22, 9), (11, 8)), '#697451' if name == 'pruner' else '#65586a')
    draw.rectangle((18, 15, 21, 17), '#bd916c')
    draw.line((24, 7, 22, 24), '#917b57', width=2)
    draw.point((23, 10), '#d3ae6c')

boar = tile('boar')
boar.polygon(((4, 16), (8, 11), (17, 11), (21, 13), (23, 10), (25, 13), (26, 17),
              (30, 19), (29, 23), (23, 22), (22, 27), (19, 27), (19, 23), (11, 23),
              (10, 26), (7, 26), (7, 22), (3, 20)), ink)
boar.polygon(((5, 17), (8, 13), (17, 12), (22, 16), (24, 15), (27, 20), (24, 21),
              (19, 20), (14, 22), (7, 20)), '#6b594a')
boar.line((8, 13, 10, 11, 12, 13, 14, 10, 17, 12), '#b4a473')
boar.point((24, 17), '#e9c67b')
boar.line((27, 22, 29, 21), '#dbd0af', width=2)

atlas = Image.new('RGBA', (COLUMNS * SIZE, ((len(tiles) + COLUMNS - 1) // COLUMNS) * SIZE))
for index, image in enumerate(tiles.values()):
    atlas.paste(image, (index % COLUMNS * SIZE, index // COLUMNS * SIZE))
atlas.save(HERE / 'tiles.png')
(HERE / 'room.json').write_text(json.dumps({'atlas_columns': COLUMNS, 'atlas_tiles': list(tiles)}, indent=2) + '\n')
