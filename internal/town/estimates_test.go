package town

import (
	"testing"
	"time"
)

func TestConstructionEstimatesFollowQueueLaborAndShortage(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	first := now.Add(Day)
	state := State{
		Households: 8, Citizens: 4, NextWork: first,
		Queue: []FundedProject{{WorkLeft: 6}, {WorkLeft: 24}},
	}
	proposal := Project{WorkDays: 2}
	have := state.ConstructionEstimates(now, &proposal)
	want := []time.Time{first, first.Add(2 * Day), first.Add(6 * Day)}
	for i := range want {
		if !have[i].Equal(want[i]) {
			t.Fatalf("completion %d = %v, want %v", i, have[i], want[i])
		}
	}
	state.Shortage = true
	for _, date := range state.ConstructionEstimates(now, &proposal) {
		if !date.IsZero() {
			t.Fatal("a paused queue has no current completion estimate")
		}
	}
}
