# Suno prompts for The Realms score

One section per music track in [score.json](../score.json). Read the
[audio direction](../../../AUDIO-DIRECTION.md) first. It explains the
leitmotif, the instrument palette for each place and how loud each track sits.

## How to generate

Suno has no public API. As of December 2026 it is talking to a small group of partners about one, with no date for general access. The "Suno API" services online are unofficial wrappers around the website. They break Suno's terms and carry no commercial rights to the output, so do not use them for this game. Generate by hand on the website, as below. To script music generation, use the same tracks in [studio.json](../studio.json), which [studio.py](../studio.py) sends to ElevenLabs Music through mediagen. When a track's style changes, change it in both files.


1. Open **Create → Custom** in Suno and turn on **Instrumental**.
2. Paste the **Style** text into *Style of Music*. Each one stays under
   1,000 characters, the field limit Suno reports for v4.5 and later. Older
   models cut it at about 200 characters, so keep the first sentence
   self-sufficient.
3. Paste **Exclude** into *Exclude styles* under Advanced Options.
4. Paste **Structure** into the *Lyrics* box. The bracketed sections steer the
   arrangement. An instrumental generation sings none of them.
5. Set the title to the track ID. Generate at least four takes. Keep the take
   with the steadiest tempo and the longest stretch that sounds the same from
   bar to bar. A loop that keeps building sounds wrong the second time round.
6. Download WAV if your plan offers it, otherwise the highest-quality MP3.
7. Find a downbeat where the groove has settled, usually after the intro.
   Note its time in seconds. Then import:

   ```sh
   assets/audio/import.py music <id> ~/Downloads/<file> --start <seconds> --bpm <tempo>
   ```

   The script keeps as many whole bars as the take holds, up to 180 s, folds
   a 250 ms crossfade over the loop point, levels the result to −20 dBFS
   active RMS and encodes Opus at 48 kbps within the TAP music-bus limit
   (180 s, 1 MiB). Use `--bars` for a shorter loop and `--length` for a
   stinger. Add `--add` to put a second, third or later take in the track's
   pool instead of replacing it: the game crossfades between pooled takes.
   Listen to the loop point at least three times before you commit.

The **Style** text avoids artist and franchise names. Suno rejects them, and
The Realms should sound like itself. Each style begins with the shared palette
below, so the tracks sound like one score.

> Shared palette: *high fantasy orchestral score, live chamber orchestra in a
> warm wooden hall, intimate close mics with natural room, analog warmth,
> dynamic not brickwalled, modal harmony, folk instruments woven into the
> orchestra*

The **Realms call** is the recurring motif. A solo horn leaps up a fifth, then
to the octave, and steps back down: *do… sol-do′… ti-sol-la-sol*. Suno will
not copy notes exactly, but asking for "a noble horn motif that leaps up a
fifth then to the octave" usually gives a family resemblance. Keep the take
that resembles the motif most. The procedural placeholder states it so you can
compare.

---

## title

- **Used for:** title card and realm picker. Loops. 84 BPM, D minor, 8 bars.
- **Style:** High fantasy orchestral overture, live chamber orchestra in a warm wooden hall, analog warmth, dynamic, modal harmony. 84 BPM, D minor turning toward F major. A noble solo French horn states a heroic motif that leaps up a fifth then to the octave and falls back by step, answered by a wordless mixed choir. Rich legato strings, low brass swells, harp glissandi, deep taiko and timpani on the downbeats. Grand, ancient, hopeful; the opening of a long adventure across kingdoms. Steady tempo, even phrase lengths, sustained full section that can loop.
- **Exclude:** vocals, lyrics, electronic, synth lead, EDM, trap drums, rock guitar, piano solo, modern pop
- **Structure:**
  ```
  [Intro: solo horn call]
  [Main Theme: full orchestra and choir, steady]
  [Main Theme repeat: same energy]
  [Outro: horn call returns]
  ```
- **Import:** start at the first downbeat of *Main Theme*. Eight bars at 84 BPM run 22.9 s.

## founding

- **Used for:** founding a company, character sheets, recruitment, guild training. Loops. 72 BPM, G lydian, 8 bars.
- **Style:** Gentle high fantasy chamber piece, warm wooden hall, intimate close mics, analog warmth. 72 BPM, G lydian, bright and hopeful. Concert harp arpeggios carry the pulse, solo cello hums a noble motif that leaps up a fifth then to the octave, soft string pad, a little celesta and low whistle. Feels like choosing your companions at dawn before the road. Calm, curious, no percussion except soft frame drum, even and loopable.
- **Exclude:** vocals, lyrics, electronic, heavy drums, brass fanfare, piano, modern pop, ambient drone
- **Structure:**
  ```
  [Intro: harp alone]
  [Theme: cello melody over harp]
  [Theme variation: whistle answers]
  [Outro: harp alone]
  ```
