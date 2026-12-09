package town

import (
	"reflect"
	"testing"
)

func TestReturningSettlersRestoreCitizensAndOriginalCohorts(t *testing.T) {
	before := State{Households: 12, Citizens: 10, Cohorts: []Cohort{
		{Origin: "first-river-camp", Pending: 1, Credit: 4},
		{Origin: "second-river-camp", Pending: 1, Credit: 7},
	}}
	home := before
	home.Cohorts = append([]Cohort(nil), before.Cohorts...)
	count, traveling := home.SendHouseholds(4)
	if count != 4 || traveling.Citizens != 2 || home.Households != 8 || home.Citizens != 8 ||
		home.Cohorts[0].Pending != 0 || home.Cohorts[1].Pending != 0 {
		t.Fatalf("a mixed settler manifest did not leave one home balance: home=%+v, traveling=%+v", home, traveling)
	}
	home.RestoreHouseholds(count, traveling)
	if home.Households != 12 || home.Citizens != 10 || !reflect.DeepEqual(home.Cohorts, before.Cohorts) {
		t.Fatalf("return changed the town's original citizenship and cohort progress: %+v", home)
	}
}
