package lobby

import (
	"bytes"
	"image"
	"strings"
	"testing"

	"github.com/pridkett/bbs-common/kitty"
	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

// framePort is a Kitty terminal whose host verified the given frame features.
type framePort struct {
	bytes.Buffer
	frames kitty.FrameCapabilities
}

func (p *framePort) Flush() error                         { return nil }
func (p *framePort) KittyGraphics() bool                  { return true }
func (p *framePort) KittyFrames() kitty.FrameCapabilities { return p.frames }
func (p *framePort) TerminalProfile() door.ScreenProfile {
	return door.ScreenProfile{Cols: 100, Rows: 40, Interactive: true, Colors: 1 << 24}
}
func (p *framePort) ScreenProfile() door.ScreenProfile { return p.TerminalProfile() }

func TestOverlandRouteMarchesWhereTheTerminalAnimates(t *testing.T) {
	origin, causeway, river := travel.Home, travel.Hex{Q: 1}, travel.Hex{Q: 2}
	view := world.TravelView{
		Location:  world.Location{Hex: travel.Landmark{At: origin, Name: "Home town"}},
		Neighbors: []travel.Landmark{{At: causeway, Name: "Old causeway", Cost: 2}},
		Rules:     world.MovementRules{UnitsPerHex: 12, DailyHexes: 8}, Remaining: 96,
	}
	menu := screen.Menu{Title: "Westgate overland map", Items: []screen.Item{{Key: '1', Label: "Old causeway"}, {Key: 'B', Label: "Back"}}}
	chart := newOverlandMap(view, menu, []frontier.Tile{
		{At: origin, Terrain: "farmland", Road: true, Passable: true},
		{At: causeway, Terrain: "plains", Road: true, Passable: true},
		{At: river, Terrain: "plains", Road: true, Passable: true},
	}, "")
	atlas, err := loadRegionalAtlas()
	if err != nil {
		t.Fatal(err)
	}
	for _, animate := range []bool{false, true} {
		port := &framePort{frames: kitty.FrameCapabilities{Edit: animate, Animate: animate}}
		err := screen.WithKitty(port, func(ks *screen.KittyScreen) error {
			canvas := newFounderCanvas(ks)
			defer canvas.Close()
			viewport := canvas.Viewport()
			frame := paintOverland(viewport.Pixels, atlas, chart, overlandCursor{hex: river, focused: true})
			if len(frame.trail.points) != 3 {
				t.Fatalf("trail = %v, want the party and two steps", frame.trail.points)
			}
			lanterns := frame.trail.frames()
			if len(lanterns) != marchFrames {
				t.Fatalf("%d lantern frames, want %d", len(lanterns), marchFrames)
			}
			for _, f := range lanterns {
				if !f.Bounds().In(frame.chart) {
					t.Fatalf("lanterns %v leave the chart %v", f.Bounds(), frame.chart)
				}
			}
			if err := canvas.present(viewport, frame.Image); err != nil {
				return err
			}
			port.Reset()
			return canvas.march(viewport, frame.trail)
		})
		if err != nil {
			t.Fatal(err)
		}
		played := strings.Contains(port.String(), "a=a")
		if played != animate {
			t.Fatalf("animate=%v: terminal-side playback sent = %v", animate, played)
		}
	}

	// Each frame moves the lanterns further from the party.
	trail := marchRoute{points: []image.Point{{0, 0}, {200, 0}}, spacing: 40, radius: 3, clip: image.Rect(-10, -10, 210, 10)}
	frames := trail.frames()
	for i := 1; i < len(frames); i++ {
		if frames[i].Bounds().Min.X <= frames[i-1].Bounds().Min.X {
			t.Fatalf("frame %d starts at %v, not past %v", i, frames[i].Bounds().Min, frames[i-1].Bounds().Min)
		}
	}
	if (marchRoute{points: []image.Point{{0, 0}, {10, 0}}, spacing: 40, radius: 3, clip: trail.clip}).frames() != nil {
		t.Fatal("a route shorter than one gap should not march")
	}
}
