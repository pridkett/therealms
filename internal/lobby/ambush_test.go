package lobby

import (
	"fmt"
	"image"
	"slices"
	"strings"
	"testing"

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
	for q := 1; q <= 12 && pick < 0; q++ {
		step, err := client.MoveOverland(ctx, world.TravelMove{
			Scope: scope, CommandID: fmt.Sprintf("east-for-ambush-%d", q),
			Revision: view.Location.Revision, To: travel.Hex{Q: q},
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

	press("Q", "Resume ambush")
	press("B", "Resume roadside ambush")
	leaveActorTestDoor(t, term, press)
}
