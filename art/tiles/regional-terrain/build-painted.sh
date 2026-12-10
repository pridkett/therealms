#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

# Crop each swatch inset from the painted dividers before scaling.
magick masters/terrain-v1.png -crop 4x4@ +repage -shave 6x6 \
    -filter Lanczos -resize '128x112!' miff:- |
    magick montage miff:- -tile 4x4 -geometry +0+0 "$work/land.png"

magick masters/structures-v1.png -crop 2x2@ +repage -shave 8x8 \
    -filter Lanczos -resize '128x112!' -modulate 91,92 +append "$work/structures.png"
magick "$work/land.png" "$work/structures.png" -append -depth 8 PNG24:painted-terrain.png

magick masters/materials-v1.png -crop 3x1@ +repage -shave 8x8 \
    -filter Lanczos -resize '96x96!' +append -depth 8 PNG24:painted-materials.png

# The ambush floor, low rock cover, woodland wall, and marked retreat edge.
magick \
    \( painted-terrain.png -crop 128x112+0+0 +repage -resize '32x32!' \) \
    \( painted-terrain.png -crop 128x112+384+224 +repage -resize '32x32!' \) \
    \( painted-terrain.png -crop 128x112+128+0 +repage -resize '32x32!' \) \
    \( painted-terrain.png -crop 128x112+0+0 +repage -resize '32x32!' \
        -fill '#2b382b' -stroke none -draw 'polygon 5,16 17,7 17,12 27,12 27,20 17,20 17,25' \
        -fill '#ecd39a' -draw 'polygon 7,16 16,9 16,14 25,14 25,18 16,18 16,23' \) \
    +append -depth 8 PNG24:ambush-terrain.png
