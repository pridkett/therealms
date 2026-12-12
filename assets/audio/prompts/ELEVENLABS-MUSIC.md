# ElevenLabs music prompts for The Realms score

These prompts cover the same tracks as [SUNO.md](SUNO.md), rewritten for ElevenLabs Music, which takes one prose prompt and a length. Read the [audio direction](../../../AUDIO-DIRECTION.md) first. Keep this file and SUNO.md in step: when a track's style changes, change it in both.

## How to generate

```sh
assets/audio/elevenlabs.py generate --music hub --takes 4     # four 150 s takes
assets/audio/elevenlabs.py reject --music hub 3               # set aside the ones that miss (kept, unused)
assets/audio/elevenlabs.py pick --music hub all --rating 3    # accept every unreviewed take into the pool
assets/audio/elevenlabs.py ui                                 # or listen, tick and save in a browser
assets/audio/elevenlabs.py generate --music --all --dry-run   # what a full pass would request
```

- **Request.** The script sends the **Prompt** with `music_length_ms` set from **Length** and `force_instrumental` on.
- **Length.** Loops ask for 150 s, so a take plays two and a half minutes before the game moves on. Music may run up to 180 s within the 1 MiB TAP limit at 48 kbps. Stingers ask for 12 s.
- **Pools, not picks.** A looping track keeps a pool of takes, and the game crossfades from one to the next as each nears its end. A scene with four takes plays about ten minutes before anything repeats. So keep every take that fits the scene, and reject only the ones that miss (the wrong mood, a vocal that crept in, a muddy mix, a stray tempo change). Accepted takes become `music/<id>.opus`, `.2.opus`, `.3.opus` and so on, best rated first, listed under `variants` in score.json. Un-accept or reject a take later and it leaves the pool. Rejected takes stay in `takes/` in case you change your mind.
- **Cutting.** [import.py](../import.py) `music` keeps as many whole bars of the score's tempo as the take holds, folds the loop seam (a take still loops if the game cannot rotate it), levels to −20 dBFS and encodes Opus at 48 kbps. Pass `--start` to skip an intro, or `--length` for a stinger.
- **No exclude field.** ElevenLabs takes a single prompt, so each prompt ends with "Avoid: …" instead of Suno's separate list.
- **The leitmotif.** The Realms call is described the same way as in SUNO.md: "a noble horn motif that leaps up a fifth then to the octave". Keep the take that resembles it most.

---

## title

- **Used for:** title card and realm picker. Loops. 84 BPM, D minor, 8 bars.
- **Prompt:** High fantasy orchestral overture, live chamber orchestra in a warm wooden hall, analog warmth, dynamic, modal harmony. 84 BPM, D minor turning toward F major. A noble solo French horn states a heroic motif that leaps up a fifth then to the octave and falls back by step, answered by a wordless mixed choir. Rich legato strings, low brass swells, harp glissandi, deep taiko and timpani on the downbeats. Grand, ancient, hopeful; the opening of a long adventure across kingdoms. Steady tempo, even phrase lengths, sustained full section that can loop. Form: Intro: solo horn call; Main Theme: full orchestra and choir, steady; Main Theme repeat: same energy; Outro: horn call returns. Keep the tempo rock steady and the main section even from bar to bar so it can be cut into a seamless loop; no fade-out, no big final climax. Instrumental only, no vocals. Avoid: electronic, synth lead, EDM, trap drums, rock guitar, piano solo, modern pop.
- **Length:** 150 s · **Instrumental:** yes
- **Import:** start at the first downbeat of *Main Theme*. Eight bars at 84 BPM run 22.9 s.

## founding

