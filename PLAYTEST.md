# The Realms release playtest

## Reproduce the launch checks

Use a disposable Afterbaud checkout and a fresh world. The harness creates two
BBS accounts and an MCP credential. It operates on the shared pin and winch,
so repeat a measurement on a fresh world. The credential stays in the test
process. The report records no credentials, account names, or session IDs.

Build the current Realms binary into the isolated launcher’s `bin` directory.
Start the Renegade checkout with `./scripts/play.sh`, pointing
`DOORGAMES_BIN_DIR` at that directory and `DOORGAMES_ROOT` at a separate world
folder. For the packaged profile, start `./scripts/play.sh docker` in the
isolated checkout with a unique `PLAY_PROJECT`, `PLAY_PORT`, and `PLAY_SSH_PORT`.
Both runs used Afterbaud `2c55cb6` with the [door catalog fix](https://github.com/pridkett/afterbaud/pull/101).
The packaged run used a dedicated subnet for its disposable Compose project
after the host's automatic subnet pool filled.

Run the following from The Realms checkout with Node.js, Playwright, and Chrome
available. Set `PLAYWRIGHT_MODULE` to the installed Playwright or
`playwright-core` package directory if it is outside Node’s module search path.

```sh
node scripts/afterbaud-playtest.cjs http://localhost:62385
```

The harness opens the default Games menu, verifies that graphics are required,
measures the four-adventurer Loading doors and one-adventurer Gallery stairs
routes, and exercises the pin and winch. It reloads the browser across the
active scene, issues a test credential through Account Settings, and reads the
saved scene and event cursor through Renegade’s authenticated MCP endpoint.

## Client coverage

| Client and launch | Profile | Observed result |
| --- | --- | --- |
| Chromium 159, Renegade Play browser | 80 × 25 and 80 × 43 | Four-adventurer tactical view, pin cue on the larger profile, mute before the winch, and saved scene resumed through authenticated MCP after browser reload. The graphics-disabled caller returned to the BBS. |
| Chromium 159, packaged Renegade Play browser | 80 × 25 and 80 × 43 | Both layouts rendered through the installed Games menu on Linux arm64. A negotiated cue played, the muted winch committed with a visible signal, and MCP read the same allowance, fixture state, and durable crossing event. |
| Hosted PTY with Kitty protocol | 80 × 24 at 640 × 384, then 120 × 44 at 960 × 704 | Keyboard and pointer chose the detour. A queued click from the previous layout spent no movement. Confirming Fireball after resize used the same selected square. [Exploration test](internal/lobby/westgate_exploration_test.go) · [Spell test](internal/lobby/westgate_spells_test.go) |
| Standalone PTY with a simulated Kitty reply | 80 × 24 | The standalone door probed graphics and restored input on exit. A hosted profile without Kitty returned before contacting the world. [Lobby tests](internal/lobby/lobby_test.go) |

## Frame bytes and timings

Measured on Apple Silicon with Chromium 159.0.8154.58 and loopback networking.
Both launchers ran game revision `94cdf77`. The native build used the
recorded shared-library dependency `b7c6edc`. The packaged build compiled
against `doorgames-common` `1e4d57b`. Each cold measurement is one first
encounter draw from a fresh ruler after the BBS and world server start. Warm
measurements are six alternating cursor moves within the same encounter.
The timing starts at Playwright’s key submission and ends after the new Kitty
PNG has arrived and the browser reports an image paint. It is an end-to-end
observation, including harness and browser scheduling. Kitty bytes include the
base64 chunks and graphics escape sequences. The counts exclude text output,
audio packets, and the outer WebSocket and network framing.

| Launcher and browser profile | Sample | Logical PNG | PNG bytes | Kitty bytes | Observed ms, median (range) |
| --- | --- | --- | ---: | ---: | ---: |
| Native 80 × 25 | First draw | 512 × 320 | 14,330 | 19,202 | 38 (one draw) |
| Native 80 × 25 | Warm cursor | 512 × 320 | 14,330–14,336 | 19,202–19,210 | 23 (20–44) |
| Native 80 × 43 | First draw | 512 × 384 | 14,309 | 19,174 | 20 (one draw) |
| Native 80 × 43 | Warm cursor | 512 × 384 | 14,309–14,365 | 19,174–19,250 | 27.5 (21–46) |
| Packaged 80 × 25 | First draw | 512 × 320 | 12,886 | 17,278 | 37 (one draw) |
| Packaged 80 × 25 | Warm cursor | 512 × 320 | 12,886–12,901 | 17,278–17,298 | 23 (21–45) |
| Packaged 80 × 43 | First draw | 512 × 384 | 12,479 | 16,734 | 35 (one draw) |
| Packaged 80 × 43 | Warm cursor | 512 × 384 | 12,479–12,518 | 16,734–16,786 | 31.5 (20–46) |

These profiles use different approaches. Visible terrain, actor count, and the
initial initiative roll affect PNG size. Each launch used a fresh world and
the normal randomized encounter seed.

## Art and replay

- The founder preview keeps the thief’s hood and body recognizable with either
  weapon. The dagger has a short bright diagonal blade. The readied shortbow
  has an upright curved limb and horizontal arrow. Shield-equipped founders
  keep the shield visible off hand. Both slinger coats survive reconnect. The
  drake’s raised plates, taut chain, and threatened square survive reduced
  motion. [Tactical actor review sheet](art/tiles/westgate-actors/review.png) ·
  [Door acceptance tests](internal/lobby/actor_art_test.go)
- The built-in pump-house scene preserves its image and saved gear after
  installing Copper River, rejecting an invalid replacement, restoring the
  default, and restarting the worker. New scenes take the latest installed
  art and keep that revision on reconnect. The winch receipt also replays
  identically after a worker restart. [Art upgrade](internal/westgateui/art_skin_test.go) ·
  [Winch replay](internal/worker/westgate_test.go)
- The normal Renegade browser on `94cdf77` completed the Drowned Orchard
  rescue through the maintenance stair and returned for the relief lining inspection on an
  installed rain-marks version. The upgrade rehearsal opens both crossings.
  The older Orchard retains its original clear-stair action and replays its
  saved movement receipt after update and restart. The older Pump House also
  resumes and frees the pin with its original rule. [Orchard bundle](internal/expedition/drowned-orchard.json) ·
  [Two-site upgrade rehearsal](internal/worker/orchard_test.go)
- On game build `ea0cc74`, the browser and authenticated MCP journal showed
  the tannery troll fall and rise. The castle breath missed the adventurer who sheltered in a
  recess with reduced motion enabled. [Signature encounters](SIGNATURE-ENCOUNTERS.md)
- On game build `b08243b`, the compact browser funded a Temple infirmary
  with zero movement available. The town spent the quoted 8 timber, 6 stone, and 80 gold. Returning from Town
  preserved the saved scene and the selected dungeon square. [Town management test](internal/lobby/town_management_test.go)

## Paired browser and MCP playtest

Start a fresh world for each run with the same native Renegade Play launcher
described above. Supply two or six adventurers per company. The script creates
two disposable accounts and their game credentials through the browser’s
Account Settings. It founds the companies, establishes a pact and a Follow
rendezvous, then takes control of the lead ruler through the browser and
chooses Gallery stairs.

```sh
node scripts/afterbaud-paired-playtest.cjs http://localhost:62385 2
node scripts/afterbaud-paired-playtest.cjs http://localhost:62386 6
```

Chromium 159.0.8154.58 ran the trials against game revision `8011fce` on
Apple Silicon with loopback networking. The script selects Defend for a wounded
figure, Guard for a figure near a visible foe, and End turn otherwise. Decision
time starts when the controller can observe its active figure and ends when
the order commits. Waiting starts at
that controller’s previous commit and ends when it can observe its next
activation. Consecutive activations under one controller may take less than
one millisecond on the MCP client. Browser repaint and polling, loopback
traffic, and opposing activations are included in the observed intervals.
These measurements cover scripted tactical choices and input overhead.

| Adventurers | Client | Orders | Decision ms, median (range) | Waiting ms, median (range) |
| ---: | --- | ---: | ---: | ---: |
| 4 | Chromium browser, 80 × 43 | 4 | 10.5 (9–18) | 379 (52–382) |
| 4 | Authenticated MCP, HTTP | 4 | 7 (6–9) | 0 (0–438) |
| 12 | Chromium browser, 80 × 43 | 12 | 12 (8–30) | 54 (53–428) |
| 12 | Authenticated MCP, HTTP | 12 | 8.5 (7–16) | 0 (0–635) |

The four-adventurer run navigates both companies to the locker. The MCP client
discards the application response to its winch command and starts a fresh
session. Resending the original command ID and revisions returns the same
receipt. Both rulers’ journals contain one crossing event. At the locker the
browser and MCP submit competing inputs from the same scene revision.
Initiative gives the browser’s active adventurer the claim, and the other
attempt is refused. The browser shows one owned millwright’s hook, while the
MCP ruler’s property list has none. Both journals show the claim.

The browser then releases control of its ruler. The MCP ally initially has
no actions on that ruler’s turn and sees the reconnect grace. After the grace
expires, the appointed ally commits one relief order on that ruler’s active
figure. The browser returns through the normal menu to the saved scene, and
both journals show one relief event. The harness checks the event counts and
prints the observed revisions and cursors without printing credentials.
In the recorded four-adventurer run, the winch committed at revision 19, the
locker at 30, and relief at 31 after a 119.985-second observed wait. Both
journals reached cursor 31. The browser resumed the same activation after
the ally’s move.

## Campaign rollover and first-week advancement

The [campaign recovery rehearsal](internal/worker/campaign_week_test.go) in
`db0f772` backs up a live world just before the board reset, with a timber wagon in transit
and two companies pursuing the same Westgate occurrence. The restored
worker keeps the earlier company's assigned December 9 day while a new
caller receives December 11. Six timber reaches its buyer and twelve gold
moves from escrow to the seller. Two companies keep their mission claims,
one opens freight, and only the waiting pursuer receives the rollover
notice. A second restart resets the idle site from cycle 1 to 2. Replayed
dispatch and completion commands retain their original receipts.

The same rehearsal runs seven one-day Westgate occurrences. It stages
each rescue at its final decision with 150 combat XP and 120 mission XP
per eligible company, then commits the exit through the normal worker.
All companies return overland to their guilds on day seven. The tested
treasuries start that visit with 168 gold each.

| Companies | Day-seven XP per hero | First eligible day | Guild quote per company | Gold paid per company |
| --- | ---: | ---: | ---: | ---: |
| Four adventurers | 472½ | 5 | 80 | 80 |
| Six adventurers | 315 | 7 | 120 | 120 |
| Two allied companies of six | 227½ | After the first week | 120 | 0 |

The two allies share combat XP across all twelve active adventurers. Each
company still receives the full mission award. The four- and six-hero
companies attain level two and spend exactly 80 and 120 gold despite retrying
every training order. Both allied companies remain at level one.

## Supply-route war

The campaign rehearsal on the tree merged as `e55fa8f` starts with three
founded rulers, a wounded guard, and seeded treasury stocks and formations. It advances the campaign clock and
restarts the worker between operations. The convoy, siege, civic and court orders
use the ordinary world socket. [Supply-war rehearsal](internal/worker/supply_war_test.go)

Two orders target the same wagon at the ford. One commits. The assigned
offline guard withdraws at the published threshold with 2 HP, so the raider
keeps the wagon, four grain and two timber. The four displaced households
remain in their own record. Replaying the interception returns the original
receipt without transferring the cargo again.

The siege stalls after 48 supplied hours. A wagon delivers twelve grain
while the worker is down, starting the final five supplied days at the
recorded arrival. The worker rejects an assault one second early. Once the
deadline arrives, the attacker opens the gate and holds the square through
an offline garrison activation. The town changes hands with 48 grain, 18
timber, 20 stone and 120 gold.

Two scheduled demolitions leave the old site in ruins. The ally admits the
original settler group and both refugee waves, 28 households in total, for
28 grain and ten timber. Two remaining rebels move to the conqueror’s own
town after a separate parley. A restart preserves the three shelter
admissions, captured cargo and private notices.

The court enters exile when its last town falls. Two reserves evacuate to
the ally and the demolition leaves the original recovery deadline in
place. Two competing resettlement orders yield one new seat with six
households and one grant of provisions. The two reserves return six
campaign hours apart. A restart between arrivals preserves the first
adventurer’s new station and the second’s journey. The field company
travels to the new town and recovers both adventurers with their original
identities and wounds. There is one notice each for exile, founding
eligibility and the new seat.

The default Renegade door in Chromium named Ida and showed her current
health in the guard confirmation. The same screen said that the company
holds its current hex, may fight while the ruler is offline, and can be
wounded or killed. It showed the 25% withdrawal threshold before the order
was accepted. The explanatory text was readable at the tested browser
terminal size.

The compact 80 × 25 native browser on `e55fa8f` stationed Ilen at
Westgate Ford. Authenticated MCP returned the same adventurer and station
with one hero still fielded. The browser returned Ilen to the field and
opened Court again from the dungeon’s Town menu. Both adventurers remained
fielded after reconnect. The hosted Court test and supply-war worker tests
also passed under the race detector on that revision.
[Hosted Court test](internal/lobby/court_test.go) ·
[Supply-war Court test](internal/worker/supply_war_court_test.go)

## Playtest decisions still open

- Establish an acceptable cursor-update budget over a slow serial connection.
  The measured updates each send the visible rectangle again.
- Run a recognition session with independent players using a compact terminal.
  The current review exercises explicit pose and palette cues on known actors.
