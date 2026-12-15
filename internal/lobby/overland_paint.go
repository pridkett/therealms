package lobby

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"slices"
	"strings"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
	"golang.org/x/image/font"
	"golang.org/x/image/vector"
)

var (
	overlandFogKey    = color.NRGBA{77, 77, 77, 255}
	overlandTrail     = color.NRGBA{234, 181, 92, 255}
	overlandBlocked   = color.NRGBA{225, 160, 131, 255}
	overlandPin       = color.NRGBA{152, 183, 170, 255}
	overlandPotential = color.NRGBA{208, 186, 249, 255}

	// Town borders say who holds the town.
	overlandYours     = color.NRGBA{92, 152, 236, 255}
	overlandAlly      = color.NRGBA{104, 198, 112, 255}
	overlandRival     = color.NRGBA{226, 84, 70, 255}
	overlandUnaligned = color.NRGBA{226, 218, 198, 255}
)

// overlandTownScale enlarges town art past its hex, in the spirit of the
// strategy-map towns that span several squares.
const overlandTownScale = 1.5

// overlandAllegiance colors a town by its holder: blue for the party's ruler,
// green for a pact ally, red for any other ruler and stone for free towns.
func overlandAllegiance(site world.Settlement, home bool) color.NRGBA {
	switch {
	case home || site.Relation == world.SettlementControlled:
		return overlandYours
	case site.Relation == world.SettlementFriendly:
		return overlandAlly
	case site.Controller != nil:
		return overlandRival
	}
	return overlandUnaligned
}

// overlandTown reports whether a known hex holds a town worth a large badge,
// and the border color to draw around it.
func (m overlandMap) overlandTown(tile frontier.Tile) (color.NRGBA, bool) {
	site := m.sites[tile.At]
	switch {
	case site.Kind == world.SettlementTown || site.Kind == world.SettlementOutpost:
		return overlandAllegiance(site, m.view.Home != nil && m.view.Home.At == tile.At), true
	case tile.Service == "market":
		return overlandUnaligned, true
	}
	return color.NRGBA{}, false
}

func paintOverland(size image.Point, atlas *regionalAtlas, chart overlandMap, cursor overlandCursor) overlandFrame {
	p := newFounderPainter(size)
	defer p.close()
	paintFounderBackdrop(p)
	pad := p.u(22)
	headerBottom := p.u(64)
	content := image.Rect(pad, headerBottom, size.X-pad, size.Y-p.u(41))
	sideWidth := max(p.u(220), content.Dx()*29/100)
	mapBox := content
	mapBox.Max.X -= sideWidth + p.u(13)
	side := image.Rect(mapBox.Max.X+p.u(13), content.Min.Y, content.Max.X, content.Max.Y)
	p.write(image.Rect(pad, p.u(12), size.X-pad, p.u(54)), chart.base.Title, 34, true, founderPaper, false)
	paintFounderRule(p, pad, size.X-pad, p.u(55))
	paintFounderPanel(p, mapBox)
	paintFounderPanel(p, side)

	chartLabel := "Local chart"
	switch cursor.scale {
	case overlandSurveyed:
		chartLabel = "Surveyed region"
	case overlandOverview:
		chartLabel = "World overview"
	}
	here := chart.view.Location.Hex.At
	facts := chart.terrain[cursor.hex]
	_, known := chart.terrain[cursor.hex]
	route, routeCost := chart.route(cursor.hex)
	terrainBox := image.Rect(mapBox.Min.X+p.u(7), mapBox.Min.Y+p.u(26), mapBox.Max.X-p.u(7), mapBox.Max.Y-p.u(60))
	frame := overlandFrame{
		founderFrame: founderFrame{Image: p.NRGBA, text: append([]string{chart.base.Title, chart.base.Subtitle}, chart.base.Info...)},
		chart:        terrainBox,
	}
	if cursor.scale == overlandOverview {
		chart.paintOverview(p, atlas, &frame, cursor, route)
	} else {
		chart.paintTerrain(p, atlas, &frame, cursor, route)
	}
	label := image.Rect(mapBox.Min.X+p.u(13), mapBox.Min.Y+p.u(6), mapBox.Max.X-p.u(10), terrainBox.Min.Y)
	p.write(label, chartLabel, 16, true, founderGold, false)
	p.write(image.Rect(label.Max.X-p.u(87), label.Min.Y, label.Max.X, label.Max.Y),
		fmt.Sprintf("%+d, %+d", here.Q, here.R), 13, false, founderMuted, true)
	paintOverlandCompass(p, terrainBox.Min.Add(image.Pt(p.u(22), p.u(35))))

	chart.paintOverlandDetails(p, &frame, side, cursor, facts, known, route, routeCost)
	frame.text = append(frame.text, chartLabel, "Selected: "+chart.locationName(cursor.hex, facts, known))
	for i, item := range chart.base.Items {
		label := fmt.Sprintf("[%c] %s", item.Key, item.Label)
		if i < len(chart.view.Neighbors) {
			label += fmt.Sprintf(" · %d movement", chart.neighborCost(i))
		}
		frame.text = append(frame.text, label)
	}
	chart.paintMapControls(p, &frame, mapBox, cursor)
	legend := image.Rect(pad, size.Y-p.u(34), size.X-pad, size.Y-p.u(12))
	paintOverlandLegend(p, legend)
	frame.text = append(frame.text, "Map key: Town · Landmark (market, temple, ford or named place, on a name plate) · Potential site · Encounter · Party · Route · Blocked · Fog of war",
		"Town borders: blue yours · green ally · red rival · stone unaligned")
	return frame
}

