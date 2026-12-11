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

A pack can also add a site of its own: give it a new `id` (lowercase letters,
digits and dashes) and fill in the fields below. It appears in the encounter
list and on the overland map for every world that installs the pack.

Each site has:

- `name`, `objective`, `arrival` and the two entrance `routes`.
- `hex`: where it sits on the overland map, as axial `[q, r]`. Installing
  refuses a site on impassable ground in that world.
- `look`: the room's tiles, one of `tannery`, `archive`, `ferry` or `castle`;
  `outdoors: true` gives the first-person view open sky; `briefing` names the
  picture shown before entering (a founding item such as `leather` or `sword`).
- `terrain`: twelve rows of sixteen squares. `#` is wall, `.` floor, `,` cover
  and `r` a window recess. Each site's two `exits` sit on the west wall.
- `crew`: the people to rescue, with a name, a square and hit points.
- `foes`: each with a `kind` (`vat-troll`, `apparition`, `bellwater-watch` or
  `sunbreak-dragon`, which sets its picture and weapon), `hp`, `defense`, `ap`,
  the `xp` it is worth, and any `traits`:
  - `rises-once`: the first time it falls it gets up on its next turn. It is
    worth its `xp` only when it stays down.
  - `breath`: it marks a band of fire one turn and burns everyone still in it
    the next. Window recesses shelter from it.
- `fixture` (optional): a `move_bookcase` with a `rolling-bookcase` that opens
  its `toggle` square, or a `lower_portcullis` with a `portcullis-lever` that
  closes it.
- `ledger` (optional): a square holding the tide ledger, which must be carried
  out for the rescue to count.
- `text`: what the room says while you play. Every rescue needs `crew_safe`,
  `crew_safe_clear` and `escaped`. A fixture needs `fixture_used`, a ledger
  `ledger_recovered`, `rises-once` needs `rise_fell`, `rise`, `rise_title`,
  `risen_name`, `rise_heard` and `rise_heard_title`, and `breath` needs
  `breath_windup`, `breath_hit` and `breath_missed`. A `*_title` line stops
  play with a notice of that title.
- `story`: the ending, by outcome. `slain` is a rescue with every foe down,
  `fled` a rescue with foes still standing, `partial` some saved, `withdrew`
  and `defeated` no one saved, `lost` anyone who died.
- `headlines`: the report's title for `departed`, `withdrew` and `defeated`,
  for the whole pack or one site.

Lines can use `{name}` (the figure the line is about), `{who}` (the people in
an ending) and `{site}` (in a headline). The check refuses a pack that leaves
a line out, uses another placeholder, names a kind, trait, look or picture the
program does not have, puts a figure in a wall, or cuts anyone off from either
entrance. The `roadside-ambush` entry must stay, since overland travel uses it.

Version 1 packs still install; the program fills in the original four sites'
places, looks and behaviours.

What still takes a program change is a new kind of behaviour, creature,
fixture or tile set. The pack can combine the ones above freely.

## Client verification

On Chromium 159 through Renegade's standard Play launcher, Ida entered the
tannery by the ash-cart doors. The fall and rise both appeared in the terminal
and in the authenticated MCP journal at cursor 10 after changing control.
The same launcher opened Sunbreak through the audience doors. Ida stepped
into a recess before the marked breath resolved and kept all 12 HP. The
castle flow also runs in the compact 640 × 384 terminal regression.
