# World service, door graphics and content packs

These are proposed implementation contracts for the [first playable expedition](PUMP-HOUSE.md). The deliverable for this design pass is the contract. The acceptance run requires working software and two genuinely connected sessions.

## One world per board

Run a Go world worker for the installed BBS world. Both the graphical door and the authenticated MCP adapter submit game commands to it. Start with one SQLite database on local disk, foreign keys, transactions and a single authoritative writer per world. The worker owns the campaign clock and durable schedule. Read snapshots can serve several simultaneous players. Keep a world ID in every externally addressed object. Bind a ruler to the verified BBS owner at session acquisition.

| Durable records | Critical identity or invariant |
| --- | --- |
| Owner, ruler, controller session, allowance ledger | One active controller lease per ruler. One spendable movement balance and reroll balance per player, world and assigned board day. A session carries a lease generation. |
| Party, hero, reserve journey, royal pact | Each hero has one owner and one location. Record allegiance and temporary battle controller separately from ownership. |
| Region, discovered square, site revision, encounter | Private discoveries belong to the observing ruler. A battle pins content version, terrain state, roster, turn cursor, rolls, guard reserves and delayed effects. |
| Town, project, route, shipment, site claim | Stock is held in exactly one town, shipment or settled transfer. A shipment has an origin, route progress, last travel timestamp and average speed. An outpost has a unique site claim. |
| Item instance, custody, pending loot, enchantment investment | Each instance has one location and at most one owner at a time. A kill or chest claim can hold delivery pending. Custody, identity and rolled properties survive an ordinary trade. |
| Mission occurrence, participation, reward, deed | Each eligible ruler receives at most one completion per occurrence. Durable changes to the world carry their own effect key. Encounter XP has a single settlement for the locked roster. |
| Command receipt, visible event stream, alarm, mail outbox | A retried command returns the original result. Each scheduled effect can settle once. Notice creation commits with its cause and transport delivery can retry independently. |

For a mutation, resolve caller and session, look up the scoped command ID, check the target revision and legal costs, apply the change and append the result in one transaction. A duplicate from the same authorized scope and with the same payload returns the receipt even when the current revision has advanced. Reusing the ID for another payload returns a conflict. A superseded session can read its permitted recap and cannot authorize new moves. Publish visible events after commit. A subscription missed during restart can resume from the persisted cursor or obtain a fresh snapshot if its cursor has expired.

### Multiplayer deployment and Go boundaries

Ship the door client and world worker from the same Go module. The sysop starts one supervised worker per installed world as part of the default deployment. A door process connects locally as the verified player. Afterbaud’s MCP broker connects authenticated clients to the same worker. Both receive events from committed commands. Disconnecting the final client leaves the worker available for caravan arrivals, sieges and BBS mail. Use an in-process subscriber list for live delivery and the durable event cursor for recovery. SQLite is the authority for the initial single-host deployment. Introduce Redis only if a measured need for fan-out across multiple hosts justifies another service.

Keep tactical rules and campaign transitions in Go packages that take explicit state, a command, a clock and a source of dice. Put storage transactions, schedules and delivery retries behind the application service. Keep terminal rendering and MCP serialization in adapters. Test battle rules with deterministic rolls, deadlines with a controlled clock, transaction races against the real storage adapter, and migrations against a saved world. Exercise two door sessions and one MCP session observing the same winch. A retry after restarting the worker must still charge one action and dispatch one shipment.

| Component | Existing basis | Proposed shared work |
| --- | --- | --- |
| doorgames-common | Door launch context, session input, resize, mouse events, Kitty splash, TAP clip helpers and doormcp caller grants | Add connection-scoped image and placement lifetimes, scene damage redraw and an idempotent personal-mail client usable by an offline world worker. Keep the interfaces small enough for a second door to use without importing Realms rules. |
| Afterbaud | Launch-time Kitty capability, per-installation MCP integration and the BBS personal mailbox | Supply a board-authorized game-mail endpoint. Address by board and player ID, label the installed game as sender, acknowledge a durable message ID, and deduplicate repeat delivery by installation, event and recipient. Reuse the existing optional audio launch field. Add a capability provider for another transport when it can report the caller’s TAP support. |
| The Realms | Game-specific design | Own player state, battle rules, content, scene composition, event-to-sound mapping and who gets which notice when. Mission notices wait for rollover. Siege declarations use the existing immediate-notice design. |

