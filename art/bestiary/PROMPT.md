# The Realms: bestiary and battlefield art brief

Give this whole file to ImageGen or Codex as one job. It replaces every
battlefield figure and object that was drawn by a script with painted art.

---

## Your job

You are making original painted art for **The Realms**, an illustrated
1990s-style fantasy tactical RPG that is played in a terminal with Kitty
graphics. Today the creatures, townsfolk and battlefield objects are 32-pixel
tiles that small Python scripts drew. They look crude next to the party, and
they are being thrown out. You will paint their replacements.

There are four kinds of output:

1. **Reference portraits.** One full-body illustration for each creature and
   each named person. The bestiary shows these, and every later sprite is
   checked against them.
2. **Creature battle sheets.** A row of battle poses for each creature, plus a
   second row holding the creature's detachable gear, in register with the
   first.
3. **The people kit.** Painted parts (held tools, headgear, cloaks) that the
   game layers onto its own figure bodies, so keepers, pruners and guards can
   change cloak colour, tool and facing the way player heroes do.
4. **Battlefield sheets.** The floors, walls, cover and interactive objects of
   every site: bridges, stairs, gates, winches, levers, chests, baskets,
   doors, portcullises and the rest.

Work in the repository checkout at:

```
/Users/pwagstro/Documents/workspace/doorgames/therealms-bestiary-art
```

