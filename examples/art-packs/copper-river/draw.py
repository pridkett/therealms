#!/usr/bin/env python3
"""Draw an alternate Westgate floor and registered costume pieces."""

from pathlib import Path
import runpy

from PIL import Image, ImageDraw


HERE = Path(__file__).resolve().parent


def floor():
    board = Image.new("RGBA", (32, 32), "#402d2c")
    draw = ImageDraw.Draw(board)
    for i, hue in enumerate(("#846052", "#735044", "#896253", "#76594e")):
        y = i * 8
        draw.rectangle((0, y, 31, y + 6), hue)
        draw.line((0, y, 31, y), "#b0826d")
        draw.line((5 + 2 * i, y + 3, 16 + i, y + 3), "#936f60")
        draw.line((21 - i, y + 4, 29, y + 4), "#6b4940")
        draw.point((3, y + 5), "#c09877")
        draw.point((28, y + 2), "#503632")
    return board


def main():
    source = HERE.parents[2] / "art" / "tiles" / "westgate-actors" / "draw.py"
    actors = runpy.run_path(str(source))
    floor().save(HERE / "wet-boards.png")
    for stance in ("idle", "windup"):
        outfit = actors["slinger_clothes"](False, stance == "windup", ("#71384c", "#dda278", "#c28566"))
        outfit.save(HERE / f"slinger-{stance}.png")
    for stance in ("idle", "bow"):
        body = actors["thief"](stance == "bow", jacket="#9a5f3d")
        body.save(HERE / f"thief-{stance}.png")


if __name__ == "__main__":
    main()
