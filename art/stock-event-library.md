# Shop, treasure and campaign art

The [catalog](stock-event-library.json) records each full-resolution master, its source art and exact generation brief. The stock masters keep the outline and material landmarks readable for shop, loot, and held or worn derivatives. The campaign plates each show one event with a quiet caption area.

## Stock

| Group | Shape and material landmarks |
| --- | --- |
| Edged and pole weapons | The broad short dagger and long straight sword have different blade lengths and guards. The pike has a long ash shaft and a compact leaf tip. |
| Bow and focus | The shortbow leaves clear air between the limbs and string. The focus staff keeps its slim wood shaft and small aqua crystal. |
| Shield and armor | The round plank shield shows one iron boss. Soft stitched leather, looped mail and hard overlapping plate use distinct edge shapes and surfaces. |
| Drinks | The potion is a green round glass bottle with a narrow neck and corded cork. Ale uses a stout oak vessel, visible handle and pale foam. |
| Treasure | The oak chest has a partially open lid, iron straps and a brass latch. Keep coins within the open silhouette. |
| Millwright's hook | The squared open crook, blunt steel tip, two brass collars and short oak handle with an iron ring identify it at a glance. |

Compare the [isolated millwright's hook](references/stock-event/items/millwright-hook-v1.png) with its [compact shop view](references/stock-event/compact/millwright-hook-shop-v1.png). The shop commission uses the isolated master and retains its open hook, collars and ring. Both are references for the `millwright-hook` gameplay item. The catalog also records matching founder item IDs where defined.

## Campaign plates

| Event | Beat at compact size |
| --- | --- |
| [Level gained](references/stock-event/compact/level-up-v1.png) | An instructor pins a rank clasp onto an equipped adventurer in the training guild. |
| [Hero died](references/stock-event/compact/hero-died-v1.png) | A folded cloak and sheathed weapon lie on a candlelit memorial. |
| [Hero recruited](references/stock-event/compact/hero-recruited-v1.png) | A new recruit shakes hands at a threshold with a packed travel satchel. |
| [Outpost founded](references/stock-event/compact/outpost-founded-v1.png) | A mallet drives the first stakes into bare riverside earth. |
| [Outpost grown](references/stock-event/compact/outpost-grown-v1.png) | The same clearing has roofed buildings and workers raising a gate beam. |
| [City under siege](references/stock-event/compact/city-under-siege-v1.png) | A defender seizes the rope beneath a hanging bronze bell and an upright gate. |
| [City razed](references/stock-event/compact/city-razed-v1.png) | The gate has collapsed and the same bell lies askew in ashes. |
| [Quest completed](references/stock-event/compact/quest-completed-v1.png) | Both engineers return safely through the open Westgate loading doors. |

The founding and growth plates share the river, tree and pale cliffs. The siege and razing plates share the same bell, rope, gate and street. The [32-pixel unconscious marker](references/stock-event/unconscious-marker-v1.png) keeps the fallen hero visible on their combat square. The memorial plate depicts the death outcome through objects and a candlelit place of remembrance.

The compact event plates and shop view are 320 × 200. `caption_rect` is the inset `(x, y, width, height)` in compact pixels. Draw localized labels above the art in that area with the renderer's normal contrast backing. Keep equipment and visible action cues clear of the text.

The masters come from built-in ImageGen, apart from the hand-drawn comparison marker. Recreate the compact exports with ImageMagick and the marker with Python 3 and Pillow.

```sh
for master in art/references/stock-event/events/*.png art/references/stock-event/shop/*.png; do
  magick "$master" -filter point -resize '320x200!' -alpha off -strip "art/references/stock-event/compact/${master##*/}"
done
python3 art/references/stock-event/draw-unconscious.py
```