Save everything under `art/bestiary/` with exactly the paths, sizes and grids
given below. When you are done, print the list described in
[When you finish](#when-you-finish).

### The one rule about code

**Never draw, paint, shade or generate art with code.** No Python, Pillow,
SVG, shaders or procedural noise may make a single visible pixel. Every
picture must come from the image model.

You **may** use code only to:

- slice a generated image into cells;
- scale a painted image to its cell (high-quality downscale, or
  nearest-neighbour for pixel art);
- trim and pad it onto a transparent canvas;
- place painted cells side by side into the required grid; and
- check sizes, alpha and registration, and write `manifest.json`.

If a cell comes out wrong, generate it again. Never patch it by hand in code.

---

## Style

Study these files in the checkout before you paint. Your work has to sit
beside them without looking foreign.

| What | Path | What to take from it |
| --- | --- | --- |
| **Battle-figure target** | `art/bestiary/style/ida-battle-icon.png` | Ida, the party fighter, at 128 px: the look every battle sprite must match. Compact heroic proportions (about 2½ heads tall), a bold near-black outline of 2 px at 128, two- or three-step cel shading, saturated but earthy colours and a readable face. |
| What is being replaced | `art/bestiary/style/current-npcs-to-replace.png` | The keeper, boar and pruner as they look today. Do not imitate them. |
| Portrait target | `art/references/heroes/monk-v1.png`, `art/references/heroes/druid-v1.png`, `art/references/heroes/half-elf-female-v1.png` | The full-body reference style: richly shaded, hand-placed pixel clusters about 160 logical pixels tall, clean stair-step edges and selective dark outlines. |
| Creature portraits already made | `art/references/mooring-drake-v1.png`, `art/references/reed-slinger-v1.png`, `art/references/silt-runner-v1.png` | Match these in finish and palette. Keep these three creatures' designs. |
| Places | `art/references/drowned-orchard-v1.png`, `art/references/river-ward-pump-house-v1.png` | The colour and materials of the orchard and the pump house. |
| Painted board art | `art/tiles/roadside-ambush/masters/terrain.png`, `art/tiles/roadside-ambush/masters/runners.png` | The finish of terrain and figures on the board, which is the bar for the battlefield sheets. |
| Overlays | `art/tiles/westgate-effects/masters/effects.png`, `art/tiles/westgate-ambient/masters/loops.png` | The glow and accent language. Keep it consistent. |

### Shared rules

- **Light.** Warm light from the upper left (north-west on the board), with
  cooler shadow to the lower right. Every image uses the same light.
- **Palette.** Muted, earthy materials (wet slate, oak, moss, pear-leaf
  green, river blue, rust, bone and linen), with bright accents only where
  something matters: brass fittings, magic, fire, a keeper's bell. The
  interface around the board is deep navy (`#101826`) with brass (`#c9a25a`)
  and cream (`#fbebcd`), so art must read against dark navy as well as on
  its own floor.
- **Silhouette first.** Every figure and object must read at 32 pixels, the
  smallest size it is drawn on screen. Check by shrinking the cell to 32 px:
  you should still tell a boar from a troll, and a closed gate from an open
  one.
- **Facing.** Figures face **right (east)** in side-on three-quarter view, as
  Ida does. The game mirrors them to face west, so nothing may depend on
  facing: no lettering, and no badge that would read backwards.
- **Board camera.** Battlefield tiles and objects are seen from above,
  tilted a little so the south face of tall things shows: a three-quarter
  top-down view, like the ambush terrain master. Floors are flat with no
  perspective. Objects sit centred, with their footprint inside the cell.
- **Alpha.** Use true PNG alpha. Figures, objects and gear stand on fully
  transparent backgrounds with soft anti-aliased edges, no matte fringe, no
  ground shadow, no frame, no text and no UI. Only floor and wall tiles fill
  their whole cell.
- **Registration.** In a sheet, every cell of one creature uses the same
  scale and the same ground line: feet or paws rest on **y = 116** of the
  128-px cell, and the body is centred on **x = 64**. Gear in row 2 overlays
  row 1 pixel for pixel.
- **Originality.** Everything must be original to The Realms, with no
  likeness to any existing game, film or franchise.

---

## Part 1: Reference portraits

Each portrait is **1024 × 1536**, a full-body single figure, facing right in
side-on three-quarter elevation, both feet visible, on true alpha with ample
margin. Use the portrait style above. Add no scenery, ground, cast shadow,
lettering or other figures.

Save each one as `art/bestiary/<group>/<id>/reference.png`.

### Creatures (`creatures/`)

| id | Name | Brief |
| --- | --- | --- |
| `reed-boar` | Reed boar | A heavy wild boar of the drowned orchard. Pale reed stems and burrs are matted into a coarse olive-brown mane along its spine, with mud to the knees, short upturned ivory tusks, a wet snout and small angry amber eyes. Head low and ready to charge. Damp brush, not a farm pig. |
| `vat-troll` | Vat troll | A hulking grey-green troll that lives in a tannery's lye vats. It has long arms, knuckles near the ground, and blotched skin bleached in patches by lye, with a stained leather apron and a broken vat hoop around one forearm. It drips. It is slow and immense, and it once rose from a vat thought empty. |
| `index-apparition` | Index apparition | A tall, thin ghost of an archivist from the Lantern Archive, robed in drifting translucent pages. Card-catalogue slips flutter around it, and it holds a cold blue-white lantern in one long hand. The lower body fades to wisps. Its face is a calm, blank oval with two faint lights. Eerie, not gory. |
| `sunbreak-dragon` | Sunbreak dragon | A regal, sun-gold and copper dragon that holds the Sunbreak audience hall. It has a crown-like crest of flared horn plates that glow ember-orange at the edges, sinuous with folded wings, and smoke curling from its nostrils. Proud and dangerous. It must still fit a single battle square, so give it a compact, coiled pose in the battle sheet. |
| `brush-runner` | Brush runner | Keep the design in `art/tiles/roadside-ambush/masters/runners.png`: the squat amber runner with a hooked tail. Repaint it in the new battle style. |
| `ridge-runner` | Ridge runner | Keep the design: the taller slate-blue runner with silver plates. |
| `silt-runner` | Silt runner | Keep the design in `art/references/silt-runner-v1.png`. |
| `reed-slinger` | Reed slinger | Keep the design in `art/references/reed-slinger-v1.png`. Paint two looks side by side in this one portrait, a darker and a lighter colourway (the game alternates them). |
| `mooring-drake` | Mooring drake | Keep the design in `art/references/mooring-drake-v1.png`, with its trailing mooring chain. |

### People (`people/`)

People are composed in battle from the people kit (Part 3), so their
portraits fix what each one wears and carries.

| id | Name | Brief |
| --- | --- | --- |
| `keeper-halwen` | Keeper Halwen | The orchard's levee keeper. A broad, weathered older woman in a long oilcloth coat the green of wet pear leaves, with high waders. Her hood is down to show grey braids. She holds a tall ash staff with a small brass warning bell hung from its crook, and a coil of rope is slung over one shoulder. Stern and protective of the lower houses. |
| `orchard-pruner` | Pruner (Anet, Fenn, Sabin, Wren) | Orchard workers caught by the flood. Show **two** pruners side by side in one portrait: Anet, a lean young woman in a straw sun hat and a rust smock, and Fenn, a stocky man in a hooded brown jerkin. Both wear rolled sleeves and muddy boots, and each carries a long-handled pruning hook. |
| `engineer` | Engineer (Rilla, Bram) | Pump-house engineers trapped by the water. Show two side by side: Rilla in a leather apron over a blue work shirt, with goggles pushed up and a wrench, and Bram in a canvas coat and flat cap, with a coil of hose. |
| `toll-collector` | Toll collector | A thin, patient river-crossing collector. Wears a long charcoal coat, a brass toll chain of office and a tricorn-like rain hat. Holds a small iron cash box in one hand while the other is open and waiting. |
| `bellwater-watch` | Bellwater watch defender | A ferry-fort guard in a deep blue tabard over mail, an open-faced kettle helm and a round shield with a pale wave device. Carries a short spear. |
| `sella` | Sella, apprentice tanner | A teenage apprentice in a stained leather apron, sleeves tied back and dye-stained forearms. Frightened but determined. |
| `oren` | Oren, scholar | An elderly archive scholar in ink-blotted grey robes, with round spectacles. He clutches a satchel of papers. |
| `tovis` | Tovis, ferry passenger | A travelling merchant in a mustard travelling cloak with a large pack. |
| `mara-ferry` | Mara, ferry passenger | A young mother in a plum shawl carrying a wrapped bundle. |
| `fen-herald` | Fen, wounded herald | A herald in a torn sun-gold tabard with an arm in a sling, limping. |

---

## Part 2: Creature battle sheets

For each creature in the table above, make
`art/bestiary/creatures/<id>/sheet.png`: **1024 × 256**, a grid of **8
columns × 2 rows** of 128 × 128 cells with no gutters. Use the **battle-figure
style** (match Ida), not the portrait style.

**Row 1 is the body.** Read it left to right:

| Col | Pose | Notes |
| --- | --- | --- |
| 1 | Idle | Weight settled and alert. This is the main battle icon. |
| 2 | Breath | The same as idle, but the chest or back raised 2 to 3 px. The game alternates 1 and 2. |
| 3 | Stride | Mid-step, moving east. |
| 4 | Tell | The wind-up before an attack: the warning pose. |
| 5 | Strike | The attack at full extension: bite, swipe, slam or breath. |
| 6 | Hurt | A recoil, flinching left and away from the blow. |
| 7 | Fallen | Defeated and lying on the ground, colours a little drained. It must read as dead or beaten at a glance. |
| 8 | Special | Per creature: see below. |

**Row 2 is the gear.** The same eight poses, but only the creature's
detachable or recolourable gear, in register with row 1, on alpha. The game
can hide, swap or recolour this layer to make variants (a reed boar or an
iron boar) without new painting.

| id | Special pose (col 8) | Gear layer (row 2) |
| --- | --- | --- |
| `reed-boar` | Charge: head down, all four legs off the ground | The reed-and-burr mane and the tusks |
| `vat-troll` | Rising: halfway up from a crouch, dripping | The leather apron and the vat hoop |
| `index-apparition` | Fading: half transparent, pages scattering | The lantern and its glow, and the floating slips |
| `sunbreak-dragon` | Breath tell: the crest blazing and the jaw opening | The glowing crest plates and the smoke |
| `brush-runner` | Crouch: low, ready to spring | The tail hook and the back fur ridge |
| `ridge-runner` | Crouch: low, ready to spring | The silver plates |
| `silt-runner` | Head-down tell: dart pose | The silt crust and plates |
| `reed-slinger` | Release: the sling just let go | The sling, pouch and clothes. Paint the dark colourway in this row, then make a second file, `sheet-alt.png`, with the light colourway. |
| `mooring-drake` | Submerged: only its back, eyes and foam above a water line | The mooring chain |

The sunbreak dragon must stay inside its 128 × 128 cell. Coil it, and show
its scale with bulk and detail, not size.

---

## Part 3: The people kit

The game builds people the way it builds player heroes: a body, then
clothes, headgear, a cloak and a held item. It changes colours and mirrors
the figure to face either way. These sheets add the parts this cast needs.
Use the battle-figure style and match Ida's scale: her head is about 34 px
wide at 128.

Paint every part **alone**, on alpha, at the scale it will be worn by a
figure the size of Ida, in a neutral mid-tone colourway. The game recolours
cloaks and cloth, so paint cloth in **neutral warm grey with clear shading**,
and paint metal, wood and leather in their true colours.

### `art/bestiary/people/kit/held.png`: 1024 × 128, 8 × 1 cells

Each item is drawn upright. Its **grip point (where the hand closes) is at
exactly x = 64, y = 72** of its cell.

1. Pruning hook: a long ash handle with a curved steel blade.
2. Keeper's bell staff: tall ash, with a small brass bell hung from the crook.
3. Lantern: brass and glass, held by its ring, with a warm flame.
4. Engineer's wrench: large, iron.
5. Short spear: ash shaft and leaf blade.
6. Iron cash box, held by its handle.
7. Ledger satchel, held by its strap.
8. Coil of rope, held in the hand.

### `art/bestiary/people/kit/worn.png`: 1024 × 256, 8 × 2 cells

Row 1 is headgear, with the **bottom centre of the brim or rim at x = 64,
y = 52** (where Ida's brow sits).

1. Straw sun hat
2. Hood up, in neutral cloth
3. Flat cap
4. Kettle helm
5. Rain tricorn
6. Goggles pushed up on the brow
7. Grey braids, hood down: a hair piece only
8. Round spectacles

Row 2 is back and body pieces, placed where they sit on a figure the size of
Ida, standing on y = 116 and centred on x = 64.

1. Long oilcloth coat, in neutral cloth
2. Short cloak, in neutral cloth
3. Leather apron
4. Tabard, in neutral cloth
5. Smock, in neutral cloth
6. Rope coil slung over the shoulder
7. Round shield with a wave device in neutral paint, on the left arm
8. Arm sling with a bandage

### `art/bestiary/people/kit/fallen-check.png`: 512 × 128, 4 × 1 cells

Paint Keeper Halwen, a pruner, the watch defender and the toll collector
assembled in the battle style and **lying fallen**. These are checks only:
the game will lay figures down itself. They show what a correct composition
looks like.

---

## Part 4: Battlefield sheets

All tiles are **128 × 128** cells in the board camera described above. Floors
and walls fill their cells edge to edge and must **tile seamlessly** with
their own variants and with each other. Objects sit on alpha, centred, with
footprints inside the cell, so they can stand on any floor.

Where an object has states, paint each state in the next cell, **exactly
registered**: only the moving part changes.

### Drowned Orchard: `art/bestiary/sites/drowned-orchard/`

Match `art/references/drowned-orchard-v1.png`: a flooded pear orchard, with
wet grass, hedge walls, slate channels and grey water.

**`terrain.png`: 1024 × 384, 8 × 3**

- Row 1: four variants of wet orchard grass, then four variants of grass with
  fallen pears and leaf litter.
- Row 2: four hedge-wall variants (dense, layered box hedge, tops lit from
  the north-west), then wet boards, drained channel stone, and flowing
  water in two cells: the north half of the channel, then the south half,
  meeting in the middle.
- Row 3: four channel-bank edge pieces (grass meeting water on its north,
  south, east and west sides), then four empty cells.

**`objects.png`: 1024 × 384, 8 × 3**

- Row 1:
  1. The plank footbridge across the channel, east–west.
  2. The maintenance stair: stone steps down to the channel.
  3. The same stair blocked by fallen branches and debris.
  4. The upper gate, closed.
  5. The upper gate, open.
  6. The spillway winch, set: crank at rest and the sluice shut.
  7. The spillway winch, turned: crank rotated and the sluice raised.
  8. The inspection lever.
- Row 2:
  1. The shelter: a small thatched field hut, open front facing south.
  2. The salvage basket, closed: a wicker basket with a lid.
  3. The salvage basket, open and empty, with the lid off.
  4. The exit marker: a worn path arrow pressed into the grass, pointing west.
  5. Debris: fallen branches.
  6. Debris: a broken crate.
  7. A pear tree stump for cover.
  8. A hay bale for cover.
- Row 3: eight empty cells.

### Westgate pump house: `art/bestiary/sites/pump-house/`

Match `art/references/river-ward-pump-house-v1.png`: wet boards, pale
limestone, dark oak joinery, blue water and brass fixtures.

**`terrain.png`: 1024 × 384, 8 × 3**

- Row 1: four variants of limestone floor, then four of damp limestone.
- Row 2: four wall variants, then wet boards, drained stone, and the two
  water halves of the channel.
- Row 3: drag marks, a damp moss patch, the gallery stair, then five empty
  cells.

**`objects.png`: 1024 × 384, 8 × 3**

- Row 1:
  1. The door jamb.
  2. The door leaf, open.
  3. The door leaf, closed. It must register to the same jamb.
  4. The plank bridge.
  5. The gallery rail (east–west).
  6. A bollard.
  7. The winch at rest.
  8. The winch turned.
- Row 2:
  1. The locking pin, set.
  2. The locking pin, freed.
  3. The tool locker, closed: an iron-bound oak chest.
  4. The same locker, open.
  5. A storage bin.
  6. Mooring-drake foam, frame 1.
  7. Foam, frame 2.
  8. A coil of hose.
- Row 3: eight empty cells.

### Signature sites: `art/bestiary/sites/signature/`

**`terrain.png`: 1536 × 512, 12 × 4.** One row per site, each with four
floor variants, four wall variants and four cover pieces:

1. **Cinder Tannery.** Stained flagstones, soot-dark brick, and lye vats as
   cover.
2. **Lantern Archive.** Polished parquet, tall shelving walls, and reading
   desks or card cabinets as cover.
3. **Bellwater Ferry Fort.** Wet quay planks, mossy fort stone, and cargo
   crates and barrels as cover.
4. **Sunbreak Audience Hall.** Gold-veined marble, pillared walls with sun
   banners, and fallen pillar drums as cover.

**`objects.png`: 1024 × 256, 8 × 2**

- Row 1:
  1. Rolling bookcase, in place.
  2. Rolling bookcase, moved aside.
  3. The tide ledger on its lectern.
  4. The lectern, empty.
  5. The portcullis lever, up.
  6. The portcullis lever, down.
  7. The portcullis, raised.
  8. The portcullis, lowered.
- Row 2:
  1. A window recess: the passage out.
  2. A tannery vat, overturned.
  3. A scattered pile of index cards.
  4. A ferry rope post.
  5. A sun brazier, lit.
  6. A sun brazier, cold.
  7. A treasure chest, closed: iron-bound, brass lock.
  8. The same chest, open, with a warm glint inside.

---

## Checking your work

Before you finish, look at every sheet at **32 px per cell** next to the
style references.

- Each figure is recognisable.
- States differ only in their moving part.
- Feet share one ground line.
- Gear rows overlay their bodies exactly.
- Floors tile with no seams.
- Nothing has text, a frame or a stray background.

Regenerate anything that fails.

Then write `art/bestiary/manifest.json`:

```json
{
  "format": "realms.bestiary-art.v1",
  "made": "<date>",
  "files": [
    {"path": "creatures/reed-boar/reference.png", "kind": "reference", "entity": "reed-boar", "size": [1024, 1536]},
    {"path": "creatures/reed-boar/sheet.png", "kind": "battle-sheet", "entity": "reed-boar", "size": [1024, 256], "grid": [8, 2]},
    {"path": "sites/drowned-orchard/objects.png", "kind": "site-objects", "entity": "drowned-orchard", "size": [1024, 384], "grid": [8, 3]}
  ]
}
```

List every file you made, with its real pixel size.

## When you finish

Print exactly this, so the list can be pasted back into the agent:

```
BESTIARY ART COMPLETE
<one line per file: path relative to art/bestiary, then its width×height>
MISSING
<one line per file you could not make, and why, or "none">
```
