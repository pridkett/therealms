# ElevenLabs prompts for The Realms effects

One section per placeholder cue in [score.json](../score.json). Read the [audio direction](../../../AUDIO-DIRECTION.md) first, especially *Effects* and *One voice per beat*.

## How to generate

Use the API script. It reads the Prompt, Duration and Prompt influence below, so this file stays the only description of each cue:

```sh
export ELEVENLABS_API_KEY=...                                   # direct: elevenlabs.io > Profile > API keys
# or through simple-llm-proxy, which holds the ElevenLabs key:
#   export ELEVENLABS_PROXY_URL=https://your-proxy  ELEVENLABS_PROXY_KEY=<app key>
#   (model aliases: ELEVENLABS_SFX_MODEL, default game-sfx; ELEVENLABS_MUSIC_MODEL, default game-music)
assets/audio/elevenlabs.py list                         # cues, status, takes so far
assets/audio/elevenlabs.py generate --category combat   # 4 takes of each placeholder cue
assets/audio/elevenlabs.py generate ui-move ui-select --takes 6
assets/audio/elevenlabs.py generate --all --dry-run     # what would be requested, and how much audio
assets/audio/elevenlabs.py pick ui-move 3               # import take 3
```

- **Takes.** Takes land in `assets/audio/takes/<id>/take-N.mp3`, which is git-ignored. Keep the take whose attack is immediate and whose texture is distinct from its neighbours in the same category. A hit should never be mistaken for a block.
- **Picking.** `pick` runs the import below and marks the cue final. To import without listening, pass `--pick N` to `generate`.
- **Finished cues are skipped.** `--all` and `--category` pass over cues that are already final. Name a cue, or add `--force`, to redo it.
- **Model and format.** Directly, the default model is `eleven_text_to_sound_v2`; `--model eleven_text_to_sound_v3` selects the newer one. Through the proxy, `--model` is a proxy alias, and the alias picks the ElevenLabs model. The default format is `opus_48000_128`: Ogg Opus at 48 kHz, the codec and rate the game ships, so a take is never resampled or passed through MP3. If your plan refuses it, use `--format mp3_44100_128`, which every plan allows.
- **Loop is always off.** Every cue here is a one-shot.
- **Proxy.** With `ELEVENLABS_PROXY_URL` set, requests go to the proxy's `/v1/sound-generation` with `Authorization: Bearer $ELEVENLABS_PROXY_KEY` and `model` set to the alias. The proxy prints an accounting ID for each request. Give the app key `allowed_models` for the aliases it needs. `elevenlabs.py models` lists the aliases the key may use. When `game-sfx` or `game-music` is not among them, the script uses the one alias whose name says sfx, sound or music, or else stops and lists them all.
- **Music.** The same script generates music from [ELEVENLABS-MUSIC.md](ELEVENLABS-MUSIC.md) with `--music`.

To use the website instead, open **Sound Effects**, paste the **Prompt**, set **Duration** and **Prompt influence** (0.6 means 60%) and leave **Loop** off. Then import the download the same way the script does, which trims leading silence, cuts to the score's `duration_ms`, levels to −22 dBFS RMS and writes Opus and PCM:

```sh
assets/audio/import.py cue <id> ~/Downloads/<file>
```

Every effect must stay under 2 s, the TAP clip limit. The six original cues (`hit`, `spell`, `notification`, `chain-strain`, `locking-pin`, `gate-rush`) are finished designs rendered by `render.py`. They have no prompts here.

---

# Interface

## ui-move

- **Trigger:** Keyboard or wheel moves menu focus (never mouse hover). Delivered length about 45 ms.
- **Prompt:** Single tiny dry wooden bead click, like an abacus bead tapped once, very short, close mic, no reverb, clean.
- **Duration:** 0.5 s · **Prompt influence:** 0.7 · **Loop:** off
- **Note:** Trim to the first click; keep under 60 ms.

## ui-select

- **Trigger:** A menu choice runs. Delivered length about 170 ms.
- **Prompt:** Small brass latch clicking shut followed by a soft high bell overtone, short and satisfying, close mic, dry, clean.
- **Duration:** 0.5 s · **Prompt influence:** 0.6 · **Loop:** off

## ui-back

- **Trigger:** Leaving a screen with Esc or Back. Delivered length about 140 ms.
- **Prompt:** Soft leather-bound book closing gently, muted thump, short, close mic, dry room.
- **Duration:** 0.5 s · **Prompt influence:** 0.6 · **Loop:** off

## ui-error

