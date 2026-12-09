#!/usr/bin/env python3
"""Draw the native-size comparison with the campaign memorial plate."""

from pathlib import Path

from PIL import Image, ImageDraw


def main():
    tile = Image.new("RGBA", (32, 32))
    draw = ImageDraw.Draw(tile)
    outline = "#241e2b"
    draw.polygon(((3, 20), (7, 17), (12, 17), (16, 21), (14, 25), (8, 25),
                  (7, 23), (3, 24), (2, 22)), "#78553f", outline=outline)
    draw.line((4, 22, 8, 21, 10, 23), "#b37b50")
    draw.polygon(((12, 17), (17, 15), (22, 17), (24, 21), (21, 24), (15, 24),
                  (12, 22)), "#4a807c", outline=outline)
    draw.line((14, 18, 19, 17, 21, 19), "#8cb4a6")
    draw.line((13, 22, 17, 23), "#c59058")
    draw.polygon(((21, 16), (24, 14), (28, 15), (30, 18), (29, 22), (25, 23),
                  (22, 21)), "#874a65", outline=outline)
    draw.line((23, 16, 26, 15, 28, 16), "#ba6981")
    draw.polygon(((25, 17), (28, 17), (29, 19), (28, 21), (25, 21), (24, 19)), "#ca8964")
    draw.line((26, 19, 28, 19), outline)
    draw.line((17, 21, 21, 24, 24, 23), "#e39a6e", width=2)
    draw.line((18, 22, 20, 24), outline)

    for x in (3, 28):
        inner = x + (4 if x == 3 else -4)
        for y in (10, 28):
            tick = ((x, y + (3 if y == 10 else -3)), (x, y), (inner, y))
            draw.line(tick, "#293443", width=3)
            draw.line(tick, "#cadfdf")
    tile.save(Path(__file__).with_name("unconscious-marker-v1.png"))


if __name__ == "__main__":
    main()
