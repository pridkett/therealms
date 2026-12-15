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
the **Shoal Sea**. The **Greenwold** fills the ground between the road and the
sea, and the bare **Sallow Downs** rise south of Stoneford.
**Crane's Notch** is the only way through the fells to the north.

The March is the middle of a much larger atlas, 384 by 240 hexes. North of
the fells lie the **Hoarward** moors, the **Coldmere** and the snows of
**Whitecrown**; the **Rimewood** and the **Deepwood** cover the north-west;
the **Westerling Downs** run down to the **Sundering Sea** and the **Selkie
Isles**; the **Drowned Fens** fill the south-west, with **Southmark** and the
**Gannet Isles** across the Shoal Sea. East of the Copperridge the March
road crosses the **Saltwater** at Ember Ford and runs on through the
**Ember Reach** to the atlas edge.

## Editing the map

Each `terrain` row is one map row read west to east. The key is in the
file: `.` plains, `,` farmland, `n` hills, `^` mountain, `T` woods,
`%` wetland, `~` water. The `areas` rows use the same layout and name the
region each hex belongs to. Rivers are lists of neighboring `[q, r]` hexes
from source to mouth, roads are lists of neighboring hexes, and places name
single hexes. Past the map's eastern edge the March road carries on along
r = 0, and each road market has a spur to its temple.

The towns stand far apart: Old March Market at 18,-4 (nine days by wagon),
Lantern Abbey at -10,18, Stoneford Rise at 6,14, and a road market every 48
hexes east (48,0, 96,0 and so on) with its temple six hexes north. Westgate and its grounds (the
causeway, river bend, meadow, reedbank and pump house) are where they always
were. These places stay passable whatever the map draws under them. Saved
worlds from before the change are moved onto the new grid when the worker
starts: the three towns, the road markets and their temples move to their
new places and everything else stays put. Roads are always walkable, and wagons take the
quickest road route.

After an edit:

```sh
therealms map check --file internal/frontier/maps/the-march.json
therealms map guide --out art/region-map/the-march-guide.png
therealms map guide --size 5664x4128 --grid=false --out art/region-map/the-march-painting-guide.png --json
```

`check` reports rivers that never reach water, places off the map and
fixed towns drawn on impassable ground. Raise `revision` whenever the
geography changes.

## Guides

- [the-march-guide.png](the-march-guide.png): every hex outlined, for
  reviewing an edit.
- [the-march-painting-guide.png](the-march-painting-guide.png): 5664 × 4128,
  no grid, the layout reference for the painted atlas. A hex centre on it,
  and on a painting made over it, is
  `x = 9.7908 × 1.5q + 2604.36`, `y = 9.7908 × √3 (r + q/2) + 1864.74`.

The guides are flat-color layouts made by `therealms map guide`. They are
not game art.

## The painted map

[the-march-painted.webp](the-march-painted.webp) is the painted atlas. The
overview zoom shows a window of it about 150 hexes wide around the party;
the arrows or a drag pan it and F brings it back to Westgate. The party
marker sits on top and the hexes the company has not seen yet are veiled.
The game writes the names on it: towns, markets, temples and named places
the company knows, and the names of the regions it has seen. Where names
would overlap, the most important one is written and the rest wait for a
closer zoom. Past the painting's edge, the closer zooms still show the
wilds hex by hex.

It was painted with mediagen's `image_edit` (`openai/gpt-image-2.6-sunburst`,
high quality, no `input_fidelity`) as nine 2048 × 1536 sheets in a 3 × 3
grid that overlap by 240 pixels. The seed,
[the-march-seed.png](the-march-seed.png), is
`therealms map guide --size 5664x4128 --grid=false --bare`. The sheets were
painted centre first, then edges, then corners; each sheet's seed had the
overlap from its painted neighbours pasted in so the new sheet joins on, and
the nine were feathered together across the overlaps. Three spots were
touched up with small patches afterwards: a river delta that had appeared
inland, a town painted off its square, and a stretch of river near
Westgate. The kit (sheet script, prompts), every take and the full-size
5664 × 4128 PNG are on the `claude/atlas-takes` branch, which is never
merged. The game holds the painting at 3072 pixels wide, so that is the
size kept here, as WebP at quality 86. The prompt is in
[the-march-painted.json](the-march-painted.json).

The terrain was then read back from the full-size painting:

```sh
therealms map derive --painting atlas.png \
    --file internal/frontier/maps/the-march.json --write internal/frontier/maps/the-march.json
```

`derive` learns what each ground looks like in the painting from the
map's own interior hexes. It moves a hex to another ground only when the
paint clearly shows one that already lies within two hexes. Lone
disagreements follow their neighbors. Towns, river mouths, river and road
hexes, and the map's outer two rings keep their ground. For the atlas it
moved 12,344 of 92,160 hexes, mostly between hills and mountain, and meadow
and woods. Run it once per painting: a second run learns from the moved
hexes and moves more.

To repaint: change the map, redraw the seed, paint the sheets with the kit
on `claude/atlas-takes`, join them, save a 3072-wide WebP over
`the-march-painted.webp`, run `derive` on the full-size PNG, and raise the
map's `revision`. The painting must keep the seed's 5664 × 4128 shape, or
the party marker will not line up.
