# The Realms audio direction

The Realms is high fantasy told through painted pixels on a BBS terminal. Its
sound should make the same promise as the pictures. Give each place a
character and each event weight. Save the brightest, loudest moments for real
danger and the player's own decisions. This document is the sound counterpart
to [ART-DIRECTION.md](ART-DIRECTION.md). Read both before you add a sound, and
follow this one so later agents and artists keep the score consistent.

The machinery lives in three places:

| What | Where |
| --- | --- |
| Which sound plays when, track settings and event mappings | [assets/audio/score.json](assets/audio/score.json), the single source of truth |
| Generation prompts | Music: [Suno](assets/audio/prompts/SUNO.md) and [ElevenLabs](assets/audio/prompts/ELEVENLABS-MUSIC.md), the same tracks in each. Effects: [ElevenLabs](assets/audio/prompts/ELEVENLABS.md) |
| Playback | [internal/doorsound](internal/doorsound) (effects and music buses), [internal/westgateui/sound.go](internal/westgateui/sound.go) (battle board), scene calls in [internal/lobby](internal/lobby) |
| Placeholders, generation and import | [assets/audio/placeholders.py](assets/audio/placeholders.py), [assets/audio/elevenlabs.py](assets/audio/elevenlabs.py) and [assets/audio/import.py](assets/audio/import.py) |

## What a sound from The Realms sounds like

Picture a live chamber orchestra in a warm wooden hall, with folk players
seated among the strings. Recording is close and modern, with real room tone
and analog warmth. Dynamics are intact: nothing is brickwalled, and quiet
passages stay quiet. Harmony is modal. Dorian, mixolydian and lydian give the
world an old, open colour. Phrygian and locrian darken it underground. Avoid
synth leads, trailer "braams", EDM, rock kits and modern pop production. Avoid
music that recalls any particular film or game score.

The art direction asks for full-spectrum colour chosen for each place, not one
grade over everything. The audio counterpart is a distinct palette for each
place, with the score holding them together.

| Place | Visual language | Sound palette |
| --- | --- | --- |
| Westgate River Ward | Red clay roofs, whitewashed timber, flood piers, bottle-green water | Fiddle, hammered dulcimer, low whistle, bodhran in 6/8. Water and wheel rhythms. |
| Upland Slate | Dry stone, slate roofs, deep doorways | Lower and drier. Frame drum, cello drone, wind, fewer high instruments. Use it for future upland tracks. |
| Ruler's hall and court | Compact framed panels, amber accents | Harpsichord and lute continuo, warm strings, the call quoted quietly on horn |
| Temple | Pale stone, candlelight, sanctuary | Wordless choir, organ pedal and bells. No percussion. |
| Overland chart | Painted hexes, atmospheric fog, roads meeting at edge midpoints | Broad strings, the call on horn and a walking frame drum |
| Pump house and drowned orchard | Slate-blue water, dark timber, brass winch, wet chain | Drones with a rubbing minor second, drips and bowed metal. A distant heartbeat drum. |
| Lantern Archive | Shelves, ledgers, an apparition | Glass harmonica, whispered choir and a detuned music box |
| Cinder Tannery and Sunbreak Hall | Vats, ash, a troll that rises, a dragon's breath footprint | Low brass clusters and a slow, enormous drum. The call bends into minor. |
| Battle board | Bright accents reserved for the selected actor and immediate danger | String ostinato, taiko and brass stabs. Use choir only when a great foe is present. |

### The Realms call

One leitmotif ties the score together. A horn leaps up a fifth, then to the
octave, and steps back down: *1 – 5 – 8 – 7 – 5 – 6 – 5*. The answering phrase
falls *4 – 3 – 2 – 1*. The motif is the Realms itself, the promise of a
kingdom worth founding.

| Track | Treatment of the call |
| --- | --- |
| title | Stated in full on horn, answered by choir |
| founding | Hummed softly on solo cello, as a promise |
| hub | Quoted quietly on horn, as the court remembering why it exists |
| wandering | Sung on horn over the road |
| battle, war | Shouted as a battle cry by horns |
| battle-boss | Fights its way through the choir and low brass |
| lair | Bent into minor with a lowered second degree. The promise is in danger. |
| victory | Resolved in major as a fanfare |
| defeat | Falls slowly on cello |

Town, market, temple, camp, dungeon and haunt leave it out. Those places
belong to the people and things that live there, not to the player's crown.

### Tension ladder

Each musical step should be a clear change of state, as each view in the art
direction has a different job.

1. **Rest**: temple, camp. Use no or almost no percussion.
2. **Civic**: hub, town, building, market, founding. Give it a steady pulse.
   It should be pleasant and loop without fatigue.
3. **Journey**: wandering. Make it open and forward-moving.
4. **Dread**: dungeon, haunt, lair. Use drones and sparse sound with no
   melodic hooks. Silence is part of the music.
5. **Combat**: battle and war. Drive the rhythm hard and keep the texture
   clear.
6. **Peril**: battle-boss, with choir, organ and the full weight of the
   orchestra.

