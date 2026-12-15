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

Westgate, the pump house, Lantern Abbey, Stoneford, Old March Market and
the road markets keep their coordinates and stay passable whatever the
map draws under them. Roads are always walkable, and wagons take the
quickest road route.

After an edit:

```sh
therealms map check --file internal/frontier/maps/the-march.json
therealms map guide --out art/region-map/the-march-guide.png
therealms map guide --size 1536x1024 --grid=false --out art/region-map/the-march-painting-guide.png --json
```

`check` reports rivers that never reach water, places off the map and
fixed towns drawn on impassable ground. Raise `revision` whenever the
geography changes.

## Guides

- [the-march-guide.png](the-march-guide.png): every hex outlined, for
  reviewing an edit.
- [the-march-painting-guide.png](the-march-painting-guide.png): 1536 × 1024,
  no grid, the layout reference for the painted map. A hex centre on it,
  and on a painting made over it, is
  `x = 12.9153 × 1.5q + 613.02`, `y = 12.9153 × √3 (r + q/2) + 383.37`.

The guides are flat-color layouts made by `therealms map guide`. They are
not game art.

## The painted map

[the-march-painted.webp](the-march-painted.webp) is the painted map of the
whole region. The overview zoom shows it as the map of the March, with the
party marker on top and the hexes the company has not seen yet veiled.
Past the painting's edge, the closer zooms still show the wilds hex by hex.

It was made with mediagen's `image_edit`, which takes a seed image: the
seed was [the-march-seed.png](the-march-seed.png), made by
`therealms map guide --size 1536x1024 --grid=false --bare`. That gives the
model the layout with no names to garble. The model was
`openai/gpt-image-2.6-sunburst` at high quality and 1536 × 1024. That model
refuses `input_fidelity`, so leave it out. The full prompt and usage are in
[the-march-painted.json](the-march-painted.json). Four takes were made
(two watercolor, two illustrated-atlas). The raw PNGs are on the
`claude/painted-march-takes` branch, and take B1 was kept and saved as
WebP at quality 90.

The terrain was then read back from the painting:

```sh
therealms map derive --painting take-b1.png \
    --file internal/frontier/maps/the-march.json --write internal/frontier/maps/the-march.json
```

`derive` learns what each ground looks like in the painting from the
map's own interior hexes. It moves a hex to another ground only when the
paint clearly shows one that already lies within two hexes. Lone
disagreements follow their neighbors. Towns, river and road hexes, and the
map's outer two rings keep their ground. For take B1 it moved 120 hexes,
mostly hills, meadow and fen edges.

To repaint: change the map, redraw the seed, run `image_edit` with the
seed and the prompt from the JSON, pick a take, save it as WebP over
`the-march-painted.webp`, run `derive` on the PNG, and raise the map's
`revision`. The painting must stay 1536 × 1024 and made over the seed, or
the party marker will not line up.
