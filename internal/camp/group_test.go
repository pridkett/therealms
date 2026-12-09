package camp

import (
	"reflect"
	"testing"

	"github.com/pridkett/therealms/internal/founder"
)

func TestSharedCampCuresItsOwnRostersAndChecksOnePatrol(t *testing.T) {
	parties := groupTestRosters()
	group, err := NewGroup([]string{"west", "east"}, "east", Passage, 2, parties)
	if err != nil || group.Phase != Proposed {
		t.Fatalf("proposal = %+v, %v", group, err)
	}
	if _, _, err := group.Apply("east", Command{Action: Step}, parties); err == nil {
		t.Fatal("recovery began before the other company had a chance to skip")
	}

	group, parties = groupAct(t, group, parties, "west", Command{Action: Join})
	group, parties = groupAct(t, group, parties, "east", Command{Action: Step})
	if group.LastRuler != "west" || group.Last.Kind != "cure" || group.Elapsed != 0 ||
		parties["west"][1].Prepared[0].Remaining != 0 ||
		parties["east"][0].HP != 2 || parties["east"][1].Prepared[0].Remaining != 1 {
		t.Fatalf("the first cure crossed a party boundary: %+v, %+v", group, parties)
	}
	group, parties = groupAct(t, group, parties, "west", Command{Action: Step})
	if group.LastRuler != "east" || parties["east"][0].HP <= 2 || parties["east"][1].Prepared[0].Remaining != 0 {
		t.Fatalf("second healer did not treat their own injured hero: %+v, %+v", group, parties)
	}
	group, parties = groupAct(t, group, parties, "east", Command{Action: Pause})
	if _, _, err := group.Apply("west", Command{Action: Step}, parties); err == nil {
		t.Fatal("the other ruler advanced a paused campsite")
	}
	group, parties = groupAct(t, group, parties, "east", Command{Action: Resume})
	before := parties
	group, parties = groupAct(t, group, parties, "east", Command{Action: Step})
	if group.Phase != Ambushed || group.Elapsed != StretchSeconds/2 || !reflect.DeepEqual(before, parties) {
		t.Fatalf("a patrol gave an uncompleted stretch of recovery: %+v, %+v", group, parties)
	}
	for _, company := range group.Companies {
		if company.Camp.Phase != Ambushed {
			t.Fatalf("the same patrol did not interrupt both companies: %+v", group.Companies)
		}
	}
}

func TestSkippingSharedCampPreservesAbsentCompanyAndOneSafeStretch(t *testing.T) {
	parties := groupTestRosters()
	before := parties["west"]
	group, err := NewGroup([]string{"west", "east"}, "east", Inn, 2, parties)
	if err != nil {
		t.Fatal(err)
	}
	group, parties = groupAct(t, group, parties, "west", Command{Action: Skip})
	group, parties = groupAct(t, group, parties, "east", Command{Action: Step})
	group, parties = groupAct(t, group, parties, "east", Command{Action: Step})
	if group.Elapsed != StretchSeconds || group.Companies[0].Attendance != Departed ||
		!reflect.DeepEqual(parties["west"], before) || parties["east"][1].Prepared[0].Remaining != 1 {
		t.Fatalf("the group advanced an absent company: %+v, %+v", group, parties)
	}
	if _, _, err := group.Apply("west", Command{Action: Join}, parties); err == nil {
		t.Fatal("a departed company entered an already committed stretch")
	}
}

func groupAct(t *testing.T, group Group, rosters map[string][]Member, ruler string, cmd Command) (Group, map[string][]Member) {
	t.Helper()
	next, party, err := group.Apply(ruler, cmd, rosters)
	if err != nil {
		t.Fatal(err)
	}
	return next, party
}

func groupTestRosters() map[string][]Member {
	return map[string][]Member{
		"west": {
			{ID: "same-hero-id", Name: "West fighter", HP: 2, MaxHP: 15},
			{ID: "same-cleric-id", Name: "West cleric", HP: 8, MaxHP: 8,
				Prepared: []founder.PreparedUse{{Spell: founder.Cure, Prepared: 1, Remaining: 1}}},
		},
		"east": {
			{ID: "same-hero-id", Name: "East fighter", HP: 2, MaxHP: 15},
			{ID: "same-cleric-id", Name: "East cleric", HP: 8, MaxHP: 8,
				Prepared: []founder.PreparedUse{{Spell: founder.Cure, Prepared: 1, Remaining: 1}}},
		},
	}
}