- **Trigger:** An order is refused or unavailable. Delivered length about 200 ms.
- **Prompt:** Two dull knocks on a thick oak door, the second slightly lower, short and muted, close mic, dry.
- **Duration:** 0.5 s · **Prompt influence:** 0.7 · **Loop:** off

## ui-page

- **Trigger:** A letter or document page turns. Delivered length about 260 ms.
- **Prompt:** Single old parchment page turning, crisp but soft, close mic, quiet library.
- **Duration:** 0.6 s · **Prompt influence:** 0.6 · **Loop:** off

---

# Movement

## step-stone

- **Trigger:** A figure steps across stone. Delivered length about 320 ms.
- **Prompt:** Two leather boot footsteps on dry flagstone floor with light grit, medieval dungeon, close, short stone reverb.
- **Duration:** 0.6 s · **Prompt influence:** 0.6 · **Loop:** off
- **Note:** Keep exactly two steps.

## step-wet

- **Trigger:** A figure steps on wet stone or shallows. Delivered length about 340 ms.
- **Prompt:** Two leather boot footsteps on wet stone with shallow puddle splashes, dripping underground waterworks, short reverb.
- **Duration:** 0.6 s · **Prompt influence:** 0.6 · **Loop:** off
- **Note:** Keep exactly two steps.

## step-grass

- **Trigger:** A figure steps outdoors. Delivered length about 320 ms.
- **Prompt:** Two soft leather boot footsteps through grass and damp earth outdoors, light rustle, no wind, close mic.
- **Duration:** 0.6 s · **Prompt influence:** 0.6 · **Loop:** off
- **Note:** Keep exactly two steps.

## step-wood

- **Trigger:** A figure steps on boards. Delivered length about 320 ms.
- **Prompt:** Two hollow boot footsteps on old wooden floorboards with a faint creak, quiet old library, short room reverb.
- **Duration:** 0.6 s · **Prompt influence:** 0.6 · **Loop:** off
- **Note:** Keep exactly two steps.

## march

- **Trigger:** The company moves one hex overland. Delivered length about 900 ms.
- **Prompt:** Small band of adventurers marching on a dirt road, several boots in step, a backpack jingling with buckles, one horse snorts, outdoors, short.
- **Duration:** 1.5 s · **Prompt influence:** 0.5 · **Loop:** off

---

# World and exploration

## door-creak

- **Trigger:** A heavy door swings open. Delivered length about 800 ms.
- **Prompt:** Heavy iron-hinged oak door creaking slowly open in a stone dungeon, ending in a soft thud against the wall.
- **Duration:** 1.5 s · **Prompt influence:** 0.5 · **Loop:** off

---

# Combat

## blade-swing

- **Trigger:** A melee attack misses. Delivered length about 260 ms.
- **Prompt:** Single fast sword swing whoosh through empty air, a miss, close and crisp, no impact.
- **Duration:** 0.5 s · **Prompt influence:** 0.6 · **Loop:** off

## blade-hit

- **Trigger:** A sword or dagger strikes home. Delivered length about 300 ms.
- **Prompt:** Steel sword slicing through a leather jerkin into a body, sharp impact with a short metallic ring, fantasy combat, close.
- **Duration:** 0.5 s · **Prompt influence:** 0.6 · **Loop:** off

## blunt-hit

- **Trigger:** A mace, club or fist lands. Delivered length about 280 ms.
- **Prompt:** Heavy wooden mace striking chain mail and a body, deep thump with a rattle of rings, fantasy combat, close.
- **Duration:** 0.5 s · **Prompt influence:** 0.6 · **Loop:** off

## arrow-hit

- **Trigger:** A bow shot hits. Delivered length about 420 ms.
- **Prompt:** Longbow string twang, short arrow whistle in flight, then a solid thunk as it hits a wooden shield and flesh, fantasy combat.
- **Duration:** 1.0 s · **Prompt influence:** 0.6 · **Loop:** off

## sling-hit

- **Trigger:** A slinger's stone hits. Delivered length about 520 ms.
- **Prompt:** Leather sling whirling twice, sharp release snap, then a stone cracking hard against an iron helmet, fantasy combat.
- **Duration:** 1.0 s · **Prompt influence:** 0.6 · **Loop:** off

## claw-hit

- **Trigger:** A beast rakes with claws. Delivered length about 300 ms.
- **Prompt:** Fast vicious rake of animal claws tearing cloth and skin with a short snarl from a lean predator, close.
- **Duration:** 0.6 s · **Prompt influence:** 0.5 · **Loop:** off

## bite

- **Trigger:** A great jaw bites. Delivered length about 420 ms.
- **Prompt:** Huge reptile jaws snapping shut on armour, wet crunch, low hiss, large swamp drake, close.
- **Duration:** 0.8 s · **Prompt influence:** 0.5 · **Loop:** off

