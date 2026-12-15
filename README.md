# Painting the Realms atlas, sheet by sheet

The atlas seed (5664 x 4128, `therealms map guide --bare --grid=false
--size 5664x4128`) is cut into nine 2048 x 1536 sheets, `sheets/seed-RC.png`
(R = row, C = column, 0-2), overlapping their neighbours by 240 px.

Paint them in this order: 11 01 10 12 21 00 02 20 22 (centre, edges,
corners). For each sheet:

1. `uv run kit/atlas_sheets.py prepare sheets RC` writes
   `sheets/input-RC.png`: the seed sheet with any overlap that a painted
   neighbour already covers pasted in.
2. mediagen `image_edit` with that input as the only image, the prompt in
   `kit/prompt.txt`, model `openai/gpt-image-2.6-sunburst`, quality high,
   size 2048x1536, output png, n 2. Do not pass input_fidelity.
3. Keep the take that best keeps the layout (coasts, rivers, roads, the
   black town squares each painted as a separate town, no frame or margin)
   and joins its painted neighbours. Save it as `sheets/painted-RC.png`
   and the raw takes as `takes/RC-take-N.png`.

Then `uv run kit/atlas_sheets.py compose sheets atlas.png` feathers the
nine sheets into `atlas.png` and `atlas.webp`.

## What was painted

`kit/prompt.txt` alone was used for sheet 11 and for the rejected takes
01-take-1 and 01-take-2, which turned the grey mountains into sea. Every
other take adds the `all` text and the sheet's own text from
`kit/prompt-extra.json`.

Kept takes: 00-2, 01-4, 02-1, 10-2, 11-1, 12-2, 20-1, 21-1, 22-2.

## Touch-ups

Three details were repainted and blended in: the inland delta on the
eastern river (12/22), the shifted temple town (12) and the missing river
by Westgate (11). `touchups/` has the sketches and takes,
`kit/touchup-prompts.json` the prompts. `uv run kit/touchup.py` applies
them to the original sheets in `sheets/before-touchup/`; run compose after.
