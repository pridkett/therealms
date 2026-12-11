# The Realms: raised walls, doors, floors and overlays

Give this whole file to ImageGen or Codex as one job. It follows
[PROMPT.md](PROMPT.md). Read its **Style** section and **The one rule about
code** first, and keep to both: every visible pixel comes from the image
model, and code may only slice, scale, trim, place and check.

Work in the checkout at
`/Users/pwagstro/Documents/workspace/doorgames/therealms-bestiary-art` and
save everything under `art/bestiary/sites/`.

---

## Why this job exists

The battle board is a square grid. The first site sheets painted every wall
as a **front view**: a gate, a window or a banner seen from the south. Used
for a whole room, those front views stand sideways down the east and west
walls. Repeated down a wall, they turn into a column of doors. The floors had
light spots painted in the same place on every tile, so each room read as a
grid of stamps.

The board is changing to **raised walls**, as many modern top-down tactics
games use. The grid stays square and the camera looks straight down the
board, tilted a little towards the north. Every wall square becomes a solid
block:

```
        ┌──────────────┐   ← the wall's TOP (cap), seen from above,
        │   cap 128×128│     drawn raised: it starts 64 px above its square
  ──────┼──────────────┼── ← top edge of the wall's own square
        │              │
        ├──────────────┤   ← the cap's lower half covers the top of the square
        │ face 128×64  │   ← the wall's FRONT, only where open floor lies south
  ──────┴──────────────┴── ← bottom edge of the wall's square: floor begins
```

- The **cap** is the top of the wall seen from directly above. It is drawn
  **64 px higher** than its square, so a wall stands half a square tall
  and partly hides whoever is standing just north of it.
- The **face** is the front of the wall, seen from the south. It is **64 px
  tall** and fills the lower half of the wall's square. It is drawn only
  where the square to the south is open, so a long wall shows one band of
  face along its bottom, never a stack of faces.
- East and west sides of a wall show no face: the camera looks north. A
  wall running north–south shows a column of caps with a **rim** along its
  open edges and one face at its south end.
- **Doors in east and west walls** are seen edge-on from above: a thick
  door leaf in the gap between two caps, and swung half into the room when
  open.

Figures are 128 px tall and stand with their feet on the bottom of their
square, like Ida in `art/bestiary/style/ida-battle-icon.png`. A wall is
about one and a half figures tall.

Light comes from the upper left (north-west). Nothing casts a shadow inside
a cap or floor cell. Shadows are separate overlays (row 5 below), which the
game places only where a wall really stands.

---

## Sites

Paint the same set for each of these six sites. Keep each site's materials
and colours from its existing sheets and references.

| Site | Folder and file prefix | Walls are | Floor is |
| --- | --- | --- | --- |
| Westgate pump house | `pump-house/` | timber-framed plaster over limestone footings (see `art/references/river-ward-pump-house-v1.png`) | pale limestone, damp limestone and wet boards |
| Drowned Orchard | `drowned-orchard/` | dense pear hedges: the cap is a leafy crown with blossom and the odd pear; the face is the hedge's south side, with roots and no stone footing | wet orchard grass and leaf litter |
| Cinder Tannery | `signature/tannery-` | soot-dark brick with a stone coping | stained flagstones |
| Lantern Archive | `signature/archive-` | tall oak shelving: the cap shows the tops of the shelf units and books; the face shows shelves of books | polished herringbone parquet |
| Bellwater Ferry Fort | `signature/ferry-` | mossy fort stone with a walkable parapet: the cap is the parapet walk seen from above | wet quay planks |
| Sunbreak Audience Hall | `signature/castle-` | pale stone with gilded pillars: the cap is a marble ledge with a gold inlay | gold-veined marble |

For the signature sites, put the prefix in front of each file name, for
example `signature/tannery-raised.png`.

---

## What to paint for each site

### 1. `raised.png`: 1024 × 576

Eight columns of 128 px. The rows are different heights, as listed.

**Row 1, y 0–127: caps and rims (128 × 128 cells).**

- Columns 1–4: four **cap** variants seen from directly above. They must
  tile seamlessly with each other on every side and be evenly lit. They
  differ only in small details, such as a cracked coping stone, a moss
  patch, a different book spine or a blossom. Paint no doors, windows or
  banners in a cap.
- Column 5: the **north rim**, on alpha: the cap's edge where open floor
  lies to the north. It is a lit lip along the top 12–16 px of the cell,
  fading to nothing below.
- Column 6: the **east rim**: the same kind of edge, along the right
  12–16 px, in light shadow.
- Column 7: the **west rim**: along the left 12–16 px, lit.
- Column 8: the **outer-corner rim**: the north and west rims meeting in the
  top-left corner. Paint the meeting only; the game lays the straight rims
  too.

**Row 2, y 128–191: faces (128 × 64 cells).**

The front of the wall, seen from the south, filling the whole cell. Its top
edge meets the cap above it without a seam, and its bottom edge is the line
where the wall meets the floor. Faces must tile left to right with each
other.

- Columns 1–5: **plain** faces, with courses, planks, shelves or hedge only.
  These are used most of the time.
- Columns 6–7: two faces with a **small feature**: a slit window, a wall
  torch, a lamp niche, a mooring ring or a flue.
- Column 8: one face with the site's **signature feature**: a sun banner, a
  tide-board, a dye rack, the pump-house gauge or a pear espalier.

**Row 3, y 192–255: faces in north and south walls with a way through (128 × 64 cells).**

- Column 1: a **door in the face, closed**, in the site's material.
- Column 2: the same door **open**, showing darkness or the next room beyond.
- Column 3: an **archway** with no door, open.
- Column 4: a **portcullis** in the face, lowered. (Ferry Fort only; the other
  sites leave this cell empty.)
