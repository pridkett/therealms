# Roadside ambush

The three text-free masters were created with the built-in ImageGen tool.
Build the Kitty derivatives with `bash art/tiles/roadside-ambush/build.sh`
and ImageMagick 7.

| Master | Art brief |
| --- | --- |
| [Arrival](masters/arrival.png) | An overhead-lit woodland road, an amber brush runner with a hooked tail in the foreground, and a taller slate-blue ridge runner with silver plates blocking the trail. Hand-painted fantasy illustration with landscape framing and clear creature silhouettes. |
| [Runners](masters/runners.png) | True-alpha four-cell tactics atlas. Left is the squat amber brush runner and right the taller slate-and-silver ridge runner. The upper row stands alert and the lower row lies flat with closed eyes. Clean silhouettes must survive at 32 pixels. |
| [Terrain](masters/terrain.png) | Four muted turf, trail, leaf, and clover surfaces. Four low cover pieces are limestone, slate, fern-covered rocks, and a fallen log. Four dark walls show pine, fir, oak, and birch or bramble cover. Every swatch uses warm northwest light and leaves contrast for actors. |

The runners appear at 128 pixels in the sprite atlas. Their paws share a
baseline. The ambush uses coordinate-derived terrain variants while the
worker's floor, cover, wall, and exit properties determine movement. The
two western exits use a pale arrow over the grass.