func paintOverlandLegend(p *founderPainter, box image.Rectangle) {
	x := box.Min.X
	center := (box.Min.Y + box.Max.Y) / 2
	for _, item := range []struct {
		label string
		draw  func(image.Point)
	}{
		{"Town", func(at image.Point) { paintOverlandTownKey(p, at) }},
		{"Landmark", func(at image.Point) { paintOverlandPlateKey(p, at) }},
		{"Potential site", func(at image.Point) { paintOverlandSiteFlag(p, at, false) }},
		{"Encounter", func(at image.Point) { paintOverlandEncounter(p, at, p.u(5)) }},
		{"Party", func(at image.Point) { paintOverlandPin(p, at.Add(image.Pt(0, p.u(4)))) }},
		{"Route", func(at image.Point) { paintFounderDiamond(p, at, p.u(4), overlandTrail) }},
		{"Blocked", func(at image.Point) { paintOverlandCross(p, at) }},
		{"Fog", func(at image.Point) { paintFounderDiamond(p, at, p.u(4), overlandFogKey) }},
	} {
		item.draw(image.Pt(x+p.u(10), center))
		x += p.u(23)
		p.write(image.Rect(x, box.Min.Y, box.Max.X, box.Max.Y), item.label, 14, false, founderMuted, false)
		x += font.MeasureString(p.face(14, false), item.label).Ceil() + p.u(13)
	}
}

func (m overlandMap) paintMapControls(p *founderPainter, frame *overlandFrame, box image.Rectangle, cursor overlandCursor) {
	type control struct {
		key   door.Key
		label string
	}
	controls := []control{{'-', ""}, {'+', ""}, {'O', "Overview"}, {'P', "Party"}}
	if m.view.Home != nil {
		controls = append(controls, control{'F', "Find town"})
	}
	x, y := box.Min.X+p.u(7), frame.chart.Max.Y+p.u(5)
	gap, height := p.u(4), p.u(25)
	var shortcuts []string
	for _, item := range controls {
		stepper := item.label == ""
		width := p.u(26)
		if !stepper {
			width = p.u(39) + font.MeasureString(p.face(14, true), item.label).Ceil()
		}
		button := image.Rect(x, y, x+width, y+height)
		if stepper && (item.key == '-' && cursor.scale == overlandOverview || item.key == '+' && cursor.scale == overlandLocal) {
			// Keep the layout fixed at either limit.
			p.panel(button, founderWell, founderBrass)
			p.write(button, string(rune(item.key)), 13, false, founderMuted, true)
		} else {
			paintOverlandButton(p, frame, button, cursor, item.key, item.label, 0)
		}
		if !stepper {
			shortcuts = append(shortcuts, fmt.Sprintf("[%c] %s", item.key, item.label))
		}
		x += width + gap
	}
	hint := "Wheel or +/− zoom · Arrows inspect"
	switch cursor.scale {
	case overlandSurveyed:
		hint = "Wheel or +/− zoom · Drag or arrows pan"
	case overlandOverview:
		hint = "Click the map to zoom in · +/− zoom"
	}
	p.write(image.Rect(box.Min.X+p.u(9), y+height+p.u(1), box.Max.X-p.u(7), box.Max.Y-p.u(3)), hint, 12, false, founderMuted, false)
	frame.text = append(frame.text, strings.Join(shortcuts, " · "), hint)
}

