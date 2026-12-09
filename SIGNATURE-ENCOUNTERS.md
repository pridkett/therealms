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
combat events. The stored revival round is private. Sunbreak highlights the
breath footprint until the attack resolves, including with reduced motion.
Unit and integration tests cover terrain, auditable client receipts, and
resume from a saved journal cursor after restart.

## Client verification

On Chromium 159 through Renegade's standard Play launcher, Ida entered the
tannery by the ash-cart doors. The fall and rise both appeared in the terminal
and in the authenticated MCP journal at cursor 10 after changing control.
The same launcher opened Sunbreak through the audience doors. Ida stepped
into a recess before the marked breath resolved and kept all 12 HP. The
castle flow also runs in the compact 640 × 384 terminal regression.