- **Import:** eight bars at 72 BPM run 26.7 s. Start where the cello enters.

## hub

- **Used for:** the ruler's adventure hub, court, messages and mission board. Loops. 80 BPM, B-flat major, 8 bars.
- **Style:** Regal high fantasy court music, live chamber orchestra in a stone hall with a fire lit, warm analog mix. 80 BPM, B-flat major, measured and dignified. Warm string section, harpsichord and lute continuo, a French horn quietly quotes a noble rising motif, soft brushed snare and low pizzicato bass. The ruler weighing reports at a council table. Unhurried, warm, steady tempo, and loopable without a climax.
- **Exclude:** vocals, lyrics, electronic, epic drums, choir, battle, synth, modern pop
- **Structure:**
  ```
  [Intro]
  [Verse: strings and harpsichord]
  [Verse: horn melody joins]
  [Outro]
  ```
- **Import:** eight bars at 80 BPM run 24 s.

## town

- **Used for:** inside a settlement, such as the Westgate river ward. Loops. 104 BPM in 6/8, A mixolydian, 8 bars.
- **Style:** Lively high fantasy folk town music in 6/8 jig time, live acoustic ensemble in a timber hall, warm and close. 104 BPM dotted-quarter pulse, A mixolydian. Fiddle and low whistle trade the tune, hammered dulcimer sparkles, bodhran and tambourine drive the lilt, plucked lute and upright bass. Busy river market, red roofs and a turning water wheel, friendly faces. Cheerful but not silly, steady and loopable.
- **Exclude:** vocals, lyrics, electronic, orchestra, choir, rock drums, synth, bagpipes
- **Structure:**
  ```
  [Intro: bodhran and lute]
  [Jig A: fiddle melody]
  [Jig B: whistle melody]
  [Jig A]
  ```
- **Import:** use `--beats 3`. The score counts a 6/8 bar as three beats at 104 BPM, so eight bars run about 13.8 s. If the take has a dotted-quarter pulse of 104, use `--beats 2`. Check that the cut lands on a bar line. A longer loop, such as `--bars 16`, sounds less repetitive.

## building

- **Used for:** town management, construction, civic orders, outposts and caravans. Loops. 112 BPM, C major, 8 bars.
- **Style:** Industrious high fantasy work music, live orchestra in a wooden hall, punchy but warm. 112 BPM, C major, proud and purposeful. Marcato low strings in a driving ostinato, mallets and marimba-like wood, an anvil strike on the backbeat, staccato woodwinds, horns state a short rising motif. Builders raising timber and stone, wagons rolling out. Steady groove with no big climax, loopable.
- **Exclude:** vocals, lyrics, electronic, synth, choir, epic trailer, rock, ambient
- **Structure:**
  ```
  [Intro: strings ostinato]
  [Main: full groove with anvil]
  [Main: horns join]
  [Outro]
  ```
- **Import:** eight bars at 112 BPM run 17.1 s. Sixteen bars, 34.3 s, sound less repetitive.

## market

- **Used for:** equipment, trading, the town chest and buying and selling. Loops. 116 BPM, E dorian, 8 bars.
- **Style:** Playful high fantasy market music, small acoustic ensemble in a timber hall, close and warm. 116 BPM, E dorian. Plucked lute and recorder banter, tambourine and finger cymbals, pizzicato bass, a cheeky clarinet answer. Merchants haggling over swords and cloaks under awnings. Light, bouncy and steady, loopable.
- **Exclude:** vocals, lyrics, electronic, orchestra brass, choir, heavy drums, synth, modern pop
- **Structure:**
  ```
  [Intro: lute]
  [Tune: recorder]
  [Tune: clarinet answer]
  [Outro]
  ```
- **Import:** eight bars at 116 BPM run 16.6 s. Sixteen bars run 33.1 s.

## temple

