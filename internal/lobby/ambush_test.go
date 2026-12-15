package lobby

import (
	"fmt"
	"image"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/creack/pty"

	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

func TestHostedRoadsideAmbushShowsBriefingThenResumesTheTacticalDashboard(t *testing.T) {
	client, ctx := founderTestWorker(t)
	scope := makeSharedDoorRuler(t, ctx, client, 42, "Mara")
	foundSharedDoorParty(t, ctx, client, scope)
	view, err := client.Travel(ctx, scope)
	if err != nil {
		t.Fatal(err)
	}

	pick := -1
	route, ok := frontier.Region{Seed: 143}.RoadRoute(travel.Home, travel.Hex{Q: frontier.HubSpacing}, 80)
	if !ok {
		t.Fatal("no road from Westgate to March Market 2")
	}
	for q, at := range route {
		if pick >= 0 {
			break
		}
		step, err := client.MoveOverland(ctx, world.TravelMove{
			Scope: scope, CommandID: fmt.Sprintf("east-for-ambush-%d", q),
			Revision: view.Location.Revision, To: at,
		})
		if err != nil || step.Ambush != nil {
			t.Fatalf("approaching ambush ground along the road: %+v, %v", step, err)
		}
		view = step.View
		if q < 7 {
			continue
		}
		survey, err := client.SurveyFrontier(ctx, scope)
		if err != nil {
			t.Fatal(err)
		}
		for i, near := range view.Neighbors {
			ground := slices.IndexFunc(survey.Known, func(tile frontier.Tile) bool { return tile.At == near.At })
			if ground < 0 || slices.ContainsFunc(survey.Settlements, func(site world.Settlement) bool { return site.At == near.At }) {
				continue
			}
			tile := survey.Known[ground]
			if !tile.Road && tile.Landmark == "" && (tile.Terrain == "woods" || tile.Terrain == "hills") {
				pick = i
				break
			}
		}
	}
	if pick < 0 {
		t.Fatal("no off-road ambush approach in the fixture")
	}

	term := openSharedDoorCaller(t, client, 42)
	output := term.output.String()
	press := actorTestPress(t, term, &output)
	press("T", "Westgate overland map")
	start := len(output)
	press(string(rune('1'+pick)), "A brush runner springs from the verge")
	waitTacticalPNG(t, term, &output, start, "A brush runner springs from the verge", image.Pt(640, 384))

	start = len(output)
	press("F", "[E End turn]")
	waitTacticalPNG(t, term, &output, start, "[E End turn]", image.Pt(640, 384))
	if page := output[start:]; !strings.Contains(page, "Initiative") || !strings.Contains(page, " AP ") {
		t.Fatal("the tactical frame omitted initiative or the active figure's AP")
	}
	press("Q", "Resume ambush")
	start = len(output)
	press("A", "[E End turn]")
	waitTacticalPNG(t, term, &output, start, "[E End turn]", image.Pt(640, 384))
	if strings.Contains(output[start:], "A brush runner springs from the verge") {
		t.Fatal("resuming the fight replayed the arrival illustration")
	}

	start = len(output)
	press("V", "Facing East")
	waitTacticalPNG(t, term, &output, start, "Facing East", image.Pt(640, 384))
	press("\x1b[B\x1b[B\r", "moves.")
	start = len(output)
	actions := press("A", "Retreat")
	match := regexp.MustCompile(`\[([1-9A-Z])\] Retreat`).FindStringSubmatch(actions)
	if len(match) != 2 {
		t.Fatal("the Kitty action dialog did not expose the retreat shortcut")
	}
	waitTacticalPNG(t, term, &output, start, match[0], image.Pt(640, 384))
	if err := pty.Setsize(term.master, &pty.Winsize{Cols: 80, Rows: 30, X: 640, Y: 480}); err != nil {
		t.Fatal(err)
	}
	waitTacticalPNG(t, term, &output, len(output), match[0], image.Pt(640, 480))
	start = len(output)
	press(match[1], "Continue overland")
	waitTacticalPNG(t, term, &output, start, "Continue overland", image.Pt(640, 480))
	press("\r", "Westgate overland map")
	press("B", "Movement remaining:")
	leaveActorTestDoor(t, term, press)
}
