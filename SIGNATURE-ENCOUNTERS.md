# Signature encounters

Select **Encounter sites** in the normal ruler menu and choose one of the
local approaches. The company spends the ordinary travel allowance to the
site and one movement unit for entry. An active expedition resumes from its
saved position. Complete it or withdraw through an exit before traveling
to another site.

| Site and MCP ID | North entrance | South entrance | Room decision |
| --- | --- | --- | --- |
| Cinder Tannery, `cinder-tannery` | Vat passage | Ash-cart doors | Fight around the vats and guide Sella west. The narrow passages between vats change which figures can pass each other. |
| Lantern Archive, `lantern-archive` | Upper catalog aisle | Copyists' aisle | Follow the outer aisles or roll the bookcase aside to open a direct sightline. Take the tide ledger and guide Oren back. |
| Bellwater Ferry Fort, `bellwater-fort` | Ferry quay | Under the west rampart | Guide both passengers to the ferry. The portcullis blocks the upper approach, leaving the lower passage for anyone still on the far side. |
| Sunbreak Audience Hall, `sunbreak-hall` | Audience doors | Window passage | Escort Fen. The open floor gives a shorter path, while the marked window recesses shelter figures from breath. |

Use the site's stable ID in `start_expedition`, with `approach` set to `north`
or `south`. `get_scene`, `inspect_figure`, `inspect_feature`, `inspect_map`, `preview_move`,
`preview_spell`, `act`, and `read_events` accept the same site ID.
Record the scene revision before each order and reuse the original command ID
to recover a lost receipt. Persist the journal's `next_cursor` per site.
The browser and MCP share the ruler's active controller and view rules.

The initial fall and later rise in Cinder Tannery appear as separate visible
combat events. The stored revival round is private until the troll stands;
then play stops with a notice, or a heard one if no one can see it. Sunbreak highlights the
breath footprint until the attack resolves, including with reduced motion.
Unit and integration tests cover terrain, auditable client receipts, and
resume from a saved journal cursor after restart.

## Editing the sites

Each site's map, people, foes and words live in the
[signature pack](internal/expedition/signature-encounters.json), not in the
program. Copy it, edit it, raise `version`, then check and install it as the
board service account:

```sh
./therealms content check --manifest ./signature-update.json
./therealms content install --manifest ./signature-update.json \
  --socket ./westgate/run/worker.sock --world-id westgate
```

New arrivals use the installed pack. A fight already underway keeps the words
and map it started with, and its report names the version it came from. A
version always names one set of words, so a changed pack needs a new version.

What a pack can change for each site:

- `name`, `objective`, `arrival` and the two entrance `routes`.
- `terrain`: twelve rows of sixteen squares. `#` is wall, `.` floor, `,` cover
  and `r` a window recess. Each site's two `exits` sit on the west wall.
- `crew` (the people to rescue) and `foes`, with names, squares and strength.
- `text`: what the room says while you play, such as `crew_safe` or the troll's
  `troll_rose`. A `*_title` line stops play with a notice of that title.
- `story`: the ending, by outcome. `slain` is a rescue with every foe down,
  `fled` a rescue with foes still standing, `partial` some saved, `withdrew`
  and `defeated` no one saved, `lost` anyone who died.
- `headlines`: the report's title for `departed`, `withdrew` and `defeated`,
  for the whole pack or one site.

Lines can use `{name}` (the figure the line is about), `{who}` (the people in
an ending) and `{site}` (in a headline). The check refuses a pack that leaves
a line out, uses another placeholder, puts a figure in a wall, or cuts anyone
off from either entrance.

The rules that make a site itself stay in the program and are bound to its
ID: the tannery's troll (kind `vat-troll`) rises once, the archive keeps the
tide ledger and a bookcase, the ferry fort has its portcullis, and the hall's
dragon (kind `sunbreak-dragon`) breathes fire. Site IDs, art and where each
site sits on the overland map are also fixed, so a brand new site still needs
a program change.

## Client verification

On Chromium 159 through Renegade's standard Play launcher, Ida entered the
tannery by the ash-cart doors. The fall and rise both appeared in the terminal
and in the authenticated MCP journal at cursor 10 after changing control.
The same launcher opened Sunbreak through the audience doors. Ida stepped
into a recess before the marked breath resolved and kept all 12 HP. The
castle flow also runs in the compact 640 × 384 terminal regression.