- **Used for:** founding a company, character sheets, recruitment, guild training. Loops. 72 BPM, G lydian, 8 bars.
- **Prompt:** Gentle high fantasy chamber piece, warm wooden hall, intimate close mics, analog warmth. 72 BPM, G lydian, bright and hopeful. Concert harp arpeggios carry the pulse, solo cello hums a noble motif that leaps up a fifth then to the octave, soft string pad, a little celesta and low whistle. Feels like choosing your companions at dawn before the road. Calm, curious, no percussion except soft frame drum, even and loopable. Form: Intro: harp alone; Theme: cello melody over harp; Theme variation: whistle answers; Outro: harp alone. Keep the tempo rock steady and the main section even from bar to bar so it can be cut into a seamless loop; no fade-out, no big final climax. Instrumental only, no vocals. Avoid: electronic, heavy drums, brass fanfare, piano, modern pop, ambient drone.
- **Length:** 150 s · **Instrumental:** yes
- **Import:** eight bars at 72 BPM run 26.7 s. Start where the cello enters.

## hub

- **Used for:** the ruler's adventure hub, court, messages and mission board. Loops. 80 BPM, B-flat major, 8 bars.
- **Prompt:** Regal high fantasy court music, live chamber orchestra in a stone hall with a fire lit, warm analog mix. 80 BPM, B-flat major, measured and dignified. Warm string section, harpsichord and lute continuo, a French horn quietly quotes a noble rising motif, soft brushed snare and low pizzicato bass. The ruler weighing reports at a council table. Unhurried, warm, steady tempo, and loopable without a climax. Form: Intro; Verse: strings and harpsichord; Verse: horn melody joins; Outro. Keep the tempo rock steady and the main section even from bar to bar so it can be cut into a seamless loop; no fade-out, no big final climax. Instrumental only, no vocals. Avoid: electronic, epic drums, choir, battle, synth, modern pop.
- **Length:** 150 s · **Instrumental:** yes
- **Import:** eight bars at 80 BPM run 24 s.

## town

- **Used for:** inside a settlement, such as the Westgate river ward. Loops. 104 BPM in 6/8, A mixolydian, 8 bars.
- **Prompt:** Lively high fantasy folk town music in 6/8 jig time, live acoustic ensemble in a timber hall, warm and close. 104 BPM dotted-quarter pulse, A mixolydian. Fiddle and low whistle trade the tune, hammered dulcimer sparkles, bodhran and tambourine drive the lilt, plucked lute and upright bass. Busy river market, red roofs and a turning water wheel, friendly faces. Cheerful but not silly, steady and loopable. Form: Intro: bodhran and lute; Jig A: fiddle melody; Jig B: whistle melody; Jig A. Keep the tempo rock steady and the main section even from bar to bar so it can be cut into a seamless loop; no fade-out, no big final climax. Instrumental only, no vocals. Avoid: electronic, orchestra, choir, rock drums, synth, bagpipes.
- **Length:** 150 s · **Instrumental:** yes
- **Import:** use `--beats 3`. The score counts a 6/8 bar as three beats at 104 BPM, so eight bars run about 13.8 s. If the take has a dotted-quarter pulse of 104, use `--beats 2`. Check that the cut lands on a bar line. A longer loop, such as `--bars 16`, sounds less repetitive.

## building

- **Used for:** town management, construction, civic orders, outposts and caravans. Loops. 112 BPM, C major, 8 bars.
- **Prompt:** Industrious high fantasy work music, live orchestra in a wooden hall, punchy but warm. 112 BPM, C major, proud and purposeful. Marcato low strings in a driving ostinato, mallets and marimba-like wood, an anvil strike on the backbeat, staccato woodwinds, horns state a short rising motif. Builders raising timber and stone, wagons rolling out. Steady groove with no big climax, loopable. Form: Intro: strings ostinato; Main: full groove with anvil; Main: horns join; Outro. Keep the tempo rock steady and the main section even from bar to bar so it can be cut into a seamless loop; no fade-out, no big final climax. Instrumental only, no vocals. Avoid: electronic, synth, choir, epic trailer, rock, ambient.
- **Length:** 150 s · **Instrumental:** yes
- **Import:** eight bars at 112 BPM run 17.1 s. Sixteen bars, 34.3 s, sound less repetitive.

