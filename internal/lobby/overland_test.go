package lobby

import (
	"fmt"
	"image"
	"slices"
	"strings"
	"testing"

	"github.com/creack/pty"
	"github.com/pridkett/bbs-common/input"
	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

func TestOverlandChartRoutesAndHitTargets(t *testing.T) {
	origin, causeway := travel.Home, travel.Hex{Q: 1}
	meadow, wall := travel.Hex{Q: 1, R: -1}, travel.Hex{Q: 2, R: -1}
	river := travel.Hex{Q: 2}
	view := world.TravelView{
		Location:  world.Location{Hex: travel.Landmark{At: origin, Name: "Home town"}},
		Neighbors: []travel.Landmark{{At: causeway, Name: "Old causeway", Cost: 2}, {At: meadow, Name: "Upper meadow", Cost: 6}},
		Rules:     world.MovementRules{UnitsPerHex: 12, DailyHexes: 8}, Remaining: 96,
	}
	menu := screen.Menu{Title: "Westgate overland map", Items: []screen.Item{
		{Key: '1', Label: "Old causeway"}, {Key: '2', Label: "Upper meadow"}, {Key: 'V', Label: "View surveyed terrain"}, {Key: 'B', Label: "Back"},
	}}
	chart := newOverlandMap(view, menu, []frontier.Tile{
		{At: origin, Terrain: "farmland", Road: true, Passable: true},
		{At: causeway, Terrain: "plains", Road: true, Passable: true},
		{At: meadow, Terrain: "grass", Passable: true},
		{At: wall, Terrain: "mountain"},
		{At: river, Terrain: "plains", Road: true, Passable: true},
	}, "")
	if route, cost := chart.route(river); !slices.Equal(route, []travel.Hex{causeway, river}) || cost != 4 {
		t.Fatalf("route to the river = %v for %d movement", route, cost)
	}
	for _, goal := range []travel.Hex{wall, {R: 2}} {
		if route, _ := chart.route(goal); route != nil {
			t.Fatal("route crossed blocked or unknown terrain")
		}
	}
	atlas, err := loadRegionalAtlas()
	if err != nil {
		t.Fatal(err)
	}
	cursor := overlandCursor{hex: river, focused: true}
	for _, size := range []image.Point{image.Pt(640, 400), image.Pt(640, 688)} {
		frame := paintOverland(size, atlas, chart, cursor)
		if len(frame.cells) <= 19 {
			t.Fatalf("local chart drew %d cells at %v", len(frame.cells), size)
		}
		positions := map[travel.Hex]image.Point{}
		for _, cell := range frame.cells {
			positions[cell.at] = cell.center
			if !cell.center.In(frame.chart) {
				continue
			}
			if picked, ok := frame.hexAt(cell.center); !ok || picked != cell.at {
				t.Fatalf("center of %v hit %v (%v) at %v", cell.at, picked, ok, size)
			}
		}
		source, top, bottom := positions[origin], positions[meadow], positions[causeway]
		if top.X <= source.X || top.X != bottom.X || top.Y >= source.Y || bottom.Y <= source.Y {
			t.Fatalf("flat-top axial steps did not alternate above and below the origin: %v, %v, %v", source, top, bottom)
		}
		if _, ok := frame.hexAt(image.Pt(size.X-1, size.Y-1)); ok {
			t.Fatal("hit outside the chart")
		}
		if key, _ := chart.activate(&cursor, 'G'); key != '1' {
			t.Fatalf("travel next hex requested %v instead of the first step", key)
		}
	}
	road := chart.overlandRoadEdges(atlas, chart.terrain[causeway])
	if road != 1<<2|1<<5 {
		t.Fatalf("causeway did not connect to both matching road edges: %06b", road)
	}
	if key, redraw := chart.activate(&cursor, 'V'); key != 0 || !redraw || cursor.scale != overlandSurveyed {
		t.Fatal("survey shortcut triggered travel or failed to zoom")
	}
	if frame := paintOverland(image.Pt(640, 400), atlas, chart, cursor); len(frame.cells) <= 91 {
		t.Fatalf("wider chart drew %d cells", len(frame.cells))
	}
	chart.view.Remaining = 1
	if key, redraw := chart.activate(&cursor, '1'); key != 0 || !redraw || cursor.hex != causeway {
		t.Fatal("an unaffordable move did not remain as a preview")
	}
}

func TestOverlandCheapestDetourPricesTheRouteAndDirectStep(t *testing.T) {
	origin, road, marsh := travel.Home, travel.Hex{Q: 1}, travel.Hex{Q: 1, R: -1}
	view := world.TravelView{
		Location: world.Location{Hex: travel.Landmark{At: origin}},
		Neighbors: []travel.Landmark{
			{At: road, Cost: 6}, {At: marsh, Cost: 12},
		},
		Rules: world.MovementRules{UnitsPerHex: 12, DailyHexes: 8}, Remaining: 6,
	}
	menu := screen.Menu{Title: "Westgate overland map", Items: []screen.Item{{Key: '1'}, {Key: '2'}}}
	chart := newOverlandMap(view, menu, []frontier.Tile{
		{At: origin, Terrain: "plains", Passable: true},
		{At: road, Terrain: "plains", Road: true, Passable: true},
		{At: marsh, Terrain: "wetland", Road: true, Passable: true},
	}, "")
	if route, cost := chart.route(marsh); !slices.Equal(route, []travel.Hex{road, marsh}) || cost != 10 {
		t.Fatalf("route to the marsh = %v for %d movement, want the 10-point road detour", route, cost)
	}
	atlas, err := loadRegionalAtlas()
	if err != nil {
		t.Fatal(err)
	}
	cursor := overlandCursor{hex: marsh, focused: true}
	frame := paintOverland(image.Pt(640, 400), atlas, chart, cursor)
	for _, label := range []string{"Cheapest route 10", "Next hex 6 · Direct 12", "Need 4 more for whole route"} {
		if !strings.Contains(strings.Join(frame.text, "\n"), label) {
			t.Errorf("map did not show %q", label)
		}
	}
	if key, _ := chart.activate(&cursor, '2'); key != 0 {
		t.Fatal("the direct step exceeded the movement budget")
	}
	if key, _ := chart.activate(&cursor, 'G'); key != '1' {
		t.Fatal("the cheaper first step was not available")
	}
	chart.view.Remaining = 12
	if key, _ := chart.activate(&cursor, '2'); key != '2' {
		t.Fatal("choosing a neighbor directly took the detour")
	}
}

func TestOverlandPotentialSiteMarkerStaysDistinctFromTownAndParty(t *testing.T) {
	potential := world.Settlement{At: frontier.Stoneford, Name: "Stoneford Rise", Kind: world.SettlementFounding, Relation: world.SettlementUnclaimed}
	home := world.Settlement{At: travel.Hex{Q: 1, R: 4}, Name: "Home", Kind: world.SettlementTown, Relation: world.SettlementControlled}
	view := world.TravelView{
		Location: world.Location{Hex: travel.Landmark{At: potential.At, Name: potential.Name}}, Settlement: &potential, Home: &home,
		Neighbors: []travel.Landmark{{At: home.At, Name: home.Name, Cost: 2}}, Remaining: 96,
		Rules: world.MovementRules{UnitsPerHex: 12, DailyHexes: 8},
	}
	menu := screen.Menu{Items: []screen.Item{{Key: '1'}, {Key: 'I', Label: "Founding guide"}, {Key: 'V'}, {Key: 'B'}}}
	chart := newOverlandMap(view, menu, []frontier.Tile{
		{At: potential.At, Terrain: "farmland", Passable: true}, {At: home.At, Terrain: "farmland", Passable: true},
	}, "", home)
	atlas, err := loadRegionalAtlas()
	if err != nil {
		t.Fatal(err)
	}
	for _, scale := range []overlandScale{overlandLocal, overlandSurveyed} {
		frame := paintOverland(image.Pt(640, 400), atlas, chart, overlandCursor{hex: potential.At, focused: true, scale: scale})
		for _, cell := range frame.cells {
			if cell.at != home.At && cell.at != potential.At {
				continue
			}
			flag := false
			area := image.Rectangle{Min: cell.center.Sub(image.Pt(22, 12)), Max: cell.center.Add(image.Pt(4, 12))}
			for x := area.Min.X; x < area.Max.X; x++ {
				for y := area.Min.Y; y < area.Max.Y; y++ {
					pt := image.Pt(x, y)
					flag = flag || overlandContains(cell.outline, pt) && frame.At(x, y) == overlandPotential
				}
			}
			if flag != (cell.at == potential.At) {
				t.Fatalf("survey flag on %v = %v in wide view %v", cell.at, flag, scale)
			}
		}
		for _, want := range []string{potentialTownSite, foundingSiteHint, "Unclaimed land · no town services", "Map key: Town · Landmark (market, temple, ford or named place, on a name plate) · Potential site"} {
			if !strings.Contains(strings.Join(frame.text, "\n"), want) {
				t.Errorf("map did not describe the potential town site with %q", want)
			}
		}
	}
}

func TestHostedOverlandChartRetainsSelectionOnResizeAndTravelsByMouse(t *testing.T) {
	client, ctx := founderTestWorker(t)
	scope := makeSharedDoorRuler(t, ctx, client, 42, "Mara")
	foundSharedDoorParty(t, ctx, client, scope)
	view, err := client.Travel(ctx, scope)
	if err != nil {
		t.Fatal(err)
	}
	if view.Location.Hex.At != travel.Home {
		t.Fatalf("expected to start at home, got %+v", view.Location.Hex)
	}
	survey, err := client.SurveyFrontier(ctx, scope)
	if err != nil {
		t.Fatal(err)
	}
	atlas, err := loadRegionalAtlas()
	if err != nil {
		t.Fatal(err)
	}
	term := openSharedDoorCaller(t, client, 42)
	waitFrame := func(start int, marker string, size image.Point) {
		term.waitFor(t, start, marker)
		term.waitUpload(t, start)
		term.screenPNG(t, start, size)
	}
	press := func(keys, marker string, size image.Point) {
		start := len(term.output.String())
		term.send(t, keys)
		waitFrame(start, marker, size)
	}
	compact, expanded := image.Pt(640, 384), image.Pt(640, 688)
	press("T", "Selected: Westgate Ford", compact)
	press("\x1b[C", "Selected: Upper meadow", compact)
	press("V", "Surveyed region", compact)
	start := len(term.output.String())
	if err := pty.Setsize(term.master, &pty.Winsize{Cols: 80, Rows: 43, X: 640, Y: 688}); err != nil {
		t.Fatal(err)
	}
	waitFrame(start, "Selected: Upper meadow", expanded)
	press("V", "Local chart", expanded)

	// Use the same axial geometry to choose a terminal cell whose center is
	// genuinely in the causeway, independent of the terminal's pixel size.
	chart := newOverlandMap(view, screen.Menu{Items: make([]screen.Item, len(view.Neighbors))}, survey.Known, "")
	frame := paintOverland(expanded, atlas, chart, overlandCursor{hex: travel.Hex{Q: 1, R: -1}, focused: true})
	target := travel.Hex{Q: 1}
	var mouse image.Point
	for _, cell := range frame.cells {
		if cell.at == target {
			mouse = image.Pt(1+cell.center.X*80/expanded.X, 1+cell.center.Y*43/expanded.Y)
			break
		}
	}
	press(fmt.Sprintf("\x1b[<35;%d;%dM", mouse.X, mouse.Y), "Selected: Old causeway", expanded)
	// The first arrival at the tannery's hex announces the encounter.
	press(fmt.Sprintf("\x1b[<0;%d;%dM", mouse.X, mouse.Y), "Encounter found", expanded)
	press("C", "Selected: Old causeway", expanded)
	if !strings.Contains(term.output.String()[start:], "94 movement left") {
		t.Fatal("click did not spend exactly one overland step")
	}
	pressSharedDoor(t, term, "B", "Movement remaining: 94")
	pressSharedDoor(t, term, "B", "Your rulers")
	term.send(t, "Q")
	term.waitExit(t)

	scope, err = client.StartSession(ctx, world.RulerRef{WorldID: scope.WorldID, OwnerID: scope.OwnerID, RulerID: scope.RulerID})
	if err != nil {
		t.Fatal(err)
	}
	view, err = client.Travel(ctx, scope)
	if err != nil || view.Location.Hex.At != target || view.Remaining != 94 {
		t.Fatalf("reopening the chart did not retain the paid move: %+v, %v", view, err)
	}
}

func TestHostedTravelShowsStonefordAndKeepsWestgateAsHome(t *testing.T) {
	client, ctx := founderTestWorker(t)
	scope := makeSharedDoorRuler(t, ctx, client, 42, "Mara")
	foundSharedDoorParty(t, ctx, client, scope)
	// Walk to the hex just north of Stoneford, then take the last step on the
	// chart.
	walkSharedRuler(t, ctx, client, scope, "toward-stoneford", travel.Hex{Q: frontier.Stoneford.Q, R: frontier.Stoneford.R - 1})
	term := openSharedDoorCaller(t, client, 42)
	pressSharedDoor(t, term, "T", "Selected:")
	pressSharedDoor(t, term, "\x1b[B\r", "You reached Stoneford Rise")
	term.waitFor(t, 0, "Founding guide")
	pressSharedDoor(t, term, "I", "Send settlers")
	pressSharedDoor(t, term, "B", "Selected: Stoneford Rise")
	start := len(term.output.String())
	term.send(t, "B")
	term.waitFor(t, start, "Party at Stoneford Rise")
	term.waitFor(t, start, "Home seat")
	term.waitFor(t, start, "Westgate Ford")
	pressSharedDoor(t, term, "B", "Your rulers")
	term.send(t, "Q")
	term.waitExit(t)
}

func TestSurveyPansToRememberedGroundWithoutRevealingFog(t *testing.T) {
	home, distant, unseen := travel.Hex{}, travel.Hex{R: -10}, travel.Hex{R: -9}
	chart := newOverlandMap(world.TravelView{Location: world.Location{Hex: travel.Landmark{At: home}}},
		screen.Menu{}, []frontier.Tile{
			{At: home, Terrain: "plains", Passable: true},
			{At: travel.Hex{R: -3}, Terrain: "woods", Passable: true},
			{At: distant, Terrain: "mountain", Landmark: "Old range"},
		}, "")
	atlas, err := loadRegionalAtlas()
	if err != nil {
		t.Fatal(err)
	}
	var cursor overlandCursor
	cursor.recenter(home)
	size := image.Pt(640, 384)
	frame := paintOverland(size, atlas, chart, cursor)
	hasHex := func(at travel.Hex) bool {
		return slices.ContainsFunc(frame.cells, func(cell overlandCell) bool { return cell.at == at })
	}
	if !hasHex(travel.Hex{R: -3}) {
		t.Fatal("local chart dropped remembered terrain three hexes away")
	}
	chart.zoom(&cursor, overlandSurveyed)
	for cursor.hex != distant {
		frame = paintOverland(size, atlas, chart, cursor)
		if !chart.moveFocus(&cursor, frame, door.KeyUp) {
			t.Fatal("survey could not pan to the old range")
		}
	}
	frame = paintOverland(size, atlas, chart, cursor)
	if !hasHex(distant) || !hasHex(unseen) || !strings.Contains(strings.Join(frame.text, "\n"), "Old range") {
		t.Fatal("the panned survey lost the saved landmark or the nearby fog")
	}
	cursor.focus(unseen)
	frame = paintOverland(size, atlas, chart, cursor)
	if !strings.Contains(strings.Join(frame.text, "\n"), "Unsurveyed") {
		t.Fatal("panning revealed unexplored terrain")
	}
	chart.input(screen.CanvasViewport{}, frame, &cursor, door.KeyHome)
	if cursor.hex != home || cursor.chartCenter(home) != home {
		t.Fatal("Home did not center the chart on the company")
	}
}

func TestHostedOverlandOpensTanneryBattleFromTheCauseway(t *testing.T) {
	client, ctx := founderTestWorker(t)
	scope := makeSharedDoorRuler(t, ctx, client, 42, "Mara")
	foundSharedDoorParty(t, ctx, client, scope)
	term := openSharedDoorCaller(t, client, 42)
	pressSharedDoor(t, term, "T", "Nearby encounter · Cinder Tannery")
	pressSharedDoor(t, term, "1", "Encounter found")
	pressSharedDoor(t, term, "A", "Vat passage")
	pressSharedDoor(t, term, "N", "[E End turn]")
	pressSharedDoor(t, term, "Q", "In an encounter near")
	pressSharedDoor(t, term, "B", "Movement remaining: 93")
	pressSharedDoor(t, term, "B", "Your rulers")
	term.send(t, "Q")
	term.waitExit(t)

	ref := world.RulerRef{WorldID: scope.WorldID, OwnerID: scope.OwnerID, RulerID: scope.RulerID}
	scope, err := client.StartSession(ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	scene, err := client.Signature(ctx, world.SiteScope{Scope: scope, Site: expedition.TannerySite})
	if err != nil || scene.Revision == 0 || scene.Active == "" || scene.Remaining != 93 {
		t.Fatalf("chart did not open saved tactical initiative for the normal cost: %+v, %v", scene, err)
	}
}

func TestOverlandFillsAndClipsTheChartViewport(t *testing.T) {
	atlas, err := loadRegionalAtlas()
	if err != nil {
		t.Fatal(err)
	}
	origin := travel.Hex{}
	water := travel.Hex{R: 2}
	view := world.TravelView{Location: world.Location{Hex: travel.Landmark{At: origin}}}
	chart := newOverlandMap(view, screen.Menu{}, []frontier.Tile{{At: water, Terrain: "water", Passable: true}}, "")
	for _, size := range []image.Point{image.Pt(640, 400), image.Pt(640, 688), image.Pt(1100, 400)} {
		for _, scale := range []overlandScale{overlandLocal, overlandSurveyed} {
			p := newFounderPainter(size)
			panel := image.Rect(22, 65, size.X*2/3, size.Y-34)
			frame := overlandFrame{chart: panel}
			cursor := overlandCursor{hex: origin, focused: true, scale: scale}
			chart.paintTerrain(p, atlas, &frame, cursor, nil)

			partial := map[travel.Hex]bool{}
			for _, cell := range frame.cells {
				for _, point := range cell.outline {
					if point.X < panel.Min.X || point.X > panel.Max.X || point.Y < panel.Min.Y || point.Y > panel.Max.Y {
						partial[cell.at] = true
					}
				}
				if cell.at == water {
					c := p.NRGBAAt(cell.center.X, cell.center.Y)
					if c.G < c.R+20 || c.B < c.R+20 {
						t.Fatalf("water lost its teal color at %v (scale %v): %v", size, scale, c)
					}
				}
			}
			checkEdge := func(pt image.Point) bool {
				t.Helper()
				at, hit := frame.hexAt(pt)
				if !hit {
					t.Fatalf("pixel %v did not hit the map at %v (scale %v)", pt, size, scale)
				}
				c := p.NRGBAAt(pt.X, pt.Y)
				if c.R != c.G || c.G != c.B || c.R < 25 {
					t.Fatalf("pixel %v at the chart edge is not painted gray fog: %v", pt, c)
				}
				return partial[at]
			}
			var top, bottom, left, right bool
			for x := panel.Min.X; x < panel.Max.X; x++ {
				top = checkEdge(image.Pt(x, panel.Min.Y)) || top
				bottom = checkEdge(image.Pt(x, panel.Max.Y-1)) || bottom
			}
			for y := panel.Min.Y; y < panel.Max.Y; y++ {
				left = checkEdge(image.Pt(panel.Min.X, y)) || left
				right = checkEdge(image.Pt(panel.Max.X-1, y)) || right
			}
			if !top || !bottom || !left || !right {
				t.Fatalf("viewport lacked partial hexes at %v (scale %v): top %v bottom %v left %v right %v", size, scale, top, bottom, left, right)
			}

			edge := image.Pt(panel.Min.X, (panel.Min.Y+panel.Max.Y)/2)
			at, _ := frame.hexAt(edge)
			cursor.focus(at)
			frame.cells = nil
			chart.paintTerrain(p, atlas, &frame, cursor, nil)
			for y := panel.Min.Y; y < panel.Max.Y; y++ {
				if c := p.NRGBAAt(panel.Min.X-1, y); c != founderInk {
					t.Fatalf("selection outline escaped the chart at row %d: %v", y, c)
				}
			}
			if at, hit := frame.hexAt(edge.Sub(image.Pt(1, 0))); hit {
				t.Fatalf("hit testing escaped the left edge onto %v", at)
			}
			p.close()
		}
	}
}

func TestWorldOverviewFindsDistantHomeAndPansWithoutTravel(t *testing.T) {
	home := world.Settlement{At: travel.Home, Name: "Westgate Ford", Kind: world.SettlementTown}
	town := world.Settlement{At: travel.Hex{Q: 18}, Name: "Riverside", Kind: world.SettlementTown}
	party := travel.Hex{Q: 40}
	view := world.TravelView{
		Location:  world.Location{Hex: travel.Landmark{At: party}},
		Neighbors: []travel.Landmark{{At: travel.Hex{Q: 39}, Cost: 1}},
		Rules:     world.MovementRules{UnitsPerHex: 3, DailyHexes: 8}, Home: &home,
	}
	var known []frontier.Tile
	for q := 0; q <= party.Q; q++ {
		known = append(known, frontier.Tile{At: travel.Hex{Q: q}, Terrain: "plains", Road: true, Passable: true})
	}
	menu := screen.Menu{Title: "Westgate overland map", Items: []screen.Item{{Key: '4', Label: "West"}}}
	chart := newOverlandMap(view, menu, known, "", town)
	var cursor overlandCursor
	cursor.recenter(party)
	if action, redraw := chart.activate(&cursor, 'F'); action != 0 || !redraw || cursor.scale != overlandOverview ||
		cursor.hex != home.At || !cursor.homeward {
		t.Fatalf("find town did not select the home route: %+v", cursor)
	}
	atlas, err := loadRegionalAtlas()
	if err != nil {
		t.Fatal(err)
	}
	size := image.Pt(640, 384)
	viewport := screen.CanvasViewport{Cells: image.Pt(80, 24), Pixels: size}
	frame := paintOverland(size, atlas, chart, cursor)
	for _, label := range []string{"World overview", "Your home town", "Selected: Westgate Ford", "Cheapest route 40", "[F] Find town"} {
		if !strings.Contains(strings.Join(frame.text, "\n"), label) {
			t.Errorf("overview omitted %q", label)
		}
	}
	cell := frame.projection.point
	for _, at := range []travel.Hex{home.At, town.At, party} {
		point := cell(at)
		if got, hit := frame.hexAt(point); !hit || got != at {
			t.Fatalf("overview at %v pointed to %v (%v)", at, got, hit)
		}
	}
	if action, _ := chart.activate(&cursor, 'G'); action != 0 {
		t.Fatal("previewing the home route spent movement")
	}
	chart.view.Remaining = 12
	// West is always key 4, whichever sides are open.
	if action, _ := chart.activate(&cursor, 'G'); action != '4' {
		t.Fatal("the home route did not offer the first step")
	}
	cursor.partyMoved(view.Neighbors[0].At)
	if cursor.hex != home.At {
		t.Fatal("taking a step dropped the selected home town")
	}
	// Clicking the overview navigates to that part of the map. It never
	// spends movement, even within one hex of the party. The painted overview
	// pans by dragging, so a click is a press and a release in one place.
	point := cell(town.At)
	chart.input(viewport, frame, &cursor, input.MouseKey(0, point.X/8+1, point.Y/16+1))
	if cursor.drag != nil {
		up, ok := input.ParseSGRMouse([]byte(fmt.Sprintf("[<0;%d;%dm", point.X/8+1, point.Y/16+1)))
		if !ok {
			t.Fatal("invalid release fixture")
		}
		chart.input(viewport, frame, &cursor, up.Key())
	}
	if cursor.scale != overlandSurveyed || overlandDistance(cursor.center, town.At) > 2 {
		t.Fatalf("overview click did not zoom to Riverside: %+v", cursor)
	}
	center := cursor.center
	frame = paintOverland(size, atlas, chart, cursor)
	point = frame.chart.Min.Add(frame.chart.Size().Div(2))
	col, row := point.X/8+1, point.Y/16+1
	chart.input(viewport, frame, &cursor, input.MouseKey(0, col, row))
	if action, redraw := chart.input(viewport, frame, &cursor, input.MouseKey(32, col+7, row)); action != 0 || !redraw || cursor.center.Q >= center.Q {
		t.Fatalf("dragging right did not pan west: %+v", cursor)
	}
	event, ok := input.ParseSGRMouse([]byte(fmt.Sprintf("[<0;%d;%dm", col+7, row)))
	if !ok {
		t.Fatal("invalid release fixture")
	}
	if action, _ := chart.input(viewport, frame, &cursor, event.Key()); action != 0 || cursor.drag != nil {
		t.Fatal("releasing a drag attempted travel or left a drag active")
	}
	if action, _ := chart.input(viewport, frame, &cursor, input.MouseKey(65, col, row)); action != 0 || cursor.scale != overlandOverview {
		t.Fatal("scrolling down did not zoom out to the overview")
	}
}

func TestOverlandKeysStayWithTheirDirection(t *testing.T) {
	origin := travel.Hex{Q: 5, R: 2}
	// The southwest side (key 5) is blocked, so only five sides are open.
	view := world.TravelView{Location: world.Location{Hex: travel.Landmark{At: origin}}}
	for i, at := range frontier.Neighborhood(origin) {
		if i != 4 {
			view.Neighbors = append(view.Neighbors, travel.Landmark{At: at, Cost: 1})
		}
	}
	var keys string
	for i := range view.Neighbors {
		keys += string(rune(neighborKey(view, i)))
	}
	if keys != "12346" {
		t.Fatalf("open sides took keys %q, want south to stay on 6", keys)
	}
	chart := newOverlandMap(view, screen.Menu{}, nil, "")
	if index, ok := chart.neighborIndex('6'); !ok || view.Neighbors[index].At != (travel.Hex{Q: 5, R: 3}) {
		t.Fatalf("key 6 picked neighbor %d (%v)", index, ok)
	}
	if _, ok := chart.neighborIndex('5'); ok {
		t.Fatal("the blocked side still had a key")
	}
}

func TestOverlandTownBordersFollowAllegiance(t *testing.T) {
	ruler := world.PublicRuler{ID: "r", Name: "Rival"}
	for _, tc := range []struct {
		site world.Settlement
		home bool
		want any
	}{
		{world.Settlement{Relation: world.SettlementControlled, Controller: &ruler}, false, overlandYours},
		{world.Settlement{Relation: world.SettlementNeutral, Controller: &ruler}, true, overlandYours},
		{world.Settlement{Relation: world.SettlementFriendly, Controller: &ruler}, false, overlandAlly},
		{world.Settlement{Relation: world.SettlementNeutral, Controller: &ruler}, false, overlandRival},
		{world.Settlement{}, false, overlandUnaligned},
	} {
		if got := overlandAllegiance(tc.site, tc.home); got != tc.want {
			t.Errorf("%+v (home %v) drew %v, want %v", tc.site, tc.home, got, tc.want)
		}
	}
	chart := newOverlandMap(world.TravelView{}, screen.Menu{}, nil, "",
		world.Settlement{At: travel.Hex{Q: 2}, Kind: world.SettlementTown, Relation: world.SettlementFriendly, Controller: &ruler},
		world.Settlement{At: travel.Hex{Q: 3}, Kind: world.SettlementFounding, Relation: world.SettlementUnclaimed})
	if ink, ok := chart.overlandTown(frontier.Tile{At: travel.Hex{Q: 2}}); !ok || ink != overlandAlly {
		t.Fatal("an allied town did not get a green badge")
	}
	if _, ok := chart.overlandTown(frontier.Tile{At: travel.Hex{Q: 3}}); ok {
		t.Fatal("an empty founding site was drawn as a town")
	}
	if ink, ok := chart.overlandTown(frontier.Tile{Service: "market"}); !ok || ink != overlandUnaligned {
		t.Fatal("the market hub did not get an unaligned town badge")
	}
}
