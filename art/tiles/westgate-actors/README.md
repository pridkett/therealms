# Westgate tactical actors

The [32-pixel RGBA atlas](pieces.png) uses the row-major order in [`pieces.json`](pieces.json). Take each frame's `layers` in order and alpha-composite them at the origin of the actor's square. Anchors are zero-based pixels in that square. The pieces face right. To mirror one, mirror the layers together and transform anchor x coordinates with `31 − x`. All pieces fit one square.

| Actor | Frame keys |
| --- | --- |
| Thief | `thief-idle`, `thief-dagger`, `thief-bow` |
| Fighter, cleric, wizard | `fighter-sword`, `cleric-mace`, `wizard-staff` |
| Engineer | `worker` |
| Reed slinger | `reed-slinger-0`, `reed-slinger-1`, and the matching `-windup` frames |
| Silt runner | `silt-runner-idle`, `silt-runner-tell` |
| Mooring drake | `mooring-drake-idle`, `mooring-drake-rise-1` through `mooring-drake-rise-3`, `mooring-drake-windup-1`, `mooring-drake-windup-2` |

Select the thief's frame from the held weapon. The dagger and bow layers fit their listed poses and the hand layers cover each grip. Preserve the low bit of a slinger's appearance seed for both idle and wind-up. Variant 0 has the pointed reed hood and teal jacket. Variant 1 has the low round cap and russet jacket. The pouch remains separate in both variants, and the actor displays the equipped sling in either costume.

`fighter.shield` is an off-hand equipment layer with its grip at (9, 18). Founders equipped with a shield compose it over the body while the main-hand weapon stays visible. The [Westgate skin contract](../../westgate-skins.md) describes how to replace a layer and preserve individual dye choices.

The drake rises in three frames. Its two-frame shove wind-up lifts the shoulder plates and straightens the chain. Use `animations.mooring-drake-shove.still` for reduced motion and [the room kit's threat outline](../westgate-pump-house/README.md) on the affected square. The runner's tell tightens its stance and dips its head toward the flank. The [native-size sheet](review.png) compares the party, slinger variants, runner poses and drake frames over stone and boards.

In the door, preview a thief in the founder editor, switch between Dagger and lock tools and Shortbow and lock tools, then preview the same thief again. Field five or six adventurers to see both slinger costumes in a single encounter. In Westgate, `M` toggles reduced motion. A pending shove shows the raised shoulders, taut chain and marked destination when you reopen the encounter.

The [halfling thief](../../references/halfling-thief-v1.png) and the [three bestiary masters](../../../ART-DIRECTION.md#westgate-pump-house-creatures) guided the hand-drawn pixel shapes. The [encounter portrait source record](portraits/provenance.json) identifies each full-resolution ImageGen illustration, its prompts, its input references and its 320 × 200 export. The compact portraits are [mooring drake](portraits/mooring-drake-v1.png), [reed slinger](portraits/reed-slinger-v1.png) and [silt runner](portraits/silt-runner-v1.png).

Rebuild the atlas, manifest and review sheet with Python 3 and Pillow.

```sh
python3 art/tiles/westgate-actors/draw.py
```

The portrait exports use an ImageMagick nearest-neighbor resize to the full 320 × 200 frame.

```sh
for master in art/tiles/westgate-actors/portraits/masters/*.png; do
  magick "$master" -filter point -resize '320x200!' -alpha off -strip "${master%/masters/*}/${master##*/}"
done
```