## shield-block

- **Trigger:** A guard strike or a blocked shove. Delivered length about 300 ms.
- **Prompt:** Sword glancing off a round iron-rimmed wooden shield, bright metallic clang with a wooden knock, close.
- **Duration:** 0.6 s · **Prompt influence:** 0.6 · **Loop:** off

## shield-raise

- **Trigger:** A figure takes a guard stance. Delivered length about 280 ms.
- **Prompt:** Soldier raising a wooden shield into guard, armour plates shifting, leather strap pulled tight, quiet and close.
- **Duration:** 0.6 s · **Prompt influence:** 0.5 · **Loop:** off

## shove-impact

- **Trigger:** A figure is shoved across the board. Delivered length about 500 ms.
- **Prompt:** Massive creature body-slams an armoured warrior who skids across wet stone, heavy thud and scraping armour.
- **Duration:** 1.0 s · **Prompt influence:** 0.5 · **Loop:** off

## downed

- **Trigger:** An adventurer falls. Delivered length about 700 ms.
- **Prompt:** Armoured adventurer collapsing to a stone floor, chain mail crunch, a dropped sword rings and spins once, final breath.
- **Duration:** 1.2 s · **Prompt influence:** 0.5 · **Loop:** off

## foe-defeated

- **Trigger:** A foe is defeated. Delivered length about 600 ms.
- **Prompt:** Goblin-sized creature collapses with a final exhale, its gear and weapon clattering on stone.
- **Duration:** 1.0 s · **Prompt influence:** 0.5 · **Loop:** off
- **Note:** No voice words.

## foe-fled

- **Trigger:** A foe flees. Delivered length about 600 ms.
- **Prompt:** Small creature scrambling away in panic, quick scrabbling footsteps receding into a dark tunnel.
- **Duration:** 1.0 s · **Prompt influence:** 0.5 · **Loop:** off

## battle-start

- **Trigger:** Initiative: combat begins. Delivered length about 1200 ms.
- **Prompt:** One huge war drum hit with a short low orchestral brass stab and several swords drawn at once, fantasy battle begins.
- **Duration:** 1.5 s · **Prompt influence:** 0.5 · **Loop:** off

## ambush

- **Trigger:** A surprise or a detected ambush. Delivered length about 900 ms.
- **Prompt:** Sudden sharp orchestral string stab with a shout of alarm cut short, ambush surprise, fantasy.
- **Duration:** 1.0 s · **Prompt influence:** 0.5 · **Loop:** off
- **Note:** No intelligible words.

## bleed

- **Trigger:** A wound bleeds. Delivered length about 400 ms.
- **Prompt:** Slow heavy blood drip onto stone followed by a pained, restrained breath, close and quiet.
- **Duration:** 0.8 s · **Prompt influence:** 0.5 · **Loop:** off

---

# Magic

## spell-gather

- **Trigger:** A caster begins a spell. Delivered length about 900 ms.
- **Prompt:** Magical energy gathering around a wizard's hands, rising airy shimmer and soft hum growing in intensity, fantasy spell charge.
- **Duration:** 1.0 s · **Prompt influence:** 0.4 · **Loop:** off

## arcane-burst

- **Trigger:** A wizard releases a spell. Delivered length about 800 ms.
- **Prompt:** Arcane spell released, crackling discharge with a crystalline burst and bright sparkling tail, fantasy wizard magic.
- **Duration:** 1.0 s · **Prompt influence:** 0.4 · **Loop:** off

## holy-light

- **Trigger:** A cleric releases a spell. Delivered length about 900 ms.
- **Prompt:** Divine spell released, warm bell-like swell with a single angelic choir voice, radiant and gentle, fantasy cleric magic.
- **Duration:** 1.2 s · **Prompt influence:** 0.4 · **Loop:** off
- **Note:** No words in the voice.

## fire-burst

- **Trigger:** A flaming shot or fire lands. Delivered length about 900 ms.
- **Prompt:** Flaming arrow igniting and bursting into fire on impact, whoosh of flame, crackle and short roar.
- **Duration:** 1.0 s · **Prompt influence:** 0.5 · **Loop:** off

## heal

- **Trigger:** Health recovers. Delivered length about 900 ms.
- **Prompt:** Healing magic, gentle rising cluster of soft chimes with a relieved breath out, warm and comforting.
- **Duration:** 1.0 s · **Prompt influence:** 0.4 · **Loop:** off

## entangle

