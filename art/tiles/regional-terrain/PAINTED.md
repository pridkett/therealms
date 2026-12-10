# Painted Westgate chart

The default Kitty chart and Survey use three original ImageGen sheets painted
in 24-bit sRGB. Each has a text-free master and a compact runtime derivative.
Rebuild the derivatives with ImageMagick 7 and
`bash art/tiles/regional-terrain/build-painted.sh`.

| Source | Panels in reading order |
| --- | --- |
| [Terrain](masters/terrain-v1.png) | Meadow, conifers, oak grove, mixed wood, snow peaks, rust crags, slate ridge, hills, wheat, deep water, marsh, rocky meadow, fog, town, abbey, stone ruins |
| [Structures](masters/structures-v1.png) | Frontier outpost, crossroads market, blue-wheel pump house, ruined tollhouse |
| [Materials](masters/materials-v1.png) | Packed dirt, rounded cobbles, rippling teal water |

The terrain and structure briefs called for overhead hand-painted medieval
fantasy swatches, dimensional shapes lit from the upper left, and subjects
centered on compatible olive-green grass to leave room for the flat-top hex
mask. The material brief asked for evenly lit, straight-down textures with
small-scale grit, stone highlights, and water ripples.

The renderer selects woodland, mountain, and road variants by world coordinate.
Road curves join at the edge midpoints from the regional geometry manifest
in both zoom levels. Neutral gray clouds span the unsurveyed ground in
world coordinates. Terrain and markers are clipped at the chart edge so
partially visible hexes fill the viewport. Expedition and settlement markers
appear only after the company surveys the hex.

The ambush battlefield reuses the meadow, low rock cover and woodland
swatches at tactical scale. The two pale arrows mark the western retreat exits.
