# The Realms: top-down walls, calmer floors and overlays

Give this whole file to ImageGen or Codex as one job. It follows
[PROMPT.md](PROMPT.md): read its **Style** section and **The one rule about
code** first, and keep to them. Work in the same checkout and save under
`art/bestiary/sites/`.

## Why this job exists

The battle board is seen from straight above, one square per tile. The first
signature-site sheet painted every wall as a **front elevation**: a gate, a
window, a banner, a dock seen from the south. Those look right only on a wall
that has open floor below it. Everywhere else (the side walls of a room, the
back of a wall, the middle of a thick wall, a free-standing pillar) they stand
the wrong way up. Repeated down a column they read as a stack of doors.

The floors have a second fault: each variant carries a bright patch of light
in the same place, so a room reads as a grid of identical stamps.

Rooms also look flat because every square is one tile and nothing lies on
top. The game can now lay painted **overlays** on the ground: shadow under
walls, stains, puddles, scattered litter, moss, and pools of light. Each
overlay is a painted image on alpha. The site's `tiles.json` says which
ground it may lie on, which neighbours it needs (for example a wall to the
north), how often it appears, and how it blends: over, multiply (for
shadows and stains), or screen (for light).

The game now draws a wall's **face** only where open floor lies directly
south of it, and a wall's **top** everywhere else. This job paints the tops,
plainer faces, calmer floors, and an overlay sheet for every site.

## What to paint

### `art/bestiary/sites/signature/walls.png`: 1024 × 512, 8 × 4 cells of 128 px

One row per site, in this order: Cinder Tannery, Lantern Archive, Bellwater
Ferry Fort, Sunbreak Audience Hall. Each row has:

- **Columns 1–4: the wall top, seen from directly above.** This is the top
  of a solid wall mass: coping stones, a brick cap, a timber walkway, or a
  marble ledge. Each cell must **tile seamlessly with itself and with the
  other three on every side**, with no border, no shadow along one edge, and
  no feature that can only point one way. Paint four variants that differ in
  small details only (a cracked stone, a moss patch, a stain).
- **Columns 5–8: the wall face, seen from the south.** This is a short front
  face that fills the lower **two thirds** of the cell. Its top third is the
  same wall top as columns 1–4, so a face joins the top above it without a
  seam. Its left and right edges must tile with each other. Paint two
  **plain** faces (stone or brick courses only), then one with a small
  feature (a slit window, a torch, a shelf end, a pilaster), then one with
  the site's signature feature (a sun banner, a lantern niche, a tannery
  flue, a mooring ring). The plain faces will be used far more often.

Light falls from the top left. There is no cast shadow on the floor; the game
adds none.

### `art/bestiary/sites/pump-house/walls.png`: 1024 × 128, 8 × 1 cells of 128 px

The pump house has the same fault: its timber-and-plaster walls are painted
as front views and stand sideways down the east and west sides of the room.
Paint one row in the same way as a signature row above:

- Columns 1–4: the wall top, seen from directly above (a timber sill and
  plaster cap, or a beam walkway), seamless on every side.
- Columns 5–8: plain timber-and-plaster faces, whose top third is that same
  top. No doors or machinery: those are separate objects.

### `art/bestiary/sites/signature/floors.png`: 1024 × 512, 8 × 4 cells of 128 px

The same four rows. Each row has **eight floor variants** for that site, seen
from directly above:

- Every variant tiles seamlessly with every other.
- Lighting is **even across the cell**, with no bright spot, beam or
  vignette.
- Variation comes from material only: a different plank, a stain, a crack,
  a nail, a puddle, a scuff. Keep it low in contrast, so that figures stand
  out against it.
- Planks and flagstones run in the same direction in every variant of a
  row, and their joints meet across cell edges.

### `art/bestiary/sites/drowned-orchard/hedges.png`: 1024 × 128, 8 × 1 cells of 128 px

The orchard's hedges are front views with a stone footing, so a thick hedge
reads as a stack of boxes. The game makes a stopgap top from each hedge's
leafy middle. Paint the real thing:

