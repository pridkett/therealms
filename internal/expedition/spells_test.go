package expedition

import (
	"errors"
	"reflect"
	"slices"
	"testing"
)

func TestThreeTurnCastBreaksOnSecondTurnAndCanRestart(t *testing.T) {
	state := spellTrial()
	state = landSpellTestHit(t, state)
	if caster := spellActor(t, state, "wizard"); remaining(caster, GatheringFlame) != 2 || caster.Casting != nil {
		t.Fatal("a hit outside concentration spent a prepared spell")
	}

	state, began := spellOrder(t, state, Command{Kind: StartSpell, Spell: GatheringFlame})
	assertInOrder(t, began, "spell_started")
	if caster := spellActor(t, state, "wizard"); caster.AP != 0 || caster.Casting.Turn != 1 || remaining(caster, GatheringFlame) != 1 {
		t.Fatalf("opening commitment = %+v", caster)
	}
	original := roundTrip(t, state)
	state, maintained := spellOrder(t, state, Command{Kind: EndTurn})
	assertInOrder(t, maintained, "spell_maintained")
	if caster := spellActor(t, state, "wizard"); caster.Casting.Turn != 2 || caster.Casting.Ready || state.Active != "guard" {
		t.Fatalf("second cast turn = %+v; active %s", caster, state.Active)
	}
	if original.Actors[0].Casting.Turn != 1 || original.Actors[0].Casting.Ready {
		t.Fatal("the cast mutated an earlier snapshot")
	}
	state = roundTrip(t, state)

	state = landSpellTestHit(t, state)
	if caster := spellActor(t, state, "wizard"); caster.Casting != nil || remaining(caster, GatheringFlame) != 1 {
		t.Fatalf("interrupted commitment = %+v", caster)
	}
	state, _ = spellOrder(t, state, Command{Kind: EndTurn})
	state, _ = spellOrder(t, state, Command{Kind: StartSpell, Spell: GatheringFlame})
	if caster := spellActor(t, state, "wizard"); caster.Casting.Turn != 1 || remaining(caster, GatheringFlame) != 0 {
		t.Fatalf("retry did not begin at the first turn = %+v", caster)
	}
	state, _ = spellOrder(t, state, Command{Kind: EndTurn})
	state, ready := spellOrder(t, state, Command{Kind: EndTurn})
	assertInOrder(t, ready, "spell_ready")
	if state.Active != "wizard" || !spellActor(t, state, "wizard").Casting.Ready {
		t.Fatalf("retry did not reach its release marker: %+v", state)
	}
	target := Point{10, 8}
	preview, err := PreviewSpell(state, target)
	if err != nil || !slices.Contains(preview.Actors, "guard") || !slices.Contains(preview.Actors, "slinger") {
		t.Fatalf("release preview = %+v, %v", preview, err)
	}
	if _, err := PreviewSpell(state, Point{1, 1}); !errors.Is(err, ErrIllegal) {
		t.Fatalf("opaque aim = %v", err)
	}
	oldGuard, oldFoe := spellActor(t, state, "guard"), spellActor(t, state, "slinger")
	next, released := spellOrder(t, state, Command{Kind: ReleaseSpell, Spell: GatheringFlame, At: target})
	assertInOrder(t, released, "spell_released", "hit")
	if spellActor(t, next, "guard").HP >= oldGuard.HP || spellActor(t, next, "slinger").HP >= oldFoe.HP ||
		spellActor(t, next, "wizard").Casting != nil {
		t.Fatalf("burst did not hit both allegiances: %+v", released)
	}
	next = landSpellTestHit(t, next)
	if remaining(spellActor(t, next, "wizard"), Fireball) != 1 {
		t.Fatal("a hit after release spent a different prepared use")
	}
}