## market

- **Used for:** equipment, trading, the town chest and buying and selling. Loops. 116 BPM, E dorian, 8 bars.
- **Prompt:** Playful high fantasy market music, small acoustic ensemble in a timber hall, close and warm. 116 BPM, E dorian. Plucked lute and recorder banter, tambourine and finger cymbals, pizzicato bass, a cheeky clarinet answer. Merchants haggling over swords and cloaks under awnings. Light, bouncy and steady, loopable. Form: Intro: lute; Tune: recorder; Tune: clarinet answer; Outro. Keep the tempo rock steady and the main section even from bar to bar so it can be cut into a seamless loop; no fade-out, no big final climax. Instrumental only, no vocals. Avoid: electronic, orchestra brass, choir, heavy drums, synth, modern pop.
- **Length:** 150 s · **Instrumental:** yes
- **Import:** eight bars at 116 BPM run 16.6 s. Sixteen bars run 33.1 s.

## temple

- **Used for:** temples, healing and raising the fallen. Loops. 60 BPM, F lydian, 6 bars.
- **Prompt:** Sacred high fantasy sanctuary music, cathedral reverb but clear, warm. 60 BPM, F lydian, serene and luminous. Wordless mixed choir sustains soft chords, pipe organ pedal tones, distant tuned temple bells, a solo violin line floating above. No percussion. Candlelight on pale stone, healers at work. Calm, timeless, loopable. Form: Intro: organ pedal; Choir: sustained chords; Choir and violin; Outro: bells. Keep the tempo rock steady and the main section even from bar to bar so it can be cut into a seamless loop; no fade-out, no big final climax. Instrumental only, no vocals. Avoid: vocals with words, drums, percussion, electronic, synth, gospel, pop ballad.
- **Length:** 150 s · **Instrumental:** yes
- **Import:** six bars at 60 BPM run 24 s. Use `--seam-ms 600` because long reverb tails need a longer fold.

## wandering

- **Used for:** overland travel and the regional map. Loops. 92 BPM, D major, 8 bars.
- **Prompt:** Sweeping high fantasy travel music, live orchestra in a warm hall, wide and airy. 92 BPM, D major with a turn to B minor. Broad legato strings, the French horn sings a noble motif that leaps up a fifth then to the octave, a steady walking frame drum and soft timpani, flute and harp colour the horizon. A company crossing green valleys and river fords toward far mountains. Adventurous and open, steady tempo, loopable. Form: Intro: walking drum; Theme: horn melody over strings; Theme: strings take the melody; Outro. Keep the tempo rock steady and the main section even from bar to bar so it can be cut into a seamless loop; no fade-out, no big final climax. Instrumental only, no vocals. Avoid: electronic, rock, trailer braams, synth, choir chant, battle percussion.
- **Length:** 150 s · **Instrumental:** yes
- **Import:** eight bars at 92 BPM run 20.9 s. Sixteen bars, 41.7 s, give the road room.

## camp

- **Used for:** camping during an expedition. Loops. 66 BPM, A minor, 8 bars.
- **Prompt:** Quiet high fantasy campfire music, solo performers close-miked outdoors at night, warm and intimate. 66 BPM, A minor. Fingerpicked lute or nylon guitar, a soft cello drone, a low whistle phrase now and then, faint crackling fire and crickets in the background. Weary adventurers resting but watchful. Tender with a thread of unease, sparse, steady and loopable. Form: Intro: lute alone; Verse: lute and cello; Verse: whistle phrase; Outro: lute alone. Keep the tempo rock steady and the main section even from bar to bar so it can be cut into a seamless loop; no fade-out, no big final climax. Instrumental only, no vocals. Avoid: drums, orchestra, electronic, synth, choir, upbeat.
- **Length:** 150 s · **Instrumental:** yes
- **Import:** eight bars at 66 BPM run 29.1 s.