func (m overlandMap) paintOverlandDetails(p *founderPainter, frame *overlandFrame, side image.Rectangle, cursor overlandCursor,
	tile frontier.Tile, known bool, route []travel.Hex, routeCost int) {
	content := side.Inset(p.u(12))
	box := func(y1, y2 int) image.Rectangle {
		return image.Rect(content.Min.X, content.Min.Y+p.u(y1), content.Max.X, content.Min.Y+p.u(y2))
	}
	origin := m.view.Location.Hex.At
	remaining := m.view.Remaining
	p.write(box(0, 21), fmt.Sprintf("MOVEMENT · MAX %d/HEX", m.view.Rules.UnitsPerHex), 13, true, founderMuted, false)
	p.write(box(20, 45), fmt.Sprintf("%d left", remaining), 17, true, founderPaper, false)
	budget := box(49, 53)
	p.fill(budget, founderWell)
	if total := m.view.Rules.Allowance(); total > 0 {
		budget.Max.X = budget.Min.X + budget.Dx()*min(remaining, total)/total
		p.fill(budget, overlandTrail)
	}
	paintFounderRule(p, content.Min.X, content.Max.X, box(65, 66).Min.Y)

	title := m.locationName(cursor.hex, tile, known)
	if !known {
		title = fmt.Sprintf("Hex %d,%d", cursor.hex.Q, cursor.hex.R)
	}
	titleBox := box(72, 101)
	titleSize := 22
	for titleSize > 15 && font.MeasureString(p.face(titleSize, true), title).Ceil() > titleBox.Dx() {
		titleSize--
	}
	p.write(titleBox, title, titleSize, true, founderGold, false)
	terrain := overlandTerrainLabel(tile)
	site, hasSite := m.sites[cursor.hex]
	siteHere := hasSite && m.view.Location.Interior == "" && known
	tag, detail := "Unsurveyed", "Travel toward this hex to reveal the terrain."
	encounters := overlandSites(cursor.hex)
	var prices []string
	nextCost := 0
	switch {
	case m.view.Location.Interior != "":
		tag, detail = partyLocationLabel(m.view.Location), "Leave the encounter before traveling overland."
	case cursor.hex == origin:
		tag = "You are here"
		detail = terrain
		if m.view.ThresholdCost == 1 {
			detail = "Pump house entry costs 1 movement."
		}
	case !known:
	case !tile.Passable:
		tag, detail = "Blocked · "+terrain, "This terrain cannot be crossed."
	case len(route) == 0:
		tag, detail = terrain, "No surveyed route from here."
	default:
		tag = terrain
		nextCost = m.neighborCost(m.neighbors[route[0]])
		detail = ""
		if len(route) == 1 {
			prices = append(prices, fmt.Sprintf("Step cost %d", nextCost))
		} else {
			prices = append(prices, fmt.Sprintf("Cheapest route %d · %d hexes", routeCost, len(route)))
			next := fmt.Sprintf("Next hex %d", nextCost)
			if direct, adjacent := m.neighbors[cursor.hex]; adjacent {
				next += fmt.Sprintf(" · Direct %d", m.neighborCost(direct))
			}
			prices = append(prices, next)
		}
		if nextCost > remaining {
			prices = append(prices, fmt.Sprintf("Need %d more for next hex", nextCost-remaining))
		} else if routeCost > remaining {
			prices = append(prices, fmt.Sprintf("Need %d more for whole route", routeCost-remaining))
		}
	}
	if siteHere {
		tag = settlementTitle(site)
		if cursor.hex == origin {
			detail = "You are here"
			if affiliation := settlementAffiliation(site); affiliation != "" {
				detail += " · " + affiliation
			}
		} else if affiliation := settlementAffiliation(site); affiliation != "" {
			prices = append([]string{affiliation}, prices...)
		}
	}
	if m.view.Home != nil && cursor.hex == m.view.Home.At && m.view.Location.Interior == "" {
		tag = "Your home town"
	}
	if m.view.Location.Interior == "" && known {
		switch tile.Service {
		case "temple":
			tag = "Public temple"
			detail = "Healing and recovery"
			if cursor.hex != origin {
				detail = "Travel here for healing and recovery."
			}
		case "market":
			tag = "Market"
			detail = "Buy and sell grain, timber and stone. Wagons can trade here from home."
			if cursor.hex == origin {
				detail = "Visit the stalls to buy and sell."
			}
		}
	}
	status := box(102, 125)
	ink := founderMuted
	if town, isTown := m.overlandTown(tile); known && isTown && m.view.Location.Interior == "" {
		ink = town
	}
	if siteHere && site.Kind == world.SettlementFounding {
		reserved := site.Relation == world.SettlementReserved
		ink = overlandPotential
		if reserved {
			ink = founderGold
		}
		p.panel(status, founderWell, ink)
		paintOverlandSiteFlag(p, image.Pt(status.Min.X+p.u(11), (status.Min.Y+status.Max.Y)/2), reserved)
		status.Min.X += p.u(25)
	}
	p.write(status, tag, 14, true, ink, false)
	frame.text = append(frame.text, tag)

	btnHeight, space := p.u(29), p.u(6)
	footer := image.Rect(content.Min.X, content.Max.Y-btnHeight, content.Max.X, content.Max.Y)
	split := footer.Min.X + footer.Dx()*60/100
	surveyLabel := "Survey"
	if cursor.scale != overlandLocal {
		surveyLabel = "Local chart"
	}
	left := image.Rect(footer.Min.X, footer.Min.Y, split-space, footer.Max.Y)
	right := image.Rect(split, footer.Min.Y, footer.Max.X, footer.Max.Y)
	y := footer.Min.Y - space
	if m.canMove(nextCost) {
		show := fmt.Sprintf("Travel next hex · %d", nextCost)
		step := image.Rect(content.Min.X, y-btnHeight, content.Max.X, y)
		paintOverlandButton(p, frame, step, cursor, 'G', show, 0)
		y -= btnHeight + space
	}
	// Venue links stay in the right-hand panel when the party stands there.
	for _, item := range m.base.Items[len(m.view.Neighbors):] {
		if cursor.hex != origin || item.Key == 'V' || item.Key == 'B' || item.Disabled {
			continue
		}
		link := image.Rect(content.Min.X, y-btnHeight, content.Max.X, y)
		paintOverlandButton(p, frame, link, cursor, door.Key(item.Key), item.Label, 0)
		y -= btnHeight + space
	}
	notes := append([]string{detail}, prices...)
	if known && m.view.Location.Interior == "" {
		for _, site := range encounters {
			notes = append(notes, site.Name)
		}
		if !tile.Road && tile.Landmark == "" && tile.Passable && overlandDistance(cursor.hex, travel.Home) > 6 &&
			(!hasSite || site.Kind == world.SettlementFounding) {
			notes = append(notes, "Off-road travel here can draw an ambush.")
		}
		if len(encounters) == 0 && cursor.hex == origin && tile.Service == "" {
			for _, neighbor := range m.view.Neighbors {
				if _, scouted := m.terrain[neighbor.At]; !scouted {
					continue
				}
				if nearby := overlandSites(neighbor.At); len(nearby) > 0 {
					notes = append(notes, "Nearby encounter · "+nearby[0].Name)
					break
				}
			}
		}
	}
	if siteHere && site.Kind == world.SettlementFounding {
		if unclaimedTownSite(site) {
			notes = append(notes, "Unclaimed land · no town services")
			if controlsHomeSeat(m.view) {
				notes = append(notes, foundingSiteHint)
			}
		} else {
			notes = append(notes, "A ruler has reserved this site.")
		}
	}
	frame.text = append(frame.text, notes...)
	detailBottom := box(129, 130).Min.Y
	row := p.u(19)
	for _, line := range wrapAdventureNotes(p, notes, content.Dx()) {
		if detailBottom+row > y {
			break
		}
		p.write(image.Rect(content.Min.X, detailBottom, content.Max.X, detailBottom+row), line, 15, false, founderPaper, false)
		detailBottom += row
	}
	if m.notice != "" && !strings.HasPrefix(m.notice, "You reached ") {
		notice := image.Rect(content.Min.X, detailBottom, content.Max.X, min(detailBottom+p.u(45), y))
		p.paragraph(notice, m.notice, 13, overlandBlocked)
	}
	listTop := max(box(221, 222).Min.Y, detailBottom+space)
	if len(m.view.Neighbors) > 0 && y-listTop >= btnHeight*len(m.view.Neighbors)+p.u(36) {
		p.write(image.Rect(content.Min.X, listTop, content.Max.X, listTop+p.u(26)), "ADJACENT DESTINATIONS", 13, true, founderMuted, false)
		top := listTop + p.u(27)
		for i, adjacent := range m.view.Neighbors {
			choice := cursor
			key := m.neighborKey(i)
			if choice.hex == adjacent.At && choice.key == 0 {
				choice.key = key
			}
			row := image.Rect(content.Min.X, top, content.Max.X, top+btnHeight-p.u(4))
			paintOverlandButton(p, frame, row, choice, key, adjacent.Name, m.neighborCost(i))
			top += btnHeight
		}
		// Tab already visits these destinations on the chart itself.
		frame.order = frame.order[:len(frame.order)-len(m.view.Neighbors)]
	}
	paintOverlandButton(p, frame, left, cursor, 'V', surveyLabel, 0)
	paintOverlandButton(p, frame, right, cursor, 'B', "Back", 0)
}