- **Used for:** temples, healing and raising the fallen. Loops. 60 BPM, F lydian, 6 bars.
- **Style:** Sacred high fantasy sanctuary music, cathedral reverb but clear, warm. 60 BPM, F lydian, serene and luminous. Wordless mixed choir sustains soft chords, pipe organ pedal tones, distant tuned temple bells, a solo violin line floating above. No percussion. Candlelight on pale stone, healers at work. Calm, timeless, loopable.
- **Exclude:** vocals with words, lyrics, drums, percussion, electronic, synth, gospel, pop ballad
- **Structure:**
  ```
  [Intro: organ pedal]
  [Choir: sustained chords]
  [Choir and violin]
  [Outro: bells]
  ```
- **Import:** six bars at 60 BPM run 24 s. Use `--seam-ms 600` because long reverb tails need a longer fold.

## wandering

- **Used for:** overland travel and the regional map. Loops. 92 BPM, D major, 8 bars.
- **Style:** Sweeping high fantasy travel music, live orchestra in a warm hall, wide and airy. 92 BPM, D major with a turn to B minor. Broad legato strings, the French horn sings a noble motif that leaps up a fifth then to the octave, a steady walking frame drum and soft timpani, flute and harp colour the horizon. A company crossing green valleys and river fords toward far mountains. Adventurous and open, steady tempo, loopable.
- **Exclude:** vocals, lyrics, electronic, rock, trailer braams, synth, choir chant, battle percussion
- **Structure:**
  ```
  [Intro: walking drum]
  [Theme: horn melody over strings]
  [Theme: strings take the melody]
  [Outro]
  ```
- **Import:** eight bars at 92 BPM run 20.9 s. Sixteen bars, 41.7 s, give the road room.

## camp

- **Used for:** camping during an expedition. Loops. 66 BPM, A minor, 8 bars.
- **Style:** Quiet high fantasy campfire music, solo performers close-miked outdoors at night, warm and intimate. 66 BPM, A minor. Fingerpicked lute or nylon guitar, a soft cello drone, a low whistle phrase now and then, faint crackling fire and crickets in the background. Weary adventurers resting but watchful. Tender with a thread of unease, sparse, steady and loopable.
- **Exclude:** vocals, lyrics, drums, orchestra, electronic, synth, choir, upbeat
- **Structure:**
  ```
  [Intro: lute alone]
  [Verse: lute and cello]
  [Verse: whistle phrase]
  [Outro: lute alone]
  ```
- **Import:** eight bars at 66 BPM run 29.1 s.

## dungeon

- **Used for:** exploring before contact in the pump house, the drowned orchard and the ferry fort. Loops. 60 BPM, C-sharp phrygian, 6 bars.
- **Style:** Ominous dark fantasy dungeon ambience score, dry close sound with deep stone reverb, unsettling and quiet. 60 BPM, C-sharp phrygian. Low sustained string drones with a rubbing minor second, bowed metal and bowed cymbal, slow distant taiko like a heartbeat, water dripping in the dark, a low cello figure that rises one half step and falls back. Something is waiting under the floor. Tense, sparse, no melody hooks, steady and loopable.
- **Exclude:** vocals, lyrics, heroic, major key, electronic beats, synth arps, choir singing words, jump scare hits
- **Structure:**
  ```
  [Intro: drone]
  [Ambient: drips and heartbeat drum]
  [Ambient: cello figure]
  [Outro: drone]
  ```
- **Import:** six bars at 60 BPM run 24 s. The tempo is loose, so `--length 32` with a 400 ms seam loops more easily than counting bars.

## haunt

- **Used for:** haunted sites such as the Lantern Archive. Loops. 56 BPM, B locrian, 6 bars.
- **Style:** Spectral dark fantasy haunting, dusty library acoustic, intimate and eerie. 56 BPM, B locrian. Glass harmonica tones that bend, a whispered wordless choir, a slightly detuned music box playing a fragment that never resolves, low viola sul ponticello, paper rustles and a faint ticking clock. Ghosts among the shelves. Cold, delicate and unsettling, loopable.
- **Exclude:** vocals with words, lyrics, drums, heroic, major key, electronic, synth, jump scare hits
- **Structure:**
  ```
  [Intro: glass harmonica]
  [Ambient: music box and whispers]
  [Ambient: viola]
  [Outro]
  ```
- **Import:** six bars at 56 BPM run 25.7 s.

## lair

