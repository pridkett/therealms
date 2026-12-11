# The Realms: painted battle backdrops

Give this whole file to ImageGen or Codex as one job. It follows
[PROMPT.md](PROMPT.md). Read its **Style** section and **The one rule about
code** first and keep to both. Every visible pixel must come from the image
model. Code may only slice, scale, trim, place and check.

Work in the checkout at
`/Users/pwagstro/Documents/workspace/doorgames/therealms-bestiary-art` and
save everything under `art/bestiary/backdrops/`.

---

## What this job is

Each battle in The Realms is fought on one of six fixed maps, 16 squares wide
and 12 tall. Until now the maps have been built from repeating tiles. They
read as a grid of stamps, and the walls never look like real buildings.

This job paints **each map whole, as one picture**: a dark-fantasy battle
scene in the classic hand-painted style of late-1990s computer RPGs. The
camera looks down from high in the south, at about 45 degrees. Light pools
from lamps, braziers and windows. The rest of the scene falls into shadow.
The architecture has real height and depth. The game lays its figures, ring
markers, doors that open and close, and spell effects over the picture as
sprites.

The style must be **The Realms' own**: painted pixel art in the palette and
finish of `art/bestiary/sites/*/raised.png`, `art/bestiary/sites/signature/*-raised.png`
and the reference paintings in `art/references/`. It is not a 3D render,
with no plastic sheen, bloom or depth-of-field blur, and it does not
resemble any existing game.

## The camera and the grid

The board's rules stay on a square grid, so the picture must keep to it.

- **Image size: 2048 × 1664.** The board's floor fills the area from
  **y = 128 to y = 1664**: 16 × 12 squares of **128 × 128** pixels. Square
  (column c, row r), counted from 1, has its floor at x = (c−1)·128 and
  y = 128 + (r−1)·128. The 128-pixel band at the top shows the tops of the
  northernmost walls rising into it, and the darkness beyond them.
- **The floor is a flat plane laid square to the image.** Rows run straight
  across the picture and columns straight up it. The plane is not
  diamond-shaped as in a true isometric view. A figure standing on a square
  is drawn with its feet at the bottom of that square.
- **The camera looks north, tilted about 45 degrees down.** Anything tall
  stands on its own square and rises **up the picture**, over the squares to
  its north. You see its south face and its top. East and west faces show
  only slightly, if at all.
- **Height.** A wall is about one and a half times a person's height. It
  stands on its own square and rises about **96 pixels** above it, covering
  the lower three-quarters of the square to its north. Pillars, hedges and
  shelving follow the same rule. Crates and rails rise about 48 pixels.
- **Architecture can turn.** Wall runs must sit on the squares the guide
  marks, but their detail can be as rich as you like: buttresses, beams
  running diagonally, sloped roof edges, arches seen at an angle, broken
  masonry, and roots and branches spilling across. Breaking the grid's
  regularity is the point.

### The guides

Each map has a plan in its folder:

- `art/bestiary/backdrops/<map>/guide.png` is 2048 × 1536, one flat colour
  per square. Place it at y = 128 of your canvas: the board area (y 128–1664)
  is 2048 × 1536. **Use it as a layout underlay only.** Nothing of its
  colours or grid lines may show in the finished painting.
- `art/bestiary/backdrops/<map>/guide.txt` gives the same plan as characters,
  then lists the special objects and their squares.

Guide characters and plan colours:

| Mark | Plan colour | What stands there |
| --- | --- | --- |
| `#` | dark grey | wall (or hedge, in the orchard): solid, rising as described above |
| `.` | pale | open floor |
| `,` | pale green | low cover on floor: crates, barrels, a toppled bench, a rubble pile, a bush; about knee high |
| `c` | green | a rail, bollard, bin or window recess: low, waist high at most |
| `~` | blue | water, open and deep |
| `=` | brown | a narrow plank bridge across the water |
| `E` | yellow | an exit: an open archway or gap in the outer wall, leading out of the map into darkness |
| `O` | magenta centre | a sprite object (see "Leave out" below). Paint plain floor under it, or plain wall for an `O` in a wall run |

## The six maps

| Folder | Place | Materials and mood |
| --- | --- | --- |
| `pump-house/` | Westgate pump house: a timber-framed river building with a loading floor in the north, an open water channel crossed by one plank bridge, and a flagged yard in the south | pale limestone floor, white plaster between dark oak beams, green-black river water, rusted iron rails, oil lamps on brackets |
| `drowned-orchard/` | The Drowned Orchard: a flooded pear orchard walled by thick hedges, with a narrow stream running north–south through it. Only its top-left 12 × 8 squares are open; the rest of the board is dense hedge and old pear trees, with crowns spreading over the edges | wet grass, fallen leaves and pears, white blossom, grey morning light under leaves, a few lantern posts |
| `cinder-tannery/` | The Cinder Tannery: two soot-stained brick halls joined by gaps, with dye vats and brick piers | sooty brick, stained flagstones, brazier and torch light, orange and indigo dye spills, smoke |
| `lantern-archive/` | The Lantern Archive: a long reading hall split by two tall bookcase runs | herringbone parquet, oak shelving packed with books, brass lamps, scattered paper, warm lamplight against deep shadow |
| `bellwater-fort/` | Bellwater Ferry Fort: a mossy river fort with stone piers and a wet plank floor | dark wet planks, mossy grey stone, rope and nets, cold blue light from slits, a few lanterns |
| `sunbreak-hall/` | Sunbreak Audience Hall: a bright marble hall with gilded pillars and window alcoves | gold-veined marble, cream stone, gilded pillar heads, sunlight through high windows falling in warm shafts, red and gold banners |