func TestCloudRemainsAfterReleaseAndCatchesFriendlyEntrants(t *testing.T) {
	state := spellTrial()
	state.Actors[1].At = Point{8, 8}
	state.Actors[2].At = Point{14, 10}
	state, _ = spellOrder(t, state, Command{Kind: StartSpell, Spell: StinkingCloud})
	state, _ = spellOrder(t, state, Command{Kind: EndTurn})
	target := Point{11, 8}
	state, _ = spellOrder(t, state, Command{Kind: ReleaseSpell, Spell: StinkingCloud, At: target})
	if len(state.Areas) != 1 || state.Areas[0].TurnsLeft != 2 {
		t.Fatalf("cloud = %+v", state.Areas)
	}
	state = landSpellTestHit(t, state)
	if len(state.Areas) != 1 {
		t.Fatal("injuring a former caster removed the released cloud")
	}
	state, _ = spellOrder(t, state, Command{Kind: EndTurn})
	for seed := uint64(0); ; seed++ {
		dice := battle{state: State{Seed: seed}}
		if dice.roll(20)+spellSave(spellActor(t, state, "guard"), StinkingCloud) < 12 {
			state.Seed = seed
			break
		}
	}
	state = roundTrip(t, state)
	before := spellActor(t, state, "guard")
	state, entered := spellOrder(t, state, Command{Kind: Move, At: Point{9, 8}})
	assertInOrder(t, entered, "move", "spell_area_exposure", "hit")
	after := spellActor(t, state, "guard")
	if after.HP >= before.HP || after.SpellPenalty != 2 || after.AP != before.AP-1 {
		t.Fatalf("allied exposure = %+v", after)
	}
	next, _ := spellOrder(t, state, Command{Kind: Move, At: Point{10, 8}})
	if spellActor(t, next, "guard").HP != after.HP {
		t.Fatal("walking within the cloud damaged a hero twice in one round")
	}

	next, _ = spellOrder(t, next, Command{Kind: EndTurn})
	next, _ = spellOrder(t, next, Command{Kind: EndTurn})
	if guard := spellActor(t, next, "guard"); guard.AP != guard.MaxAP-2 {
		t.Fatalf("next activation did not apply the cloud penalty: %+v", guard)
	}
	next, expired := spellOrder(t, next, Command{Kind: EndTurn})
	assertInOrder(t, expired, "spell_area_expired")
	if len(next.Areas) != 0 {
		t.Fatal("cloud remained after two caster activations")
	}
}

func TestExistingCureAndBindingStillSpendOnlyTheirOwnUses(t *testing.T) {
	state := spellTrial()
	state.Actors[0].At = Point{8, 8}
	state.Actors[1].At = Point{9, 8}
	state.Actors[0].Cures, state.Actors[0].Binds = 2, 1
	state.Actors[1].HP = 21
	state, cure := spellOrder(t, state, Command{Kind: Cure, Target: "guard"})
	assertInOrder(t, cure, "cure")
	if got := spellActor(t, state, "wizard"); got.Cures != 1 || got.Binds != 1 || got.AP != 4 {
		t.Fatalf("cure commitment = %+v", got)
	}
	if healed := spellActor(t, state, "guard").HP; healed <= 21 {
		t.Fatalf("cure did not restore HP: %d", healed)
	}
	state, binding := spellOrder(t, state, Command{Kind: Bind, Target: "slinger"})
	if len(binding) != 1 || binding[0].Kind != "binding" && binding[0].Kind != "binding_resisted" {
		t.Fatalf("binding result = %+v", binding)
	}
	if got := spellActor(t, state, "wizard"); got.Cures != 1 || got.Binds != 0 || got.Casting != nil || got.AP != 0 {
		t.Fatalf("binding commitment = %+v", got)
	}
	for _, spell := range []Spell{Fireball, StinkingCloud, GatheringFlame} {
		if remaining(spellActor(t, state, "wizard"), spell) != remaining(spellActor(t, spellTrial(), "wizard"), spell) {
			t.Fatalf("a quick spell spent %s", spell)
		}
	}
}

