package expedition

import (
	"reflect"
	"testing"
)

func TestWestgateOppositionUsesConsciousNovicesWithoutScalingItsDrake(t *testing.T) {
	for _, trial := range []struct {
		name                             string
		conscious, established, veterans int
		want                             []string
	}{
		{"two conscious from a full roster", 2, 0, 0, nil},
		{"five conscious novices", 5, 0, 0, []string{"reed-slinger-2"}},
		{"eight conscious novices", 8, 0, 0, []string{"reed-slinger-2"}},
		{"nine conscious novices", 9, 0, 0, []string{"reed-slinger-2", "silt-runner-west", "silt-runner-north"}},
		{"mixed veterans and novices", 12, 0, 1, nil},
		{"established majority", 8, 6, 0, nil},
		{"full veteran companies", 12, 0, 12, nil},
	} {
		t.Run(trial.name, func(t *testing.T) {
			parties := sharedParties(ApproachGallery)
			for i := range parties {
				for j := range parties[i].Heroes {
					h := &parties[i].Heroes[j]
					position := j*len(parties) + i
					switch {
					case position < trial.veterans:
						h.Level = 11
					case position < trial.veterans+trial.established:
						h.Level = 7
					}
					// Each company retains at least one conscious actor.
					if position >= trial.conscious {
						h.HP, h.Stabilized = 0, true
					}
				}
			}
			state, err := NewWithParties(parties, 12)
			if err != nil {
				t.Fatal(err)
			}
			drake, ok := state.Actor("mooring-drake")
			if !ok || drake.MaxHP != 18 || drake.Defense != 12 || drake.MaxAP != 6 {
				t.Fatalf("Westgate’s signature creature changed its sheet: %+v", drake)
			}
			var got []string
			for _, actor := range state.Actors {
				if actor.Team == Foes && actor.ID != "mooring-drake" && actor.ID != "reed-slinger" {
					got = append(got, actor.ID)
				}
			}
			if !reflect.DeepEqual(got, trial.want) {
				t.Fatalf("authored support = %v, want %v", got, trial.want)
			}
		})
	}
}

func TestVeteranCompanyClearsWestgateWithItsAuthoredOpposition(t *testing.T) {
	veterans := sharedParties(ApproachLoading)[0].Heroes[:5]
	for i := range veterans {
		veterans[i].Level = 12
	}
	scene, err := NewWithCompany(ApproachLoading, veterans, 26)
	if err != nil {
		t.Fatal(err)
	}
	if _, deployed := scene.Actor("reed-slinger-2"); deployed {
		t.Fatal("veteran company triggered novice reinforcements")
	}
	finished, _ := runRescue(t, scene, false)
	if !finished.Result.DrakeDefeated || !finished.Result.FreightReady || finished.Result.CrewSaved != 2 {
		t.Fatalf("established Westgate objectives did not resolve: %+v", finished.Result)
	}
}
