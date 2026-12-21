# The Realms

The Realms is a persistent multiplayer fantasy door game for BBSes.
[Game design](DESIGN.md) and the [world service specification](SERVICE.md)
describe the planned game and deployment.

## Run a world worker

Build the Go CLI with Git access to `github.com/pridkett/doorgames-common`.
Start one worker under the board's service account. Use a stable world ID for
each installed world. Keep the SQLite database on local
disk. The worker creates the socket directory as needed, with access restricted
to the service account.

```sh
GOWORK=off GOPRIVATE='github.com/pridkett/*' go build -o therealms ./cmd/therealms
./therealms serve --world-id westgate --db ./westgate/world.sqlite --socket ./westgate/run/worker.sock
```

In another terminal, check the running worker with the same world ID and socket.

```sh
./therealms status --world-id westgate --socket ./westgate/run/worker.sock
```

The worker remains available between callers. It runs in the foreground for
supervision and handles SIGTERM. A restarted worker recovers its prior SQLite
state and reclaims its stale socket. Use the same database and world ID on
subsequent runs.

The first startup saves the board's rollover settings. Rollover defaults to
midnight in Afterbaud's board timezone, or midnight UTC on a standalone world.
Pass `--board-zone America/New_York --board-reset 02:00` to establish a
different local reset. Subsequent launches use the saved settings when the
flags are omitted.

## Inspect, back up, and restore a world

Run the operator commands as the service account. A supervised Afterbaud world
prints its `world`, `database` and `socket` in the **Realms world worker ready**
log line. Use those values for the local launcher or container, and run the
operator command inside the container for a packaged board. A standalone
worker uses the paths given to `therealms serve`.

```sh
therealms admin status --world-id westgate --socket ./westgate/run/worker.sock
therealms admin backup --world-id westgate --db ./westgate/world.sqlite --backup ./backups/westgate.sqlite
therealms admin restore --world-id westgate --backup ./backups/westgate.sqlite --db ./rehearsal/world.sqlite
```

Afterbaud board operators can open **Administration** from The Realms title
screen. Choose the realm to administer when prompted. The dashboard displays
the selected realm and its active settings. When the actions need more room,
the range above them shows which ones are visible. Scroll with the wheel,
click the arrows or scrollbar, or use the arrow keys, Page Up, Page Down,
Home and End. Letter shortcuts work even when the action is offscreen.

Choose **Create world** to enter
a name, a maximum number of BBS accounts, and the starting movement allowance.
The new world opens in Administration as soon as it is ready and appears for
callers in the realm picker. Each world has a separate save.

**Configure world** lets you rename the world, adjust its player cap, choose
the in-game art pack, and preview and select a cover for the realm picker.
The player cap counts BBS accounts with rulers. Existing accounts keep their
rulers, including when the cap is lowered. The bundled **Westgate Ford** art
pack is active in a new world. Installed art packs are available in the picker
for their world. Existing encounters keep the artwork saved with them.
Use `therealms art install --managed --socket PATH --world-id ID --manifest PATH`
to install a replacement in a world created from Administration. The worker
log records the world ID, database path, and socket.

**Set movement policy** opens with
the saved daily steps at maximum cost and maximum cost per overland step.
Saving schedules the new allowance and step costs for the next board reset.
The policy applies every day from that reset until you replace it.
The dashboard and **World status** show both the active and scheduled values.
**Rulers per BBS user** sets the realm's default limit per account.
Enter `Unlimited` to remove the default cap or `0` to stop new rulers.
Escape closes either settings dialog and returns to the dashboard.
**Mail administration** checks the sender binding, retries pending copies, and
sends a test to the signed-in operator's mailbox for an Afterbaud installation
with a configured sender. Worlds created from Administration use in-game
notices.

**Reset current day** tops up every ruler's movement allowance for the active
board day. Campaign time, sieges, and claims keep their current state.
**Advance current day** starts the next logical board day and runs the normal
rollover, including siege progression and scheduled effects. The next
automatic rollover still follows the board's local reset schedule. Both
actions ask for confirmation and apply to the selected realm.

**Edit NPCs** shows the Orchard cast and the home town sawyer, including
their posts, quests and active visits.
Browse with the arrows. Enter or click to rename an NPC for new visits.
Leave the name empty to restore the pack name, or press Esc to cancel.