- **Trigger:** Vines entangle a target. Delivered length about 800 ms.
- **Prompt:** Magical roots and vines bursting from the ground, creaking and twisting tight around legs, twigs snapping.
- **Duration:** 1.0 s · **Prompt influence:** 0.4 · **Loop:** off

## binding

- **Trigger:** A binding or control takes hold. Delivered length about 700 ms.
- **Prompt:** Magical binding spell, low resonant lock closing with ghostly spectral chains tightening.
- **Duration:** 0.8 s · **Prompt influence:** 0.4 · **Loop:** off

## spell-fizzle

- **Trigger:** A spell is resisted, interrupted or expires. Delivered length about 500 ms.
- **Prompt:** Magic spell failing, energy sputtering out with a descending fizzy sizzle, short.
- **Duration:** 0.6 s · **Prompt influence:** 0.5 · **Loop:** off

---

# Creatures

## troll-roar

- **Trigger:** The troll rises again. Delivered length about 1600 ms.
- **Prompt:** Huge troll rising from the dead, deep guttural roar, wet and furious, in a stone tannery hall with reverb.
- **Duration:** 1.8 s · **Prompt influence:** 0.5 · **Loop:** off

## troll-stir

- **Trigger:** Something huge stirs out of sight (heard, not seen). Delivered length about 1200 ms.
- **Prompt:** Distant low growl and heavy shifting of something enormous in another room, muffled through stone walls.
- **Duration:** 1.4 s · **Prompt influence:** 0.5 · **Loop:** off

## heavy-fall

- **Trigger:** A large creature falls. Delivered length about 900 ms.
- **Prompt:** Enormous creature crashing to a stone floor, deep impact boom, debris and dust settling.
- **Duration:** 1.0 s · **Prompt influence:** 0.5 · **Loop:** off

## dragon-inhale

- **Trigger:** A dragon draws breath. Delivered length about 1500 ms.
- **Prompt:** Huge dragon drawing a deep rasping breath, embers crackling in its throat, building menace, large hall.
- **Duration:** 1.6 s · **Prompt influence:** 0.5 · **Loop:** off

## dragon-breath

- **Trigger:** Dragon fire sweeps the hall. Delivered length about 1800 ms.
- **Prompt:** Roaring torrent of dragon fire sweeping across a stone hall, intense whoosh and roar, stone hissing.
- **Duration:** 2.0 s · **Prompt influence:** 0.5 · **Loop:** off

## drake-surface

- **Trigger:** The mooring drake rises from the water. Delivered length about 1400 ms.
- **Prompt:** Large reptile surging up out of dark water in a flooded pump house, heavy splash and a long menacing hiss.
- **Duration:** 1.6 s · **Prompt influence:** 0.5 · **Loop:** off

## apparition

- **Trigger:** The archive apparition is first seen. Delivered length about 1600 ms.
- **Prompt:** Ghostly breathy wail of a library spirit with pages rustling in a sudden cold draught, eerie reverb.
- **Duration:** 1.8 s · **Prompt influence:** 0.4 · **Loop:** off
- **Note:** No words.

---

# World and exploration

## trap-found

- **Trigger:** A trap is noticed. Delivered length about 400 ms.
- **Prompt:** Faint metallic click of a hidden trap mechanism noticed, followed by a held breath, quiet and tense.
- **Duration:** 0.6 s · **Prompt influence:** 0.6 · **Loop:** off

## trap-disarm

- **Trigger:** A trap is disarmed. Delivered length about 500 ms.
- **Prompt:** Tiny lockpicking tools on metal, a small spring released carefully, quiet satisfying click.
- **Duration:** 0.7 s · **Prompt influence:** 0.6 · **Loop:** off

## trap-spring

- **Trigger:** A trap goes off. Delivered length about 500 ms.
- **Prompt:** Spring trap snapping and several darts whizzing past close to the ear, quick.
- **Duration:** 0.7 s · **Prompt influence:** 0.6 · **Loop:** off

## search

- **Trigger:** Search mode begins. Delivered length about 700 ms.
- **Prompt:** Hands rummaging through dusty wooden crates and cloth sacks, searching, close and quiet.
- **Duration:** 1.0 s · **Prompt influence:** 0.5 · **Loop:** off

## lever

- **Trigger:** A lever is tested. Delivered length about 700 ms.
- **Prompt:** Heavy iron lever pulled, ratcheting gears clicking, ending in a solid wooden clunk.
- **Duration:** 1.0 s · **Prompt influence:** 0.5 · **Loop:** off

## bookcase

- **Trigger:** The archive bookcase rolls aside. Delivered length about 1200 ms.
- **Prompt:** Heavy wooden bookcase grinding across a stone floor, revealing a passage, books shuffling.
- **Duration:** 1.5 s · **Prompt influence:** 0.5 · **Loop:** off