func paintOverlandButton(p *founderPainter, frame *overlandFrame, box image.Rectangle, cursor overlandCursor, key door.Key, label string, cost int) {
	fill, edge, text := founderPanel, founderBrass, founderPaper
	if key == cursor.key || key == 'G' {
		fill, edge, text = founderFocus, founderGold, founderGold
	}
	p.panel(box, fill, edge)
	keyBox := image.Rect(box.Min.X+p.u(4), box.Min.Y+p.u(3), box.Min.X+p.u(24), box.Max.Y-p.u(3))
	p.panel(keyBox, founderWell, edge)
	p.write(keyBox, string(rune(key)), 13, true, founderGold, true)
	labelBox := image.Rect(keyBox.Max.X+p.u(6), box.Min.Y, box.Max.X-p.u(4), box.Max.Y)
	if cost > 0 {
		priceBox := labelBox
		priceBox.Min.X = priceBox.Max.X - p.u(35)
		p.write(priceBox, fmt.Sprint(cost), 14, true, founderGold, true)
		labelBox.Max.X = priceBox.Min.X
	}
	p.write(labelBox, label, 14, true, text, false)
	frame.controls = append(frame.controls, founderControl{box, key, key})
	frame.order = append(frame.order, key)
}

func (m overlandMap) locationName(at travel.Hex, tile frontier.Tile, known bool) string {
	if site, ok := m.sites[at]; known && ok {
		return adventureLabel(site.Name)
	}
	if at == m.view.Location.Hex.At {
		return m.view.Location.Hex.Name
	}
	if tile.Landmark != "" {
		return tile.Landmark
	}
	if index, ok := m.neighbors[at]; ok {
		return m.view.Neighbors[index].Name
	}
	if !known {
		return fmt.Sprintf("Unknown hex %d,%d", at.Q, at.R)
	}
	if tile.Region != "" {
		return tile.Region
	}
	return fmt.Sprintf("Hex %d,%d", at.Q, at.R)
}

