package armybattle

import (
	"strings"
	"testing"

	"github.com/pridkett/therealms/internal/formation"
	"github.com/pridkett/therealms/internal/founder"
)

func TestDelayedAreaHitsBothSidesAndSingleCureKeepsFigureCount(t *testing.T) {
	wizard := Piece{ID: "wizard", Owner: "west", Side: Attacker, Name: "Wizard", HP: 40, MaxHP: 40,
		MaxAP: 8, Hero: &Hero{Fires: 1, Cures: 1, Weapon: founder.Weapon{AP: 3, Range: 1, DamageSides: 4}}}
	ally := Formation("west", Attacker, formation.Unit{ID: "bow", Kind: formation.Bows, Name: "Allied bows", HP: 11})
	enemy := Formation("east", Defender, formation.Unit{ID: "spear", Kind: formation.Spears, Name: "Defending spears", HP: 24})
	state, err := New("west", "east", "plains", []Piece{wizard, ally}, []Piece{enemy}, 943)
	if err != nil {
		t.Fatal(err)
	}
	state.Pieces[0].At = Point{2, 4}
	state.Pieces[1].At = Point{3, 4}
	state.Pieces[2].At = Point{4, 4}
	state = act(t, state, "east", Order{Action: End})
	state = act(t, state, "west", Order{Action: Cast, Actor: wizard.ID, Spell: Cure, Target: ally.ID})
	cured, _ := state.Piece(ally.ID)
	if cured.HP != 12 || cured.Figures() != 4 {
		t.Fatalf("single-target cure did not close the surviving figure's wound: %+v", cured)
	}
	state = act(t, state, "west", Order{Action: Cast, Actor: wizard.ID, Spell: Fireball, To: Point{4, 4}})
	casting, _ := state.Piece(wizard.ID)
	before, _ := state.Piece(enemy.ID)
	if casting.Casting == nil || before.HP != 24 || casting.Hero.Fires != 0 {
		t.Fatal("spell was neither committed nor delayed")
	}
	state = act(t, state, "west", Order{Action: End})
	state = act(t, state, "east", Order{Action: End})
	after, _ := state.Piece(enemy.ID)
	friendly, _ := state.Piece(ally.ID)
	if after.HP >= 24 || friendly.HP >= 12 {
		t.Fatalf("delayed area skipped a formation: enemy=%+v ally=%+v", after, friendly)
	}
}

func TestGuardConsumesReservedAPWhenAUnitStepsIntoReach(t *testing.T) {
	a := Formation("west", Attacker, formation.Unit{ID: "scout", Kind: formation.Scouts, Name: "Scout", HP: 15})
	d := Formation("east", Defender, formation.Unit{ID: "spears", Kind: formation.Spears, Name: "Spears", HP: 24})
	state, err := New("west", "east", "plains", []Piece{a}, []Piece{d}, 7)
	if err != nil {
		t.Fatal(err)
	}
	state.Pieces[0].At, state.Pieces[1].At = Point{2, 4}, Point{4, 4}
	state = act(t, state, "east", Order{Action: Guard, Actor: d.ID})
	state = act(t, state, "east", Order{Action: End})
	state = act(t, state, "west", Order{Action: Move, Actor: a.ID, To: Point{3, 4}})
	guard, _ := state.Piece(d.ID)
	if guard.Guard != 1 || !guard.Engaged || !strings.Contains(state.Events[len(state.Events)-1].Text, "Spears") {
		t.Fatalf("the guarding unit did not take its reserved reaction: %+v", guard)
	}
}

func act(t *testing.T, state State, side string, order Order) State {
	t.Helper()
	next, err := Apply(state, side, order)
	if err != nil {
		t.Fatal(err)
	}
	return next
}