**NPC Intelligence** manages profiles, relationships, memory, public news
and optional generation. Players can open **Realm → People of the March**
to talk, write letters and read past conversations. The built-in dialogue
works offline. Choose Chat Completions, Responses or Messages for
generated dialogue. See [NPC setup and tools](NPCS.md) for the worker environment,
spending limits, and player and operator MCP calls.

**Edit players** finds a ruler by name or ID in the selected realm. You can set
their remaining movement for the current board day, change company gold or the
controlled town's treasury. Open **Edit character** to manage a hero's
identity, class, background, abilities, hit points, experience, level,
equipment, inventory, prepared spells, and portrait and battle icon
appearance. You can edit company and court-reserve characters, set each
ability independently, and revive a dead or gone hero. The editor checks
whether the records changed while you were editing. If the player is active
in the realm, the editor asks you to acknowledge the risk of editing their
live character before saving. Finish an open encounter before changing the
health, prepared spells, or equipment it is using.

Use `admin status --json` for headless inspection. After a board configuration
change, use `mail check` to refresh the sender binding immediately.

Take a backup while the worker is running. SQLite captures committed state in a
single private file, including recent writes still in its write-ahead log. The
backup keeps the original world ID and its saved configuration. It includes
queued mail and player state, so keep it in an operator-controlled directory.
For an installation with worlds created in Administration, back up the primary
database and each child database separately. The primary database records the
catalog and each child's directory beneath `world.db.realms/`. Preserve those
paths when recovering the entire installation.

Restore requires a fresh database path, with no existing database or SQLite
journal files. For a rehearsal, use a separate directory, socket and standalone
worker with the original world ID. Start it without Afterbaud mail credentials
so the restored queue stays local. Compare the active encounter, mail queue,
rollover and scheduled campaign events before moving any live caller to a
recovered installation.

## Open the graphical door

Use the same world ID and socket from a Kitty-capable terminal.

```sh
./therealms door --world-id westgate --socket ./westgate/run/worker.sock
```

Afterbaud supplies the caller's verified graphics capability at launch. The
standalone command verifies the terminal directly. The Kitty title advances to
**Your rulers** when one realm is available. Open **Return to BBS** from the
ruler picker to leave. An unsupported terminal returns to the BBS before
connecting to the world.

### Configure realms on Afterbaud

Worlds created in Administration inherit access to the Afterbaud door entry
through which they were created. For a realm that needs its own BBS access
rules, ancestry configuration, or BBS mail identity, give it a separate
definition in Afterbaud's door catalog. All definitions can
share the same **The Realms** executable. Give each a distinct ID and
directory. Afterbaud starts a worker and keeps a separate `world.db` in each
directory. Keep the `the-realms` entry as the target of the default Games
menu. When the caller can access several realms, that entry opens the Kitty
**Choose a realm** screen. A caller with access to one realm goes directly to
its rulers. From **Your rulers**, the **Choose another realm** action switches
campaigns when more than one is available. Operators can use the same action
from **Administration** to choose a different realm to manage.

For example, this Afterbaud catalog runs the regular campaign and a private
testing realm with a smaller ancestry selection. Replace the executable and
world paths with paths on your board, and use the BBS account numbers of your
testers.

```json
[
  {
    "id": "the-realms",
    "name": "Westgate",
    "command": ["/usr/local/bin/therealms"],
    "directory": "/srv/realms/westgate",
    "world": "/srv/realms/westgate",
    "world_worker": "therealms",
    "access": "S10",
    "capacity": 8,
    "inline_context": true,
    "mcp": true
  },
  {
    "id": "glass-marches",
    "name": "Glass Marches",
    "command": ["/usr/local/bin/therealms"],
    "directory": "/srv/realms/glass-marches",
    "world": "/srv/realms/glass-marches",
    "world_worker": "therealms",
    "access": "S10",
    "capacity": 8,
    "inline_context": true,
    "allow_player_ids": [42, 73],
    "deny_player_ids": [73],
    "env": ["REALMS_ALLOWED_ANCESTRIES=elf,dwarf"],
    "mcp": true
  }
]
```

The Realms reads and writes UTF-8, so leave `encoding` out of these entries
(or set `"encoding": "utf8"`).

