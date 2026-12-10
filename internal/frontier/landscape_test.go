package frontier

import (
	"math/bits"
	"testing"

	"github.com/pridkett/therealms/internal/travel"
)

func TestWestgateChannelIsOneContinuousCourse(t *testing.T) {
	head := travel.Hex{Q: 1, R: -5}
	mouth := travel.Hex{Q: 8, R: 5}
	region := Region{Seed: 143}
	if len(westgateChannel) < 10 {
		t.Fatalf("expected a regional channel with at least ten reaches, got %d", len(westgateChannel))
	}
	seen := make(map[travel.Hex]bool)
	current := head
	for {
		seen[current] = true
		edges := region.Landscape(region.At(current)).River
		wanted := 2
		if current == head || current == mouth {
			wanted = 1
		}
		if bits.OnesCount8(edges) != wanted {
			t.Fatalf("unexpected number of reaches at %v: %06b", current, edges)
		}
		if current == mouth {
			break
		}
		moved := false
		for bit, direction := range landscapeDirections {
			if edges&(1<<bit) == 0 {
				continue
			}
			next := travel.Hex{Q: current.Q + direction.Q, R: current.R + direction.R}
			if westgateChannel[next]&(1<<((bit+3)%6)) == 0 {
				t.Fatalf("river ended between %v and %v", current, next)
			}
			if !seen[next] {
				current, moved = next, true
				break
			}
		}
		if !moved {
			t.Fatalf("could not follow the channel to its mouth from %v", current)
		}
	}
	if len(seen) != len(westgateChannel) {
		t.Fatalf("the channel left some mapped reaches unconnected: %v", seen)
	}
	if tile := region.At(travel.Hex{Q: 2}); !tile.Passable || !tile.Road {
		t.Fatalf("the channel changed the traveled River Bend crossing: %+v", tile)
	}
}