- **Used for:** approaching a great foe, such as the tannery troll or the Sunbreak dragon. Loops. 70 BPM, D phrygian dominant, 6 bars.
- **Style:** Dread-filled dark fantasy lair music, huge cavern reverb, heavy and slow. 70 BPM, D phrygian dominant. Low brass clusters swell and recede, a slow heavy war drum like an enormous heartbeat, contrabass and contrabassoon grind, a horn bends a heroic rising motif into minor, distant metallic scrapes. A great beast is near. Building tension that never releases. Steady and loopable.
- **Exclude:** vocals, lyrics, electronic, synth, heroic major key, rock, trailer whoosh
- **Structure:**
  ```
  [Intro: low brass]
  [Build: heartbeat drum]
  [Build: bent horn motif]
  [Outro: low brass]
  ```
- **Import:** six bars at 70 BPM run 20.6 s.

## battle

- **Used for:** tactical combat on the battle board, duels and ambushes. Loops. 140 BPM, E minor, 8 bars.
- **Style:** Driving heroic high fantasy battle music, live orchestra in a large hall, punchy and clear. 140 BPM, E minor. Relentless string ostinato, taiko and frame drums, snare rolls, brass stabs, horns shout a noble motif that leaps up a fifth then to the octave as a battle cry, low choir syllables. Swords drawn on a stone floor, the party holding its line. Energetic and tense without being chaotic, steady tempo, loopable with no ending.
- **Exclude:** vocals with words, lyrics, electronic, dubstep, rock guitar, synth, trailer braams
- **Structure:**
  ```
  [Intro: drums]
  [Battle A: strings ostinato and brass]
  [Battle B: horn battle cry]
  [Battle A]
  ```
- **Import:** eight bars at 140 BPM run 13.7 s. Sixteen bars, 27.4 s, hold up better over a long fight.

## battle-boss

- **Used for:** combat with a troll, a dragon or the mooring drake. Loops. 150 BPM, C minor, 8 bars.
- **Style:** Epic dark high fantasy boss battle, full orchestra and large choir in a vast hall, powerful and clear. 150 BPM, C minor. Chanting choir in an invented language, low brass roaring, pipe organ, pounding war drums and taiko, frantic string runs, horns fight through with a heroic rising motif. A troll that will not stay down, a dragon filling the hall with fire. Overwhelming peril with flashes of courage. Steady tempo, loopable.
- **Exclude:** lyrics in English, electronic, dubstep, metal guitar, synth, pop
- **Structure:**
  ```
  [Intro: war drums and choir]
  [Boss A: full orchestra]
  [Boss B: heroic horns]
  [Boss A]
  ```
- **Import:** eight bars at 150 BPM run 12.8 s. Sixteen bars run 25.6 s.

## war

- **Used for:** army battles, musters and sieges. Loops. 120 BPM, G minor, 8 bars.
- **Style:** Massed martial high fantasy war music, large orchestra outdoors on a ridge, wide and heavy. 120 BPM, G minor. Snare drum corps cadence, huge war drums, massed horns and trombones state a heroic motif that leaps up a fifth then to the octave, low strings marching, distant battle horn calls. Banners, spears and a besieged city. Determined and grim, steady, loopable.
- **Exclude:** vocals, lyrics, electronic, rock, synth, choir solo, trailer braams
- **Structure:**
  ```
  [Intro: snare cadence]
  [March: horns and drums]
  [March: low strings]
  [Outro: snare cadence]
  ```
- **Import:** eight bars at 120 BPM run 16 s. Sixteen bars run 32 s.

## victory

- **Used for:** the expedition report after success. Plays once. 96 BPM, D major.
- **Style:** Short triumphant high fantasy fanfare, live brass and orchestra in a warm hall. 96 BPM, D major. Trumpets and horns play a heroic motif that leaps up a fifth then to the octave and resolves, a timpani roll, one bright cymbal crash, strings ring out. A rescue completed and the crew safe. Glorious and brief.
- **Exclude:** vocals, lyrics, electronic, synth, long intro, rock
- **Structure:**
  ```
  [Fanfare]
  [End]
  ```
- **Import:** `--length 7.5`. Start just before the first brass note. The script keeps a 1.5 s ring-out and fades the tail.

## defeat

- **Used for:** the expedition report after a defeat or withdrawal. Plays once. 60 BPM, D minor.
- **Style:** Short sorrowful high fantasy lament, solo cello with soft strings in a stone hall. 60 BPM, D minor. The cello descends slowly through a fallen heroic motif, a single low drum stroke, strings fade to silence. Companions lost, the company limping home. Grave and dignified, not melodramatic, brief.
- **Exclude:** vocals, lyrics, electronic, synth, choir, drums kit, hopeful ending
- **Structure:**
  ```
  [Lament]
  [End]
  ```
- **Import:** `--length 8`.
