# The Realms art direction

Start with one subject per reference image. A halfling thief establishes proportions, stance and costume. A pump house establishes how Westgate builders join timber to stone above the flood line. A later artist can draw a second thief or a whole river settlement from those decisions. Keep the full-resolution master. Give it enough detail that another artist can tell how the cloak fastens, how the wheel is mounted, or where the timber picks up water stains. Those decisions give portraits, illustrations, sprites and later generations a common source.

The [catalog](art/catalog.json) is a queue of subjects and example commissions. The [pump-house expedition](PUMP-HOUSE.md) supplies a scene where the art has to work together. The [service contract](SERVICE.md#what-a-content-artist-delivers) defines what ships in a content pack.

The first two candidates are the [halfling thief](art/references/halfling-thief-v1.png) and [Westgate river-ward pump house](art/references/river-ward-pump-house-v1.png). Their original generation prompts, dimensions and review notes are in the catalog under `pilot_jobs`.

## What a picture from The Realms looks like

Aim for the moment an encounter illustration in a 1990s computer RPG made you pause before choosing Fight or Parley. Give the creature weight, something to stand on in the encounter painting, and a pose that suggests what it might do. The tactical piece should feel like the creature that just stepped out of that picture.

Paint in 24-bit sRGB. Build shapes with contiguous clusters of hard-edged pixels, reserve isolated bright pixels for small highlights, and simplify detail as it recedes. A polished blade catches a short, sharp highlight. Wool has broad, quiet planes. Water picks up the color of its banks. Use the full spectrum across the world. Spring floodwater can be bottle green under a red mill roof, a limestone crypt can catch violet twilight, and a sunlit army can cross fields of yellow flax. Choose colors for the subject and light in each place. A single orange-and-teal grade would erase those differences.

Light reusable pieces from the upper left. Keep colored shadows attached to the form and ground shadows on their own layer where required. Establish the pose with large shapes before painting buckles, scales or embroidery. Use selective outlines where similar values meet. Avoid photographic textures, smooth 3D highlights, blur used to suggest depth, and a pixel filter applied over a detailed painting. Leave captions, borders, faction colors, targeting marks and lettering to the renderer. An encounter painting can use dramatic local lighting because it owns the whole scene.

## Reviewing a reference

Review the master at its authored size and alongside references from the same family. Can another artist depict the same subject from a fresh angle and preserve its proportions, colors, materials and construction? For the pump house, distinguish features of this particular mill, such as its blue wheel, from features another Westgate building might share, such as braced timber on pale flood piers. Record that distinction with the image so an agent can tell which details to carry forward.

A later commission can scale down the master, crop it, composite it with other art, or use it to guide a new rendering. Choose the method for that use. Fine moss and chipped paint can enrich a town illustration. At hex scale the same pump house might be recognizable from its red roof and blue wheel alone. Keep every size-specific edit in a derivative file.

## Reviewing a gameplay asset at its display size

| Surface | Camera and scale | Readability test |
| --- | --- | --- |
| Encounter introduction | Landscape illustration composed for 320 × 200 logical pixels. Show the creature in its habitat. | The distinguishing feature survives the crop. A still communicates the encounter before the first command. |
| Party battlefield | Overhead square terrain with side-on or slightly turned figures. Use a 32 × 32 logical tile and foot registration. Paint player icons at 128 × 128 and composite at the displayed tile size. | Recognize the particular thief, their readied weapon, the occupied square and an adjacent target on stone and grass. |
| Army battlefield | Pull back. A stand of spears occupies a tile, as does a single hero. A copse can cover ground that one tactical tree would fill at party scale. | Infantry, hero, wagon, ford and impassable bank read at playing size. Hero identity survives the scale change. |
| Regional map | Painted 24-bit hexes with dimensional woodland, ridges, and civic skylines. Roads and waterways meet at shared edge midpoints. | Follow a road across adjacent hexes. Identify a town, outpost, temple, and gold encounter marker at both zoom levels. |
| Dungeon exploration | Illustrated eye-level view into the same space represented on the tactical grid. Reuse materials, fixtures and states. | An open sluice, a barred doorway and a dry walkway agree with the battle view. |
| Town and shop | Slightly elevated building vignette or composed street. Give stock its own close, clean inventory view. | Identify the inn by its entrance and hanging sign, the armorer by its open forge, the temple by its sanctuary. |
| Event illustration | Compose a quiet area for a separate caption. Use a specific action and a strong silhouette. | The still distinguishes founding stakes going into fresh earth from a new gate being raised around an established outpost. |

The graphical door uses Kitty. Test the compact 640 × 384 layout as well as an integer enlargement. Give the cursor, AP preview and area-of-effect boundary room over busy terrain. Keep hazardous squares distinguishable by shape when a spell crosses an ally. Test the same selection with mouse and arrow keys. Static cues must survive a redraw, reduced motion and a client reconnect.

## Heroes and creatures

Build an ancestry reference for each female and male presentation, including human, elf, dwarf, tiefling, half-elf, half-orc and halfling. Give characters within each ancestry varied faces, hair, complexions and builds. Show both presentations in the same working kit. Start the tactical fit trials with human, elf, dwarf and halfling per the adventuring spec. A short figure changes the blade's grip height. Horns need a hood opening. Those are reasons to commission fitted layers. A new dye color is a material mask on an existing garment.

Give each base class a costume landmark that also works when the weapon changes. A ranger can have a split trail cloak, a bard a short performance jacket, a thief a distinctive hood. A specialist keeps recognizable features of the adventurer who joined the guild. An illusionist could add a split mantle that repeats their silhouette in motion. A dark cleric could retain their vestments and replace the healer's stole with a rigid devotional collar. These are artist briefs. Enabled classes and schools come from the rules pack.

The [hero reference library](art/hero-library.md) pairs the ancestry and working kits, and records the related school treatments and pose handoff.

One creature needs a body reference, an encounter illustration and a tactical family. Record habitat, outline, signature motion, size and visible equipment. For three undead seen in a dark passage, a skeleton has open space between ribs and limbs, a ghoul leads with low reaching hands, and a wraith trails a broken lower edge. They should read before the player sees a name. A troll's first illustration can suggest heavy, knotted flesh. Save the first unmistakable regrowth cue for when it actually happens.

For a kobold troop, author compatible headwear, trousers, belt and grip layers. Pick the appearance once per individual and persist it. If a slinger drops a sling, its hand must have shown a sling. Keep an actual equipped weapon authoritative even when the player changes a dye, cloak or face. Dragons deserve distinct skulls, body mass, wing edges and postures across lineages. A young river hunter and an ancient heavy-bodied dragon need distinct outlines as well as different colors. For large creatures, declare the rules footprint separately from decorative overhang and check adjacent squares under the cursor.

Use habitat, creature type and group role to find gaps in the bestiary. The Monster Manual index supplies examples across those dimensions. Record the source and permitted use for each shipped definition and create original artwork. A named request such as displacer beast belongs in the concept backlog while the pack author establishes a usable basis for the release entry. Treat published illustrations as research material. [Monster Manual index](https://www.dndbeyond.com/sources/dnd/mm-2024) · [System Reference Document 5.2.1](https://media.dndbeyond.com/compendium-images/srd/5.2/SRD_CC_v5.2.1.pdf)

### Westgate pump-house creatures

The [pump-house expedition](PUMP-HOUSE.md#first-opponents) has three original body references. The drake has high shoulders over a low jaw, the slinger stands upright with a hanging sling, and the runner keeps its broad paws under a low body and hooked tail. Keep those shapes distinct when all three appear over wet stone.

| Reference | Habitat and recognition | Individual variation |
| --- | --- | --- |
| [Mooring drake](art/references/mooring-drake-v1.png) | Sleeps under river gates. A broad jaw, paddle tail and pale shoulder plates interrupt the silhouette. A worn iron collar carries the heavy mooring chain. | Vary algae, scars and scale tones. Keep the three rising shoulder plates and visible chain on the Westgate individual. |
| [Reed slinger](art/references/reed-slinger-v1.png) | Scavenges wet storehouses and takes cover on raised walks. A lean crouch, tall woven hood, hip pouch and two sling cords identify the figure. | Vary faces, skin tones, hood weave and patched garments. Keep the pouch and the sling visible when equipped. |
| [Silt runner](art/references/silt-runner-v1.png) | Hunts the muddy banks in packs. The low wedge muzzle, coiled haunches, webbed paws and hook at the end of the thin tail give it a different profile from the drake. | Vary coat tone, cheek markings and crest tufts. Retain the low profile and splayed feet. |

Use the catalog's encounter briefs to place the drake by the sluice, the slinger on the gallery and the runner near a dark bridge approach. Show the chain drawing taut, the slinger bringing the cradle clear of its body, and the runner crouching before it darts past a guard. Carry readable stills of those cues into the motion-reduced view.

## Places, objects and events

Develop regional building kits around local materials and construction. Westgate's river ward uses flood piers, timber braces and a visible high-water mark. Upland settlements can use low slate roofs, dry stone and deep doorways. A hot river plain can have sun-baked courtyard walls, shaded arcades and glazed tiles. For each inhabited style, start with three different house plans, such as a narrow street house, a cottage with a work yard and an attached pair. Then vary roof repairs, shutters, gardens and occupancy. A street of recolored copies will still look like one house. Reuse the civic buildings' common joints, roof pitch and stonework to make each street belong to the same town.

### Westgate River Ward and Upland Slate

Westgate's raised oak sills sit on battered limestone flood piers. Whitewashed infill fits between diagonal braces. Steep red clay roofs shed rain, and olive water staining belongs low on the stone. The Upland Slate inn sets a different construction pattern. A continuous foundation supports thick dry-stone walls with corner stones, heavy lintels and deep entrances. A low slate roof keeps the building close to the ridge.

| Reference | Plan and identifying detail |
| --- | --- |
| [Westgate street house](art/references/river-ward-street-house-v1.png) | One narrow bay runs deep from the lane. A tall front gable stacks a shuttered window over a single stepped entrance. |
| [Westgate fisher's cottage](art/references/river-ward-fishers-cottage-v1.png) | One broad story lies under a ridge running along the front. An eave shelters the work porch, with net loops and a drying rack at one end. |
| [Westgate attached houses](art/references/river-ward-attached-houses-v1.png) | Two households fill a double lot. A pale stone firebreak parts the uneven gables, and each household has its own stair and door. |
| [Westgate pump house](art/references/river-ward-pump-house-v1.png) | This civic waterworks puts a blue sluice wheel and brass winch beside the main bay. Keep those fittings with the pump house. |
| [Upland Slate inn](art/references/upland-slate-inn-v1.png) | A broad, low building has a stone bench in the sheltered doorway and a horseshoe above the inn entrance. |

Use these features for settlement silhouettes at each stage.

| Stage | Westgate River Ward | Upland Slate |
| --- | --- | --- |
| Outpost | Raised storehouse and two separate steep-roof dwellings near a timber landing. | Low dry-stone store and two compact dwellings around a sheltered yard. |
| Town | Joined street houses, a market shelter on piers and a civic waterworks at the bank. | Slate-roofed rows on broad stone terraces, with an inn and walled market court at the lane junction. |
| City | A stone quay ties together several red-roof wards, market sheds and a high floodgate. | Stone retaining walls support multiple terraces, with a civic hall widening the low roofline. |
| Citadel | A raised masonry gate and lookout over the quay shelter red-roofed inner ranges. | A broad stepped gate and low, thick-walled towers follow the ridge above clustered slate roofs. |

The PNGs are full-resolution generation references. Derive separate regional map markers and settlement illustrations once their scale and camera are known.

### Settlement growth and map layers

Derive settlement growth from construction. An outpost gains storage and dwellings before the town earns a market or fortified skyline. Keep occupation banners, siege works, smoke and razing damage separate so an occupied half-burned town can change hands without springing back to life. Give each razing stage a permanent visible loss, such as a missing roof or collapsed gate. A razed site retains its terrain.

Build floor, fixture, decal and foreground cover as independent party-map layers. Author a door open and shut on the same jamb. Give torch flame and spill separate overlays. In army art, design both banks of the ford and its approaches as one crossing specification. On the world map, number the six hex edges clockwise from a documented first edge in the pack. Neighboring bits must agree at the shared edge. Test ends, bends, junctions, confluences, coastlines and road-over-water crossings. Rotate geometry where possible, then restore the lighting direction. A seamless texture still needs a legal crossing under the rules.

Paint the overland chart as a miniature landscape with full sRGB color,
directional lighting, and soft atmospheric fog. Group foliage, rock faces,
and roof planes into strong silhouettes for Survey scale. Use matching grass
at the hex edges and four distinct interior swatches per base terrain.
Carry ridges, forests, hills, fields, and wetlands across matching edges.
Paint shared water as a continuous surface and follow the authored channel
for rivers. Let a connected feature run up to the fog where it continues
beyond the survey. Vary road curves and surfaces while preserving their
mouths at shared edge midpoints. Use a muted bevel for hex selection and
keep movement, potential sites, and encounter markers legible over the art.
[Westgate chart sources and build notes](art/tiles/regional-terrain/PAINTED.md)

The [three terrain reference kits](art/tiles/TERRAIN.md) show the pump-house floor and props, regional hex joins, and army-scale crossings and terrain.

### Stock and event illustrations

For items, start from a recognizable object. The millwright's hook has a broad crook for reaching across a railing. Preserve it in the shop illustration, loot icon and miniature held layer. Express a socket or enchantment through a change on the object, such as wire winding around its grip, with a second shape cue at small sizes. Keep effect previews and critical weapon edges visible over ornamental light.

Commission separate event images for level gained, death, recruitment, outpost founded, outpost grown, city under siege, city razed and quest completed. Use a seized bell rope for a siege and a fallen bell in the ashes for its aftermath. A death plate should stay distinct from the unconscious combat marker. Draw the caption and localized event details over the finished plate at runtime.

The [stock and campaign art library](art/stock-event-library.md) records the item masters, millwright's hook shop view, eight campaign plates and caption-safe rectangles.

## From a concept to a layer that fits

1. **Commission the reference.** Select one catalog subject, use a stable job ID, name the intended use and attach the approved references by ID and revision. Write what must stay recognizable and what the artist may vary. Request a single subject per PNG with generous margin. Use real alpha for isolated objects and a complete painted background for scenes.
2. **Build the first derivative.** For a tactical actor, draw the pose at playing resolution. Record tile origin at the top left, foot and both hand anchors in logical pixels, facing and draw order for each pose. Give every swappable layer the same canvas and origin. Example idle trial on a 32 × 32 halfling canvas could put the foot at (16, 29) and the dagger grip at (22, 17). Measure and record the approved pose's actual points. Equipment binds to the grip and uses the pose-specific overlap order.
3. **Prove compatibility.** Render the near hand around the grip, check alpha edges on dark water and pale stone, and swap the dagger for a bow that uses both hands and a different pose. Repeat with cloak and shield. Mark a concept eligible for direct compositing only after checking scale, pivot, lighting and occlusion against its intended neighbors. Otherwise use the picture as a generation or drawing reference.
4. **Add motion selectively.** Author the key still first. For the pump-house drake, keep its three-frame rise and two-frame shove wind-up registered to the body. Show rising shoulder plates and a taut chain in the still wind-up. Reuse unchanged terrain and body pixels so the torch can flicker without the floor crawling. Store frame durations and a static frame for each state. Game timing comes from the encounter.
5. **Record the result.** Save the PNG, source or generation brief, input revisions, authoring tool, usage basis, role, dimensions and review status. Runtime derivatives additionally declare footprint, anchors, compatible poses, layers and any frame durations. The release manifest maps stable gameplay IDs to accepted artwork and a revision. A replacement can then travel in a content pack.

### First commissions

| Stage | Deliverables | Evidence to proceed |
| --- | --- | --- |
| Style trial | One halfling thief and one Westgate pump house as independent references. | Compare both masters at full size for light, color and treatment of materials. Record the features a later artist should preserve. |
| Playable room | Thief with two weapons, fighter, cleric, wizard, workers, mooring drake, reed slinger, silt runner, wet stone, walkways, doors, pin, winch and hook. Include the drake introduction and the ward on the regional map. | Play the pump house at compact size. Find the locking pin, distinguish the slingers, preview a spell over an ally and recognize the drake's shove with motion disabled. |
| Reuse trial | A second house, an orchard site using the same fixtures, an army ford with hero and spearmen, a kobold troop with varied kit, and a specialist using an existing hero body. | The orchard looks like another place, both kobolds carry their real weapons, the hero reads amid the army, and a school outfit fits its original grips. |
| Expansion | Pull the next biome, settlement style, monster families and event plates from upcoming missions. | Each new enemy has both a usable combat family and an introduction. Each new region supports its actual travel and battle transitions. |

An agent can take a single entry in the catalog's `next_jobs`, resolve its input file or reference IDs, and deliver just that job. Use a filename such as `art/references/halfling-thief-v1.png` for an independent reference and a new revision for a redraw. Carry forward the accepted reference revision when deriving assets. Review reference candidates at full size against the family’s visual decisions. Review gameplay derivatives in their intended view.