func overlandTerrainLabel(tile frontier.Tile) string {
	terrain := titleWord(strings.ReplaceAll(tile.Terrain, "-", " "))
	if tile.Passable {
		switch tile.Terrain {
		case "wetland":
			terrain = "Wetland"
		case "grass":
			terrain = "Meadow"
		}
	}
	if tile.Road {
		terrain += " · Road"
	}
	if tile.Water && tile.Passable {
		terrain += " · Fresh water"
	}
	if tile.Resource != "" {
		terrain += " · " + titleWord(tile.Resource)
	}
	return terrain
}

func (m overlandMap) overlandRoadEdges(atlas *regionalAtlas, tile frontier.Tile) (road int) {
	if !tile.Road {
		return 0
	}
	for _, edge := range atlas.Edges {
		at := travel.Hex{Q: tile.At.Q + edge.Neighbor[0], R: tile.At.R + edge.Neighbor[1]}
		if m.terrain[at].Road {
			road |= 1 << edge.Index
		}
	}
	return road
}

// paintOverlandRoutes returns the route's points from the party on, as far
// as the route stays on the chart.
func (m overlandMap) paintOverlandRoutes(p *founderPainter, atlas *regionalAtlas, projection overlandProjection,
	cells []overlandCell, cursor overlandCursor, route []travel.Hex) (trail []image.Point) {
	here := m.view.Location.Hex.At
	positions := make(map[travel.Hex]image.Point, len(cells))
	for _, cell := range cells {
		positions[cell.at] = cell.center
	}
	// Towns spill over their neighbors, so paint them before any marker.
	for _, cell := range cells {
		tile, known := m.terrain[cell.at]
		if !known {
			continue
		}
		if ink, town := m.overlandTown(tile); town {
			paintOverlandTownBadge(p, atlas, projection, cell, overlandArtwork(tile, m.sites[cell.at]), ink)
		}
	}
	from := here
	walking := true
	for _, to := range route {
		a, aOK := positions[from]
		b, bOK := positions[to]
		if aOK && bOK {
			overlandLine(p.NRGBA, a, b, p.u(5), founderWell)
			overlandLine(p.NRGBA, a, b, p.u(2), overlandTrail)
			paintFounderDiamond(p, a.Add(b).Div(2), p.u(4), overlandTrail)
			if walking {
				if len(trail) == 0 {
					trail = append(trail, a)
				}
				trail = append(trail, b)
			}
		} else {
			walking = false
		}
		from = to
	}
	for _, cell := range cells {
		tile, known := m.terrain[cell.at]
		if cell.at == here || cell.at == cursor.hex {
			paintOverlandSelection(p, cell.outline, cell.at == here)
		}
		if known {
			m.paintOverlandLandmark(p, tile, cell)
		}
		if cell.at == here {
			paintOverlandPin(p, cell.center)
		} else if index, neighbor := m.neighbors[cell.at]; neighbor {
			paintOverlandNumber(p, cell, rune(m.neighborKey(index)), cell.at == cursor.hex)
		} else if known && !tile.Passable && (cursor.scale == overlandLocal || cell.at == cursor.hex || overlandDistance(cell.at, here) == 1) {
			paintOverlandCross(p, cell.center)
		}
	}
	return trail
}

