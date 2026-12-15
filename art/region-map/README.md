# The March: region map

The geography of the founding valley and its neighbors is drawn by hand in
[`internal/frontier/maps/the-march.json`](../../internal/frontier/maps/the-march.json)
(schema `realms.region-map.v1`). Every world shares it. The world seed only
grows the land past its edges, and that land carries on from whatever the
edge shows: the fells keep rising, the sea stays deep.

## What is on the map

Westgate stands at the west gate of the March, where the farmland ends at
the eaves of **Ashenholt**, the old forest. The **River Wend** rises at
Wendhead Springs under the **Harrow Fells**, runs past Westgate and the pump
house, and loses itself in the **Wendmouth Fens** before the **Glassmere**.
The March road winds east-south-east past Old March Market and the three
road markets. It crosses the **Brannock** at **Harl's Bridge**. A fell road
climbs from Westgate to Crane's Notch, and a forest track runs into
Ashenholt as far as Hollin Keep. North-east
of the bridge the ground climbs into the **Copperridge**, with the Anvil and
an old copper minehead. The Glassmere drains through the Lowan Narrows to
the **Shoal Sea**. The **Greenwold** fills the south-east corner between the
road and the sea, and the bare **Sallow Downs** rise south of Stoneford.
**Crane's Notch** is the only way through the fells to the north.

## Editing the map

Each `terrain` row is one map row read west to east. The key is in the
file: `.` plains, `,` farmland, `n` hills, `^` mountain, `T` woods,
`%` wetland, `~` water. The `areas` rows use the same layout and name the
region each hex belongs to. Rivers are lists of neighboring `[q, r]` hexes
from source to mouth, roads are lists of neighboring hexes, and places name
single hexes. Past the map's eastern edge the March road carries on along
r = 0, and each road market has a spur to its temple.

The map is drawn at two hexes to every hex of the first version, so the
towns stand well apart: Old March Market at 9,-1, Lantern Abbey at -5,9,
Stoneford Rise at 3,7, and a road market every 24 hexes east (24,0, 48,0
and so on) with its temple four hexes south. Westgate and its grounds (the
causeway, river bend, meadow, reedbank and pump house) are where they always
were. These places stay passable whatever the map draws under them. Saved
worlds from before the change are moved onto the new grid when the worker
starts: every saved hex doubles, except Westgate's grounds, which stay, and
the three towns, which move to their new places. Roads are always walkable, and wagons take the
quickest road route.

After an edit:

```sh
therealms map check --file internal/frontier/maps/the-march.json
therealms map guide --out art/region-map/the-march-guide.png
therealms map guide --size 2048x1536 --grid=false --out art/region-map/the-march-painting-guide.png --json
```

`check` reports rivers that never reach water, places off the map and
fixed towns drawn on impassable ground. Raise `revision` whenever the
geography changes.

## Guides

- [the-march-guide.png](the-march-guide.png): every hex outlined, for
  reviewing an edit.
- [the-march-painting-guide.png](the-march-painting-guide.png): 2048 × 1536,
  no grid, the layout reference for the painted map. A hex centre on it,
  and on a painting made over it, is
  `x = 9.878 × 1.5q + 779.52`, `y = 9.878 × √3 (r + q/2) + 566.97`.

The guides are flat-color layouts made by `therealms map guide`. They are
not game art.

## The painted map

[the-march-painted.webp](the-march-painted.webp) is the painted map of the
whole region. The overview zoom shows it as the map of the March, with the
party marker on top and the hexes the company has not seen yet veiled. The
game writes the names on it: towns, markets, temples and named places the
company knows, and the names of the regions it has seen. Where names would
overlap, the most important one is written and the rest wait for a closer
zoom.
Past the painting's edge, the closer zooms still show the wilds hex by hex.

It was made with mediagen's `image_edit`, which takes a seed image: the
seed was [the-march-seed.png](the-march-seed.png), made by
`therealms map guide --size 2048x1536 --grid=false --bare`. That gives the
model the layout with no names to garble. The model was
`openai/gpt-image-2.6-sunburst` at high quality and 2048 × 1536. That model
refuses `input_fidelity`, so leave it out. The prompt and settings are in
[the-march-painted.json](the-march-painted.json). Four takes were made; the
raw PNGs are on the `claude/painted-march-takes-v3` branch. Take 3 was kept.
Every take dropped the three hub temples, so a small abbey was painted in
at each temple square with a second edit, and only those three patches were
blended onto take 3. The result was saved as WebP at quality 86.

The terrain was then read back from the painting:

```sh
therealms map derive --painting v3-take-3-temples.png \
    --file internal/frontier/maps/the-march.json --write internal/frontier/maps/the-march.json
```

`derive` learns what each ground looks like in the painting from the
map's own interior hexes. It moves a hex to another ground only when the
paint clearly shows one that already lies within two hexes. Lone
disagreements follow their neighbors. Towns, river mouths, river and road
hexes, and the map's outer two rings keep their ground. For take 3 it moved
1,504 of 11,440 hexes, mostly between hills and mountain, and meadow and
woods. Run it once per painting: a second run learns from the moved hexes
and moves more.

To repaint: change the map, redraw the seed, run `image_edit` with the
seed and the prompt from the JSON, pick a take, save it as WebP over
`the-march-painted.webp`, run `derive` on the PNG, and raise the map's
`revision`. The painting must stay 2048 × 1536 and made over the seed, or
the party marker will not line up.