### Leave out of the backdrop

These are drawn by the game as sprites, often in more than one state. Paint
the plain floor under them (or wall, in a wall run), with no shadow:

- **pump-house:** `locking-pin` at (10, 4), `winch` at (11, 4),
  `tool-locker` at (14, 9).
- **drowned-orchard:** `toll-crossing` at (7, 3), `orchard-shelter` at
  (3, 5), `spillway` at (9, 5), `maintenance-stair` at (7, 7),
  `salvage-basket` at (12, 8).
- **lantern-archive:** the rolling bookcase. It stands in the gap at (7, 7)
  and rolls aside to (6, 7), so paint (7, 7) as an open gap in the shelving,
  with floor. Also leave out the `tide-ledger` at (14, 7).
- **bellwater-fort:** the `portcullis-lever` at (5, 4). The portcullis drops
  into the gap at (7, 4), so paint that gap as an open stone archway with
  its groove in the floor but no portcullis.
- **No figures, creatures, ring markers, grid lines, text or UI anywhere.**

The window recesses in the hall (the `c` squares next to its walls) are
**not** sprites. Paint them into the backdrop.

---

## What to paint for each map

### 1. `backdrop.png`: 2048 × 1664, opaque

The whole scene: floor, walls, cover, water, exits, lamps and their light,
and shadow.

- **Light.** The main light comes from the upper left, as in every Realms
  image. Each map then has three to six local sources painted into it, such
  as wall lamps, a brazier, a fire pit, or a window shaft. Each casts a
  visible pool on the floor and catches nearby edges. Between pools the
  floor falls into a deep, readable shadow. It is never black, because a
  figure standing in the darkest open square must still be seen.
- **Walls cast shadow** north-west to south-east onto the floor beside
  them.
- **The edge of the board** fades into darkness beyond the outer walls. Off
  the board you may let tree crowns, roof eaves, beams or rubble overhang
  the edge for depth.
- **Variety.** No two stretches of wall or floor may look the same. Vary
  the masonry, wear, stains, puddles, moss, scattered objects and cracks
  across the whole map.
- **Keep the squares honest:**
  - Open squares (`.` `,` `c` `=` `E`) must look walkable at a glance, with
    their floor clearly visible.
  - Wall squares must look impassable.
  - Cover must read as cover: a figure could crouch behind it.

### 2. `front.png`: 2048 × 1664, transparent

The parts of the backdrop that stand **in front of** a figure on the square
to their north: the upper parts of walls, pillars, hedges, shelving, tall
cover and overhanging branches or beams that rise over open squares. Copy
them **pixel for pixel** from `backdrop.png`. Everything else is fully
transparent, with soft anti-aliased edges where a top meets the open floor
behind it.

As a rule: for every `#` (or tall cover) square that has an open square to
its north, `front.png` holds what is painted **above** the line where that
square meets its floor, within the open square's area. If you laid
`front.png` over `backdrop.png`, nothing would change.

The game draws figures between the two images. A figure standing just north
of a wall is then hidden from the knees down by the wall in front of it.

### 3. `light.png`: 2048 × 1664, transparent (optional, but please try)

The light pools and window shafts alone, on transparency, in warm (or for
windows, cool) mid-tones, as a screen layer. The game will brighten
figures standing in the light with it. Match `backdrop.png` exactly where
the pools fall.

---

## Checking your work

For each map:

1. **Grid.** Lay `guide.png` over `backdrop.png` at y = 128 and 50 percent
   opacity:
   - every `#` square must be wall, and every open square open;
   - every exit must open at its `E`;
   - every `O` square must be plain floor (or wall in a wall run), ready for
     its sprite.
2. **Depth.** Stand a 128-pixel figure (`art/bestiary/style/ida-battle-icon.png`)
   with its feet at the bottom of an open square just north of a wall, then
   lay `front.png` over it. The wall should hide the figure's legs and
   nothing else. Stand the same figure on an open square in the darkest
   corner: it must still read clearly.
3. **Stamps.** Look at the map at 25 percent size. The eye should find no
   repeated block of floor or wall, and no tile grid.
4. **Style.** Put a crop beside `art/references/river-ward-pump-house-v1.png`
   and `art/bestiary/sites/signature/castle-raised.png`. It should look like
   the same game.

---

## When you finish

Print:

```
BACKDROPS COMPLETE
<path> <width>×<height>
… one line for each file …
MISSING
<path> or none
```

Do not edit code. The game lays the backdrops, front layers, light and
sprites when the art is imported.
