package westgateui

import (
	"image"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/kittytest"
	"github.com/pridkett/therealms/world"
)

func TestPlaybackChoreographsShotsStrikesAndSpells(t *testing.T) {
	before := []expedition.Actor{
		{ID: "sling", At: expedition.Point{X: 2, Y: 2}},
		{ID: "ida", At: expedition.Point{X: 7, Y: 2}},
		{ID: "wiz", At: expedition.Point{X: 2, Y: 5}},
	}
	after := world.WestgateScene{Actors: slices.Clone(before), Areas: []expedition.SpellArea{{
		Caster: "wiz", Center: expedition.Point{X: 7, Y: 5}, Cells: []expedition.Point{{X: 7, Y: 5}, {X: 8, Y: 5}},
	}}}
	events := []expedition.Event{
		{Kind: "move", Actor: "sling", At: expedition.Point{X: 3, Y: 2}},
		{Kind: "hit", Actor: "sling", Target: "ida", At: expedition.Point{X: 7, Y: 2}, Amount: 3, Text: "Slinger hits Ida with sling for 3.", Cue: "hit"},
		{Kind: "miss", Actor: "ida", Target: "sling", At: expedition.Point{X: 3, Y: 2}, Text: "Ida misses Slinger with sword."},
		{Kind: "spell_released", Actor: "wiz", At: expedition.Point{X: 7, Y: 5}, Text: "Wiz releases Fireball.", Cue: "spell"},
	}
	p := newMovePlayback(before, after, events, true)
	var kinds []string
	for _, e := range p.effects {
		kinds = append(kinds, e.kind)
	}
	if want := []string{effectStone, effectStar, effectWhiff, effectBurst}; !slices.Equal(kinds, want) {
		t.Fatalf("effects %v, want %v", kinds, want)
	}
	shot := p.effects[0]
	if shot.from != (expedition.Point{X: 3, Y: 2}) || shot.start != stepDuration || shot.length != 4*45*time.Millisecond {
		t.Fatalf("the stone should fly from where the slinger stepped to, after the step: %+v", shot)
	}
	if p.effects[2].length != 220*time.Millisecond {
		t.Fatal("a sword miss strikes in reach: no flight, a longer whiff")
	}
	if burst := p.effects[3]; len(burst.cells) != 2 {
		t.Fatalf("the burst should cover the spell's area: %+v", burst.cells)
	}
	if hit := p.cues[0]; hit.event.Cue != "hit" || hit.at != p.effects[1].start {
		t.Fatalf("the hit should sound as the stone lands: %+v", p.cues)
	}
	if spell := p.cues[1]; spell.at != p.effects[3].start {
		t.Fatalf("the spell should sound as it blooms: %+v", p.cues)
	}
	e, progress, ok := p.showing(p.started.Add(stepDuration + 90*time.Millisecond))
	if !ok || e.kind != effectStone || progress < .49 || progress > .51 {
		t.Fatalf("half way through the flight: %+v %v", e, progress)
	}
	if plain := newMovePlayback(before, after, events, false); plain == nil || len(plain.effects) != 0 || plain.length != stepDuration {
		t.Fatal("without sprites only the moves play")
	}
	if projectile("Ida hits the boar with Lamplighter's bow for 5.") != effectArrow || projectile("The boar bites Ida.") != "" {
		t.Fatal("shots come from the weapon a strike names")
	}
}

func TestBoardFliesAShotAsSpritesWithOneUpload(t *testing.T) {
	term := openSpriteTerminal(t)
	b := spriteBoard(t, term, false)
	if err := b.paint(nil); err != nil {
		t.Fatal(err)
	}
	term.take()
	// Stand a foe a few squares off from the first adventurer.
	archer := b.data.Actors[0]
	var target expedition.Actor
	for i, a := range b.data.Actors {
		if !archer.Opposes(a) {
			continue
		}
		for _, d := range []image.Point{{4, 0}, {0, 4}, {4, 2}, {-4, 0}, {0, -4}, {3, 3}} {
			p := expedition.Point{X: archer.At.X + d.X, Y: archer.At.Y + d.Y}
			if image.Pt(p.X, p.Y).In(b.layout.camera) && sceneTile(b.data, p).Passable && !occupied(b.data, p) {
				b.data.Actors[i].At = p
				target = b.data.Actors[i]
				break
			}
		}
		break
	}
	if target.ID == "" {
		t.Fatal("no square for the target")
	}
	b.repaint = true
	if err := b.paint(nil); err != nil {
		t.Fatal(err)
	}
	term.take()
	events := []expedition.Event{{Kind: "hit", Actor: archer.ID, Target: target.ID, At: target.At, Amount: 4,
		Text: archer.Name + " hits " + target.Name + " with shortbow for 4.", Cue: "hit"}}
	b.data.Revision++
	b.moves = newMovePlayback(b.data.Actors, b.data, events, true)

	b.repaint = true
	if err := b.paint(nil); err != nil {
		t.Fatal(err)
	}
	first := term.take()
	if !kittytest.Uploaded(first) {
		t.Fatal("the receipt should send the effect frames once")
	}
	flight := b.moves.effects[0].length
	cell := image.Pt(10, 20)
	var path []image.Point
	for _, f := range []float64{.2, .5, .8} {
		b.moves.started = time.Now().Add(-time.Duration(f * float64(flight)))
		b.motionDirty = true
		if err := b.paint(nil); err != nil {
			t.Fatal(err)
		}
		out := term.take()
		if kittytest.Uploaded(out) {
			t.Fatalf("frame %v uploaded again (%d bytes)", f, len(out))
		}
		at, ok := placedAt(out, spriteEffect, cell)
		if !ok {
			t.Fatalf("frame %v placed no arrow: %q", f, out)
		}
		path = append(path, at)
	}
	toward := func(a, b image.Point) int {
		d := b.Sub(a)
		dir := image.Pt(target.At.X-archer.At.X, target.At.Y-archer.At.Y)
		return d.X*dir.X + d.Y*dir.Y
	}
	if toward(path[0], path[1]) <= 0 || toward(path[1], path[2]) <= 0 {
		t.Fatalf("the arrow should fly toward its target: %v", path)
	}
	if os.Getenv("SPRITE_DUMP") != "" {
		screen := kittytest.New(100, 40, cell)
		screen.Write(first)
		writePNG(t, os.Getenv("SPRITE_DUMP")+"/arrow.png", screen.Image())
	}

	// Once the strike has landed, the effects are gone.
	b.moves.started = time.Now().Add(-time.Second)
	b.repaint = true // as the run loop does once a playback is done
	if err := b.paint(nil); err != nil {
		t.Fatal(err)
	}
	if b.moves != nil || !strings.Contains(term.take(), "a=d") {
		t.Fatal("the playback should end and take its effects away")
	}
}