## portcullis

- **Trigger:** A portcullis drops. Delivered length about 1500 ms.
- **Prompt:** Iron chain rattling fast through a pulley, then a heavy portcullis slamming down onto stone.
- **Duration:** 1.8 s · **Prompt influence:** 0.5 · **Loop:** off

## treasure

- **Trigger:** An item or ledger is recovered. Delivered length about 600 ms.
- **Prompt:** Leather satchel opened, a few coins and a heavy bound ledger lifted out, short pleasant jingle.
- **Duration:** 0.8 s · **Prompt influence:** 0.5 · **Loop:** off

## rescue

- **Trigger:** Someone reaches safety. Delivered length about 900 ms.
- **Prompt:** Relieved exhale followed by a warm rising harp figure, rescued villager reaches safety.
- **Duration:** 1.0 s · **Prompt influence:** 0.4 · **Loop:** off

## loss-toll

- **Trigger:** Someone is lost. Delivered length about 1800 ms.
- **Prompt:** Single low funeral bell toll from a stone tower, long natural decay.
- **Duration:** 2.0 s · **Prompt influence:** 0.6 · **Loop:** off

## parley

- **Trigger:** A parley is offered or agreed. Delivered length about 700 ms.
- **Prompt:** Weapons lowered and sheathed, then a single short note on a wooden horn, calling for a parley.
- **Duration:** 1.0 s · **Prompt influence:** 0.5 · **Loop:** off

## blade-draw

- **Trigger:** A parley is refused. Delivered length about 600 ms.
- **Prompt:** Sword drawn slowly from a leather scabbard, ringing steel, threatening.
- **Duration:** 0.8 s · **Prompt influence:** 0.6 · **Loop:** off

## drag

- **Trigger:** A casualty is carried or dragged. Delivered length about 900 ms.
- **Prompt:** Wounded body dragged on a cloak over stone, strained breathing of the rescuer.
- **Duration:** 1.0 s · **Prompt influence:** 0.5 · **Loop:** off

## retreat

- **Trigger:** The company retreats. Delivered length about 900 ms.
- **Prompt:** Several armoured adventurers running away, footsteps and jingling armour fading into distance.
- **Duration:** 1.0 s · **Prompt influence:** 0.5 · **Loop:** off

---

# Realm and economy

## coins

- **Trigger:** Gold changes hands. Delivered length about 500 ms.
- **Prompt:** Handful of gold coins poured onto a wooden shop counter, bright jingle.
- **Duration:** 0.6 s · **Prompt influence:** 0.6 · **Loop:** off

## build

- **Trigger:** Construction or a civic order is placed. Delivered length about 900 ms.
- **Prompt:** Three hammer strikes on a timber beam and one long hand saw stroke, medieval carpentry.
- **Duration:** 1.0 s · **Prompt influence:** 0.5 · **Loop:** off

## gear

- **Trigger:** Equipment changes hands or is enchanted. Delivered length about 500 ms.
- **Prompt:** Armour buckles fastened and chain mail settling onto shoulders, short.
- **Duration:** 0.6 s · **Prompt influence:** 0.5 · **Loop:** off

## recruit

- **Trigger:** A hero joins. Delivered length about 900 ms.
- **Prompt:** Two gauntleted hands clasping in a firm handshake, then a short bright brass horn note.
- **Duration:** 1.0 s · **Prompt influence:** 0.5 · **Loop:** off

## level-up

- **Trigger:** Training completes. Delivered length about 1300 ms.
- **Prompt:** Ascending golden arpeggio on harp and glockenspiel with a magical shimmer, triumphant and short, fantasy level up.
- **Duration:** 1.4 s · **Prompt influence:** 0.4 · **Loop:** off

## temple-heal

- **Trigger:** A temple treatment is paid for. Delivered length about 1500 ms.
- **Prompt:** Small brass hand bell rung once in a stone temple, followed by a warm soft choir swell.
- **Duration:** 1.6 s · **Prompt influence:** 0.4 · **Loop:** off
- **Note:** No words.

## war-horn

- **Trigger:** An army order or field battle command. Delivered length about 1800 ms.
- **Prompt:** Deep ox-horn war call blown once, echoing across a wide valley, ancient and martial.
- **Duration:** 2.0 s · **Prompt influence:** 0.5 · **Loop:** off

## siege-bell

- **Trigger:** A siege order. Delivered length about 1800 ms.
- **Prompt:** Urgent alarm bell rung three times from a stone tower, city under siege.
- **Duration:** 2.0 s · **Prompt influence:** 0.6 · **Loop:** off
