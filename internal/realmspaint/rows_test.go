package realmspaint

import (
	"slices"
	"testing"
)

func TestRowsWrapWhenTheTextFits(t *testing.T) {
	ending := "Odile and Bram walked out of the tannery at dusk, the vats quiet behind them."
	got := Rows([]string{"Rescue", ending, "", "[C] Continue"}, 30, 10)
	want := []string{"Rescue", "Odile and Bram walked out of", "the tannery at dusk, the vats", "quiet behind them.", "", "[C] Continue"}
	if !slices.Equal(got, want) {
		t.Fatalf("Rows = %q\nwant %q", got, want)
	}
	// Too little room: every line keeps its row so the choices survive.
	got = Rows([]string{"Rescue", ending, "[C] Continue"}, 30, 3)
	want = []string{"Rescue", "Odile and Bram walked out of t", "[C] Continue"}
	if !slices.Equal(got, want) {
		t.Fatalf("cramped Rows = %q\nwant %q", got, want)
	}
}