A step up should always sound bigger than the step below. Don't make the
dungeon louder than the battle, and don't let the town track crowd the battle
track's energy.

## How music follows play

[score.json](assets/audio/score.json) maps a **scene** to a **track**. Screens
name scenes, and the score chooses the tracks, so a new track never needs a
code change.

| Scene | Where it is asked for | Track |
| --- | --- | --- |
| `title`, `realms` | Landing card and realm picker | title |
| `founding` | Founding a company, recruitment and guild training | founding |
| `hub` | The ruler's adventure hub away from a settlement | hub |
| `settlement` | The hub while the company stands in a settlement, and *Local settlement* | town |
| `town` | Town management, civic orders and caravan routes | building |
| `market` | Equipment and the town chest | market |
| `temple` | Any temple | temple |
| `travel` | Overland map | wandering |
| `camp` | Camp | camp |
| `explore` | Battle board while exploring, unless the site overrides it | dungeon |
| `battle` | Battle board in initiative | battle |
| `boss` | Battle board with a visible foe whose kind is listed in `bosses` | battle-boss |
| `war` | Army, field battles, sieges and relief | war |
| `victory`, `defeat` | Expedition report | victory, defeat |

`sites` overrides the exploration track, the battle track and the footstep
for one expedition site. For example, the Lantern Archive explores to `haunt`
on wooden steps. Add a site entry when a new signature site has its own look.

Timing and transitions:

- **Music never delays a picture.** `Scene` records the wish. `Settle` applies
  it after the next frame is visible. Each graphical screen calls `Settle`
  after presenting a frame. The first upload of a track can be several hundred
  kilobytes, and sending it afterward keeps the frame immediate.
- **Crossfades come from the track's `fade_ms`.** The terminal fades out the
  old track while the new one fades in. Calm tracks use 2.5–3 s. Battle uses
  1.2 s because a fight should arrive quickly. Stingers use 0.3 s.
- **The same track never restarts.** Moving from the hub to the town hall and
  back keeps a shared track playing seamlessly.
- **Victory and defeat play once.** Then the report stays quiet until the next
  scene asks for music.
- **The terminal holds at most three tracks.** The player evicts the least
  recently used one, never the track currently playing.

## Effects

### One voice per beat

TAP plays one stream per bus, and a new cue cuts off the one before it. When
a board update brings several events, only the most consequential plays. Rank
by category, from highest: **creature** → **world** → **magic** → **combat** →
**economy** → **movement** → **ui**. Within a category, the later event wins.
A troll rising outranks the hit that felled it, and a released spell outranks
the footstep that set it up. Design each cue to be complete within its own
length. Don't count on a following cue to finish it.

### Category rules

| Category | Character | Length | Rules |
| --- | --- | --- | --- |
| ui | Wood, brass and parchment. Tactile, dry and almost subliminal. | 40–260 ms | Keyboard and wheel focus moves tick. **Pointer hover is silent**, because hovering is browsing, not deciding. Select confirms. Back closes softly. Error is a dull double knock, never a harsh buzzer. |
| movement | Two footsteps per move, on the surface the art shows | ~300 ms; march ~900 ms | Stone by default, wet in the pump house, ferry fort and orchard, wood in the archive, grass outdoors. |
| combat | Clean, physical and immediate. The attack must be audible in the first 10 ms. | 250–700 ms | Every weapon family sounds different: blade, blunt, bow, sling, claw and bite. A block rings, a hit thuds and a miss only whooshes. |
| magic | Air, shimmer and resonance. Avoid realistic weapon sounds. | 500–900 ms | Wizards crackle and burst. Clerics swell like bells with one voice. Fizzles always descend. |
| creature | Big, organic and wet. The loudest cues in the game. | 1–2 s | Play one only for a visible or *heard* moment. A hidden creature stays hidden, even on headphones. `troll-stir` exists for moments that are heard but not seen. |
| world | Mechanisms and consequences | 0.4–1.8 s | Rescue rises warmly. Loss tolls once. Mechanisms tell the player the state changed. |
| economy | Orders accepted in the lobby | 0.5–1.8 s | Play on an accepted order. A refusal plays `ui-error`. |

### Loudness

| Material | Target | Peak ceiling |
| --- | --- | --- |
| Effects | −22 dBFS active-signal RMS | −3 dBFS sample peak |
| Music | −20 dBFS active RMS in the file, then each track's `volume` (40–60) in the score | −1 dBFS |

Effects therefore sit clearly above music, and the battle track stays louder
than the town track without any per-cue tuning. If one cue jumps out in play,
fix the master. Don't add volume logic in code.

### Brightness follows the art

The art reserves its brightest accents for the selected actor, the proposed
route and immediate danger. Sound does the same:

- High, bright transients belong to the player's own deliberate acts, such as
  select, a released spell or a hit landed, and to danger aimed at the
  player, such as dragon breath or ambush.
- Ambient detail, distant growls and drips stay low and soft.
- Two cues with similar purposes never share a texture. The pump house
  already separates chain, pin and water. Keep that separation for each new
  room.

## Placeholders, then real audio

