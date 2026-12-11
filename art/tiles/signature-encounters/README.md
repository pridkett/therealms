# Signature encounter kit

Each tile occupies one 32 × 32 square. The four floor and wall palettes
distinguish the tannery, archive, ferry fort and castle. The ground seams end
on tile edges so repeated rooms remain readable at native resolution.

| Figure or feature | Native cues |
| --- | --- |
| Vat troll | Broad olive shoulders and heavy forearms. Its fall becomes a low horizontal silhouette. A kneeling frame precedes the standing frame on the later rise. |
| Index apparition | Tall blue-green silhouette with a broken hem and two pale eyes. Its fallen form disperses into separated wisps. |
| Bellwater watch | Slate armor, a warm shield and upright spear. After defeat the shield and spear lie across the square. |
| Sunbreak dragon | Low rust-red body, a high sail and warm underside. The breath posture raises the neck and opens the jaw. Orange marking also shows the threatened floor during reduced motion. |
| Library and ferry fixtures | A filled shelf and open tan ledger distinguish the archive interactions. The ferry lever uses a diagonal handle. Vertical iron bars mark the lowered portcullis. |
| Window recess | Blue glazing, a pale stone edge and a deep shadow mark one protected walking square. |

The original atlas follows the room specifications in
[DESIGN.md](../../../DESIGN.md). The painted tiles in [art/bestiary/sites/signature](../../bestiary/sites/signature/) now draw this room; [tiles.json](../../bestiary/sites/signature/tiles.json) maps each key below to its painted cells. This 32-pixel atlas keeps only the layout, the focus and threat marks, and a fallback for keys without painted art. It is no longer redrawn by script. The creatures now come from their painted sheets in
[art/bestiary/creatures](../../bestiary/creatures/), and the watch is dressed
like the heroes. The renderer uses
the existing founder and civilian assets for the party and rescued figures.