func TestInvalidAimAndDismissalDoNotReturnThePreparedCopy(t *testing.T) {
	state := spellTrial()
	state, _ = spellOrder(t, state, Command{Kind: StartSpell, Spell: Fireball})
	state, _ = spellOrder(t, state, Command{Kind: EndTurn})
	unchanged, _, err := Apply(state, Command{Kind: ReleaseSpell, At: Point{1, 1}})
	if !errors.Is(err, ErrIllegal) || !reflect.DeepEqual(unchanged, state) {
		t.Fatalf("invalid aim changed the saved cast: %+v, %v", unchanged, err)
	}
	state, events := spellOrder(t, state, Command{Kind: DismissSpell})
	assertInOrder(t, events, "spell_dismissed")
	if actor := spellActor(t, state, "wizard"); actor.Casting != nil || remaining(actor, Fireball) != 0 || actor.AP != 8 {
		t.Fatalf("dismissing the spell changed its committed cost or normal turn: %+v", actor)
	}
}

func spellTrial() State {
	return State{Actors: []Actor{
		{ID: "wizard", Name: "Tovin", Kind: "wizard", Team: Party, At: Point{7, 8},
			HP: 64, MaxHP: 64, Defense: 11, AP: 8, MaxAP: 8, Spells: []SpellUse{{Fireball, 1}, {StinkingCloud, 1}, {GatheringFlame, 2}}},
		{ID: "guard", Name: "Ida", Kind: "fighter", Team: Party, At: Point{9, 8},
			HP: 48, MaxHP: 48, Defense: 16, MaxAP: 8},
		{ID: "slinger", Name: "Reed slinger", Kind: "slinger", Team: Foes, At: Point{11, 8},
			HP: 48, MaxHP: 48, Defense: 11},
	}, Active: "wizard", Initiative: []string{"wizard", "guard", "slinger"}, Round: 1, Seed: 13}
}

func spellOrder(t *testing.T, state State, order Command) (State, []Event) {
	t.Helper()
	copyBefore := roundTrip(t, state)
	next, events, err := Apply(state, order)
	if err != nil {
		t.Fatalf("round %d applying %+v: %v", state.Round, order, err)
	}
	if !reflect.DeepEqual(roundTrip(t, state), copyBefore) {
		t.Fatalf("applying %+v mutated the input", order)
	}
	return next, events
}

func spellActor(t *testing.T, state State, id string) Actor {
	t.Helper()
	actor, exists := state.Actor(id)
	if !exists {
		t.Fatalf("actor %s missing", id)
	}
	return actor
}

func remaining(actor Actor, id Spell) int {
	for _, spell := range actor.Spells {
		if spell.Spell == id {
			return spell.Remaining
		}
	}
	return 0
}

func landSpellTestHit(t *testing.T, state State) State {
	t.Helper()
	b := battle{state: roundTrip(t, state)}
	source, target := b.actor("slinger"), b.actor("wizard")
	casting := target.Casting != nil
	b.strike(source, target, weapon{cost: 4, reach: 8, toHit: 20, dice: 2, name: "sling"})
	assertInOrder(t, b.events, "hit")
	if casting {
		assertInOrder(t, b.events, "hit", "spell_interrupted")
	}
	return b.state
}

func TestSharedSpellPreviewOmitsTargetsOutsideCasterSight(t *testing.T) {
	s := spellTrial()
	s.Participants = []Participant{{RulerID: "caster"}, {RulerID: "ally"}}
	s.Actors[0].RulerID = "caster"
	s.Actors[1].RulerID = "ally"
	s.Actors[0].Casting = &Casting{Spell: Fireball, Ready: true}
	// The footprint extends beyond the caster's eight-square line of sight.
	s.Actors[0].At = Point{3, 8}
	s.Actors[2].At = Point{12, 8}
	p := Point{10, 8}
	full, err := previewSpell(s, p)
	if err != nil || !slices.Contains(full.Actors, "slinger") {
		t.Fatalf("missing engine target: %+v %v", full, err)
	}
	seen, err := PreviewSpellFor(s, "caster", p)
	if err != nil || !slices.Equal(seen.Actors, []string{"guard"}) {
		t.Fatalf("visible targets: %+v %v", seen, err)
	}
}
