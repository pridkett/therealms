package expedition

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestSignatureLayoutsHaveTwoWorkableEntrances(t *testing.T) {
	for _, layout := range signatureLayouts {
		t.Run(layout.ID, func(t *testing.T) {
			for y, row := range layout.terrain {
				if len(row) != Width {
					t.Fatalf("row %d has width %d", y+1, len(row))
				}
			}
			for _, approach := range []Approach{SignatureNorth, SignatureSouth} {
				state := State{Signature: &SignatureState{Site: layout.ID}}
				for _, slot := range signaturePositions(approach) {
					if !TileAt(state, slot).Passable {
						t.Fatalf("%s deployment blocked at %+v", approach, slot)
					}
				}
				start := signaturePositions(approach)[0]
				reachable := findPaths(state, start, roomCostLimit)
				for _, actor := range append(slices.Clone(layout.crew), layout.foes...) {
					if _, ok := reachable.to(actor.At); !ok {
						t.Fatalf("cannot reach %s via %s", actor.Name, approach)
					}
				}
				if _, ok := reachable.to(layout.exits[0]); !ok || !TileAt(state, layout.exits[1]).Exit {
					t.Fatalf("the street doors are unavailable from %s", approach)
				}
			}
		})
	}
}

func TestSignatureTrollRisesOnALaterTurn(t *testing.T) {
	state, err := NewSignature(TannerySite, SignatureSouth, nil, 1, 3)
	if err != nil {
		t.Fatal(err)
	}
	b := battle{state: state}
	troll := b.actor("vat-troll")
	hero := b.actor(state.Active)
	hero.At, troll.At = Point{7, 9}, Point{8, 9}
	b.damage(hero.ID, troll, troll.HP, "Ida lands a clean hit.")
	if troll.Condition() != Dead || b.state.Signature.RevivalRound <= b.state.Round {
		t.Fatalf("the troll did not fall: %+v", troll)
	}
	if slices.Contains(b.state.VisibleInitiative(), troll.ID) || b.signatureRise(troll) {
		t.Fatal("the fallen troll has no current initiative action")
	}
	observation, err := json.Marshal(struct {
		Actors []Actor
		Events []Event
	}{b.state.VisibleActors(), SignatureEvents(state, b.state, b.events)})
	if err != nil || strings.Contains(string(observation), "revival") || strings.Contains(string(observation), "troll_rose") {
		t.Fatalf("premature revival signal: %s, %v", observation, err)
	}
	b.state.Round++
	if !b.signatureRise(troll) || troll.Condition() != Conscious || !slices.Contains(b.state.VisibleInitiative(), troll.ID) {
		t.Fatal("the troll should stand and reappear in initiative on its later turn")
	}
	if event := b.events[len(b.events)-1]; event.Kind != "troll_rose" || event.Actor != troll.ID {
		t.Fatalf("missing visible rise: %+v", event)
	}
	b.damage(hero.ID, troll, troll.HP, "The vat troll falls again.")
	b.state.Round++
	if b.signatureRise(troll) {
		t.Fatal("the second defeat should hold")
	}
}

func TestSignatureCastleRecessAvoidsTheSignalledBreath(t *testing.T) {
	state, err := NewSignature(CastleSite, SignatureNorth, nil, 1, 15)
	if err != nil {
		t.Fatal(err)
	}
	b := battle{state: state}
	hero := b.actor(state.Active)
	dragon := b.actor("sunbreak-dragon")
	hero.At = Point{7, 3}
	b.state.Threat = nil
	b.dragonBreath(dragon)
	recess := Point{6, 2}
	area := b.state.EncounterThreat()
	if area == nil || !slices.Contains(area.Cells, hero.At) || slices.Contains(area.Cells, recess) || TileAt(state, recess).Object != "window-recess" {
		t.Fatalf("the tell did not distinguish the exposed floor and the recess: %+v", area)
	}
	hero.AP = 8
	opened := b.state
	escaped, _, err := Apply(opened, Command{Kind: Move, Actor: hero.ID, At: recess})
	if err != nil {
		t.Fatal(err)
	}
	before := hero.HP
	b = battle{state: escaped}
	b.dragonBreath(b.actor(dragon.ID))
	if safe := b.actor(hero.ID); safe.HP != before || safe.At != recess {
		t.Fatalf("the recess did not protect the hero: %+v", safe)
	}
	b = battle{state: opened}
	b.dragonBreath(b.actor(dragon.ID))
	if exposed := b.actor(hero.ID); exposed.HP != before-5 {
		t.Fatalf("the open floor had no breath cost: %+v", exposed)
	}
}

