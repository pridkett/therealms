package camp

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/pridkett/therealms/internal/founder"
)

func TestRestRecoveryStopsAfterCureAndRestoresSelection(t *testing.T) {
	party := []Member{
		{ID: "ida", Name: "Ida", HP: 8, MaxHP: 10},
		{ID: "mara", Name: "Mara", HP: 7, MaxHP: 7, Known: []founder.Spell{founder.Cure}, Slots: 2,
			Prepared: []founder.PreparedUse{{Spell: founder.Cure, Prepared: 2, Remaining: 2}}},
		{ID: "tovin", Name: "Tovin", HP: 5, MaxHP: 5, Known: []founder.Spell{founder.Binding}, Slots: 1,
			Prepared: []founder.PreparedUse{{Spell: founder.Binding, Prepared: 1, Remaining: 0}}},
	}
	s, party := act(t, State{Phase: Ready, Seed: 1}, party, Inn, Command{Action: Begin})
	s, cured := act(t, s, party, Inn, Command{Action: Step})
	if s.Last.Kind != "cure" || s.Last.Amount != 2 || s.Elapsed != 0 ||
		cured[0].HP != 10 || cured[1].Prepared[0].Remaining != 1 ||
		party[0].HP != 8 || party[1].Prepared[0].Remaining != 2 {
		t.Fatalf("cure state = %+v, party = %+v", s, cured)
	}
	s, cured = act(t, s, cured, Inn, Command{Action: Pause})
	if _, _, err := Apply(s, cured, Inn, Command{Action: Step}); err == nil {
		t.Fatal("a paused camp accepted another recovery step")
	}
	encoded, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	s = State{}
	if err := json.Unmarshal(encoded, &s); err != nil {
		t.Fatal(err)
	}
	s, cured = act(t, s, cured, Inn, Command{Action: Prepare, Hero: "mara",
		Prepared: []founder.Preparation{{Spell: founder.Cure, Uses: 1}}})
	if cured[1].Prepared[0].Prepared != 2 {
		t.Fatal("preparation applied before a completed stretch")
	}
	s, cured = act(t, s, cured, Inn, Command{Action: Resume})
	s, cured = act(t, s, cured, Inn, Command{Action: Step})
	if s.Phase != Recovered || s.Elapsed != StretchSeconds || s.Last.Kind != "rest" ||
		cured[1].Prepared[0] != (founder.PreparedUse{Spell: founder.Cure, Prepared: 1, Remaining: 1}) ||
		cured[2].Prepared[0].Remaining != 1 {
		t.Fatalf("settled camp = %+v, party = %+v", s, cured)
	}
}

func TestPatrolKeepsEarlierCureAndRejectsUnsettledPreparation(t *testing.T) {
	party := []Member{
		{ID: "ida", Name: "Ida", HP: 1, MaxHP: 15},
		{ID: "mara", Name: "Mara", HP: 7, MaxHP: 7, Slots: 2, Known: []founder.Spell{founder.Cure},
			Prepared: []founder.PreparedUse{{Spell: founder.Cure, Prepared: 2, Remaining: 1}}},
	}
	s, party := act(t, State{Phase: Ready, Seed: 2}, party, Passage, Command{Action: Begin})
	s, party = act(t, s, party, Passage, Command{Action: Step})
	if s.Last.Kind != "cure" || party[1].Prepared[0].Remaining != 0 {
		t.Fatalf("missing earlier cure: %+v %+v", s, party)
	}
	s, party = act(t, s, party, Passage, Command{Action: Prepare, Hero: "mara",
		Prepared: []founder.Preparation{{Spell: founder.Cure, Uses: 1}}})
	s, after := act(t, s, party, Passage, Command{Action: Step})
	if s.Phase != Ambushed || s.Elapsed != StretchSeconds/2 || !reflect.DeepEqual(after, party) {
		t.Fatalf("interrupted camp granted recovery: %+v %+v", s, after)
	}
	if _, _, err := Apply(s, after, Passage, Command{Action: Resume}); err == nil {
		t.Fatal("rest resumed during the patrol battle")
	}
}

func TestNaturalRecoveryTakesDaysAndReportsUntreatableWounds(t *testing.T) {
	party := []Member{{ID: "ida", Name: "Ida", HP: 3, MaxHP: 10}, {ID: "lost", Name: "Mara", HP: -10, MaxHP: 7}}
	s, party := act(t, State{Phase: Ready}, party, Inn, Command{Action: Begin})
	for i := 1; i <= 7; i++ {
		s, party = act(t, s, party, Inn, Command{Action: Step})
		if s.Elapsed != int64(i*StretchSeconds) || party[0].HP != 3+i || party[1].HP != -10 {
			t.Fatalf("stretch %d: %+v %+v", i, s, party)
		}
	}
	if s.Phase != Treatment {
		t.Fatalf("camp did not stop when only the fallen need help: %+v", s)
	}
}

func act(t *testing.T, state State, party []Member, site Site, cmd Command) (State, []Member) {
	t.Helper()
	out, roster, err := Apply(state, party, site, cmd)
	if err != nil {
		t.Fatal(err)
	}
	return out, roster
}

func TestPrepareAtReadyCampBeforeSpendingTime(t *testing.T) {
	party := []Member{{ID: "mara", Name: "Mara", HP: 7, MaxHP: 7, Slots: 2, Known: []founder.Spell{founder.Cure},
		Prepared: []founder.PreparedUse{{Spell: founder.Cure, Prepared: 2, Remaining: 2}}}}
	s, fresh := act(t, State{Phase: Ready}, party, Inn, Command{Action: Prepare, Hero: "mara",
		Prepared: []founder.Preparation{{Spell: founder.Cure, Uses: 1}}})
	if s.Phase != Paused || s.Elapsed != 0 || !reflect.DeepEqual(party, fresh) {
		t.Fatalf("preparing from a fresh camp changed the sheet or advanced time: %+v, %+v", s, fresh)
	}
	s, fresh = act(t, s, fresh, Inn, Command{Action: Resume})
	s, fresh = act(t, s, fresh, Inn, Command{Action: Step})
	if s.Phase != Recovered || fresh[0].Prepared[0].Prepared != 1 {
		t.Fatalf("changed preparation was not applied: %+v, %+v", s, fresh)
	}
}
