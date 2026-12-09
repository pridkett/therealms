# Replace the Westgate artwork

Install an art skin through the private world-worker socket as the board's service account. The normal graphical door uses the installed skin when a new Westgate encounter starts. Bring the manifest and its PNG files to the same machine or container as the operator command.

```sh
therealms art install --world-id westgate --socket ./westgate/run/worker.sock \
  --manifest examples/art-packs/copper-river/manifest.json
therealms art status --world-id westgate --socket ./westgate/run/worker.sock
```

The [Copper River example](../examples/art-packs/copper-river/manifest.json) replaces wet boards, one slinger's idle and wind-up outfits, and both dyeable thief bodies. The worker archives a validated skin under an immutable revision in its SQLite database. A saved encounter reads the revision it began with, including after a new skin is installed or the worker restarts. Individual hero appearance and the equipped weapon remain part of the saved roster loadout, and each slinger keeps its saved appearance variant.

To use the built-in art for new scenes, select it on the same worker socket.

```sh
therealms art use-builtin --world-id westgate --socket ./westgate/run/worker.sock
```

Reinstall the original manifest to make its existing revision active again. Publish a new version when changing a skin's files or metadata. Invalid files or changed contents under an installed namespace/version produce an error while the current revision stays active. The SQLite backup includes the active selection and the archived replacements.

When the board hosts several realms, use that realm's world ID and worker socket. Each realm keeps its active encounter art in its own database, so installing Copper River in one realm leaves other realms' art selections as they were. The skin controls Westgate encounter assets. The title and other shared menus use their bundled illustrations.

## Author a skin

Use `realms.westgate-art.v1`, a lowercase namespace and a `major.minor.patch` version. List a stable artwork ID, relative PNG path, origin and permitted use per entry. The asset paths are relative to the manifest directory. Use the frame specifications in the artist's source kits.

| Prefix | Size | ID suffix |
| --- | --- | --- |
| `room.` | 32 × 32 | Tile ID in the [room atlas](tiles/westgate-pump-house/room.json), such as `wet-boards` or `winch-turned` |
| `actor.` | 32 × 32 | Layer ID in the [actor atlas](tiles/westgate-actors/pieces.json), such as `reed-slinger.clothes.0.idle` or `fighter.shield` |
| `portrait.` | 320 × 200 | Creature ID in the actor atlas portraits, such as `mooring-drake` |

Supply opaque pixels across terrain bases. Keep the actor origin, canvas and grip coordinates from the existing layer. To replace a dyeable founder body, list its visible cloth swatches as `#rrggbb` values in `dye_colors`. The renderer recolors those pixels according to the adventurer's selected palette before drawing the registered weapon and hands. Replace every pose of the same costume when its appearance changes. The example provides both slinger poses and both thief bodies to demonstrate the pattern.

The worker checks the declared IDs, dimensions, required grip pixels, visible dye swatches and provenance before activating the skin. Each PNG may carry up to 512 KiB, with up to 4 MiB of PNG payload in one skin. Unlisted IDs use their built-in art. Review custom art at the playing size to check the visible weapon, stance and warning silhouette.

For a local review, enter one Westgate encounter first, install Copper River, then enter from another ruler. Compare the boards and costumes in both encounters, then reconnect each ruler. The initial encounter keeps its earlier art and the other displays Copper River, with the same equipped items and individual appearance on every reconnect.
