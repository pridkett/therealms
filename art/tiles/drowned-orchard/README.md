# Drowned Orchard artwork

The 32-pixel atlas uses the order in [room.json](room.json). Wet grass and
hedgerows flank the muddy channel. Timber marks the keeper’s crossing and pale
rubble marks the blocked maintenance stair. The spillway lever changes angle
when opened. The orchard keeper, pruners, and boar each fit one square.

The painted tiles in [art/bestiary/sites/drowned-orchard](../../bestiary/sites/drowned-orchard/) now draw this room; [tiles.json](../../bestiary/sites/drowned-orchard/tiles.json) maps each key below to its painted cells. This 32-pixel atlas keeps only the layout, the focus and threat marks, and a fallback for keys without painted art. It is no longer redrawn by script.
The arrival picture was generated with the built-in ImageGen tool for The Realms.
The [master](../../references/drowned-orchard-v1.png) is 1586 × 992. The runtime
PNG uses nearest-neighbor reduction to 320 × 200.

## ImageGen prompt

> Use case: illustration-story. Create new original landscape pixel-art entry illustration for The Realms RPG. Wide image in about an 8:5 ratio, designed to read at 320 by 200 after nearest-neighbor reduction. The Drowned Orchard is a modest medieval hillside pear orchard after a dyke breach. View from the western bank on a rainy late spring morning. Rows of slender bent trees with green leaf clumps and a few ivory blossoms are interrupted by a muddy, steady flood in the middle ground. The nearer southern crossing is a dark, blocked stone maintenance stair, visibly choked with pale fallen limbs and gray rocks. A raised timber footbridge is visible farther away by a weathered keeper’s cottage with three little pale high-water chalk strokes at the stone doorway. On the far bank, a plain wooden hand lever over a stone spillway shines slightly with wet highlights. Cluster the important silhouettes around the center and leave some breathing room near the frame edge. Moss green, willow gray, olive brown, muted rainy teal and a few warm dots of old brass. Hard-edged clustered pixel-art surfaces with selective outlines and little dithering, evoking an original 1990s fantasy RPG environmental illustration. No characters, no lettering, no border, no interface, no fog that obscures the crossings. Create a finished expressive landscape illustration that reads across the full crop.
