package lobby

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"strings"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
	imagescale "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/vector"
)

var (
	overlandFog       = color.NRGBA{31, 47, 51, 255}
	overlandGrid      = color.NRGBA{58, 77, 73, 255}
	overlandTrail     = color.NRGBA{234, 181, 92, 255}
	overlandBlocked   = color.NRGBA{225, 160, 131, 255}
	overlandPin       = color.NRGBA{124, 224, 231, 255}
	overlandPotential = color.NRGBA{208, 186, 249, 255}
)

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
	if cursor.wide {
		chartLabel = "Surveyed region"
	}
	here := chart.view.Location.Hex.At
	facts := chart.terrain[cursor.hex]
	_, known := chart.terrain[cursor.hex]
	route, routeCost := chart.route(cursor.hex)
	terrainBox := image.Rect(mapBox.Min.X+p.u(7), mapBox.Min.Y+p.u(26), mapBox.Max.X-p.u(7), mapBox.Max.Y-p.u(8))
	frame := overlandFrame{
		founderFrame: founderFrame{Image: p.NRGBA, text: append([]string{chart.base.Title, chart.base.Subtitle}, chart.base.Info...)},
		chart:        terrainBox,
	}
	chart.paintTerrain(p, atlas, &frame, cursor, route)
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
	legend := image.Rect(pad, size.Y-p.u(34), size.X-pad, size.Y-p.u(12))
	paintOverlandLegend(p, legend)
	frame.text = append(frame.text, "Map key: Town · Potential site · Party · Route · Blocked · Unsurveyed")
	return frame
}

