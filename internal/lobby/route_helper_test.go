package lobby

import (
	"context"
	"fmt"
	"testing"

	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

// walkSharedRuler moves a ruler along the cheapest road-preferring route to a
// goal, one overland step at a time, so tests can name only where a party is
// going.
func walkSharedRuler(t *testing.T, ctx context.Context, client *world.Client, scope world.Scope, prefix string, goal travel.Hex) world.TravelView {
	t.Helper()
	view, err := client.Travel(ctx, scope)
	if err != nil {
		t.Fatal(err)
	}
	region := frontier.Region{Seed: 143}
	from := view.Location.Hex.At
	path, _, ok := frontier.CheapestRoute(from, goal, func(a, b travel.Hex) int {
		if frontier.Distance(from, b) > 64 {
			return 0
		}
		return frontier.TravelCost(12, region.At(a), region.At(b))
	})
	if !ok {
		t.Fatalf("no route from %v to %v", from, goal)
	}
	for i, at := range path {
		move, err := client.MoveOverland(ctx, world.TravelMove{Scope: scope, CommandID: fmt.Sprintf("%s-%d", prefix, i),
			Revision: view.Location.Revision, To: at})
		if err != nil {
			t.Fatalf("%s step %d to %v: %v", prefix, i, at, err)
		}
		view = move.View
	}
	return view
}