## dungeon

- **Used for:** exploring before contact in the pump house, the drowned orchard and the ferry fort. Loops. 60 BPM, C-sharp phrygian, 6 bars.
- **Prompt:** Ominous dark fantasy dungeon ambience score, dry close sound with deep stone reverb, unsettling and quiet. 60 BPM, C-sharp phrygian. Low sustained string drones with a rubbing minor second, bowed metal and bowed cymbal, slow distant taiko like a heartbeat, water dripping in the dark, a low cello figure that rises one half step and falls back. Something is waiting under the floor. Tense, sparse, no melody hooks, steady and loopable. Form: Intro: drone; Ambient: drips and heartbeat drum; Ambient: cello figure; Outro: drone. Keep the tempo rock steady and the main section even from bar to bar so it can be cut into a seamless loop; no fade-out, no big final climax. Instrumental only, no vocals. Avoid: heroic, major key, electronic beats, synth arps, choir singing words, jump scare hits.
- **Length:** 150 s · **Instrumental:** yes
- **Import:** six bars at 60 BPM run 24 s. The tempo is loose, so `--length 32` with a 400 ms seam loops more easily than counting bars.

## haunt

- **Used for:** haunted sites such as the Lantern Archive. Loops. 56 BPM, B locrian, 6 bars.
- **Prompt:** Spectral dark fantasy haunting, dusty library acoustic, intimate and eerie. 56 BPM, B locrian. Glass harmonica tones that bend, a whispered wordless choir, a slightly detuned music box playing a fragment that never resolves, low viola sul ponticello, paper rustles and a faint ticking clock. Ghosts among the shelves. Cold, delicate and unsettling, loopable. Form: Intro: glass harmonica; Ambient: music box and whispers; Ambient: viola; Outro. Keep the tempo rock steady and the main section even from bar to bar so it can be cut into a seamless loop; no fade-out, no big final climax. Instrumental only, no vocals. Avoid: vocals with words, drums, heroic, major key, electronic, synth, jump scare hits.
- **Length:** 150 s · **Instrumental:** yes
- **Import:** six bars at 56 BPM run 25.7 s.

## lair

- **Used for:** approaching a great foe, such as the tannery troll or the Sunbreak dragon. Loops. 70 BPM, D phrygian dominant, 6 bars.
- **Prompt:** Dread-filled dark fantasy lair music, huge cavern reverb, heavy and slow. 70 BPM, D phrygian dominant. Low brass clusters swell and recede, a slow heavy war drum like an enormous heartbeat, contrabass and contrabassoon grind, a horn bends a heroic rising motif into minor, distant metallic scrapes. A great beast is near. Building tension that never releases. Steady and loopable. Form: Intro: low brass; Build: heartbeat drum; Build: bent horn motif; Outro: low brass. Keep the tempo rock steady and the main section even from bar to bar so it can be cut into a seamless loop; no fade-out, no big final climax. Instrumental only, no vocals. Avoid: electronic, synth, heroic major key, rock, trailer whoosh.
- **Length:** 150 s · **Instrumental:** yes
- **Import:** six bars at 70 BPM run 20.6 s.

## battle

- **Used for:** tactical combat on the battle board, duels and ambushes. Loops. 140 BPM, E minor, 8 bars.
- **Prompt:** Driving heroic high fantasy battle music, live orchestra in a large hall, punchy and clear. 140 BPM, E minor. Relentless string ostinato, taiko and frame drums, snare rolls, brass stabs, horns shout a noble motif that leaps up a fifth then to the octave as a battle cry, low choir syllables. Swords drawn on a stone floor, the party holding its line. Energetic and tense without being chaotic, steady tempo, loopable with no ending. Form: Intro: drums; Battle A: strings ostinato and brass; Battle B: horn battle cry; Battle A. Keep the tempo rock steady and the main section even from bar to bar so it can be cut into a seamless loop; no fade-out, no big final climax. Instrumental only, no vocals. Avoid: vocals with words, electronic, dubstep, rock guitar, synth, trailer braams.
- **Length:** 150 s · **Instrumental:** yes
- **Import:** eight bars at 140 BPM run 13.7 s. Sixteen bars, 27.4 s, hold up better over a long fight.

