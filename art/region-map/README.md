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
The March road runs east-south-east past Old March Market and the three
road markets. It crosses the **Brannock** at **Harl's Bridge**. North-east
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
from source to mouth, and places name single hexes.

Westgate, the pump house, Lantern Abbey, Stoneford, Old March Market and
the road markets keep their coordinates and stay passable whatever the
map draws under them. The March road is always walkable.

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

## The painted map (to be made)

A painted map of the whole region, in the spirit of the area maps of the
old Gold Box games, for a full-screen **Map of the March** that shows where
the party stands. Paint it over the painting guide so every river, town
and coast sits where the game puts it. Leave it free of lettering: the
game writes the names and the party marker on top, so they stay readable
and follow edits to the map file.

Generate at 1536 × 1024 with the painting guide attached as the layout
reference. Save the accepted take as
`art/region-map/the-march-painted-v1.png`, record the prompt and model
here, and keep the rejected takes with the raw media release.

> Use case: stylized-concept. Original game asset for The Realms, an illustrated 1990s-style fantasy tactical RPG. A top-down painted regional map of an original fantasy borderland, 1536 × 1024, matching the attached layout guide exactly: every coastline, lake, river, forest edge, hill and mountain range must sit where the guide puts it, at the same scale, with nothing moved or added. Translate the guide's flat colors into painted terrain seen from straight above: grey-violet snow-capped mountains with shadowed ridgelines across the whole north edge, one narrow pass near the top middle; tawny rolling hills below them and across the east; a deep dark-green old forest filling the west third, with a small clearing and a stagnant black mire inside it; bare chalk downs south of the forest edge; olive meadow and patchwork golden farmland in a broad band running from the upper middle to the lower right; a long clear blue-green lake south of the farmland, reed fens on its north-west shore; three thin winding rivers in clear blue drawn exactly along the guide's blue lines; a grey shallow sea along the south edge with a pale sandy shore; a second forest in the south-east corner. Draw the road as a thin worn earth track exactly along the guide's brown line, with tiny clustered roofs at the square markers and a small stone bridge where the road crosses the eastern river. Rich hand-placed pixel clusters, clean hard stair-step edges, selective dark outlines, a limited warm VGA-era palette, soft light from the upper left, a faint parchment tone at the outer margin. No lettering, no labels, no compass, no hex grid, no UI, no frame, no border ornament.

When the painting exists, the overview zoom can offer it as **Map of the
March**: draw the painting, place the party marker and the names with the
transform above, and keep the hex overview for the land beyond the map.
