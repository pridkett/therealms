package founder

import (
	"slices"
	"testing"
)

func TestNewStartingClassesKeepTheirOwnRulesThroughRecruitment(t *testing.T) {
	for _, class := range []Class{Bard, Monk, Druid} {
		t.Run(string(class), func(t *testing.T) {
			draft, err := DefaultDraft(class)
			if err != nil || draft.Scores.Total() != ScoreBudget {
				t.Fatalf("starting draft = %+v, %v", draft, err)
			}
			if err := draft.validate(true); err != nil {
				t.Fatal(err)
			}
			hero, err := NewRecruit(class, "test", "Adventurer", "town", 3)
			if err != nil || hero.Class != class || hero.Level != 3 || hero.HP != hero.MaxHP {
				t.Fatalf("level-three recruit = %+v, %v", hero, err)
			}
			for seed := range uint64(128) {
				rolled, err := RerollRecruit(hero, seed)
				if err != nil || rolled.Class != class || rolled.Level != hero.Level || rolled.Gear.ID != hero.Gear.ID ||
					!slices.Contains(SkillChoices(class, rolled.Background), rolled.BackgroundSkill) {
					t.Fatalf("seed %d produces an unsupported recruit: %+v, %v", seed, rolled, err)
				}
			}
			sheet := draft.hero("").Sheet()
			switch class {
			case Bard:
				if sheet.Skills[Influence] != 5 || !slices.Equal(draft.Prepared, []Preparation{{CharmPerson, 1}}) {
					t.Fatalf("bard = %+v / %+v", sheet, draft.Prepared)
				}
				draft.Prepared = []Preparation{{CharmPerson, 1}, {Cure, 1}}
				if err := draft.validate(true); err == nil {
					t.Fatal("bard exceeded its shared preparation allowance")
				}
			case Monk:
				if sheet.Defense != 15 || sheet.StrikeAP != 2 || sheet.DamageSides != 4 || sheet.DamageBonus != 0 {
					t.Fatalf("unarmed monk = %+v", sheet)
				}
				draft.KitID = "staff-and-wraps"
				staff := draft.hero("").Sheet()
				if staff.Defense != 15 || staff.StrikeAP != 3 || staff.DamageSides != 6 || staff.DamageBonus != 3 {
					t.Fatalf("staff monk = %+v", staff)
				}
			case Druid:
				if sheet.Aim != 5 || sheet.AttackRange != 4 || !slices.Equal(draft.Prepared, []Preparation{{Cure, 1}, {Entangle, 1}}) {
					t.Fatalf("druid = %+v / %+v", sheet, draft.Prepared)
				}
				draft.Prepared = []Preparation{{Thorn, 1}}
				if err := draft.validate(true); err == nil {
					t.Fatal("a repeatable attack consumed a prepared slot")
				}
			}
		})
	}
}