Each game notice has a durable in-game entry. Its optional board copy goes to the recipient’s **Afterbaud personal mailbox**. An installation that offers Internet forwarding can apply its board policy after filing the local message. A door should be able to address the player without knowing an external email address.

### Who sends game mail

In Renegade main at 87026fb, the stored message author references a local user. The mailbox resolves the author’s alias, and a private reply normally addresses the original author. The local database-owner actor and the workload principals described for MCP serve other purposes. I found no first-class game sender in the personal mailbox. Game mail requires a sender that remains identifiable while every player is offline.

Proposed board feature: provision one non-login mail identity per installed door world. For example, display **The Realms** with a board-rendered **Game notice** label. A sysop with two installations can label them **The Realms — Westgate** and **The Realms — North Reach**. Keep a stable installation ID across display-name changes. Afterbaud derives sender identity from the authenticated installation on delivery. The request supplies a recipient, event ID, subject, format and body. A player name in the notice is the subject of the event and never overrides the From field. A siege could read “From The Realms” with subject “Westgate is under siege” and name the attacking ruler in the body.

Store user and installation senders as distinct author types. A database migration can retain the existing user author for old messages and add an installation-sender reference with an exactly-one-author constraint. Preserve sender identity for delivered messages after a game is uninstalled. Apply the same sender logic in the memory store, inbox headers, reader, unread counts, exports and search. Treat game notices as one-way in the first release. Hide Reply in the reader and reject reply attempts through other clients. Keep the recipient explicit on all private deliveries. In particular, an absent user-author ID must never turn a reply into a public post.

### Administering the door sender

Proposed Afterbaud sysop workflow: open **Doors → The Realms → Service identity**, create or select a board-managed non-login identity, give it the display name callers will see in their mailbox, enable personal-mail delivery and save the installation binding. Offer the same installation setup through the operator CLI and standard deployment configuration. Keep an existing sysop’s chosen binding on upgrade. Changing a display name preserves the identity ID. Disabling an identity takes effect for future sends and leaves its old messages readable.

Extend the door launch context with an optional service-identity descriptor containing the stable identity ID, display name, installation ID and allowed services. Pass the binding to the supervised world worker at startup as well, since a door session may end hours before rollover. The descriptor is safe to display and conveys no authority on its own. The worker calls Afterbaud over the board-managed service channel with its installation credential. Afterbaud verifies the binding at delivery and chooses the From identity. Neither a player MCP grant nor a sender ID copied out of a launch context can send board mail.

In **The Realms → Administration → Mail**, show the board, installation, resolved sender, delivery state, oldest pending notice and last successful acknowledgment. Offer **Check configuration**, **Send test to my Afterbaud mailbox** and **Retry pending**. Expose this diagnostic on the sysop CLI for a headless installation. A missing binding should say “BBS mail paused: assign a service identity to this installation in Afterbaud → Doors.” Distinguish disabled sender, wrong installation, missing mail permission and board unavailable. Surface a persistent operator alert on startup and on health transitions in the admin view and worker log. The alert must remain visible when mail itself is broken. Keep the game and its private Messages board working. After repair, recheck pending recipients’ preferences and resume eligible deliveries under their original event IDs.

### A small rich-mail format for Afterbaud

Add a message-body format with two initial values, `plain` and `markdown-lite-v1`. Existing messages and imports default to plain, preserving literal punctuation in old correspondence. Let a human composer opt into Markdown and preview the result. Let authenticated doors submit either format. Subjects and sender labels are always plain. Keep the format version and source body together, and derive styled and plain views from one parsed representation.

Start with paragraphs, **bold**, *italic*, unordered lists and inline code. For example, a siege notice can emphasize the town and put the earliest assault time and threatened route on two short lines. Use terminal styles where available, wrap to the reader’s actual width and reset styling at the message boundary. Provide a readable text projection for plain terminals, quotes, QWK and forwarded email. Limit the first version to these constructs. Display unsupported syntax literally. Treat HTML, control bytes and board-specific expansion codes as untrusted text throughout rendering. Escape player-supplied names when interpolating them into Markdown templates. Rich mail uses the ordinary BBS reader even for players whose terminal cannot enter the Kitty-only game.