- Columns 1–4: the hedge seen from directly above, a dense crown of pear
  leaves and blossom, seamless on every side and evenly lit.
- Columns 5–8: the hedge's south face, whose top third is that same crown,
  with no stone footing.

### Overlays: `art/bestiary/sites/<site>/overlays.png`, 1024 × 512, 8 × 4 cells of 128 px

Paint one sheet for each of `drowned-orchard`, `pump-house` and
`signature`. Every overlay is painted on **alpha** and lies flat on the
ground, seen from directly above. Every overlay fades softly to nothing at
its own edges, so it never shows a square outline. Nothing in an overlay may
look like an obstacle or cover, because players read the board for those.

The rows of each sheet are:

1. **Wall-foot shadows (row 1).** A soft shadow cast onto the floor by a wall
   on the **north** of the square, dark at the top edge and gone by the
   middle. Paint it in neutral dark grey; it is multiplied over the floor.
   - Columns 1–2: two straight variants.
   - Columns 3–4: the same shadow for a wall on the west side of the square.
   - Columns 5–6: an inner corner, with walls on both the north and the west.
   - Columns 7–8: a shadow fading out to the east, for the end of a wall.
2. **Wear and stains (row 2).** Eight flat marks that suit the site:
   - Tannery: dye and lye stains, soot, scorch marks.
   - Archive: ink spills, scattered paper, a worn rug edge, dust.
   - Ferry fort: puddles, rope, wet footprints, fish scales.
   - Audience hall: a sun mosaic fragment, gold dust, petals, a scuff.
   - Orchard: fallen pears, leaf litter, mud, clover.
   - Pump house: water rings, rust, drag marks, oil.

   The signature sheet has four sites, so use rows 2 to 4 differently. Row
   2 holds two marks for each site, in the order tannery, archive, fort,
   hall.
3. **Light (row 3).** Soft pools of warm light, as cast by a torch, brazier
   or window onto the floor beneath: two round pools, two that fall from a
   wall to the north, two cool window shafts, and two flickers of the round
   pool (the same pool, slightly brighter and slightly dimmer). Paint the
   light in warm or cool mid-tones on alpha; it is screened over the floor.
4. **Edges (row 4).** Transitions laid where two grounds meet: moss or grime
   creeping from a wall foot, a wet sheen beside water, grass tufts at the
   edge of stone. Two each for north, south, east and west edges.

   On the signature sheet, rows 3 and 4 hold two marks for each of the four
   sites, so that every site ends up with six. Its light and edges go in a
   second sheet, `overlays-2.png`, of the same size, laid out as rows 3 and
   4 above, followed by two empty rows.

## Checking your work

Before you finish:

1. Tile each row's four wall tops into a 4 × 4 block in random order. No seam
   or repeat should show.
2. Put a face under a top. The face's top third and the top above it should
   join without a seam.
3. Tile each row's eight floors into an 8 × 6 block in random order. The eye
   should not find a grid.
4. Lay each overlay over the floors it suits. It must have no hard edge and
   no square outline, and figures must still stand out.

Look at all three at 32 px per square as well as at 128 px.

## When you finish

Print:

```
WALLS COMPLETE
sites/signature/walls.png <width>×<height>
sites/signature/floors.png <width>×<height>
sites/pump-house/walls.png <width>×<height>
sites/drowned-orchard/hedges.png <width>×<height>
sites/signature/overlays.png <width>×<height>
sites/signature/overlays-2.png <width>×<height>
sites/drowned-orchard/overlays.png <width>×<height>
sites/pump-house/overlays.png <width>×<height>
```

The game maps the new cells in `sites/signature/tiles.json`:
`<site>-wall-top` gets columns 1–4, `<site>-wall` gets columns 5–8
(at the pump house, `wall-top` and `wall`), and
`<site>-floor` gets all eight floors. The overlays are given their rules
(where they lie, how often, how they blend). That mapping is done when the
art is imported. Do not edit code.