func paintOverlandLegend(p *founderPainter, box image.Rectangle) {
	x := box.Min.X
	center := (box.Min.Y + box.Max.Y) / 2
	for _, item := range []struct {
		label string
		draw  func(image.Point)
	}{
		{"Town", func(at image.Point) { paintOverlandBuilding(p, at.Add(image.Pt(0, p.u(2))), "town") }},
		{"Potential site", func(at image.Point) { paintOverlandSiteFlag(p, at, false) }},
		{"Party", func(at image.Point) { paintOverlandPin(p, at.Add(image.Pt(0, p.u(4)))) }},
		{"Route", func(at image.Point) { paintFounderDiamond(p, at, p.u(4), overlandTrail) }},
		{"Blocked", func(at image.Point) { paintOverlandCross(p, at) }},
		{"Unsurveyed", func(at image.Point) { paintFounderDiamond(p, at, p.u(4), overlandGrid) }},
	} {
		item.draw(image.Pt(x+p.u(10), center))
		x += p.u(23)
		p.write(image.Rect(x, box.Min.Y, box.Max.X, box.Max.Y), item.label, 14, false, founderMuted, false)
		x += font.MeasureString(p.face(14, false), item.label).Ceil() + p.u(13)
	}
	const keys = "Arrows inspect · 1–6 move"
	if x+font.MeasureString(p.face(12, false), keys).Ceil() <= box.Max.X {
		p.write(image.Rect(x, box.Min.Y, box.Max.X, box.Max.Y), keys, 12, false, founderMuted, false)
	}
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
	tag, detail := "Unsurveyed", "Explore a neighboring hex to reveal more terrain."
	var prices []string
	nextCost := 0
	switch {
	case m.view.Location.Interior != "":
		tag, detail = partyLocationLabel(m.view.Location), "Leave the encounter before traveling overland."
	case cursor.hex == origin:
		tag = "You are here"
		detail = terrain
		if m.view.ThresholdCost == 1 {
			detail = "Pump house entry costs 1 movement from here."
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
	if m.view.Location.Interior == "" && known {
		switch tile.Service {
		case "temple":
			tag = "Temple landmark"
			if tile.At == frontier.Temple {
				tag = "Public temple"
			}
		case "market":
			tag = "Market hub"
		}
	}
	status := box(102, 125)
	ink := founderMuted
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
	if cursor.wide {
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
		label := item.Label
		if item.Key == 'M' {
			label = "Market & shipping"
		}
		paintOverlandButton(p, frame, link, cursor, door.Key(item.Key), label, 0)
		y -= btnHeight + space
	}
	notes := append([]string{detail}, prices...)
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
			key := door.Key('1' + i)
			if choice.hex == adjacent.At && choice.key == 0 {
				choice.key = key
			}
			row := image.Rect(content.Min.X, top, content.Max.X, top+btnHeight-p.u(4))
			paintOverlandButton(p, frame, row, choice, key, terminalText(adjacent.Name), m.neighborCost(i))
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
		return terminalText(tile.Landmark)
	}
	if index, ok := m.neighbors[at]; ok {
		return terminalText(m.view.Neighbors[index].Name)
	}
	if !known {
		return fmt.Sprintf("Unknown hex %d,%d", at.Q, at.R)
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

func (m overlandMap) paintTerrain(p *founderPainter, atlas *regionalAtlas, frame *overlandFrame, cursor overlandCursor, route []travel.Hex) {
	here := m.view.Location.Hex.At
	radius := cursor.radius()
	tileSize := image.Pt(atlas.Size[0], atlas.Size[1])
	anchor := image.Pt(atlas.Anchor[0], atlas.Anchor[1])
	// Cover the full flat-top chart and center its axial origin in the panel.
	nativeSize := tileSize.Add(image.Pt(radius*72, radius*84))
	tileOrigin := image.Pt(radius*36, radius*42)
	native := image.NewNRGBA(image.Rectangle{Max: nativeSize})
	panel := frame.chart
	p.fill(panel, founderInk)
	ratio := min(float64(panel.Dx())/float64(nativeSize.X), float64(panel.Dy())/float64(nativeSize.Y))
	scaledSize := image.Pt(int(float64(nativeSize.X)*ratio), int(float64(nativeSize.Y)*ratio))
	topLeft := panel.Min.Add(panel.Size().Sub(scaledSize).Div(2))
	dest := image.Rectangle{Min: topLeft, Max: topLeft.Add(scaledSize)}
	project := func(pt image.Point) image.Point {
		return topLeft.Add(image.Pt(pt.X*scaledSize.X/nativeSize.X, pt.Y*scaledSize.Y/nativeSize.Y))
	}
	points := make(map[travel.Hex]image.Point)
	for q := -radius; q <= radius; q++ {
		for r := -radius; r <= radius; r++ {
			at := travel.Hex{Q: here.Q + q, R: here.R + r}
			if overlandDistance(at, here) > radius {
				continue
			}
			origin := tileOrigin.Add(image.Pt(q*36, q*21+r*42))
			points[at] = origin
			shape := make([]image.Point, len(atlas.Polygon))
			for i, vertex := range atlas.Polygon {
				shape[i] = origin.Add(image.Pt(vertex[0], vertex[1]))
			}
			if _, known := m.terrain[at]; !known {
				overlandPolygon(native, shape, overlandFog)
				overlandOutline(native, shape, 1, overlandGrid)
			}
			for i := range shape {
				shape[i] = project(shape[i])
			}
			frame.cells = append(frame.cells, overlandCell{at: at, center: project(origin.Add(anchor)), outline: shape})
		}
	}
	// Draw terrain first so adjacent layer edges meet without lake or road
	// artwork accidentally erasing the neighboring tile's route.
	for _, cell := range frame.cells {
		if tile, known := m.terrain[cell.at]; known {
			origin := points[cell.at]
			atlas.drawTile(native, overlandBase(tile.Terrain), origin)
			if tile.Terrain == "wetland" {
				paintOverlandReeds(native, origin)
			}
		}
	}
	for _, cell := range frame.cells {
		tile, known := m.terrain[cell.at]
		if !known {
			continue
		}
		origin := points[cell.at]
		road, river := m.overlandEdges(atlas, tile, cursor)
		if river != 0 {
			atlas.drawTile(native, fmt.Sprintf("river-%02d", river), origin)
		}
		if road != 0 {
			atlas.drawTile(native, fmt.Sprintf("road-%02d", road), origin)
		}
	}
	imagescale.NearestNeighbor.Scale(p.NRGBA, dest, native, native.Bounds(), draw.Over, nil)
	m.paintOverlandRoutes(p, frame.cells, cursor, route)
}

func paintOverlandReeds(dst draw.Image, origin image.Point) {
	for _, delta := range []image.Point{{X: 12, Y: 16}, {X: 30, Y: 12}, {X: 37, Y: 30}, {X: 16, Y: 33}} {
		bank := origin.Add(delta)
		for reed := -2; reed <= 2; reed += 2 {
			base := bank.Add(image.Pt(reed, 0))
			overlandLine(dst, base, base.Sub(image.Pt(0, 5-absHex(reed))), 1, color.NRGBA{R: 106, G: 129, B: 80, A: 255})
			base = base.Sub(image.Pt(0, 5-absHex(reed)))
			dst.Set(base.X, base.Y, color.NRGBA{R: 173, G: 146, B: 83, A: 255})
		}
	}
}

func overlandBase(terrain string) string {
	switch terrain {
	case "water", "wetland", "river":
		return "lake"
	case "farmland", "woods", "hills", "mountain", "ocean":
		return terrain
	default:
		return "plains"
	}
}

func (m overlandMap) overlandEdges(atlas *regionalAtlas, tile frontier.Tile, cursor overlandCursor) (road, river int) {
	for _, edge := range atlas.Edges {
		at := travel.Hex{Q: tile.At.Q + edge.Neighbor[0], R: tile.At.R + edge.Neighbor[1]}
		near, known := m.terrain[at]
		if !known || overlandDistance(at, m.view.Location.Hex.At) > cursor.radius() {
			continue
		}
		if tile.Road && near.Road {
			road |= 1 << edge.Index
		}
		if overlandWater(tile) && overlandWater(near) {
			river |= 1 << edge.Index
		}
	}
	return road, river
}

func overlandWater(tile frontier.Tile) bool {
	return tile.Terrain == "water" || tile.Terrain == "river" || tile.Landmark == "River bend"
}

func (m overlandMap) paintOverlandRoutes(p *founderPainter, cells []overlandCell, cursor overlandCursor, route []travel.Hex) {
	here := m.view.Location.Hex.At
	positions := make(map[travel.Hex]image.Point, len(cells))
	for _, cell := range cells {
		positions[cell.at] = cell.center
	}
	from := here
	for _, to := range route {
		a, aOK := positions[from]
		b, bOK := positions[to]
		if aOK && bOK {
			overlandLine(p.NRGBA, a, b, p.u(5), founderWell)
			overlandLine(p.NRGBA, a, b, p.u(2), overlandTrail)
			paintFounderDiamond(p, a.Add(b).Div(2), p.u(4), overlandTrail)
		}
		from = to
	}
	for _, cell := range cells {
		tile, known := m.terrain[cell.at]
		if cell.at == here || cell.at == cursor.hex {
			ink := founderGold
			if cell.at == here {
				ink = overlandPin
			}
			overlandOutline(p.NRGBA, cell.outline, p.u(4), founderWell)
			overlandOutline(p.NRGBA, cell.outline, p.u(2), ink)
		}
		if known {
			m.paintOverlandLandmark(p, tile, cell)
		}
		if cell.at == here {
			paintOverlandPin(p, cell.center)
		} else if index, neighbor := m.neighbors[cell.at]; neighbor {
			paintOverlandNumber(p, cell, index, cell.at == cursor.hex)
		} else if known && !tile.Passable {
			paintOverlandCross(p, cell.center)
		}
	}
}

func (m overlandMap) paintOverlandLandmark(p *founderPainter, tile frontier.Tile, cell overlandCell) {
	at := cell.center
	site := m.sites[tile.At]
	switch {
	case tile.At == travel.PumpHouse:
		paintOverlandBuilding(p, at, "pump")
	case tile.Service == "temple":
		paintOverlandBuilding(p, at, "temple")
	case tile.Service == "market":
		paintOverlandBuilding(p, at, "market")
	case site.Kind == world.SettlementTown:
		paintOverlandBuilding(p, at.Add(image.Pt(-p.u(9), 0)), "town")
	case site.Kind == world.SettlementOutpost:
		paintOverlandBuilding(p, at.Add(image.Pt(-p.u(9), 0)), "outpost")
	case site.Kind == world.SettlementRuins:
		paintOverlandBuilding(p, at.Add(image.Pt(-p.u(9), 0)), "ruins")
	case site.Kind == world.SettlementFounding:
		paintOverlandSiteFlag(p, at.Add(image.Pt(-p.u(11), p.u(3))), site.Relation == world.SettlementReserved)
	case tile.Landmark != "" && tile.At != m.view.Location.Hex.At:
		// A location without a dedicated skyline still gets a signpost.
		up := at.Sub(image.Pt(0, p.u(7)))
		overlandLine(p.NRGBA, up, at.Add(image.Pt(0, p.u(5))), p.u(3), founderWell)
		overlandLine(p.NRGBA, up, at.Add(image.Pt(0, p.u(5))), p.u(1), founderGold)
		paintFounderDiamond(p, up, p.u(3), founderGold)
	}
}

// An open survey pennant and two stakes mark land with no buildings yet.
func paintOverlandSiteFlag(p *founderPainter, at image.Point, reserved bool) {
	point := func(x, y int) image.Point {
		return at.Add(image.Pt(x*p.u(5)/5, y*p.u(5)/5))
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

func paintOverlandBuilding(p *founderPainter, at image.Point, kind string) {
	point := func(x, y int) image.Point {
		return at.Add(image.Pt(x*p.u(5)/5, y*p.u(5)/5))
	}
	box := func(x1, y1, x2, y2 int) image.Rectangle {
		return image.Rectangle{Min: point(x1, y1), Max: point(x2, y2)}
	}
	wall := color.NRGBA{211, 181, 129, 255}
	roof := color.NRGBA{174, 80, 55, 255}
	switch kind {
	case "outpost":
		overlandPolygon(p.NRGBA, []image.Point{point(-9, 5), point(0, -8), point(9, 5)}, wall)
		overlandPolygon(p.NRGBA, []image.Point{point(-3, 5), point(0, -2), point(3, 5)}, founderWell)
		return
	case "ruins":
		p.fill(box(-9, -1, 10, 6), founderBrass)
		p.fill(box(-9, -7, -4, 5), founderBrass)
		p.fill(box(4, -5, 10, 5), founderBrass)
		p.fill(box(-2, 0, 3, 6), founderWell)
		return
	}
	if kind == "temple" {
		p.fill(box(-3, -12, 4, -3), founderWell)
		p.fill(box(-2, -11, 3, -3), wall)
		overlandPolygon(p.NRGBA, []image.Point{point(-4, -10), point(0, -15), point(4, -10)}, founderGold)
		roof = color.NRGBA{86, 131, 155, 255}
	}
	p.fill(box(-10, -3, 11, 8), founderWell)
	p.fill(box(-9, -3, 10, 6), wall)
	overlandPolygon(p.NRGBA, []image.Point{point(-11, -3), point(-5, -9), point(7, -9), point(11, -3)}, roof)
	p.fill(box(-2, 0, 3, 6), founderWell)
	p.fill(box(-7, -1, -4, 2), founderGold)
	switch kind {
	case "market":
		p.fill(box(3, -3, 9, 1), founderGold)
	case "pump":
		paintFounderDiamond(p, point(8, 4), p.u(5), founderWell)
		paintFounderDiamond(p, point(8, 4), p.u(4), overlandPin)
		paintFounderDiamond(p, point(8, 4), p.u(2), founderWell)
	}
}

func paintOverlandNumber(p *founderPainter, cell overlandCell, index int, selected bool) {
	radius := min(p.u(9), max(3, (cell.outline[2].X-cell.outline[5].X)/6))
	at := cell.center.Add(image.Pt(radius, radius/2))
	ink := founderPaper
	if selected {
		ink = founderGold
	}
	box := image.Rect(at.X-radius, at.Y-radius, at.X+radius+1, at.Y+radius+1)
	p.panel(box, founderWell, founderBrass)
	p.write(box, fmt.Sprint(index+1), 14, true, ink, true)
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
