package westgateui

import (
	"testing"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

func TestMovePlaybackWalksFiguresSquareBySquare(t *testing.T) {
	before := []expedition.Actor{{ID: "sella", Team: expedition.Crew, At: expedition.Point{X: 3, Y: 10}}}
	after := world.WestgateScene{Actors: []expedition.Actor{{
		ID: "sella", Team: expedition.Crew, At: expedition.Point{X: 1, Y: 10}, Crew: expedition.Safe, Escaped: true,
	}}}
	events := []expedition.Event{
		{Kind: "move", Actor: "sella", At: expedition.Point{X: 2, Y: 10}},
		{Kind: "move", Actor: "sella", At: expedition.Point{X: 1, Y: 10}},
		{Kind: "crew_safe", Actor: "sella", At: expedition.Point{X: 1, Y: 10}},
		{Kind: "move", Actor: "unseen", At: expedition.Point{X: 9, Y: 9}},
	}
	p := newMovePlayback(before, after, events, false)
	if p == nil || len(p.steps) != 2 {
		t.Fatalf("expected Sella's two steps only: %+v", p)
	}
	for n, want := range []expedition.Point{{X: 3, Y: 10}, {X: 2, Y: 10}} {
		sella := p.scene(after, n).Actors[0]
		if sella.At != want || sella.Escaped || sella.Crew == expedition.Safe {
			t.Fatalf("step %d: Sella should still be walking at %+v, got %+v", n, want, sella)
		}
	}
	if final := p.scene(after, 2).Actors[0]; !final.Escaped || final.At != (expedition.Point{X: 1, Y: 10}) {
		t.Fatalf("Sella should leave once her route is done: %+v", final)
	}
	if after.Actors[0].Crew != expedition.Safe {
		t.Fatal("playback must not change the receipt")
	}
	if p.step(p.started.Add(5*stepDuration)) != 2 {
		t.Fatal("playback should stop at its last step")
	}
	if newMovePlayback(before, after, nil, false) != nil {
		t.Fatal("no moves, no playback")
	}
	gone := world.WestgateScene{}
	walking := newMovePlayback(before, gone, events, false)
	if walking == nil || len(walking.scene(gone, 1).Actors) != 1 || len(walking.scene(gone, 2).Actors) != 0 {
		t.Fatal("a figure that left the scene should be seen walking out")
	}
}

func TestMovePlaybackGlidesBetweenSquares(t *testing.T) {
	before := []expedition.Actor{{ID: "ida", At: expedition.Point{X: 2, Y: 2}}}
	after := world.WestgateScene{Actors: []expedition.Actor{{ID: "ida", At: expedition.Point{X: 4, Y: 2}}}}
	p := newMovePlayback(before, after, []expedition.Event{
		{Kind: "move", Actor: "ida", At: expedition.Point{X: 3, Y: 2}},
		{Kind: "move", Actor: "ida", At: expedition.Point{X: 4, Y: 2}},
	}, false)
	g, ok := p.gliding(p.started.Add(stepDuration + stepDuration/4))
	if !ok || g.actor != "ida" || g.from != (expedition.Point{X: 3, Y: 2}) || g.to != (expedition.Point{X: 4, Y: 2}) ||
		g.progress < .24 || g.progress > .26 {
		t.Fatalf("a quarter into the second step: %+v %v", g, ok)
	}
	if _, ok := p.gliding(p.started.Add(2 * stepDuration)); ok || !p.done(p.started.Add(2*stepDuration)) {
		t.Fatal("the walk should be over after two steps")
	}
}
