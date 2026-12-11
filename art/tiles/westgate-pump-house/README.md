# Westgate pump-house room kit

Draw the party map at 32 pixels per square. The wet boards, pale limestone, dark oak joinery, blue water and brass fixtures follow the [Westgate pump-house reference](../../references/river-ward-pump-house-v1.png). The [terrain grid and layer placements](room.json) follow the one-based coordinates of the [expedition layout](../../../PUMP-HOUSE.md#site-layout-and-objectives).

The [RGBA atlas](tiles.png) contains 24 tiles in eight columns. `atlas_tiles` gives the order from left to right and top to bottom. Compose ground, decals, fixtures, foreground cover and target outlines in that order. The west doorway uses the same jamb under either door leaf. Gaps in the gallery rail line up with the bridge and the later crossing.

| Review | Read at native pixels |
| --- | --- |
| [Initial room](room-initial.png) | Enter through the two open loading doors at the west edge or the two north stairs. Cross the channel along the warmer bridge boards in column 5. The jamb leaves the west openings clear. |
| [Drained room](room-drained.png) | The same bridge remains. The six exposed stone tiles in columns 10–12 join the banks. The winch crank turns and the pin moves clear of its socket. |
| [Fixture states](fixture-states.png) | Read each column from top to bottom. The door opens or shuts against one jamb, the pin lifts out, the winch handle rotates and water gives way to stone. The last column shows the threat corners over dry floor. |

The interaction focus uses open brackets. The threat uses filled triangles. Both have contrasting edges and leave the fixture center visible. The closed door in the state sample is an alternate leaf for the shared jamb. The loading doors start open in both room previews.

The bollard at (6, 7) and bins at (12, 9) and (13, 9) are art staging choices near the bridge and south-bank engineers. The pin, winch and locker use the expedition's specified positions. Terrain passability in the manifest describes the floor. The scenario assigns fixture footprints, occupants and tactical cover.

The painted tiles in [art/bestiary/sites/pump-house](../../bestiary/sites/pump-house/) now draw this room; [tiles.json](../../bestiary/sites/pump-house/tiles.json) maps each key below to its painted cells. This 32-pixel atlas keeps only the layout, the focus and threat marks, and a fallback for keys without painted art. It is no longer redrawn by script.
