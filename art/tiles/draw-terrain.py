#!/usr/bin/env python3
"""Draw native-pixel regional and army terrain reference atlases."""

from dataclasses import dataclass
import json
from pathlib import Path

from PIL import Image, ImageChops, ImageColor, ImageDraw


ROOT = Path(__file__).resolve().parent
INK = "#293736"
GRASS = "#697e4b"
GRASS_LIGHT = "#90a05b"
GREEN = "#4f6a46"
LEAF = "#78935c"
OLIVE = "#536440"
STONE = "#797785"
STONE_LIGHT = "#b7a6a1"
SEA = "#365f77"
SEA_LIGHT = "#578694"
RIVER = "#467f94"
RIVER_BANK = "#344f57"
RIVER_LIGHT = "#7ca6a1"
ROAD = "#c4a379"
ROAD_BANK = "#6b543e"
WOOD = "#774e39"
WOOD_LIGHT = "#c58c57"
SAND = "#b4a37b"


@dataclass(frozen=True)
class Grid:
    size: tuple
    center: tuple
    edge_names: tuple
    edge_points: tuple
    steps: tuple
    pixel_steps: tuple
    polygon: tuple = ()

    def mask(self):
        mask = Image.new("L", self.size, 255 if not self.polygon else 0)
        if self.polygon:
            ImageDraw.Draw(mask).polygon(self.polygon, fill=255)
        return mask

    def clip(self, image):
        image.putalpha(ImageChops.multiply(image.getchannel("A"), self.mask()))
        return image

    def metadata(self):
        return {
            "tile_pixels": self.size,
            "anchor": self.center,
            "polygon": self.polygon,
            "edges": [
                {"index": i, "name": name, "midpoint": point,
                 "neighbor_delta": delta, "pixel_delta": self.pixel_steps[i],
                 "opposite": (i + len(self.steps) // 2) % len(self.steps)}
                for i, (name, point, delta) in enumerate(zip(self.edge_names, self.edge_points, self.steps))
            ],
        }


HEX = Grid(
    (49, 43), (24, 21), ("N", "NE", "SE", "S", "SW", "NW"),
    ((24, 0), (42, 10), (42, 31), (24, 42), (6, 31), (6, 10)),
    ((0, -1), (1, -1), (1, 0), (0, 1), (-1, 1), (-1, 0)),
    ((0, -42), (36, -21), (36, 21), (0, 42), (-36, 21), (-36, -21)),
    ((12, 0), (36, 0), (48, 21), (36, 42), (12, 42), (0, 21)),
)
SQUARE = Grid(
    (32, 32), (16, 16), ("N", "E", "S", "W"),
    ((16, 0), (31, 16), (16, 31), (0, 16)),
    ((0, -1), (1, 0), (0, 1), (-1, 0)),
    ((0, -32), (32, 0), (0, 32), (-32, 0)),
)


def image_for(grid, fill=None):
    image = Image.new("RGBA", grid.size, fill)
    return image, ImageDraw.Draw(image)


def bits(mask, size):
    return [i for i in range(size) if mask & (1 << i)]


def canopy(draw, x, y, height):
    draw.polygon(((x - 4, y + 6), (x, y + 4), (x + 6, y + 6), (x + 5, y + 8), (x - 4, y + 8)), OLIVE)
    draw.line((x + 1, y + 3, x + 1, y + 7), WOOD)
    draw.polygon(((x, y - height), (x + 2, y - height + 3), (x + 5, y + 4),
                  (x - 5, y + 4), (x - 2, y - height + 3)), GREEN, outline=INK)
    draw.line((x, y - height + 2, x - 3, y + 3), LEAF)
    draw.line((x - 1, y + 1, x + 2, y + 1), "#647e55")


def knoll(draw, x, y, height):
    draw.polygon(((x - 13, y + 6), (x - 8, y - 2), (x - 2, y - height), (x + 1, y - height + 2),
                  (x + 4, y - 2), (x + 8, y + 1), (x + 14, y + 8), (x + 4, y + 9)), STONE, outline=INK)
    draw.polygon(((x - 2, y - height + 1), (x + 4, y - 1), (x + 8, y + 5), (x + 1, y + 5)), "#5c5c6c")
    draw.line((x - 11, y + 4, x - 8, y - 1, x - 3, y - height + 1), STONE_LIGHT)
    draw.point((x - 5, y + 4), "#a18a86")


def open_terrain(grid, kind):
    image, draw = image_for(grid, SEA if kind == "ocean" else GRASS)
    x, y = grid.center
    if kind == "ocean":
        draw.line((x - 10, y - 3, x + 2, y - 3), SEA_LIGHT)
        draw.line((x + 1, y + 9, x + 12, y + 9), "#477389")
        draw.point((x + 3, y - 3), "#81a8a6")
        return grid.clip(image)

    for ox, oy in ((-10, -12), (9, -10), (-11, 5), (8, 9), (0, 12), (13, -3)):
        draw.line((x + ox - 2, y + oy, x + ox, y + oy), GRASS_LIGHT)
        draw.point((x + ox + 1, y + oy - 1), OLIVE)
    draw.line((x - 13, y + 9, x - 9, y + 9, x - 8, y + 8), "#88944e")

    if kind in ("woods", "copse", "forest"):
        sites = ((-7, -4, 7), (1, -7, 9), (6, -1, 7), (-4, 3, 6), (5, 5, 6))
        if kind == "copse":
            sites = ((-5, -4, 7), (3, -5, 8), (1, 2, 7))
        for ox, oy, height in sites:
            canopy(draw, x + ox, y + oy, height)
    elif kind in ("hills", "mountain", "ridge"):
        knoll(draw, x - 2, y + 1, 12 if kind == "mountain" else 8)
        if kind == "mountain":
            draw.line((x - 6, y - 7, x - 4, y - 11, x, y - 7), "#e1d7c5")
        if kind == "hills":
            draw.line((x - 7, y + 5, x - 2, y + 7, x + 6, y + 7), GRASS_LIGHT)
    elif kind == "farmland":
        draw.polygon(((x - 10, y - 6), (x + 7, y - 8), (x + 12, y + 1),
                      (x - 3, y + 9), (x - 13, y + 5)), "#aa8d53", outline=OLIVE)
        for ox in range(-9, 8, 4):
            draw.line((x + ox, y - 4 - (ox // 4), x + ox + 4, y + 4), "#d1b36e")
    elif kind == "lake":
        draw.polygon(((x - 13, y - 3), (x - 7, y - 8), (x + 6, y - 9), (x + 12, y - 3),
                      (x + 10, y + 3), (x + 2, y + 8), (x - 9, y + 5)), SEA, outline=RIVER_BANK)
        draw.line((x - 7, y - 4, x + 2, y - 5), RIVER_LIGHT)
        draw.line((x + 1, y + 3, x + 7, y + 2), SEA_LIGHT)
    return grid.clip(image)


def landmark(grid, name):
    image, draw = image_for(grid)
    x, y = grid.center
    knoll(draw, x, y - 5, 6)
    if name == "mine":
        draw.rectangle((x - 6, y - 8, x + 6, y + 4), INK)
        draw.rectangle((x - 7, y - 9, x + 7, y - 6), WOOD)
        for ox in (-6, 4):
            draw.rectangle((x + ox, y - 7, x + ox + 2, y + 4), WOOD)
            draw.line((x + ox, y - 8, x + ox, y + 5), WOOD_LIGHT)
        draw.line((x - 2, y + 3, x - 6, y + 10), STONE_LIGHT)
        draw.line((x + 2, y + 3, x + 5, y + 10), STONE_LIGHT)
        draw.line((x - 4, y + 6, x + 3, y + 6), WOOD)
        draw.line((x - 5, y + 8, x + 4, y + 8), WOOD)
    else:
        draw.polygon(((x - 8, y + 4), (x - 6, y - 3), (x - 2, y - 6),
                      (x + 3, y - 5), (x + 7, y - 1), (x + 7, y + 4)), INK)
        draw.line((x - 9, y + 4, x - 7, y - 4, x - 2, y - 7, x + 3, y - 6), STONE_LIGHT)
        draw.point((x + 8, y + 5), STONE_LIGHT)
    return grid.clip(image)


def network(grid, kind, mask):
    image, draw = image_for(grid)
    active = bits(mask, len(grid.edge_names))
    cx, cy = grid.center
    road = {"river": (RIVER_BANK, RIVER, 13, 8), "road": (ROAD_BANK, ROAD, 6, 3),
            "path": (ROAD_BANK, "#bdae7c", 3, 1)}
    rim, core, outer, inner = road[kind]
    if grid is HEX and kind == "river":
        outer, inner = 10, 6
    arms = []
    for index in active:
        ex, ey = grid.edge_points[index]
        dx, dy = grid.pixel_steps[index]
        # Extend the same tangent across the seam before clipping to the cell.
        beyond = (ex + dx // 4, ey + dy // 4)
        inner_point = ((ex + cx) // 2, (ey + cy) // 2)
        if kind == "river" and index % 2 == 0:
            inner_point = (inner_point[0] + 1, inner_point[1])
        arms.append(((cx, cy), inner_point, (ex, ey), beyond))
    for color, width in ((rim, outer), (core, inner)):
        for path in arms:
            draw.line(path, color, width=width, joint="curve")
        radius = width // 2
        draw.ellipse((cx - radius, cy - radius, cx + radius, cy + radius), color)
    if kind == "river":
        draw.line((cx - 2, cy - 1, cx + 2, cy - 1), RIVER_LIGHT)
        draw.point((cx - 3, cy - 1), SEA_LIGHT)
    return grid.clip(image)


def coastal(mask):
    image, draw = image_for(HEX)
    cx, cy = HEX.center
    for i in bits(mask, len(HEX.edge_names)):
        start, end = HEX.polygon[i], HEX.polygon[(i + 1) % 6]
        shore = tuple(((x * 2 + cx) // 3, (y * 2 + cy) // 3) for x, y in (start, end))
        shoreline = (start, end, shore[1], shore[0])
        draw.polygon(shoreline, SEA)
        draw.line((shore[0], shore[1]), SAND, width=2)
    return HEX.clip(image)


def crossing(grid, axis, bridge):
    image, draw = image_for(grid)
    dx, dy = grid.pixel_steps[axis]
    cx, cy = grid.center
    extent = max(abs(dx), abs(dy))
    vx, vy = round(9 * dx / extent), round(9 * dy / extent)
    start, end = (cx - vx, cy - vy), (cx + vx, cy + vy)
    if bridge:
        draw.line((start, end), INK, width=8)
        draw.line((start, end), WOOD, width=6)
        draw.line((start, end), WOOD_LIGHT, width=2)
        for step in (-1, 0, 1):
            x, y = cx + vx * step // 2, cy + vy * step // 2
            draw.line((x - vy // 4, y + vx // 4, x + vy // 4, y - vx // 4), "#a06d4f")
    else:
        draw.line((start, end), "#789b99", width=8)
        draw.line((start, end), "#a9b197", width=4)
        for step in (-2, -1, 1, 2):
            draw.point((cx + vx * step // 3, cy + vy * step // 3), "#d9cba5")
    return grid.clip(image)


def terrain_tiles(grid, ground):
    tiles = {name: open_terrain(grid, name) for name in ground}
    tiles.update({name: landmark(grid, name) for name in ("cave", "mine")})
    for kind in ("river", "road", "path"):
        for mask in range(1, 1 << len(grid.edge_names)):
            tiles[f"{kind}-{mask:02}"] = network(grid, kind, mask)
    for axis in range(len(grid.edge_names) // 2):
        tiles[f"bridge-{axis}"] = crossing(grid, axis, bridge=True)
        tiles[f"ford-{axis}"] = crossing(grid, axis, bridge=False)
    if grid is HEX:
        for mask in range(1, 1 << len(grid.edge_names)):
            tiles[f"coast-{mask:02}"] = coastal(mask)
    return tiles


def draw_atlas(grid, tiles, folder, ground):
    directory = ROOT / folder
    directory.mkdir(exist_ok=True)
    columns = 8
    w, h = grid.size
    manifest = {
        "format": "realms.terrain-reference.v1",
        "revision": 1,
        "origin": "Original native pixel drawings for The Realms",
        "coordinate_system": "flat-top-axial" if grid is HEX else "square",
        **grid.metadata(),
        "atlas_columns": columns,
        "atlas_tiles": list(tiles),
        "ground": ground,
        "landmarks": ["cave", "mine"],
        "route_kinds": ["river", "road", "path"] + (["coast"] if grid is HEX else []),
        "crossing_axis_names": grid.edge_names[:len(grid.edge_names) // 2],
    }
    if grid is HEX:
        manifest["axial_basis"] = {"q": grid.pixel_steps[2], "r": grid.pixel_steps[3]}
    (directory / "manifest.json").write_text(json.dumps(manifest, indent=2) + "\n", encoding="utf-8")
    atlas = Image.new("RGBA", (columns * w, ((len(tiles) + columns - 1) // columns) * h))
    for index, tile in enumerate(tiles.values()):
        atlas.alpha_composite(tile, (index % columns * w, index // columns * h))
    atlas.save(directory / "tiles.png")


def preview(grid, tiles, board, out):
    verify_board(grid, board)
    w, h = grid.size
    coords = {}
    for x, y in board:
        coords[x, y] = (36 * x, 42 * y + 21 * x) if grid is HEX else (32 * x, 32 * y)
    lx = min(x for x, _ in coords.values())
    ly = min(y for _, y in coords.values())
    rx = max(x for x, _ in coords.values())
    ry = max(y for _, y in coords.values())
    canvas = Image.new("RGBA", (rx - lx + w, ry - ly + h), "#243334")
    for cell, bindings in board.items():
        x, y = coords[cell]
        one = Image.new("RGBA", grid.size)
        for tile in bindings:
            one.alpha_composite(tiles[tile])
        canvas.alpha_composite(one, (x - lx, y - ly))
    canvas.save(ROOT / out)


def regional_previews(tiles):
    country = {
        (-1, -1): ("plains", "road-08"), (-1, 0): ("woods", "road-05"),
        (-1, 1): ("hills",), (0, -1): ("plains", "river-10"),
        (0, 0): ("plains", "river-09", "road-36", "bridge-2"),
        (0, 1): ("plains", "river-13"), (0, 2): ("lake", "river-01"),
        (1, -2): ("mountain", "river-16"), (1, -1): ("farmland",),
        (1, 0): ("farmland", "path-02", "road-36"), (1, 1): ("woods", "river-32"),
        (2, -1): ("hills", "path-16", "cave"), (2, 0): ("hills", "road-32", "mine"),
    }
    shore = {
        (-1, 0): ("woods",), (0, -1): ("hills", "coast-04"), (0, 0): ("farmland", "coast-06"),
        (0, 1): ("plains", "coast-02"), (1, -1): ("ocean",), (1, 0): ("ocean",),
    }
    preview(HEX, tiles, country, "regional-terrain/route-join.png")
    preview(HEX, tiles, shore, "regional-terrain/coast-join.png")


def army_preview(tiles):
    board = {(x, y): ["plains"] for y in range(7) for x in range(9)}
    for x, y in ((1, 1), (1, 3), (2, 4), (6, 6), (8, 0), (8, 1)):
        board[x, y] = ["copse" if y % 2 else "forest"]
    board[7, 4] = ["ridge", "road-04", "mine"]
    board[7, 6] = ["ridge", "cave"]
    for y in range(7):
        board[4, y].append("river-05")
    for y, span in ((2, "bridge-1"), (5, "ford-1")):
        for x in range(9):
            board[x, y].append("road-10")
        board[4, y].append(span)
    board[7, 5][-1] = "road-11"
    preview(SQUARE, tiles, board, "army-terrain/crossings.png")


def route_masks(tiles):
    masks = {}
    for tile in tiles:
        key, _, value = tile.partition("-")
        if key in ("road", "path", "river", "coast"):
            masks[key] = int(value)
    return masks


def verify_board(grid, board):
    masks = {xy: route_masks(names) for xy, names in board.items()}
    count = len(grid.edge_names)
    for (x, y), own in masks.items():
        for edge, (dx, dy) in enumerate(grid.steps):
            neighbor = (x + dx, y + dy)
            if neighbor not in board:
                continue
            opposite = (edge + count // 2) % count
            for kind in ("road", "path", "river"):
                a = bool(own.get(kind, 0) & (1 << edge))
                b = bool(masks[neighbor].get(kind, 0) & (1 << opposite))
                assert a == b, ((x, y), neighbor, kind)
            if grid is HEX and board[x, y][0] != "ocean":
                coast = bool(own.get("coast", 0) & (1 << edge))
                assert coast == (board[neighbor][0] == "ocean"), ((x, y), neighbor, "coast")


def verify_joins(grid, tiles):
    count = len(grid.edge_names)
    for kind in ("river", "road", "path"):
        for mask in range(1, 1 << count):
            tile = tiles[f"{kind}-{mask:02}"]
            for index, point in enumerate(grid.edge_points):
                pixel = tile.getpixel(point)
                if mask & (1 << index):
                    opposite = (index + count // 2) % count
                    opposite_pixel = tiles[f"{kind}-{1 << opposite:02}"].getpixel(grid.edge_points[opposite])
                    assert pixel == opposite_pixel and pixel[3] == 255, (kind, mask, index)
                else:
                    assert pixel[3] == 0, (kind, mask, index)
    if grid is HEX:
        sea_pixel = ImageColor.getcolor(SEA, "RGBA")
        for mask in range(1, 1 << count):
            for index, point in enumerate(grid.edge_points):
                pixel = tiles[f"coast-{mask:02}"].getpixel(point)
                if mask & (1 << index):
                    assert pixel == sea_pixel, ("coast", mask, index)
                else:
                    assert pixel[3] == 0, ("coast", mask, index)


def main():
    hex_ground = ["plains", "woods", "hills", "mountain", "farmland", "ocean", "lake"]
    army_ground = ["plains", "copse", "forest", "ridge"]
    regional = terrain_tiles(HEX, hex_ground)
    army = terrain_tiles(SQUARE, army_ground)
    verify_joins(HEX, regional)
    verify_joins(SQUARE, army)
    draw_atlas(HEX, regional, "regional-terrain", hex_ground)
    draw_atlas(SQUARE, army, "army-terrain", army_ground)
    regional_previews(regional)
    army_preview(army)


if __name__ == "__main__":
    main()
