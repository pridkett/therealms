package lobby

import (
	"context"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/creack/pty"
	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

// TestRoutesScreenshots saves the Routes, market and map screens as a
// player sees them at 80x25, in Kitty and in ANSI, to the folder named by
// REALMS_SCREENSHOTS. It is a tool for reviewing the screens, so it skips
// without that variable.
func TestRoutesScreenshots(t *testing.T) {
	dir := os.Getenv("REALMS_SCREENSHOTS")
	if dir == "" {
		t.Skip("set REALMS_SCREENSHOTS to a folder to save the Routes screenshots")
	}
	prefix := os.Getenv("REALMS_SCREENSHOT_PREFIX")
	for _, hub := range []bool{false, true} {
		mode := "kitty"
		t.Run(fmt.Sprintf("hub=%v", hub), func(t *testing.T) {
			kitty := true
			client, ctx := founderTestWorker(t)
			scope := makeSharedDoorRuler(t, ctx, client, 42, "Mara")
			foundSharedDoorParty(t, ctx, client, scope)
			path := []travel.Hex{{Q: 1}, {Q: 2}, travel.PumpHouse, frontier.Market}
			if hub {
				for q := 5; q <= 12; q++ {
					path = append(path, travel.Hex{Q: q})
				}
			}
			for i, at := range path {
				view, err := client.Travel(ctx, scope)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := client.MoveOverland(ctx, world.TravelMove{Scope: scope, CommandID: fmt.Sprintf("shot-%d", i),
					Revision: view.Location.Revision, To: at}); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv("RENEGADE_CONTEXT_JSON", fmt.Sprintf(`{"version":1,"board_id":"board","player_id":42,"alias":"Keeper","kitty_graphics":%v}`, kitty))
			term := openTerminal(t, client)
			if err := pty.Setsize(term.master, &pty.Winsize{Cols: 80, Rows: 25, X: 1280, Y: 800}); err != nil {
				t.Fatal(err)
			}
			if kitty {
				term.waitFor(t, 0, firstLandingFrame)
			}
			term.settle(t)
			save := func(name string) {
				t.Helper()
				term.settle(t)
				if term.screen == nil {
					t.Fatal("nothing on screen")
				}
				var img image.Image = term.screen.Image()
				file, err := os.Create(filepath.Join(dir, fmt.Sprintf("%s%s-%s.png", prefix, name, mode)))
				if err != nil {
					t.Fatal(err)
				}
				defer file.Close()
				if err := png.Encode(file, img); err != nil {
					t.Fatal(err)
				}
			}
			steps := screenshotSteps(kitty)
			if hub {
				steps = []screenshotStep{{"P", ""}, {"1", ""}, {"N", ""}, {"T", "hub-map"}, {"M", "hub-market"}, {"T", "hub-factor"}}
			}
			for _, step := range steps {
				term.send(t, step.keys)
				term.settle(t)
				if step.shot != "" {
					save(step.shot)
				}
			}
			for range 8 {
				term.send(t, "\x1b")
				term.settle(t)
			}
			term.send(t, "Q")
			term.waitExit(t)
		})
	}
}

type screenshotStep struct{ keys, shot string }

// screenshotSteps walks from the landing page to the overland map at Old
// March Market, then into Routes, the market and the drowned ford.
func screenshotSteps(kitty bool) []screenshotStep {
	return []screenshotStep{{"P", ""}, {"1", ""}, {"N", ""}, {"T", "map"}, {"M", "market"}, {"B", ""}, {"R", "routes"},
		{"3", "ford"}, {"B", ""}, {"2", ""}, {"2", ""}, {"3\r", "buy-confirm"}}
}

// TestRoutesANSIScreenshots renders the same Routes and market menus the
// Kitty screens use through the ANSI menu, which players see when their
// window is too small for graphics.
func TestRoutesANSIScreenshots(t *testing.T) {
	dir := os.Getenv("REALMS_SCREENSHOTS")
	if dir == "" {
		t.Skip("set REALMS_SCREENSHOTS to a folder to save the Routes screenshots")
	}
	prefix := os.Getenv("REALMS_SCREENSHOT_PREFIX")
	client, ctx := founderTestWorker(t)
	scope := makeSharedDoorRuler(t, ctx, client, 42, "Mara")
	foundSharedDoorParty(t, ctx, client, scope)
	for i, at := range []travel.Hex{{Q: 1}, {Q: 2}, travel.PumpHouse, frontier.Market} {
		view, err := client.Travel(ctx, scope)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := client.MoveOverland(ctx, world.TravelMove{Scope: scope, CommandID: fmt.Sprintf("ansi-%d", i),
			Revision: view.Location.Revision, To: at}); err != nil {
			t.Fatal(err)
		}
	}
	view, err := client.Trade(ctx, scope)
	if err != nil {
		t.Fatal(err)
	}
	routes, _ := routeMenu(tradeText(view), routeEntries(ctx, nil, client, scope, view), "")
	market, _, _ := marketMenu(view, view.Markets[0])
	for name, menu := range map[string]screen.Menu{"routes": routes, "market": market} {
		t.Setenv("RENEGADE_CONTEXT_JSON", `{"version":1,"board_id":"board","player_id":42,"alias":"Keeper"}`)
		term := openLobbyTerminal(t, func(ctx context.Context, session *door.Session) error {
			_, err := screen.Choose(menuPort{session}, session.GetKey, menu)
			return err
		})
		if err := pty.Setsize(term.master, &pty.Winsize{Cols: 80, Rows: 25, X: 1280, Y: 800}); err != nil {
			t.Fatal(err)
		}
		term.settle(t)
		term.send(t, "\x0c")
		term.settle(t)
		file, err := os.Create(filepath.Join(dir, fmt.Sprintf("%s%s-ansi.png", prefix, name)))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(file, term.screen.Image()); err != nil {
			t.Fatal(err)
		}
		file.Close()
		term.send(t, "\x1b")
		term.settle(t)
	}
}