Test one old plain message containing literal asterisks, one Markdown notice delivered twice with the same event ID, and one ordinary player whose alias is identical to the door’s display name. Verify From, private recipient, unread count, rendering at two widths, plain export and reply behavior. Losing the board acknowledgment must still produce one visible notice. Keep the door-send client in doorgames-common, the sender registry and Markdown rendering in Afterbaud, and game-specific wording and notification timing in The Realms.

### Player slots and MCP selection

A BBS account is the authenticated owner. A Realms player is a ruler within one installed world. The installation service identity is the sender of game mail. Keep these IDs in separate fields. The shared doormcp caller’s existing player ID denotes the BBS account at the Afterbaud boundary. The Realms issues its own stable ruler ID for each player and verifies the owner-to-ruler mapping on selection.

Model the relationship as one BBS account to zero or more Realms players per installed world. Store one record per ruler, with a stable ruler ID and an indexed owner reference. Creating the first, second or ten-thousandth ruler uses the same operation. Storage, grants, sessions and daily ledgers have no fixed per-owner player count. The door and MCP both page through the authorized roster in stable order.

The sysop can apply an optional creation limit as installation policy. Accept any nonnegative integer or an explicit uncapped value, with per-account overrides for designated users and an uncapped sysop default. For example, a board can allow three rulers per ordinary account. Enforce a finite limit atomically when adding a ruler. Lowering a limit preserves existing rulers, sessions and history and applies to future creation. Disabling access to the game is a separate administrative action. Movement, rerolls and mission credit remain per Realms player.

| Proposed operation | Selection behavior |
| --- | --- |
| `list_players` | Return a cursor-paginated list of the rulers this account and grant may inspect in this installation. Include stable ruler ID, display name, play availability and whether another controller is active. |
| `create_player` | Require the authorized account, a play-capable grant and capacity under any configured creation limit. Retrying a request returns the same ruler. Founding then follows the ordinary creator. |
| `start_session` | Accept a `ruler_id`. If exactly one ruler is playable and authorized, omission selects it and returns its ID. If several qualify, return `selection_required` and direct the caller to the paginated player list. A list or an ambiguous request never takes control of a ruler. |
| Session commands | Bind session, grant, world and ruler when acquiring the lease. Commands use that binding. Reject a conflicting ruler argument. Switching players requires an explicit session selection or handoff. |

An account can have one active terminal or MCP controller per world. A player in Westgate can use an agent in a separate realm. Starting a session in an occupied world is refused until the controller ends its session or its presence lease expires. Resuming a ruler preserves the saved company, location and pending choices under the current board-day and battle rules.

### Background calendar and delivery

Run a calendar task and a mail delivery task inside the persistent Go worker alongside the live multiplayer coordinator. Both start under the normal world supervisor even with zero connected clients. Persist the board timezone, next rollover and last completed board-day boundary. On wake or restart, process due boundaries in chronological order using local calendar dates and the configured reset time. Uniquely key each rollover by world and boundary. A player still online keeps their pinned session day under the existing rules.

At each boundary publish completion notices for other rulers’ missions to the explicit pursuers, and one status notice per besieged town and affected ruler while the siege is active. The siege status names the town, supply condition and earliest assault time as known at that boundary. A declaration or assault outcome still merits an immediate notice. On catch-up, use effective event times so a siege already lifted before a missed boundary produces no ongoing-siege report for that boundary. Commit the calendar checkpoint, in-game notices and eligible BBS delivery intents atomically. A separate delivery loop handles board acknowledgments and bounded retries. A stalled mailbox call must not hold a battle turn or the calendar writer.

Give each notice a stable ID and keep delivery state separate from the player’s in-game read state. Use the notice ID and BBS recipient for delivery deduplication. Two rulers belonging to one BBS user can have different notices for their own events. Include the affected ruler’s name in the BBS copy. One installation welcome belongs to the BBS account and has a single ID across all its rulers.

### Acceptance scenarios for the operator and two rulers