Start Afterbaud with `--doors /path/to/doors.json`, or set
`PLAY_DOORS_FILE=/path/to/doors.json` for its local play launcher.
`allow_player_ids` limits entry to the listed accounts when it is nonempty.
`deny_player_ids` takes precedence. These checks apply alongside the
existing door access rule for terminal players and MCP credentials. In the
example, account 42 can enter Glass Marches and account 73 cannot.

`REALMS_ALLOWED_ANCESTRIES` limits the built-in choices for new heroes and
ancestry changes in that realm. Leave it unset to use the full ancestry list.
Existing characters keep their ancestry. Install artwork separately on each
realm's worker with [Westgate art packs](art/westgate-skins.md). The realm's
saved scenes keep the art revision they began with.

### Start adventuring

Open **Overland map** to inspect adjacent steps and the cheapest surveyed route.
The board grants 96 movement by default, with a maximum step cost of 12.
An open plain costs 6, a connected plains road costs 2, and a passable swamp
or mountain costs 12. Travel commits one hex at a time. Previously surveyed
ground stays visible as you travel. Fog covers the rest. Use the wheel or
**+** and **−** to zoom. In **Surveyed region**, drag the map or pan with the
arrow keys. **Overview** fits the explored world, and clicking it zooms in on
that area. **Party** centers on the company. **Find town** shows your home
town and selects the cheapest surveyed route there. Press **G** to travel one
hex at a time along that route when you have movement. Inspection and panning
spend no movement. Operators can change the allowance from **Administration →
Set movement policy** or with `therealms admin movement --ratio N --hexes N`.

The March road links the markets, with spurs to temples and a river road to
Stoneford. Eligible solo off-road travel can draw an ambush. Woods and hills
are especially risky, and the chance builds over a day of wilderness travel.
Roads, the starting valley, and the immediate surroundings of occupied
settlements offer safer passage.

The action menu shows where the company is and lists the home seat separately.
On the map, an outlined survey flag marks a potential town site such as an
unclaimed Stoneford Rise. Towns use a building marker. On arrival at a potential
site, open **Founding guide** for the steps to send a settler caravan and supply
the outpost. In a town, **Inspect settlement** shows control and local services.
At a public temple such as Lantern Abbey or March Temple 2, choose **Visit
temple** to see treatment prices and recover injured adventurers.

Gold markers show surveyed encounter sites. For an early battle, take the
**Old causeway** out of Westgate Ford, choose **Investigate here**, and enter
**Cinder Tannery** by the vat passage or the ash-cart doors. Farther out,
travel off the road into woods or hills and a confirmed company traveling
alone can be ambushed once per board day. An illustrated briefing shows the
attack and the western retreat route. Choose **Enter battle** to open the tactical
view. The bottom dashboard shows
the active adventurer's AP, HP, and Defense. The combatant panel identifies
visible figures and defeated enemies. Gray fog covers undiscovered squares.
Defeat the attackers or retreat at the western edge to resume travel. Rulers
can reopen a saved ambush from their action menu.

Choose **Westgate Pump House → Explore Westgate** to enter in first person.
Use `[` and `]` to turn, `V` to change views, and the arrows or mouse to select
a square. Enter or click to move the company one square. Contact starts
initiative on the tactical grid with the company where it was standing.
The Gallery stairs and Loading doors practice routes and **Field your company**
open directly on the tactical grid.

Use [Westgate art packs](art/westgate-skins.md) to install artwork for future encounters while saved scenes retain their original revision.

Choose **Drowned Orchard** from a ruler’s menu to enter by the keeper’s
footbridge or maintenance stair. Open the spillway and guide both pruners to
the western shelter. On a relief visit, inspect the lining at the reopened
spillway and guide the new crew back to safety.

The built-in [Orchard bundle](internal/expedition/drowned-orchard.json) is
playable on a fresh world. To install an authored update, give the manifest a
new semantic version and run the content checks as the board service account.

```sh
./therealms content check --manifest ./orchard-update.json
./therealms content install --manifest ./orchard-update.json \
  --socket ./westgate/run/worker.sock --world-id westgate
```

The update applies on the next arrival. A saved visit retains its original
layout, interaction definitions, and art revision. MCP callers can set
`site` to `drowned-orchard` on `start_expedition`, `get_scene`, `inspect_map`,
`preview_move`, `preview_spell`, or `act`.