func paintOverlandSelection(p *founderPainter, outline []image.Point, party bool) {
	light, middle, shade := color.NRGBA{209, 181, 129, 255}, color.NRGBA{174, 136, 87, 255}, color.NRGBA{139, 105, 72, 255}
	if party {
		light, middle, shade = color.NRGBA{190, 207, 189, 255}, overlandPin, color.NRGBA{108, 144, 136, 255}
	}
	overlandOutline(p.NRGBA, outline, p.u(4), founderWell)
	// The bevel catches light on the north and northwest edges.
	facets := [...]color.NRGBA{light, middle, shade, shade, middle, light}
	for i, from := range outline {
		overlandLine(p.NRGBA, from, outline[(i+1)%len(outline)], p.u(2), facets[i])
	}
}

func (m overlandMap) paintOverlandLandmark(p *founderPainter, tile frontier.Tile, cell overlandCell) {
	at := cell.center
	site := m.sites[tile.At]
	switch site.Kind {
	case world.SettlementFounding:
		width := cell.outline[2].X - cell.outline[5].X
		scale := min(p.u(5), max(2, width/7))
		drawOverlandSiteFlag(p, at.Add(image.Pt(-scale, scale/2)), scale, site.Relation == world.SettlementReserved)
	}
	if len(overlandSites(tile.At)) != 0 {
		d := cell.outline[2].X - at.X
		paintOverlandEncounter(p, at.Add(image.Pt(-d/2, -d/3)), min(p.u(6), max(4, d/3)))
	}
}

func paintOverlandEncounter(p *founderPainter, at image.Point, radius int) {
	paintFounderDiamond(p, at, radius+2, founderWell)
	paintFounderDiamond(p, at, radius, overlandTrail)
	overlandLine(p.NRGBA, at.Add(image.Pt(-radius/2, radius/2)),
		at.Add(image.Pt(radius/2, -radius/2)), p.u(1), founderWell)
}

// An open survey pennant and two stakes mark land with no buildings yet.
func paintOverlandSiteFlag(p *founderPainter, at image.Point, reserved bool) {
	drawOverlandSiteFlag(p, at, p.u(5), reserved)
}

func drawOverlandSiteFlag(p *founderPainter, at image.Point, scale int, reserved bool) {
	point := func(x, y int) image.Point {
		return at.Add(image.Pt(x*scale/5, y*scale/5))
	}
	ink := overlandPotential
	if reserved {
		ink = founderGold
	}
	flag := []image.Point{point(-5, -8), point(10, -8), point(6, -4), point(10, 0), point(-5, 0)}
	overlandPolygon(p.NRGBA, flag, founderWell)
	overlandOutline(p.NRGBA, flag, p.u(3), founderWell)
	overlandOutline(p.NRGBA, flag, p.u(1), ink)
	overlandLine(p.NRGBA, point(-5, -8), point(-5, 7), p.u(3), founderWell)
	overlandLine(p.NRGBA, point(-5, -8), point(-5, 7), p.u(1), ink)
	for _, x := range []int{1, 7} {
		overlandLine(p.NRGBA, point(x, 3), point(x, 7), p.u(3), founderWell)
		overlandLine(p.NRGBA, point(x, 3), point(x, 7), p.u(1), ink)
	}
}

func paintOverlandTownKey(p *founderPainter, at image.Point) {
	paintOverlandTown(p, at, p.u(10), founderGold)
}

