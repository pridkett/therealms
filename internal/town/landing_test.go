package town

import (
	"errors"
	"github.com/pridkett/therealms/internal/founder"
	"testing"
	"time"
)

func TestLandingSuppliesTimberOnceBuilt(t *testing.T) {
	now := time.Unix(1, 0)
	for resource, want := range map[string]int{"grain": 1, "stone": 1, "timber": 3} {
		s := New(founder.Town{TownOffer: founder.TownOffer{Output: resource}}, now)
		if err := s.Fund("timber-landing", now); err != nil {
			t.Fatal(err)
		}
		s.Step(now.Add(Day))
		before := s.Stores.Timber
		if s.Estimates().Timber != want || !errors.Is(s.Fund("timber-landing", now.Add(Day)), ErrProject) {
			t.Fatal(s)
		}
		s.Step(now.Add(2 * Day))
		if s.Stores.Timber-before != want {
			t.Fatal(s)
		}
	}
}