- Columns 5–8: empty.

**Row 4, y 256–447: doors in east and west walls (128 × 192 cells).**

Each cell is one wall square, cap included: the top 64 px are the raised
part, and the bottom 128 px are the square itself. Paint the door for a
**west** wall, with the room to the east (the right of the cell). The game
mirrors it for east walls.

- Column 1: **closed.** The caps on either side are cut back to frame a
  gap. A heavy door leaf, seen edge-on from above, fills the gap: a thick
  plank edge with iron straps and hinges, under a lintel beam that bridges
  the cap. Below it is a strip of threshold stone or sill. It must read as
  a shut door at 32 px.
- Column 2: **ajar.** The same leaf, swung about 30 degrees into the room,
  hinge at the north. Part of its face catches the light, and a sliver of
  dark gap shows.
- Column 3: **open.** The leaf swung flat against the north side of the
  gap, face lit. The threshold is clear to walk through.
- Column 4: **archway.** No door: the gap and lintel only, with the threshold.
- Columns 5–8: empty.

**Row 5, y 448–575: wall shadows (128 × 128 cells, on alpha).**

Soft shadows cast on the floor by a raised wall. Paint them in neutral dark
grey on alpha; the game multiplies them over the floor. They have no hard
edges.

- Column 1: **below a face.** Shadow along the top of a floor square whose
  north neighbour is a wall. It is darkest at the top edge and gone by about
  a third of the way down.
- Column 2: **east of a wall.** The wall stands to the west; the shadow
  lies along the left edge and fades out by a quarter of the way across.
- Column 3: **inner corner.** Walls to the north and the west; the two
  shadows meet without doubling up.
- Column 4: **end of a wall.** The wall to the north ends at this square's
  west edge; its shadow fades out towards the east.
- Columns 5–8: empty.

### 2. `floors.png`: 1024 × 128

Eight floor variants, 128 × 128, seen from directly above.

- Every variant tiles seamlessly with every other.
- The lighting is **even across the cell**: no bright spot, beam, sheen or
  vignette. Light belongs to the overlays.
- Variation comes from the material only: a different plank, a stain, a
  crack, a nail, a scuff. Keep it low in contrast, so figures stand out.
- Planks and flagstone courses run the same way in every variant, and their
  joints meet across cell edges.

At the pump house, paint `floors.png` for the pale limestone and
`floors-damp.png` (same layout) for damp limestone. Its wet boards are
already fine. In the orchard, paint `floors.png` for the grass and
`floors-litter.png` for grass with fallen pears and leaf litter.

### 3. `overlays.png`: 1024 × 384, 8 × 3 cells of 128 px, on alpha

Flat marks and light that the game lays on the floor according to rules,
such as "on floor below a wall torch" or "on one square in eight". Every
overlay fades softly to nothing at its own edges and never shows a square
outline. Nothing in an overlay may look like an obstacle or cover.

- **Row 1: wear and stains.** Eight marks that suit the site:
  - Pump house: water rings, rust, oil, a coil of wet rope, footprints.
  - Orchard: fallen pears, mud, clover, a dropped pruning glove.
  - Tannery: dye and lye stains, soot, scorch marks.
  - Archive: ink spills, scattered paper, a worn rug edge, dust.
  - Ferry fort: puddles, rope, wet footprints, fish scales.
  - Hall: gold dust, petals, a scuff, a fallen ribbon.
- **Row 2: light.** Warm and cool light pools, painted in mid-tones on alpha;
  the game screens them over the floor.
  - Columns 1–2: a pool cast **south from a wall torch or lamp** in the face
    above. It is brightest at the top edge.
  - Columns 3–4: a **round pool** from a brazier or candle stand.
  - Columns 5–6: a cool **window shaft** falling south-east.
  - Columns 7–8: the torch pool again, slightly brighter and slightly
    dimmer, as flicker frames.
- **Row 3: edges.** Transitions where two grounds meet:
  - Columns 1–4: grime or moss creeping from a wall foot, one each for north,
    east, west and south.
  - Columns 5–8: the site's second ground (damp stone, leaf litter, a rug or
    puddle edge) creeping onto its first, one each for north, east, west and
    south.

---

## Also, in the existing sheets

In `signature/objects.png`, row 1 column 2 (**rolling bookcase, moved
aside**) came back identical to column 1. Paint it again with the same
bookcase rolled half out of its cell to the west, its wheels turned and its
back panel showing. Save it as `signature/objects-fix.png` (128 × 128).

---

## Checking your work

Before you finish, for each site:

1. **Wall run.** Lay a 6-wide wall: six caps, raised 64 px, over six faces.
   Below it, add floor with the row 5 shadow under the face. The caps should
   read as one continuous wall top. The faces should read as one wall. There
   should be no doors or banners in the caps.
2. **Pillar.** Lay a wall square with floor on all four sides: a cap with
   the north, east and west rims, and a face. It should read as a solid
   block standing on the floor.
3. **Side door.** Lay a north–south wall three squares long with the row 4
   door in the middle, in all three states. The door must read as closed,
   ajar or open at 128 px and at 32 px.
4. **Floors.** Tile eight floors into an 8 × 6 block in random order. The eye
   should not find a grid, a stripe or a repeated light.
5. **Overlays.** Lay each overlay over the floors it suits. It must show no
   hard edge and no square outline, and figures must still stand out.

Look at all of these at 32 px per square as well as at 128.

---

## When you finish

Print:

```
TILES COMPLETE
<path> <width>×<height>
… one line for each file …
MISSING
<path> or none
```

The game maps the new cells in each site's `tiles.json`, and draws raised
walls, rims, side doors, shadows and light pools by rule. That mapping is
done when the art is imported. Do not edit code.
