# Terrain references at three scales

The party uses the [Westgate pump-house kit](westgate-pump-house/README.md) at 32 pixels per square. The regional and army atlases use separate drawings so a copse, mine or ford can be recognized at the appropriate scale.

## Regional hexes

Regional tiles are flat-top hexes with an inclusive 49 × 43 pixel canvas. The [manifest](regional-terrain/manifest.json) declares the mask vertices, anchor, pixel strides and axial neighbors for the [atlas](regional-terrain/tiles.png). Axial `(q,r)` advances the tile origin by `(36q,21q + 42r)`. The neighboring hexes share their border pixels.

| Edge | Mask bit | Axial neighbor | Opposite |
| --- | --- | --- | --- |
| 0 north | 1 | `(0,−1)` | 3 south |
| 1 northeast | 2 | `(+1,−1)` | 4 southwest |
| 2 southeast | 4 | `(+1,0)` | 5 northwest |
| 3 south | 8 | `(0,+1)` | 0 north |
| 4 southwest | 16 | `(−1,+1)` | 1 northeast |
| 5 northwest | 32 | `(−1,0)` | 2 southeast |

### Bindings

The atlas order runs left to right in eight columns. Start with `plains`, `woods`, `hills`, `mountain`, `farmland`, `ocean` or `lake`. Add `coast-` for each set of ocean-facing edges, then `river-`, `path-` and `road-` where present. Each suffix is a two-digit decimal sum of the edge bits. For example, `river-09` joins north and south and `road-36` joins southeast and northwest. Omit the overlay for a zero mask. Draw a `bridge-` or `ford-` overlay where the world allows crossing. Its axis is one edge index of the road's opposite pair, chosen from 0, 1 or 2.

The cave and mine use independent landmarks. The cave has an irregular stone mouth. The mine has a square timber lintel and rails. Place them after terrain and routes. See [road, bridge, path, river bend and confluence at native size](regional-terrain/route-join.png) and [two ocean edges meeting the coast](regional-terrain/coast-join.png).

## Army terrain

The [army atlas](army-terrain/tiles.png) uses 32 × 32 squares in eight columns. The [manifest](army-terrain/manifest.json) gives the layer order within the atlas and numbers edges north, east, south and west with bits 1, 2, 4 and 8. `river-05` runs vertically and `road-10` runs horizontally. Compose a deck with `bridge-1` or light shallow stones with `ford-1` along the east-west road axis, and use axis 0 for a north-south crossing.

Foreground woods range from `copse` to `forest`, with the canopy grouped at army scale. `ridge` holds separate `mine` and `cave` landmarks. The [native crossing review](army-terrain/crossings.png) shows the bridge and ford joining both banks while the uninterrupted river continues between them. A branch road reaches the timber-framed mine. Tactical rules bind those terrain and crossing placements to movement and line of sight.

## Regenerate and check the joins

These are original native-pixel drawings based on the river ward's established architectural materials and the [terrain art direction](../../ART-DIRECTION.md#settlement-growth-and-map-layers). Generate the two atlases, manifests and three comparisons with Python 3 and Pillow.

```sh
python3 art/tiles/draw-terrain.py
```

The generator checks every route mask at its edge midpoints against the opposite edge and verifies every displayed shared edge in the comparisons. The comparisons were checked at their authored dimensions for the road crossing three neighboring hexes, its side path, the river bend and confluence, the coast, the two army crossings and the mine and cave silhouettes.