func TestSignatureLibrarySightAndFerryGateFollowGeometry(t *testing.T) {
	library, err := NewSignature(LibrarySite, SignatureSouth, nil, 1, 15)
	if err != nil {
		t.Fatal(err)
	}
	b := battle{state: library}
	hero := b.actor(library.Active)
	hero.At, hero.AP = Point{6, 7}, 8
	wraith := b.actor("index-apparition")
	wraith.At = Point{9, 7}
	if slices.Contains(library.VisibleInitiative(), wraith.ID) {
		t.Fatal("the archive shelf should hide the apparition")
	}
	opened, events, err := Apply(library, Command{Kind: MoveBookcase, Actor: hero.ID, Target: "rolling-bookcase"})
	if err != nil || !slices.Contains(opened.VisibleInitiative(), wraith.ID) || !TileAt(opened, Point{7, 7}).Passable || len(events) != 1 {
		t.Fatalf("moving the bookcase did not open the intended sightline: %+v, %v", events, err)
	}
	if library.Signature.Changed {
		t.Fatal("an order changed the previous room snapshot")
	}
	if opened.rescueComplete() {
		t.Fatal("opening the archive cannot replace the ledger and escort objectives")
	}

	ferry, err := NewSignature(FerrySite, SignatureNorth, nil, 1, 15)
	if err != nil {
		t.Fatal(err)
	}
	b = battle{state: ferry}
	hero = b.actor(ferry.Active)
	hero.At, hero.AP = Point{5, 4}, 8
	gate := Point{7, 4}
	if !TileAt(ferry, gate).Passable {
		t.Fatal("the ferry gate starts open")
	}
	closed, _, err := Apply(ferry, Command{Kind: LowerPortcullis, Actor: hero.ID, Target: "portcullis-lever"})
	if err != nil || TileAt(closed, gate).Passable {
		t.Fatalf("the portcullis did not close: %v", err)
	}
	layout, _ := signatureLayoutFor(FerrySite)
	paths := findPaths(closed, layout.crew[0].At, roomCostLimit)
	if _, ok := paths.to(layout.exits[1]); !ok {
		t.Fatal("the lower passage should remain open for the passenger")
	}
}

func TestSignatureSightMatchesTheFirstPersonView(t *testing.T) {
	state, err := NewSignature(TannerySite, SignatureNorth, nil, 1, 3)
	if err != nil {
		t.Fatal(err)
	}
	b := battle{state: state}
	b.actor(state.Active).At = Point{3, 3}
	// Looking down the west hall, the first-person view shows the east wall
	// faces and the side openings past the near corner.
	for _, p := range []Point{{4, 5}, {4, 6}, {4, 7}, {6, 4}} {
		if !b.state.signatureSight(p) {
			t.Errorf("%v is in plain view down the hall but stayed fogged", p)
		}
	}
	// Squares behind those walls stay hidden.
	for _, p := range []Point{{6, 7}, {12, 9}} {
		if b.state.signatureSight(p) {
			t.Errorf("%v is behind a wall but was revealed", p)
		}
	}
}

func TestSignatureTanneryEndsWhenSellaReachesTheDoor(t *testing.T) {
	state, err := NewSignature(TannerySite, SignatureSouth, nil, 1, 3)
	if err != nil {
		t.Fatal(err)
	}
	b := battle{state: state}
	sella := b.actor("sella")
	sella.Crew, sella.Escaped = Safe, true
	b.finishSignatureIfDone()
	if b.state.Result == nil || b.state.Result.Outcome != Departed || b.state.Result.CrewSaved != 1 {
		t.Fatalf("the tannery should end once Sella is safe: %+v", b.state.Result)
	}
	if len(b.state.Result.Awards) == 0 {
		t.Fatal("the company should share the combat award")
	}
}

func TestSignatureTanneryEndsWhenTheTrollStaysDown(t *testing.T) {
	state, err := NewSignature(TannerySite, SignatureSouth, nil, 1, 3)
	if err != nil {
		t.Fatal(err)
	}
	b := battle{state: state}
	troll, hero := b.actor("vat-troll"), b.actor(state.Active)
	b.damage(hero.ID, troll, troll.HP, "Ida lands a clean hit.")
	b.finishSignatureIfDone()
	if b.state.Result != nil {
		t.Fatal("a troll that is due to rise has not been beaten")
	}
	b.state.Round++
	b.signatureRise(troll)
	b.damage(hero.ID, troll, troll.HP, "The vat troll falls again.")
	b.finishSignatureIfDone()
	if b.state.Result == nil || b.state.Result.Outcome != Departed || b.state.Result.CrewSaved != 1 {
		t.Fatalf("the tannery should end once the troll stays down: %+v", b.state.Result)
	}
}

func TestSignatureTrollRiseIsHeardOutOfSight(t *testing.T) {
	state, err := NewSignature(TannerySite, SignatureNorth, nil, 1, 3)
	if err != nil {
		t.Fatal(err)
	}
	b := battle{state: state}
	troll, hero := b.actor("vat-troll"), b.actor(state.Active)
	b.damage(hero.ID, troll, troll.HP, "Ida lands a clean hit.")
	b.state.Round++
	troll.At = Point{14, 10}
	before := b.state
	if !b.signatureRise(troll) || b.state.signatureSight(troll.At) {
		t.Fatal("the troll should rise out of the company's sight")
	}
	visible := SignatureEvents(before, b.state, b.events)
	if !slices.ContainsFunc(visible, func(e Event) bool { return e.Kind == "troll_stirs" }) ||
		slices.ContainsFunc(visible, func(e Event) bool { return e.Kind == "troll_rose" }) {
		t.Fatalf("the company should hear the troll, not see it: %+v", visible)
	}
	if troll.Name != "Vat troll (risen)" {
		t.Fatalf("the risen troll should be marked as the same troll: %q", troll.Name)
	}
}
