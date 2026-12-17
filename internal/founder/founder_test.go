package founder

import (
	"errors"
	"reflect"
	"slices"
	"testing"
)

func TestWorkedFighterAndCustomSecondFighter(t *testing.T) {
	state := apply(t, State{}, Command{Kind: ChooseTown, TownID: "westgate-ford"})
	state = apply(t, state, Command{Kind: BeginHero, Class: Fighter})
	state = apply(t, state, Command{Kind: SaveHero})
	first := state.Heroes[0]
	sheet := first.Sheet()
	if first.Scores.Total() != 72 || sheet.Modifiers.Strength != 3 ||
		sheet.Proficiency != 2 || sheet.Aim != 5 || sheet.HitPoints != 12 ||
		sheet.DamageSides != 8 || sheet.DamageBonus != 3 || sheet.StrikeAP != 3 ||
		sheet.ActionPoints != 8 || (sheet.ActionPoints-2)/sheet.StrikeAP != 2 {
		t.Fatalf("worked fighter sheet = %+v", sheet)
	}
	if sheet.Saves[Strength] != 5 || sheet.Skills[Athletics] != 5 || first.BackgroundSkill != Perception {
		t.Fatalf("fighter proficiency and background = %+v, %+v", first, sheet)
	}

	state = apply(t, state, Command{Kind: BeginHero, Class: Fighter})
	if state.Pending.Name == first.Name {
		t.Fatal("second fighter reused the first name")
	}
	updated := *state.Pending
	updated.Name = "Sella"
	updated.KitID = "axe-and-shield"
	updated.Background, updated.BackgroundSkill = Scout, Survival
	updated.Appearance = Appearance{Face: "scarred", Palette: "ember", Seed: 19}
	updated.Scores.Strength += 2
	state = apply(t, state, Command{Kind: UpdateDraft, Draft: &updated})
	preview, err := state.Pending.Preview()
	if err != nil || preview.Aim != 6 || preview.DamageBonus != 4 {
		t.Fatalf("editing preview = %+v, %v", preview, err)
	}
	rejected(t, state, Command{Kind: SaveHero}, ErrInvalid)
	updated.Scores.Charisma -= 2
	state = apply(t, state, Command{Kind: UpdateDraft, Draft: &updated})
	state = apply(t, state, Command{Kind: SaveHero})
	second := state.Heroes[1]
	if second.ID == first.ID || second.Ancestry != first.Ancestry || second.Class != first.Class ||
		second.Appearance == first.Appearance || second.Gear.Weapon.ID == first.Gear.Weapon.ID ||
		second.BackgroundSkill == first.BackgroundSkill {
		t.Fatalf("the two fighters should be distinguishable: %+v and %+v", first, second)
	}
	if !reflect.DeepEqual(state.Heroes[0], first) {
		t.Fatal("editing a second hero changed the first")
	}
}

func TestPresetPreparationAndAmmunition(t *testing.T) {
	presets := Presets()
	if len(presets) != 4 {
		t.Fatalf("preset lineup = %+v", presets)
	}
	for _, preset := range presets {
		if err := preset.validate(true); err != nil {
			t.Errorf("preset %s: %v", preset.Class, err)
		}
	}
	cleric := presets[2].hero("westgate-ford")
	if !reflect.DeepEqual(cleric.Prepared, []PreparedUse{{Cure, 2, 2}}) {
		t.Fatalf("cleric spell uses = %+v", cleric.Prepared)
	}
	wizard := presets[3].hero("westgate-ford")
	if !slices.Contains(wizard.AtWillSpells, Spark) || !reflect.DeepEqual(wizard.Prepared, []PreparedUse{{Binding, 1, 1}}) {
		t.Fatalf("wizard spell uses = %+v, %+v", wizard.AtWillSpells, wizard.Prepared)
	}
	defaultRanger, err := DefaultDraft(Ranger)
	if err != nil {
		t.Fatal(err)
	}
	ranger := defaultRanger.hero("westgate-ford")
	if ranger.Gear.Weapon.Ammunition != "arrow" || !slices.ContainsFunc(ranger.Gear.Pack, func(item Item) bool {
		return item.ID == ranger.Gear.Weapon.Ammunition && item.Quantity > 0
	}) {
		t.Fatalf("ranger equipment = %+v", ranger.Gear)
	}
	illegal := presets[3]
	illegal.Prepared = []Preparation{{Spark, 1}}
	if err := illegal.validate(true); !errors.Is(err, ErrInvalid) {
		t.Fatalf("preparing an at-will ability = %v", err)
	}
}