1. Launch the default installation with no sender binding. Enter once, reconnect and inspect Messages. There is one welcome, the sysop sees the missing identity, and the BBS copy is pending. Bind a sender, send a test to the sysop, then drain pending mail. The welcome arrives once from the configured identity.
2. Turn off copies on first entry. Create a second ruler, return through MCP and cross rollover with no players online. The welcome exists once. Each affected ruler sees their own mission and siege letters in Messages and the account receives zero BBS copies. Enable copies again and check that only new notices are sent.
3. Stop the world worker before rollover and restart it after two boundaries. Complete a mission before the first and lift a siege between them. Expect one mission notice per pursuer, one ongoing-siege notice at the first boundary, and the immediate siege outcome. Drop one BBS acknowledgment and replay. Neither mailbox gains a duplicate.
4. Start with an empty roster. With a test limit of three and two existing rulers, race two creation requests. Exactly one succeeds. Remove the cap and grow past a full page of rulers. Select a ruler from a later page by ID through MCP and spend one of its moves. Verify the first ruler’s balance is unchanged. Lower the creation limit to zero and check that existing rulers still play while new creation is refused.

## Three clocks and ties

| Clock | Advances | Drives |
| --- | --- | --- |
| Board day | Board-local rollover assigns a day at session start. An active session retains its assigned day until it ends. | Movement, rerolls, mission eligibility, rollover batch of completion mail. |
| Campaign time | Elapsed time even while the board is quiet. Store an absolute dispatch instant and distance already traveled. | Cargo, supported siege time, projects, exile and the two stages of razing. |
| Expedition time | Accepted exploration, camp stretches, initiative activations and spell release markers. | Local recovery, patrol exposure, AP, guard strikes and interruption. |

Evaluate due campaign events before a new command that would observe or alter their result. On restart, replay due events in effective-time order. If two caravans reaching a site were processed late, compare their actual arrival times, then dispatch times to the second, then ascending ruler ID. For coincident scheduled events of other kinds, use stored sequence for deterministic replay. If an attack was already committed before arrival it can change the travel record and invalidate that scheduled arrival. Resolve a site reset against the last committed activity revision.

For session rollover tests, a player begins day D with 96 movement units. With 12 left, hand control from the human to an MCP agent. One 12-unit move exhausts that player’s balance. A second player operated by the same agent retains their own balance. A session pinned to D may finish a battle after rollover. Its paid moves still debit D. A new session uses D+1. Advancing the camping clock by a week changes neither balance. Polling a subscription for mail leaves the idle clock alone. A ruler can receive and inspect an invitation while its play lease is closed.

## Commands shared by human and agent

Door inputs map to the same domain operations as MCP. Queries return what the acting ruler can currently perceive, with stable object IDs and costs. The door paints that result. The MCP adapter supplies structured objects. The shared doormcp caller already carries board ID, player ID, installed world and grant. Authenticate at the board boundary, then select only a ruler owned by that caller. Issue a separate, revocable appointment for allied relief command.

| Operation | Input | Result that matters to the player |
| --- | --- | --- |
| start_session / end_session | Ruler and current world controller presence | Assigned day, lease, player balance, idle expiry and the next decision. End releases only the caller’s lease. |
| get_scene / inspect_map | Session, current site or observed region, optional cursor | Own party and conditions, visible squares and figures, remembered landmarks, legal interactions, initiative, accessibly named targeting cues and scoped revision. |
| preview_move / preview_target | Actor, destination or spell and aim | Legal path or footprint, observed occupants, estimated cost, remaining AP and known risks. Preview changes no state. Hidden traps and unobserved guards produce no revealing differences. |
| act | Session, command ID, expected revision, actor, typed verb and arguments | Committed costs and resulting events, new revision and next pending decision. Conflicting state returns a fresh revision and an instruction to inspect the scene. |
| invite / respond / follow / unfollow | Rulers, known rendezvous, expiration or invitation ID | Pending, accepted, following, lapsed or declined. Following requires actual co-location. A late arrival sees that the roster is locked. |
| inspect_town / order_project / set_route | Town, project or route, quoted terms and command ID for mutations | Local stores, reserved payment, elapsed work, next dispatch or reason the order is waiting. |
| get_mail_preferences / set_mail_preferences | Installation-scoped BBS-copy setting for the authenticated owner | Current preference and effective delivery policy across that owner’s rulers. |
| read_inbox / read_events | Recipient scope and cursor | Durable invitations and notices with event IDs. A party that saw an encounter gets its visible result. Other rulers see only their own observations and published deeds. |

