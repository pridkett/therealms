package founder

import (
	"reflect"
	"slices"
	"testing"
)

func TestRangerRecruitsKeepTheirAssignedExperienceAndAmmunition(t *testing.T) {
	for _, level := range []int{1, 13} {
		r, err := NewRecruit(Ranger, "road-ranger", "Brin", "westgate-ford", level)
		if err != nil {
			t.Fatal(err)
		}
		rolled, err := RerollRecruit(r, 42)
		if err != nil || rolled.Level != level || rolled.Experience.Numerator != MinimumExperience(level) ||
			rolled.Experience.Denominator != 1 || !reflect.DeepEqual(rolled.Gear, r.Gear) {
			t.Fatalf("level %d recruit reroll changed fixed XP or equipment: %+v, %v", level, rolled, err)
		}
		ammo := rolled.Gear.Weapon.Ammunition
		if ammo == "" || !slices.ContainsFunc(rolled.Gear.Pack, func(item Item) bool { return item.ID == ammo && item.Quantity > 0 }) {
			t.Fatalf("the ranger's field bow lacks its ammunition: %+v", rolled.Gear)
		}
	}
}

func TestRecruitLevelsIgnoreDeadAndDestroyedAdventurers(t *testing.T) {
	median, ceiling, ready := RecruitLevels([]Hero{
		{Level: 1, HP: 4}, {Level: 4, HP: 9}, {Level: 13, HP: 0, Stabilized: true},
		{Level: 19, HP: -10}, {Level: 20, Destroyed: true},
	})
	if !ready || median != 4 || ceiling != 13 {
		t.Fatalf("living field levels = median %d, ceiling %d, ready %v", median, ceiling, ready)
	}
}