The Cinder Tannery, Lantern Archive, Bellwater Ferry Fort and Sunbreak
Audience Hall take their maps and words from an installable
[signature pack](SIGNATURE-ENCOUNTERS.md#editing-the-sites), installed the same way.

See the [Westgate release playtest](PLAYTEST.md) for the launch harness, terminal measurements, and replay checks.

Open **Encounter sites** from the ruler menu for Cinder Tannery, Lantern
Archive, Bellwater Ferry Fort, and Sunbreak Audience Hall. Each site has two
approaches and saves its scene independently. Board MCP uses
`start_expedition`, `get_scene`, `act`, `inspect_map`, and `read_events`
with the site ID. If omitted on `read_events`, the site defaults to the
current expedition, or Westgate outside an expedition.
See [Signature encounters](SIGNATURE-ENCOUNTERS.md).

For a whole map, `inspect_map` returns rows of zero-based indices into
`legend`. Request `full_tiles` or a rectangle to get tile objects. Use
`omit_moves` on compact `act` replies to skip the path list. When
`threat_unchanged` is true, keep the previous scene's threat. Otherwise
replace it, clearing it if absent. Read `get_scene` to recover a full
threat preview after reconnecting. In solo encounters, `blocked_shots`
explains why the active archer cannot attack a visible opponent. Terrain
can block a shot even when an ally sees the target. Dragons signal breath
on their initiative when they see a target, then fire on their next turn.
They can act before the first hero. Initiative omits unseen creatures.

Successful MCP expedition results use `outcome: success` and numeric XP.
Signature encounters give combat XP on every run. Eligible Westgate and
Orchard rescues can also pay mission XP. The mission board lists the
five most recent discoveries, Westgate claims and successful signature
or Orchard runs. The latter two enter history from the first completion
after upgrading, including each replay.

At the home inn, use `camp_order`
with `begin` then `step` to refill a conscious archer's quiver to 20 arrows,
even if the party is healthy. You can begin again from `recovered`.
Refills alone take no time. Rest stretches for healing or preparing
spells take eight hours each. The party purse pays for temple services
and duel wagers. Tuition comes from town stores above the gold reserve.

Open **T Town** from a dungeon view to read the construction queue, issue
standing orders, locate reserve adventurers, and check route delays. The
governor and construction screens share a town-stores bar. Browse a project
to see what it unlocks, its costs, and its estimated completion. Funding pays
the full cost from stores and adds the job to the end of the queue. The town
works on one job at a time. Open a later job and choose **Move to next** to
prioritize it behind the active job. Closing Town returns to the same dungeon
square and cursor.
Healing and chest transfers still require the company to arrive in town.

## Ask a private question

With an available Afterbaud companion for this installation, press **!**
at the adventure hub. Choose a helper, type a question and press Enter.
The ANSI prompt sends only the submitted question with the ruler ID.
Esc cancels. Dismiss the answer to return to the same graphical tab.
The helper gets no play session or game controls.

## Worker client API

The [world client package](world/client.go) connects trusted adapters under the
same OS account to the worker. After verifying the BBS account and ruler, the
adapter opens a session and uses the worker-issued scope for snapshots and
commands. The worker pins the allowance day until that session ends. On
reconnect it assigns the board day then in effect.

Movement persists a scoped receipt and an event together with the debit. Retry
with the same command ID and payload to recover the original receipt, including
after a restart or rollover. Reusing the ID with different arguments returns a
conflict. Expedition time advances through its own commands. The worker
publishes scheduled campaign effects through a durable event cursor, including
while no callers are connected.

## Player MCP pilot

Each MCP-enabled realm uses the same supervised worker as its terminal
players. In **Account Settings → MCP credentials**, select the desired realm
and **Read and play**. Add its displayed URL to a Streamable HTTP MCP client
with an `Authorization: Bearer <token>` header. For example, Westgate and
Glass Marches use `/mcp/games/the-realms` and `/mcp/games/glass-marches`.
The URL and credential select the realm for the connection. Tool arguments
stay the same. Configure separate client connections and credentials to play
in more than one realm.

Use `list_players` and `create_player` to manage the roster in that realm.
Pass the selected `ruler_id` to `start_session`. Omitting it selects your
ruler when you have exactly one. Each account can play in a realm through
one terminal or MCP controller at a time. Other realms remain available.
Use `list_players` to see the current controller kind and recent activity.
End the current session to hand play over immediately, or rejoin after its
lease expires. The next controller picks up the saved company and encounter.

The worker assigns the board day. Use `get_ruler` with the returned session
ID, then call `spend_movement` with that session ID, the reported revision,
a unique command ID and a positive amount. Retry a command with the same
ID, revision and amount to retrieve its saved result. For overland travel,
`get_overland` lists adjacent hex prices and `expedition_sites` with
coordinates, approaches and entry costs. Zero means out of reach. For a
distant site, send its exact `entry_cost` as `confirmed_entry_cost` to
`start_expedition`. The price includes the march and the first dungeon
square. At the entrance only the dungeon square costs movement.
The start receipt reports `entry_cost_charged`. While inside, check
`location.entry_cost_charged` and `remaining_movement` in `get_overland`.

For a single solo step, set `safe_solo_cost` to the positive price of an
adjacent hex. The worker rejects a different price, a route with extra
steps, any follower or any wilderness ambush exposure before charging.
Omitting this option keeps ordinary travel and group movement available.

Pass the location revision and first destination in `to` to
`move_overland`. Add an array of adjacent hexes in `then` to travel up
to 128 steps. An ambush ends the journey immediately. A blocked or
unaffordable step rolls back the whole route. End a session with
`end_session`.

Use the encounter's `site` when calling `act`. Its receipt includes the
events, active and changed figures, objectives, actions and revisions.
With `partial_actors`, retain other figures except those listed in
`no_longer_visible`. Use `get_scene` for the current visible roster.
Moves appear as `moves_xy_cost` triples of x, y and cost. The scene's
`cost_unit` applies to these triples and the other action costs.
Attack and spell orders include range in squares. A target must also
be in sight. Escort goals report direct distance to the nearest exit
for each visible civilian, ignoring obstacles. Escorts wait before
stepping into a visible breath warning.

Set `full_scene` on `start_expedition`, `get_scene`, `act` or
`move_overland` for the map,
expanded moves and recent history. Replay the original command ID with
`full_scene` to inspect the map at the time of that action.

Send `end_round` as the order kind to finish your consecutive turns in
this round. It stops before a delayed hero resumes. Spend their remaining
points or send `end_turn`. After objectives are complete, `leave_party` walks heroes to
an exit under normal combat rules. Both orders stop for another
controller or a spell decision. Check the result and active figure
before continuing. Individual `retreat` allows early withdrawal and has
the same effect as `leave` once the goals are complete.

To buy from a discovered market, use `inspect_routes` to find an empty
wagon, a market and its asking price. The market's
`journey_from_home_hours` gives the one-way travel time. Send `route_order` with directive
`market_buy`, `wagon_id`, `site_id`, `cargo` and `gold_per_unit`. Omit
`route` to follow known terrain. From home, you can specify the round
trip by listing adjacent hexes from home through the market. The wagon
retraces them with the goods. A route starting at the market describes
only the delivery home. A purchase reserves goods immediately. The
wagon loads `reserved_at_market` even when the remaining stock is zero.
For a moving wagon, `crossing.elapsed_seconds` and `crossing.total_seconds`
measure progress to its next hex in campaign time.

`get_scene`, `get_duel`, `inspect_figure` and action receipts use the
player's combat display. Figures report condition, roster readings and
the active figure's defense. The weapon label replaces the internal
`founder` record. Reports give company experience totals and recovered
item names. These limits also apply when retrying an old command.
Site records show recovered items and mission totals. Recruitment,
instruction and equipment use their respective menu readings. When creating
heroes, let the worker roll attributes. Use the current list's opaque IDs
for mission offers, equipment and chest items. Refresh the list after a
session change or worker restart before making a new selection. Retrying a
committed order still uses its original arguments and command ID.

`read_inbox` lists up to five subjects and unread markers per page.
`read_message` returns the rendered body and requires play access because
opening a notice marks it read.

With `founder_act`, send the full edited draft in `order.draft` with
`update_draft` or `save_hero`. Omitting it on `save_hero` saves the pending
draft shown by `get_founder`. Choose the character's gender before saving.
After saving, only the operator can change gender in the character editor.

## Operator MCP

See [NPC administration and dialogue](NPCS.md) for the Orchard cast and operator tools.

In Afterbaud, open **Personal Settings → MCP credentials → Create an agent key**
and select The Realms. SysOps can grant **Admin · Read** to browse rulers and
inspect characters, or **Admin · Read and edit** to save changes. Player and
admin permissions are independent. Connect once at the board’s `/mcp` URL
and use `afterbaud_list_games` to find the installation prefix. The same key
works at `/mcp/games/the-realms` with unprefixed tool names. Both roles use
the same worker and database. No additional process is required.

Existing local stdio clients can still use the same operator tools through
the worker’s private socket. Use the socket and world ID from its startup log.

```sh
therealms operator-mcp --socket ./westgate/run/worker.sock --world-id westgate
```

The process is bound to that realm. Use `operator_list_rulers` and
`operator_inspect_ruler` to find a character, then
`operator_inspect_character` for their sheet, edit options, and current
revision. Pass that revision and the fields to change to
`operator_edit_character`. If the character's player is active, read the
warning before acknowledging it in the edit. Afterbaud's **Read and play**
credentials expose the player tools.

To set an installation-wide ruler creation limit, run this as the local
operator on the worker socket.

```sh
./therealms ruler-limit --socket ./westgate/run/worker.sock --world-id westgate --limit 3
```

Add `--board-id BOARD --player-id ACCOUNT` for an account override. Set
`unlimited` to allow any number of rulers or `inherit` to remove an account
override. A limit of `0` blocks even the first ruler. A limit of `1` lets
each account create one ruler. Lowering the limit preserves existing rulers.
The separate world player limit controls how many distinct accounts can join.
When either limit blocks creation, MCP `list_players` includes
`creation_blocked_reason` even if the roster is empty.

## Private Messages and BBS delivery

Open **Messages** after selecting a ruler. The account welcome is shared by
your rulers. Each ruler sees their own notices. The first-entry choice and
the **Afterbaud mailbox copies** setting apply to the whole account. Turning
copies off cancels pending copies and leaves the in-game inbox available.
Turning copies back on applies to new notices. A TAP-capable terminal plays a
short cue after a message first appears. The sound setting in Westgate also
applies to Messages for the current door connection.

Starting the Westgate expedition records the mission you are pursuing. When
another ruler finishes that occurrence while your company is still pursuing
it, the worker publishes the letter after the next board rollover, including
while nobody is connected. The private copy stays available if the BBS sender
is paused or mailbox copies are off.

After the first rescue opens Westgate for freight, a later company can escort
the relief engineers and test the gate's inspection lever. Both rescues grant
120 mission XP among that company's eligible adventurers. **Westgate records**
shows your ruler's claims and identifies the first freight opening.

Afterbaud provisions the sender under **SysOp Menu → Doors → The Realms**.
**Mail administration → Connection details** shows the Afterbaud board ID and
the door installation ID. Realms on the same board share its board ID. The
stored Afterbaud database keeps this identifier across restarts, and a fresh
Afterbaud database gets a new one.
The world worker reports the current binding and sends pending messages
while callers are offline. The host operator can check it on the worker's
private Unix socket. Use the socket path from the worker's `--socket`
argument and **your own** Afterbaud account number for a test.

```sh
therealms mail check --socket PATH --world-id the-realms
therealms mail retry --socket PATH --world-id the-realms
therealms mail test --socket PATH --world-id the-realms --recipient-id ID
```

Reuse `--request-id` to repeat a test whose acknowledgment was lost.

### Two MCP players in the duel yard

Use separate accounts with play grants. Each confirmed company needs its
own `start_session` in the same location. Use `list_duels` for nearby rulers.
One sends `duel_order` with action `offer` and the opponent ruler ID. The
other reads the invitation with `get_duel` and repeats its exact terms on
`accept`. Try practice before wagering gold or risking persistent wounds.

Use the current expected revision and a new command ID per decision.
Only the active controller can `act`. Refresh after each order and use
`yield` to concede. Retry a lost receipt with the identical order and
command ID. Each ruler gets their own recap. Prefix tools with `realms_`
on Afterbaud’s unified endpoint.
