# Westgate release playtest

## Reproduce the launch checks

Use a disposable Renegade checkout and a fresh world. The harness creates two
BBS accounts and an MCP credential. It operates on the shared pin and winch,
so repeat a measurement on a fresh world. The credential stays in the test
process. The report records no credentials, account names, or session IDs.

Build the current Realms binary into the isolated launcher’s `bin` directory.
Start the Renegade checkout with `./scripts/play.sh`, pointing
`DOORGAMES_BIN_DIR` at that directory and `DOORGAMES_ROOT` at a separate world
folder. For the packaged profile, start `./scripts/play.sh docker` in the
isolated checkout with a unique `PLAY_PROJECT`, `PLAY_PORT`, and `PLAY_SSH_PORT`.
The package run used the door catalog fix from [Renegade #101](https://github.com/pridkett/renegade-go/pull/101).

Run the following from The Realms checkout with Node.js, Playwright, and Chrome
available. Set `PLAYWRIGHT_MODULE` to the installed Playwright or
`playwright-core` package directory if it is outside Node’s module search path.

```sh
node scripts/renegade-playtest.cjs http://localhost:62385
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
| Chromium 159, packaged Renegade Play browser | 80 × 25 and 80 × 43 | Both layouts rendered through the installed Games menu. A negotiated cue played, the muted winch committed with a visible signal, and MCP read the same allowance, fixture state, and durable crossing event. |
| Hosted PTY with Kitty protocol | 80 × 24 at 640 × 384, then 120 × 44 at 960 × 704 | Keyboard and pointer chose the detour. A queued click from the previous layout spent no movement. Confirming Fireball after resize used the same selected square. [Exploration test](internal/lobby/westgate_exploration_test.go) · [Spell test](internal/lobby/westgate_spells_test.go) |
| Standalone PTY with a simulated Kitty reply | 80 × 24 | The standalone door probed graphics and restored input on exit. A hosted profile without Kitty returned before contacting the world. [Lobby tests](internal/lobby/lobby_test.go) |

## Frame bytes and timings

Measured on Apple Silicon with Chromium 159.0.8154.58 and loopback networking.
The tested game revision was `445a21a`. Each cold measurement is one first
encounter draw from a fresh ruler after the BBS and world server start. Warm
measurements are six alternating cursor moves within the same encounter.
The timing starts at Playwright’s key submission and ends after the new Kitty
PNG has arrived and the browser reports an image paint. It is an end-to-end
observation, including harness and browser scheduling. Kitty bytes include the
base64 chunks and graphics escape sequences. The counts exclude text output,
audio packets, and the outer WebSocket and network framing.

| Launcher and browser profile | Sample | Logical PNG | PNG bytes | Kitty bytes | Observed ms, median (range) |
| --- | --- | --- | ---: | ---: | ---: |
| Native 80 × 25 | First draw | 512 × 320 | 14,349 | 19,226 | 19 (one draw) |
| Native 80 × 25 | Warm cursor | 512 × 320 | 14,349–14,355 | 19,226–19,234 | 22.5 (21–40) |
| Native 80 × 43 | First draw | 512 × 384 | 14,293 | 19,154 | 19 (one draw) |
| Native 80 × 43 | Warm cursor | 512 × 384 | 14,293–14,347 | 19,154–19,226 | 23.5 (22–45) |
| Packaged 80 × 25 | First draw | 512 × 320 | 12,880 | 17,270 | 19 (one draw) |
| Packaged 80 × 25 | Warm cursor | 512 × 320 | 12,880–12,900 | 17,270–17,294 | 23.5 (19–36) |
| Packaged 80 × 43 | First draw | 512 × 384 | 12,479 | 16,734 | 18 (one draw) |
| Packaged 80 × 43 | Warm cursor | 512 × 384 | 12,479–12,518 | 16,734–16,786 | 21.5 (20–38) |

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
- The playable Orchard bundle opens either crossing and supports the relief
  lining inspection. The older Orchard retains its original clear-stair
  action and accepts a replayed move after installing the new version and
  restarting. The Pump House resumes its saved state and frees the pin with
  the same rule as before the Orchard update. [Orchard bundle](internal/expedition/drowned-orchard.json) ·
  [Two-site upgrade rehearsal](internal/worker/orchard_test.go)

## Playtest decisions still open

- Establish an acceptable cursor-update budget over a slow serial connection.
  The measured updates each send the visible rectangle again.
- Run a recognition session with independent players using a compact terminal.
  The current review exercises explicit pose and palette cues on known actors.
- Use the dedicated two-party receipts and timing from
  [#34](https://github.com/pridkett/therealms/issues/34) to measure time waiting
  for a controller alongside the four- and twelve-adventurer scenarios.
- Finish the campaign rehearsals for rollover and supply-route war.
  [Rollover](https://github.com/pridkett/therealms/issues/48) ·
  [Supply-route war](https://github.com/pridkett/therealms/issues/58)
