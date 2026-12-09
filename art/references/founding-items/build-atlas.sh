#!/usr/bin/env bash
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
stock="$here/../stock-event/items"
tiles=$(mktemp -d)
trap 'rm -rf -- "$tiles"' EXIT

for sheet in weapons packs cloth-and-focus; do
  magick "$here/$sheet-v1.png" -crop '2x2@' +repage "$tiles/$sheet-%d.png"
done

# Read in the same row-major order as foundingItemCells in art/founding_items.go.
sources=(
  "$stock/sword-v1.png" "$tiles/weapons-0.png" "$stock/dagger-v1.png" "$stock/bow-v1.png" "$tiles/weapons-1.png"
  "$tiles/weapons-2.png" "$tiles/weapons-3.png" "$stock/staff-v1.png" "$tiles/cloth-and-focus-1.png" "$tiles/packs-3.png"
  "$stock/mail-v1.png" "$stock/leather-armor-v1.png" "$tiles/cloth-and-focus-0.png" "$stock/shield-v1.png" "$tiles/packs-0.png"
  "$tiles/packs-1.png" "$tiles/packs-2.png" "$tiles/cloth-and-focus-2.png" "$tiles/cloth-and-focus-3.png" "$stock/potion-v1.png"
)
cards=()
for i in "${!sources[@]}"; do
  card="$tiles/card-$i.png"
  magick "${sources[$i]}" -alpha on -fuzz 1% -trim +repage -filter point -resize '162x162' \
    -background none -gravity center -extent 176x176 "PNG32:$card"
  cards+=("$card")
done
magick montage "${cards[@]}" -background none -tile 5x4 -geometry '176x176+0+0' -strip "PNG32:$here/atlas-v1.png"