func TestFounderRollIsSeededAndFitsBudget(t *testing.T) {
	for _, class := range Classes() {
		for seed := range uint64(100) {
			first, err := RollScores(class.ID, seed)
			if err != nil {
				t.Fatal(err)
			}
			second, err := RollScores(class.ID, seed)
			if err != nil || first != second || second.Total() != ScoreBudget {
				t.Fatalf("roll for %s, seed %d = %+v, %+v, %v", class.ID, seed, first, second, err)
			}
			for _, score := range first.values() {
				if score < MinScore || score > MaxScore {
					t.Fatalf("roll for %s, seed %d = %+v", class.ID, seed, first)
				}
			}
		}
	}
	state := apply(t, State{}, Command{Kind: ChooseTown, TownID: "stoneford-rise"})
	state = apply(t, state, Command{Kind: BeginHero, Class: Ranger})
	before := *state.Pending
	after := apply(t, state, Command{Kind: RollAttributes, Seed: 12})
	want, _ := RollScores(Ranger, 12)
	if after.Pending.Scores != want || after.Pending.Name != before.Name ||
		after.Pending.Appearance != before.Appearance || after.Pending.KitID != before.KitID || after.Purse != state.Purse {
		t.Fatalf("roll changed more than the draft's scores: %+v", after)
	}
}

func TestRosterCapacityFormationAndConfirmation(t *testing.T) {
	state := apply(t, State{}, Command{Kind: ChooseTown, TownID: "westgate-ford"})
	rejected(t, state, Command{Kind: Confirm}, ErrInvalid)
	for range MaxHeroes {
		state = apply(t, state, Command{Kind: BeginHero, Class: Fighter})
		state = apply(t, state, Command{Kind: SaveHero})
	}
	rejected(t, state, Command{Kind: BeginHero, Class: Wizard}, ErrInvalid)
	order := heroIDs(state)
	badOrder := slices.Clone(order)
	badOrder[0] = badOrder[1]
	rejected(t, state, Command{Kind: Reorder, Order: badOrder}, ErrInvalid)
	slices.Reverse(order)
	state = apply(t, state, Command{Kind: Reorder, Order: order})
	state = apply(t, state, Command{Kind: Confirm})
	if got := state.Formation(); got[0] != (FormationSlot{order[0], 1, 1}) ||
		got[5] != (FormationSlot{order[5], 3, 2}) {
		t.Fatalf("formation = %+v", got)
	}
	rejected(t, state, Command{Kind: ChooseTown, TownID: "stoneford-rise"}, ErrFoundingComplete)
	rejected(t, state, Command{Kind: BeginHero, Class: Fighter}, ErrFoundingComplete)

	// Cosmetic edits at the ordinary roster do not heal or reissue gear.
	wounded := state.Heroes[0]
	wounded.HP = 2
	state.Heroes[0] = wounded
	appearance := Appearance{Face: "narrow", Palette: "forest", Seed: 44}
	next := apply(t, state, Command{Kind: ChangeAppearance, HeroID: wounded.ID, Appearance: &appearance})
	want := wounded
	want.Appearance = appearance
	if !reflect.DeepEqual(next.Heroes[0], want) || !reflect.DeepEqual(state.Heroes[0], wounded) {
		t.Fatalf("changing appearance rewrote hero state: %+v", next.Heroes[0])
	}
}

func apply(t *testing.T, state State, command Command) State {
	t.Helper()
	next, err := Apply(state, command)
	if err != nil {
		t.Fatalf("apply %+v: %v", command, err)
	}
	return next
}

func rejected(t *testing.T, state State, command Command, want error) {
	t.Helper()
	next, err := Apply(state, command)
	if !errors.Is(err, want) || !reflect.DeepEqual(state, next) {
		t.Fatalf("rejection of %+v = %+v, %v; want unchanged state and %v", command, next, err, want)
	}
}

func heroIDs(state State) []string {
	ids := make([]string, 0, len(state.Heroes))
	for _, hero := range state.Heroes {
		ids = append(ids, hero.ID)
	}
	return ids
}
