package expedition

import (
	"testing"

	"github.com/pridkett/therealms/internal/camp"
	"github.com/pridkett/therealms/internal/founder"
)

func TestDarkClericCurePenaltyAppliesInCombatAndCamp(t *testing.T) {
	cleric, err := founder.NewRecruit(founder.Cleric, "mara", "Mara", "home", founder.InductionLevel)
	if err != nil {
		t.Fatal(err)
	}
	dark, err := cleric.Induct(founder.DarkCleric)
	if err != nil {
		t.Fatal(err)
	}
	wounded, err := founder.NewRecruit(founder.Fighter, "ida", "Ida", "home", 1)
	if err != nil {
		t.Fatal(err)
	}
	wounded.HP = 1
	var combatHeal, campHeal [2]int
	for i, healer := range []founder.Hero{cleric, dark} {
		actors, err := companyActors([]founder.Hero{healer, wounded})
		if err != nil {
			t.Fatal(err)
		}
		actors[0].At, actors[0].AP, actors[1].At = Point{11, 3}, 8, Point{12, 3}
		before := State{Actors: actors, Active: healer.ID, Seed: 1}
		after, _, err := Apply(before, Command{Kind: Cure, Target: wounded.ID})
		if err != nil {
			t.Fatal(err)
		}
		combatHeal[i] = after.Actors[1].HP - wounded.HP
		party := []camp.Member{camp.FromFounder(healer), camp.FromFounder(wounded)}
		rest, party, err := camp.Apply(camp.State{Phase: camp.Ready, Seed: 1}, party, camp.Inn, camp.Command{Action: camp.Begin})
		if err != nil {
			t.Fatal(err)
		}
		_, healed, err := camp.Apply(rest, party, camp.Inn, camp.Command{Action: camp.Step})
		if err != nil {
			t.Fatal(err)
		}
		campHeal[i] = healed[1].HP - wounded.HP
	}
	if combatHeal[0]-combatHeal[1] != 1 || campHeal[0]-campHeal[1] != 1 {
		t.Fatalf("rank-one Cure penalty changes combat by %d and camp by %d", combatHeal[0]-combatHeal[1], campHeal[0]-campHeal[1])
	}
}
