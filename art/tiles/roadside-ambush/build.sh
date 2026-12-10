#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

magick masters/arrival.png -resize '768x576' +repage -strip -depth 8 PNG24:arrival.png

magick masters/runners.png -crop 2x2@ +repage -trim +repage -resize '112x106' \
    -background transparent -gravity south -extent '128x116' \
    -gravity north -extent '128x128' miff:- |
    magick montage miff:- -tile 2x2 -background transparent -geometry +0+0 \
        +repage -strip -depth 8 PNG32:runners.png

magick masters/terrain.png -crop 4x3@ +repage -shave 5x5 \
    -resize '32x32!' -modulate 113,95 miff:- |
    magick montage miff:- -tile 4x3 -geometry +0+0 "$work/swatches.png"
magick -size 32x32 xc:none \
    -stroke none -fill '#2b382b' -draw 'polygon 5,16 17,7 17,12 27,12 27,20 17,20 17,25' \
    -fill '#ecd39a' -draw 'polygon 7,16 16,9 16,14 25,14 25,18 16,18 16,23' \
    -background transparent -gravity west -extent '128x32' "$work/exit.png"
magick "$work/swatches.png" "$work/exit.png" -append +repage -strip -depth 8 PNG32:terrain.png
