# The Realms: top-down walls and calmer floors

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

The game now draws a wall's **face** only where open floor lies directly
south of it, and a wall's **top** everywhere else. This job paints the tops,
plainer faces and calmer floors.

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

## Checking your work

Before you finish:

1. Tile each row's four wall tops into a 4 × 4 block in random order. No seam
   or repeat should show.
2. Put a face under a top. The face's top third and the top above it should
   join without a seam.
3. Tile each row's eight floors into an 8 × 6 block in random order. The eye
   should not find a grid.

Look at all three at 32 px per square as well as at 128 px.

## When you finish

Print:

```
WALLS COMPLETE
sites/signature/walls.png <width>×<height>
sites/signature/floors.png <width>×<height>
```

The game maps the new cells in `sites/signature/tiles.json`:
`<site>-wall-top` gets columns 1–4, `<site>-wall` gets columns 5–8, and
`<site>-floor` gets all eight floors. That mapping is done when the art is
imported. Do not edit code.
