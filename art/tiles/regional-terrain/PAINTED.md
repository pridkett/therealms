# Painted Westgate chart

The Local chart and Survey use original 24-bit sRGB artwork generated with
the built-in ImageGen tool. The text-free masters and atlas derivatives are
checked in. Rebuild with ImageMagick 7 and
`bash art/tiles/regional-terrain/build-painted.sh`.

| Master | Contents in reading order |
| --- | --- |
| [Lowlands](masters/lowlands-v2.png) | Four meadows, four cultivated fields, four hills, and four marshes |
| [Uplands and water](masters/uplands-v2.png) | Four woodlands, four mountain groups, four open-water surfaces, then continuous canopy, granite, turf, and crop-row textures |
| [Original terrain](masters/terrain-v1.png) | Fog, town, abbey, stone ruins, and tactical swatches used by the ambush map |
| [Structures](masters/structures-v1.png) | Frontier outpost, crossroads market, blue-wheel pump house, ruined tollhouse |
| [Materials](masters/materials-v1.png) | Packed dirt and rounded cobbles for the roads |

Both new sheets were commissioned as exact four-by-four grids of original
overhead medieval fantasy terrain for small flat-top hexes. The lowlands
prompt specified dark olive grass and upper-left light. Its rows show
windswept grass and daisies, boulders and moss, yellow wildflowers, clover
and heather, then wheat terraces, vegetable furrows, golden grain, stubble,
then grass humps with granite, broad green ridges, limestone and gorse,
mossy folded hills, then blackwater and sedges, reed islands, muddy channels
and reeds, and clay pools with saturated grasses. The uplands prompt paired
dark conifers, golden oaks, mixed birches and blue pine, and old firs with
red understory with slate snow peaks, rust crags, dark granite, and pale
limestone. The water row uses four deep emerald teal surfaces from calm
ripples to wind chop. The last row provides matching full-cell textures
for edges. Buildings and grassy swatches reserve contrast for the center
and all masters omit labels, icons, dividers, and gutters.

The worker supplies six edge bits with each surveyed hex in the order N,
NE, SE, S, SW, NW. Known land can hint at a continuing feature along the
edge of fog. The adjacent hex stays hidden until surveyed. On the chart,
a world-space texture joins edges where the terrain matches. A feathered
mask extends ridges, canopy, fields and marshes into connected neighbors.
Open water shares a single surface across each edge with no artificial
river strip.

The Westgate channel is an authored meander through Reedbank and River
Bend to the lower marshes. The chart paints this course independently of
lake joins. Its banks taper around bends and its curves meet at the shared
edge midpoints and the channel flows into any lake it meets. The course
follows the valley's existing crossings.

The renderer chooses interior variants by world coordinate. Road curves
meet at shared edge midpoints, neutral gray fog spans the unsurveyed ground,
and terrain and markers are clipped at the viewport. The party border uses
a muted jade bevel and the inspected hex uses warm brass.

The ambush battlefield keeps the original meadow, low rock cover and
woodland swatches at tactical scale. Two pale arrows mark the western
retreat exits.