## battle-boss

- **Used for:** combat with a troll, a dragon or the mooring drake. Loops. 150 BPM, C minor, 8 bars.
- **Prompt:** Epic dark high fantasy boss battle, full orchestra and large choir in a vast hall, powerful and clear. 150 BPM, C minor. Chanting choir in an invented language, low brass roaring, pipe organ, pounding war drums and taiko, frantic string runs, horns fight through with a heroic rising motif. A troll that will not stay down, a dragon filling the hall with fire. Overwhelming peril with flashes of courage. Steady tempo, loopable. Form: Intro: war drums and choir; Boss A: full orchestra; Boss B: heroic horns; Boss A. Keep the tempo rock steady and the main section even from bar to bar so it can be cut into a seamless loop; no fade-out, no big final climax. Instrumental only, no vocals. Avoid: lyrics in English, electronic, dubstep, metal guitar, synth, pop.
- **Length:** 150 s · **Instrumental:** yes
- **Import:** eight bars at 150 BPM run 12.8 s. Sixteen bars run 25.6 s.

## war

- **Used for:** army battles, musters and sieges. Loops. 120 BPM, G minor, 8 bars.
- **Prompt:** Massed martial high fantasy war music, large orchestra outdoors on a ridge, wide and heavy. 120 BPM, G minor. Snare drum corps cadence, huge war drums, massed horns and trombones state a heroic motif that leaps up a fifth then to the octave, low strings marching, distant battle horn calls. Banners, spears and a besieged city. Determined and grim, steady, loopable. Form: Intro: snare cadence; March: horns and drums; March: low strings; Outro: snare cadence. Keep the tempo rock steady and the main section even from bar to bar so it can be cut into a seamless loop; no fade-out, no big final climax. Instrumental only, no vocals. Avoid: electronic, rock, synth, choir solo, trailer braams.
- **Length:** 150 s · **Instrumental:** yes
- **Import:** eight bars at 120 BPM run 16 s. Sixteen bars run 32 s.

## victory

- **Used for:** the expedition report after success. Plays once. 96 BPM, D major.
- **Prompt:** Short triumphant high fantasy fanfare, live brass and orchestra in a warm hall. 96 BPM, D major. Trumpets and horns play a heroic motif that leaps up a fifth then to the octave and resolves, a timpani roll, one bright cymbal crash, strings ring out. A rescue completed and the crew safe. Glorious and brief. Form: Fanfare; End. A short cue that starts immediately with no intro and rings out naturally. Instrumental only, no vocals. Avoid: electronic, synth, long intro, rock.
- **Length:** 12 s · **Instrumental:** yes
- **Import:** `--length 7.5`. Start just before the first brass note. The script keeps a 1.5 s ring-out and fades the tail.

## defeat

- **Used for:** the expedition report after a defeat or withdrawal. Plays once. 60 BPM, D minor.
- **Prompt:** Short sorrowful high fantasy lament, solo cello with soft strings in a stone hall. 60 BPM, D minor. The cello descends slowly through a fallen heroic motif, a single low drum stroke, strings fade to silence. Companions lost, the company limping home. Grave and dignified, not melodramatic, brief. Form: Lament; End. A short cue that starts immediately with no intro and rings out naturally. Instrumental only, no vocals. Avoid: electronic, synth, choir, drums kit, hopeful ending.
- **Length:** 12 s · **Instrumental:** yes
- **Import:** `--length 8`.