Sample MCP input for a committed interaction at the pump house:

~~~json
{"session":"s-west","command_id":"west-41","expected_revision":17,"actor":"hero-ida","verb":"operate","arguments":{"target":"locking-pin"}}
~~~

Example receipt with the actor adjacent to the pin and holding 5 AP:

~~~json
{"command_id":"west-41","status":"committed","revision":18,"cost":{"ap":3,"movement":0},"actor_ap":2,"events":[{"kind":"mechanism_changed","target":"locking-pin","state":"free"}],"next":{"actor":"hero-ida","decision":"continue_or_end_turn"}}
~~~

A second player may have visible changes since revision 17 even when neither player’s own AP changed. Scope revisions to the affected scene or town. Actions in a distant city should never invalidate a thief’s movement preview in the pump house. For risky paths through unseen terrain, quote known costs and stop on first discovery or interruption. Never return unseen map occupancy via a planning query.

## Kitty rendering and input

Afterbaud’s launch context exposes the negotiated Kitty flag. The shared Go library already has a screen profile, keyboard and mouse input, resize handling and a splash that uploads a PNG, reuses it on resize and releases it on exit. Use these paths for the normal Games menu launch, native console/SSH launcher and container installation. Name and terminal color depth alone cannot establish support. Admit gameplay after the connection can display a test image. A failed check shows the short exit explanation and returns to the board. [Kitty graphics protocol](https://sw.kovidgoyal.net/kitty/graphics-protocol/)

Extend the shared library with connection-scoped image IDs, upload, place, replace, invalidate and release operations plus cell-to-pixel geometry. Give The Realms ownership of tactical sprites, fog, map transforms, selection layers and animation timing. Use in-band image transfer through the BBS transport. Compose dirty tiles into scene patches where a terminal lacks the optional placement or animation primitives. Both paths produce the graphical interface. Clean up placements and restore BBS input modes on every exit, including a resize failure.

Use a 32 by 32 pixel logical square for the first art pass. Author square terrain overhead and slightly angled figures with shared hand, shield and foot anchors. Keep a thief’s hood or other chosen silhouette visible under armor. Swap the bow, dagger or pike layer from the equipped item. Use outline shape as well as color for reachable terrain, Guard, pending effects and the square under the cursor. Remembered terrain has a distinct border. Hide actors after sight is lost.

Target 640 by 384 drawable pixels for the compact playtest. A 16-by-10 window of 32-pixel squares uses 512 by 320 pixels, leaving room for a strip and command line. Scroll larger maps, pan to a selected offscreen hero, and open the roster as an overlay. At larger sizes add a persistent initiative strip and scale sprites in integer steps where they fit. Below the compact target, try a smaller scrollable viewport before asking the player to resize. The final minimum depends on actual weapon recognition. Convert mouse coordinates through the same camera transform used to draw the square. On resize, recompute the transform and discard input tagged with the old layout.

A level-one player should be able to hover or arrow to a square, see the actual AP path, press Enter to commit, and press Escape to cancel targeting. Use Tab for the next available command or actor under inspection. On a spell preview, highlight everyone in the footprint including allies. A pending cast can finish while animation is skipped. A player inspecting another unit never changes the unit taking its turn.

### Optional terminal audio

Use the shared Go session’s `AudioEnabled`, `PreloadCue`, `PlayCue` and `ReleaseCue`. The checked doorgames-common checkout accepts the negotiated `tap-clips-1` profile and chooses among the caller’s advertised formats. It supports 48 kHz Ogg Opus and signed 16-bit little-endian PCM at 44.1 or 48 kHz. Its bounds are 16 resident cues, 256 KiB per encoded clip, and at most two seconds per PCM clip. Export short, level-matched effects that fit both the chosen representation and the byte limit. Preload only cues relevant to the visible scene, after its first usable frame. Serialize writes with image output. Keep optional media off the world simulation’s critical path. Music uses the `rg-mix-1` music bus when the caller negotiates it. `internal/doorsound` uploads each loop at most once per connection, crossfades between tracks and sends nothing without the extension ([audio direction](AUDIO-DIRECTION.md#technical-contract)).

Renegade main at 87026fb already carries an optional audio capability in its door launch JSON. Its web transport supplies the session’s supported TAP formats to the native-door launch path. The runner omits invalid capabilities and omits audio for legacy door adapters. Consume that field in The Realms through the existing shared session helpers. For another transport such as SSH, the extension point is capability discovery and forwarding on that transport. Advertising Kitty graphics alone cannot establish audio support. A silent session sends no audio payload. Sound playback failure on a live connection disables further cues for that session. A transport hangup still invokes the normal reconnect rule.

Run the pump-house scene (1) with Kitty and audio disabled, (2) with Kitty and a negotiated TAP codec, and (3) without working Kitty, including when TAP is available. The first two must have identical actions, costs, turn ordering and visible cues. In the second, the visible chain strain sounds once, survives rapid subsequent input without stalling the next player, and stays quiet on reconnect. The third returns to the board. Repeat the playable runs by mouse alone, keyboard alone and with reduced motion.

### What a content artist delivers

For a new enemy, commission one encounter portrait and one layered tactical family. The first art trial uses a 320-by-200 landscape portrait and 32-by-32 logical tactical tiles with transparent backgrounds. Record feet, main-hand and off-hand anchors in tile coordinates and give each equipment layer explicit compatible poses. A short sword raised to strike must not float at its idle hand position. Compose body, garment, rear hand, visible armament, front hand and observed effects in the pose’s authored draw order. Store the palette choices and layer variants for the individual. Use the actual readied weapon to select its silhouette. The artist can add idle variants without changing a weapon’s mechanics.

For each family test a neutral pose, movement, attack wind-up, hit and recovery. An original creature can share or mirror poses where handedness and its weapon remain legible. A spell or trap warning gets a static final-state cue in addition to any animation. The overhead floor and figure scale stay constant between pointer and keyboard previews. A motion-reduced caller can tell a crouched boar preparing to charge from a wounded boar holding position. Newly visible enemies use the same recognition cues in illustration and sprite.

The release build needs an asset manifest linking each mechanical creature to its licensed or original portrait, sprite family, equipped layers and required static cues. A reskin can replace all of those by stable ID for the whole world. An individual ruler can customize their adventurer's appearance within compatible layers. Validate the actor holding a bow, dagger and shield in the small viewport before approving a new frame family. Record the active art revision with the battle snapshot so two reconnecting clients see the same individual.

## Content contract

A pack declares its namespace, semantic version, compatible rules version, stable definition IDs, asset paths and the rights/source of each imported entry. The engine pins definition and asset versions at encounter creation and retains them while a saved encounter needs them. Let a sysop replace a portrait or a complete encounter through a declared override manifest. Validate it before activation, report the conflicting ID or missing frame by name, and keep the last valid pack active.

Each creature supplies habitat, motive, faction, statistics, a short list of legal actions, target preferences, morale, visible introduction, tactical layers and observable cues. Provide two or three intelligible behaviors before adding a new effect. Each mission supplies prerequisites, approaches, feature bindings, scoped objectives, consequences and reward terms. Reuse the same verbs for player and NPC actions. The engine owns dice, costs, invariants and persistence. Start with data bindings. Allow bounded Starlark hooks for a site with a genuine conditional interaction. Expose only a read-only scene and proposed game effects to the hook. A failed validation commits no costs. Save the chosen seed, effects and outcomes, so loading a new pack cannot change an old character’s loot or an unfinished spell.

The optional `scripts` object maps stable IDs to Starlark source. A creature or interaction can reference one of those IDs with `script`. The one `resolve(scene)` function accepts an immutable dictionary of booleans, integers and strings. The worker supplies `trigger` and the engine supplies the observed context. A creature-turn hook can propose `escape`. An interaction-attempt hook can propose `allow` or `deny`. Return a dictionary with `effect` and an optional visible `message`, or return `None` for ordinary behavior. The subset permits conditionals, comparisons, boolean operators and literal dictionary access. The loader checks function shape, syntax and proposed effects before activation. The engine checks position, reach and action cost before applying a valid proposal.

Check a Westgate manifest with `therealms content check --manifest PATH`. Use `content install --manifest PATH --socket PATH --world-id ID` on the worker’s private socket to activate a compatible version for newly entered expeditions. `content status` reports the active version. `content use-builtin` selects the shipped version for future arrivals. These two commands take the same socket and world flags. A version’s definitions remain immutable after installation. Saved expeditions reopen with their original definitions and separately pinned art revision, including after reverting to the built-in content. Compatible replacements use the same Westgate layout, approaches, creature and fixture IDs and engine action bindings. Apply visual overrides through `art install`. The same `content install` command accepts a market pack (schema `realms.market-pack.v1`), which holds every word of the Routes and market screens: wagon names, market factors, what each good is for and the drowned-ford quest. `content check --manifest PATH` validates one before installation.

For the pump house, bind the command target `locking-pin` to a 3 AP interaction from an adjacent square. A successful action sets the pin free. Operating `winch` requires that state and changes the channel. Repeat on the orchard pack with the same two feature types and different assets. Failing either prerequisite gives the player the visible reason and leaves AP intact. A change scoped to a particular board-day encounter must not reissue a regional stock transfer.

### Review release provenance

List each proposed definition and artwork entry by stable ID and kind in a `realms.pack-provenance.v1` manifest for the pack namespace and version. Record the origin, edition or revision, source reference, attribution and permitted use per entry. For attributed entries, include their license and a note describing any changes. Use `changes: "None"` for an unchanged entry. Artwork keeps its own entry even when it depicts a sourced rule or creature. Include the publisher's supplied notice where requested. The SRD 5.2.1 notice appears on the first page. [SRD 5.2.1](https://media.dndbeyond.com/compendium-images/srd/5.2/SRD_CC_v5.2.1.pdf)

Build the release check from the repository root and give it a manifest.

```sh
go build -o /tmp/realms-provenance ./cmd/realms-provenance
/tmp/realms-provenance examples/provenance.json
```

The JSON report gives each entry a disposition of `original`, `attributed`, `missing` or `replaced`. To exclude a candidate and use a different definition, name the replacement's ID in `replacement`. It must be a documented entry of the same kind in the manifest. The [example review manifest](examples/provenance.json) contains the original mooring drake, an attributed ability-check rule, a separately credited pump-house artwork, a candidate replaced by the drake and one candidate still missing provenance. The command reports the unresolved candidate and exits with status 1. A complete record set exits with status 0. Invalid input or an I/O error exits with status 2.

The review checks completeness of the declared records. Verify each source and its terms when preparing the pack for release.

## From a graphical command to a durable result

The caller and selected ruler are different identifiers. Resolve the owner from the board’s authenticated caller, then resolve the selected ruler from the owner’s roster. A command envelope names the selected ruler, session, expected relevant revision and an idempotency key. Store the receipt under (world, owner, ruler, command ID). Look up movement by world, selected player and assigned BBS day. Both interfaces spend from the same ledger when they control that player. In the receipt, report who decided, whose adventurer acted, who paid movement and who owns any awarded item. A relief commander and a dominated actor can make these four identities differ.

| Situation | Commit behavior | What the caller sees |
| --- | --- | --- |
| Second chest open after another player won the race | The server verifies the current site revision and keeps the first item claim. The second request spends nothing. | An observed empty chest or a revision change requiring a fresh inspection. |
| Disconnect after paying for a building | The project and debited town stock are already committed. Retrying the same request returns that receipt. | The original cost, town, estimated completion, current project state on refresh. |
| An agent takes over a player’s final move | Check the active lease and that player’s assigned-day balance in one transaction. | A retired human session cannot double-spend the move. Other players’ balances are unchanged. |
| Follow leader logs out between rooms | Stop joint movement at the last committed square. End active Follow for the departed controller. The companion can wait, travel independently or meet the leader again. | Current square, relationship and payer for the next move. A saved invitation cannot move either party. |
| A charm ends while someone is aiming | Validate the new controller, target eligibility and unchanged aim at commit. Keep any previously committed casting costs. | A fresh aim or controller prompt when the attempted command has become illegal. |
| A grant expires while waiting for an invite | Persist the invitation for the ruler. Let the normal authorization and lease checks run on acceptance. | After reauthorization the owner can inspect a live or expired invitation by its original ID. |

Give each human or MCP action a small set of stable outcomes: committed, already committed, refresh required, insufficient resource, control ended, unavailable action or expired offer. Pair the outcome with legal recovery steps for this actor. For an unavailable action on an unseen feature, disclose only the information the caller could learn on the graphical map. Disable pointer hitboxes, keyboard focus targets and MCP objects for undiscovered features alike.

## Battle events with distinct audiences

In the pump house a wizard in the gallery can see the drake's back while a thief outside the loading doors can see only the chain. Record one authoritative shove event. The wizard’s scene gets the source and threatened tile. The thief gets the chain tightening if it is perceptible from that square. Reveal the drake to the thief when it actually becomes visible. The initiative strip can show an unknown opponent taking an observed action. Keep its undiscovered name, position, HP, sprite seed and future action out of the client snapshot. Group pathfinding previews over observed terrain so moving a hidden slinger cannot change the color of an unseen square.

Use per-ruler visible event cursors. Include event identity across reconnects and an explicit snapshot boundary. After log compaction return a current snapshot and a new cursor. A durable invitation, contract, item claim, pending spell decision or BBS notice remains available by its own persistent ID after the short-lived event stream expires. On an agent-to-human handoff, show the last committed order and the first still-pending choice. Rendering replay animations is optional and cannot accidentally resubmit the order.

## Content and world update checks

For a replacement pack, validate definition IDs, asset contracts, compatible actions, reachable objectives and both initial and follow-up variants before activation. Catalog the installed revisions used by active battles, unclaimed encounter loot, living heroes and persistent item instances. Pin or migrate each referenced definition explicitly before retiring an old version. A cosmetic-only replacement can reuse an item’s saved variation index and adjust layer anchors. A mechanical change applies to newly generated encounters first. If a live item’s effect changes, record the version migration and resulting effective stats in its owner’s recap.

Store an absolute timestamp for each departure, arrival and change of ownership. Advance to the next dated effect rather than stepping every world hex every minute. Treat an en-route caravan as occupying its last entered hex until the next crossing instant. At a crossing, place it in the new hex together with an attached formation and check known intercept orders there. When an interception opens, pause that caravan’s progress and invalidate its former arrival. On defender victory, resume from the recorded hex and remaining distance. Other shipments continue on their own clocks. An owner logging in after the attack cannot retroactively post a party at the prior hex.

Before a world release, start two sites on the current version, update the orchard pack, and reopen the saved pump-house fight. Verify that the live caster, locker contents and existing bow still resolve through their recorded versions. Repeat the same cases with a simulated board reset and an interrupted mail acknowledgment. The graphical caller should see the same material outcome through a normal menu launch as the MCP caller sees through its authenticated session.

## Delivery sequence

1. **One local party.** Launch from the default BBS menu. Complete the pump-house room using keyboard and mouse. Check identical AP receipts, sight and wounds after reconnect and on a compact resized window.
2. **A second ruler.** Connect an authenticated MCP ruler alongside a human. Exercise Follow, parley, area targeting, one legal handoff and two simultaneous chest claims. Replay the winch command after losing its acknowledgment.
3. **A persistent campaign.** Take the board across rollover with both a pinned session and a new-day login. Settle one trade shipment and one completion notice per recipient. Restart with an arrival and a site reset due and verify stock, custody and world time.
4. **A second content author.** Install the orchard variant, an independent sprite skin and a scripted named-foe exit. Keep an older encounter running across the pack switch. Confirm that an unknown hostile remains hidden in both door and MCP until observed.

Record real terminal/client combinations, frame byte counts, cold scene time and warm cursor-update time when the renderer exists. Review an ordinary fight with four adventurers and a co-op fight with twelve. Count meaningful decisions and time waiting for another player rather than optimizing the number of animation frames in isolation.
