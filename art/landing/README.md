# The Realms landing screen

The [1586 × 992 master](../references/realms-landing-v1.png) is an original
landscape commissioned with OpenAI ImageGen on December 9, 2026. It shows a
caravan approaching a walled river city by way of a ruined aqueduct and stone
causeway. The master is text-free for reuse in another crop or treatment.

The [wordmark](wordmark.png) is a separate transparent layer. It sets the
exact title “The Realms” in Cinzel Semibold with gold lettering, a dark
outline, and ornamental rules. Cinzel is by Natanael Gama and distributed
under the SIL Open Font License 1.1. The repository ships the rendered
lettering. [Cinzel source and license](https://github.com/google/fonts/tree/main/ofl/cinzel).

The embedded [544 × 340 landscape](landscape.png) is an indexed PNG prepared
for a compact Kitty transfer. To rebuild it with ImageMagick and pngquant, run
this command from this directory.

```sh
magick ../references/realms-landing-v1.png -resize '544x340!' -strip png:- |
  pngquant --speed 1 --force --output landscape.png 232 -
```

The normal BBS door layers the landscape and transparent wordmark at runtime
and uploads the result as one Kitty image. This preserves the sky under the
transparent lettering in Renegade, where a second placement owns the cells it
covers. Live terminal controls sit over the lower foreground and their cell
bounds also define the clickable areas.
Press any key to advance to the ruler picker. A is reserved for administration
and opens it only for an authorized operator. Click Return to BBS on the title
or press Q in the ruler picker to leave the door.

## Generation prompt

```text
Use case: stylized-concept
Asset type: original text-free title landscape for The Realms, a fantasy roleplaying BBS door.
Scene/backdrop: A panoramic highland valley crossed by a winding silver river. A worn stone causeway links the foothills to a far walled city with layered pale limestone flood defenses, steep tiled roofs, inhabited towers and small amber windows. A ruined aqueduct crosses a nearer gorge. Distant ridges stack against a freshly lit sky. Use a tiny, quiet foreground caravan on a winding road and the tiny city roofs against vast cliffs to establish immense scale.
Composition/framing: Wide landscape around 16:10. Frame through dark pine and rock along the lower corners. Put the distant citadel and its towers right of center in the middle half. Preserve a continuous, dark, simple cloud mass across the top quarter, including the upper center, as clear space for a separate golden wordmark. Keep the lowest 15 percent in simple underlit rock and pine shapes as a quiet area for separate buttons. The silver river, roadway and sunlight lead the eye across the middle strip so the most interesting scene remains visible when small.
Style/medium: Painted 1990s fantasy RPG illustration in fine hand-placed pixel clusters, 24-bit color with crisp contour accents, large readable forms and deliberate texture. Sophisticated painterly color separation, distinctive connected forms at 600 pixels wide. Deep pine greens, blue slate and plum clouds, pale sandstone, copper roof accents, a narrow opening of warm morning light.
Constraints: An original location and ornamental structure. No text, letters, number shapes, logo, interface, frame, borders, watermark, modern objects, glossy 3D look, photographic detail, or uniform pixel-grid filter.
```