// paintOverlandTownBadge draws the hex's town art at overlandTownScale with a
// border in the holder's color.
func paintOverlandTownBadge(p *founderPainter, atlas *regionalAtlas, projection overlandProjection, cell overlandCell, artwork int, ink color.NRGBA) {
	if projection.stepX <= 0 || projection.stepY <= 0 {
		return
	}
	kx := projection.stepX / overlandStrideX * overlandTownScale
	ky := projection.stepY / overlandStrideY * overlandTownScale
	corner := cell.center.Sub(image.Pt(int(float64(atlas.anchor.X)*kx), int(float64(atlas.anchor.Y)*ky)))
	size := image.Pt(int(float64(atlas.size.X)*kx), int(float64(atlas.size.Y)*ky))
	if size.X < 4 || size.Y < 4 {
		return
	}
	outline := make([]image.Point, len(cell.outline))
	for i, vertex := range cell.outline {
		offset := vertex.Sub(cell.center)
		outline[i] = cell.center.Add(image.Pt(int(float64(offset.X)*overlandTownScale), int(float64(offset.Y)*overlandTownScale)))
	}
	shadow := make([]image.Point, len(outline))
	for i, pt := range outline {
		shadow[i] = pt.Add(image.Pt(p.u(2), p.u(3)))
	}
	overlandPolygon(p.NRGBA, shadow, color.NRGBA{A: 110})
	draw.Draw(p.NRGBA, image.Rectangle{Min: corner, Max: corner.Add(size)}, atlas.townSprite(artwork, size), image.Point{}, draw.Over)
	overlandOutline(p.NRGBA, outline, p.u(6), founderWell)
	overlandOutline(p.NRGBA, outline, p.u(3), ink)
}

func paintOverlandTown(p *founderPainter, at image.Point, width int, ink color.NRGBA) {
	roof := at.Sub(image.Pt(0, max(3, width*2/3)))
	bottom := at.Y + max(2, width/2)
	outline := []image.Point{roof, {X: at.X + width, Y: at.Y}, {X: at.X + width, Y: bottom},
		{X: at.X - width, Y: bottom}, {X: at.X - width, Y: at.Y}}
	overlandOutline(p.NRGBA, outline, p.u(3), founderWell)
	overlandPolygon(p.NRGBA, outline, ink)
	doorway := max(1, width/5)
	p.fill(image.Rect(at.X-doorway, at.Y+1, at.X+doorway, bottom), founderWell)
}

func paintOverlandNumber(p *founderPainter, cell overlandCell, key rune, selected bool) {
	radius := min(p.u(9), max(3, (cell.outline[2].X-cell.outline[5].X)/6))
	at := cell.center.Add(image.Pt(radius, radius/2))
	ink := founderPaper
	if selected {
		ink = founderGold
	}
	box := image.Rect(at.X-radius, at.Y-radius, at.X+radius+1, at.Y+radius+1)
	p.panel(box, founderWell, founderBrass)
	for size := 14; size >= 8; size-- {
		if p.u(size) <= box.Dy()-1 || size == 8 {
			p.write(box, string(key), size, true, ink, true)
			break
		}
	}
}

func paintOverlandPin(p *founderPainter, at image.Point) {
	y := at.Y - p.u(9)
	dx := p.u(7)
	pin := []image.Point{{X: at.X - dx, Y: y}, {X: at.X + dx, Y: y}, {X: at.X + dx, Y: y + p.u(8)}, at, {X: at.X - dx, Y: y + p.u(8)}}
	overlandPolygon(p.NRGBA, pin, overlandPin)
	overlandOutline(p.NRGBA, pin, p.u(1), founderWell)
	paintFounderDiamond(p, image.Pt(at.X, y+p.u(4)), p.u(3), founderWell)
}

func paintOverlandCross(p *founderPainter, at image.Point) {
	d := p.u(4)
	a, b := at.Sub(image.Pt(d, d)), at.Add(image.Pt(d, d))
	c, e := at.Add(image.Pt(d, -d)), at.Add(image.Pt(-d, d))
	for _, edge := range [][2]image.Point{{a, b}, {c, e}} {
		overlandLine(p.NRGBA, edge[0], edge[1], p.u(3), founderWell)
		overlandLine(p.NRGBA, edge[0], edge[1], p.u(1), overlandBlocked)
	}
}