Every entry has a `status`. `placeholder` is a procedural stand-in from
`placeholders.py`. It is tiny, deterministic and recognizably the right
gesture, but it is not shippable sound design. `final` is a reviewed
recording or a finished original design, such as the six pump-house cues from
`render.py`.

To replace a placeholder:

1. Generate with the prompt for that ID. For effects,
   `assets/audio/elevenlabs.py generate <id>` calls the ElevenLabs
   API with the prompt in [ELEVENLABS.md](assets/audio/prompts/ELEVENLABS.md),
   and `elevenlabs.py pick <id> <take>` imports the take you choose. For
   music, either run `elevenlabs.py generate --music <id>` with
   [ELEVENLABS-MUSIC.md](assets/audio/prompts/ELEVENLABS-MUSIC.md), or work by
   hand on Suno's website from [SUNO.md](assets/audio/prompts/SUNO.md), since
   Suno has no public API. Both prompt files describe the same tracks: change
   them together. Set `ELEVENLABS_PROXY_URL` and `ELEVENLABS_PROXY_KEY` to go
   through simple-llm-proxy instead of using an ElevenLabs key.
2. Import music, and any effect not imported by `pick`, with
   `assets/audio/import.py music|cue <id> <file> [...]`.
   It cuts, folds the loop seam, levels, encodes and marks the entry `final`.
3. Run `go test ./assets/audio`. It checks that every ID has a file, fits its
   TAP bus and has a prompt.
4. Listen in the game. Use the checklist below. Commit the delivery files.
   The lossless masters can live outside the repository unless they are
   original designs.

A sysop can also replace sounds without rebuilding the door. Point
`REALMS_AUDIO_DIR` at a directory laid out like `assets/audio`. A
`music/town.opus`, `sfx/blade-hit.opus` or `score.json` in that directory
takes precedence over the built-in copy. Files outside that directory are
never read. A broken `score.json` falls back to the built-in score.

Record each generated asset's origin and permitted use, as the art direction
requires for images. Use the service, generation date and account plan that
grants commercial use, plus the prompt ID. The score's `notes` field and the
commit message are enough for now.

### Adding a sound

1. Pick an ID in lowercase kebab case. Add it to `score.json` with a
   category, a trigger that names the *visible* event and a one-line sound
   description.
2. Map it from an event kind (`events`), a scene (`scenes`) or a site
   (`sites`). Use a lobby call such as `doorsound.Result(err, "<id>")` only
   for an order that has no event.
3. Write its prompt in the matching prompts file. Add a placeholder recipe in
   `placeholders.py` and run it. The test fails until all three exist.
4. Check that its category rank is right for one voice per beat.

## Technical contract

Sound rides on TAP, the Terminal Audio Protocol, through `bbs-common/tap` and
the doorgames-common session. See also
[SERVICE.md](SERVICE.md#optional-terminal-audio).

- **Effects bus.** Every TAP terminal has it. It uses Ogg Opus, or PCM where
  the file exists, at 48 kHz mono and ≤ 2 s and 256 KiB. The player keeps at
  most 12 cues resident under the session's 16-cue ceiling and releases the
  least recently used one.
- **Music bus.** Only terminals that negotiate the `rg-mix-1` extension have
  one. These include the Renegade web terminal and TAP-enabled Ghostty. Music
  is Ogg Opus at 48 kHz, mono or stereo, ≤ 180 s and ≤ 1 MiB (48 kbps stereo
  fits), and loops with `L=forever`. Without the extension, music stays
  silent and effects behave exactly as before.
- **Music pools.** A looping track may list `variants` in score.json: more
  takes of the same piece. The player starts a scene on a random take and,
  as it nears its end, crossfades (the track's `fade_ms`, at least 3 s) into
  the next. It checks the clock once a second while the caller waits at a
  prompt, and on every settled frame. At most two takes are resident: the
  one playing and the one fading in. A one-take track simply loops, as
  before. Generating music costs little compared to composing it, so keep
  every take that fits and reject only the ones that miss.
- **Failure.** Any write failure silences the rest of the connection. A
  hangup still follows the normal reconnect rule.
- **Mute.** `S` on the battle board toggles all sound and stops the music
  with a 600 ms fade. Unmuting resumes the current scene's track.
  `Player.ToggleMusic` switches only the music bus and is ready for a
  settings screen.
- **Reconnect and replay.** Board cues follow scene revisions, so a reconnect
  replays nothing. Music for the visible scene starts again, which is correct.

## Review checklist

Run the pump house, one signature site, the overland map and a town on the
Renegade web terminal with sound on.

- Does every transition between the hub, the town hall, the temple and the hub
  crossfade without restarting the hub track?
- Does exploration turn to battle music on first contact, and to boss music
  only once the troll, dragon or drake is visible?
- Do the hit, block and miss on one turn sound clearly different?
- Can you play by keyboard alone, hear focus ticks and confirmations, and hear
  nothing while you move the mouse?
- Does each loop point pass three times without a click, gap or tempo jump?
- Muted, does the game look and behave the same as with sound on?
- Without the mix extension, do effects still play and is music silent?