func paintOverlandCompass(p *founderPainter, at image.Point) {
	radius := p.u(12)
	paintFounderDiamond(p, at, radius, founderBrass)
	paintFounderDiamond(p, at, radius-p.u(2), founderWell)
	overlandLine(p.NRGBA, at.Sub(image.Pt(0, radius)), at.Add(image.Pt(0, radius)), p.u(1), founderMuted)
	north := at.Sub(image.Pt(0, radius+p.u(11)))
	p.write(image.Rect(north.X-p.u(7), north.Y-p.u(7), north.X+p.u(7), north.Y+p.u(7)),
		"N", 14, true, founderGold, true)
}

func overlandPolygon(dst draw.Image, points []image.Point, ink color.Color) {
	box := image.Rectangle{Min: points[0], Max: points[0].Add(image.Pt(1, 1))}
	for _, pt := range points[1:] {
		box = box.Union(image.Rectangle{Min: pt, Max: pt.Add(image.Pt(1, 1))})
	}
	raster := vector.NewRasterizer(box.Dx(), box.Dy())
	raster.MoveTo(float32(points[0].X-box.Min.X), float32(points[0].Y-box.Min.Y))
	for _, pt := range points[1:] {
		raster.LineTo(float32(pt.X-box.Min.X), float32(pt.Y-box.Min.Y))
	}
	raster.ClosePath()
	raster.Draw(dst, box, image.NewUniform(ink), image.Point{})
}

func overlandOutline(dst draw.Image, points []image.Point, width int, ink color.Color) {
	for i, pt := range points {
		overlandLine(dst, pt, points[(i+1)%len(points)], width, ink)
	}
}

func overlandLine(dst draw.Image, from, to image.Point, width int, ink color.Color) {
	dx, dy := to.X-from.X, to.Y-from.Y
	steps := max(absHex(dx), absHex(dy), 1)
	offset := image.Pt(width/2, width/2)
	size := image.Pt(width, width)
	fill := image.NewUniform(ink)
	for i := 0; i <= steps; i++ {
		at := from.Add(image.Pt(i*dx/steps, i*dy/steps)).Sub(offset)
		draw.Draw(dst, image.Rectangle{Min: at, Max: at.Add(size)}, fill, image.Point{}, draw.Src)
	}
}

// overlandPlaceLabel is the name a map hex carries on a plate: markets,
// temples and the pump house ford, the places the Routes screen talks about,
// then the named places of the region map.
func overlandPlaceLabel(tile frontier.Tile) string {
	switch {
	case tile.Service == "market" || tile.Service == "temple":
		return tile.Landmark
	case tile.At == travel.PumpHouse:
		return "Pump house ford"
	}
	if place, ok := frontier.March.Place(tile.At); ok {
		return place.Name
	}
	return ""
}

// paintOverlandPlaceLabels writes name plates under the known markets,
// temples and the ford, when the hexes are large enough to carry them.
func (m overlandMap) paintOverlandPlaceLabels(p *founderPainter, frame *overlandFrame) {
	if frame.projection.stepX < float64(p.u(20)) {
		return
	}
	// Markets first, then temples, the ford and named places: a plate that would cover
	// one already drawn is left off.
	var drawn []image.Rectangle
	for _, rank := range []int{0, 1, 2, 3} {
		for _, cell := range frame.cells {
			tile, known := m.terrain[cell.at]
			label := overlandPlaceLabel(tile)
			if !known || label == "" || overlandPlaceRank(tile) != rank {
				continue
			}
			face := p.face(11, true)
			width := font.MeasureString(face, label).Ceil() + p.u(10)
			top := cell.center.Y + int(frame.projection.stepY*0.32)
			plate := image.Rect(cell.center.X-width/2, top, cell.center.X+width/2, top+p.u(16))
			overlaps := slices.ContainsFunc(drawn, func(r image.Rectangle) bool { return r.Overlaps(plate) })
			if !plate.In(frame.chart) || overlaps {
				continue
			}
			drawn = append(drawn, plate)
			p.panel(plate, founderInk, founderBrass)
			p.write(plate, label, 11, true, founderPaper, true)
			frame.text = append(frame.text, "Map label: "+label)
		}
	}
}

func overlandPlaceRank(tile frontier.Tile) int {
	switch tile.Service {
	case "market":
		return 0
	case "temple":
		return 1
	}
	if tile.At == travel.PumpHouse {
		return 2
	}
	return 3
}

func paintOverlandPlateKey(p *founderPainter, at image.Point) {
	plate := image.Rect(at.X-p.u(9), at.Y-p.u(5), at.X+p.u(9), at.Y+p.u(5))
	p.panel(plate, founderInk, founderBrass)
}
