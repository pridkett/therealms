package lobby

import (
	"image"
	"image/color"
	"math"
	"slices"

	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
	"golang.org/x/image/font"
)

type overlandProjection struct {
	origin       image.Point
	hex          travel.Hex
	stepX, stepY float64
}

func (p overlandProjection) hexDelta(offset image.Point) travel.Hex {
	if p.stepX == 0 || p.stepY == 0 {
		return travel.Hex{}
	}
	q := float64(offset.X) / p.stepX
	r := float64(offset.Y)/p.stepY - q/2
	s := -q - r
	nearestQ, nearestR, nearestS := math.Round(q), math.Round(r), math.Round(s)
	qError, rError, sError := math.Abs(nearestQ-q), math.Abs(nearestR-r), math.Abs(nearestS-s)
	if qError > rError && qError > sError {
		nearestQ = -nearestR - nearestS
	} else if rError > sError {
		nearestR = -nearestQ - nearestS
	}
	return travel.Hex{Q: int(nearestQ), R: int(nearestR)}
}

func (p overlandProjection) at(point image.Point) travel.Hex {
	delta := p.hexDelta(point.Sub(p.origin))
	return travel.Hex{Q: p.hex.Q + delta.Q, R: p.hex.R + delta.R}
}

func (p overlandProjection) point(at travel.Hex) image.Point {
	relative := overlandTileOffset(at).Sub(overlandTileOffset(p.hex))
	x := math.Round(float64(relative.X) * p.stepX / overlandStrideX)
	y := math.Round(float64(relative.Y) * p.stepY / overlandStrideY)
	return p.origin.Add(image.Pt(int(x), int(y)))
}

var overviewTerrain = [...]color.NRGBA{
	frontier.Meadow:    {108, 121, 70, 255},
	frontier.Fields:    {151, 137, 68, 255},
	frontier.Hills:     {124, 109, 83, 255},
	frontier.Marsh:     {76, 104, 94, 255},
	frontier.Forest:    {67, 93, 63, 255},
	frontier.Mountains: {118, 118, 112, 255},
	frontier.OpenWater: {56, 103, 115, 255},
}

func (m overlandMap) paintOverview(p *founderPainter, atlas *regionalAtlas, frame *overlandFrame, cursor overlandCursor, route []travel.Hex) {
	origin := m.view.Location.Hex.At
	home := m.view.Home
	worldOrigin := overlandTileOffset(origin)
	offset := func(at travel.Hex) image.Point { return overlandTileOffset(at).Sub(worldOrigin) }
	bounds := image.Rectangle{Min: atlas.anchor.Mul(-1), Max: atlas.size.Sub(atlas.anchor)}
	for at := range m.terrain {
		bounds = bounds.Union(image.Rectangle{Min: offset(at), Max: offset(at).Add(image.Pt(1, 1))})
	}
	if home != nil {
		at := offset(home.At)
		bounds = bounds.Union(image.Rectangle{Min: at, Max: at.Add(image.Pt(1, 1))})
	}
	bounds = bounds.Inset(-overlandStrideY / 2)
	panel := frame.chart.Inset(p.u(18))
	fit := func(span image.Point) float64 {
		return min(float64(panel.Dx())/float64(span.X), float64(panel.Dy())/float64(span.Y))
	}
	// The overview stays wider than the surveyed view even early in play.
	surveySpan := atlas.size.Add(image.Pt(2*overlandSurveyRadius*overlandStrideX, 2*overlandSurveyRadius*overlandStrideY))
	ratio := min(fit(bounds.Size()), fit(surveySpan)*0.8)
	projectDelta := func(pt image.Point) image.Point {
		return image.Pt(int(math.Round(float64(pt.X)*ratio)), int(math.Round(float64(pt.Y)*ratio)))
	}
	screenOrigin := panel.Min.Add(panel.Size().Div(2)).Sub(projectDelta(bounds.Min.Add(bounds.Size().Div(2))))
	frame.overview = true
	frame.projection = overlandProjection{origin: screenOrigin, hex: origin, stepX: ratio * overlandStrideX, stepY: ratio * overlandStrideY}
	project := frame.projection.point
	clipped := *p
	clipped.NRGBA = p.NRGBA.SubImage(frame.chart).(*image.NRGBA)
	fog := color.NRGBA{33, 42, 45, 255}
	clipped.fill(frame.chart, fog)

	// Inside the March, the overview is the painted map of the region.
	var names []image.Rectangle
	if painted := loadPaintedMap(); painted != nil && frontier.March.Contains(origin) {
		var box image.Rectangle
		frame.projection, box = painted.frame(frame.chart, origin, cursor.chartCenter(origin))
		project = frame.projection.point
		m.paintPaintedGround(&clipped, painted, atlas, frame, box)
		pins := map[travel.Hex]bool{origin: true}
		if home != nil {
			pins[home.At] = true
		}
		names = m.paintPaintedNames(&clipped, frame, pins)
	} else {
		var vertices [6]image.Point
		for i, pt := range atlas.polygon {
			vertices[i] = projectDelta(pt.Sub(atlas.anchor))
		}
		for at, tile := range m.terrain {
			center := project(at)
			if frame.projection.stepX < 2 {
				clipped.NRGBA.SetNRGBA(center.X, center.Y, overviewTerrain[tile.Ground()])
				continue
			}
			var outline [6]image.Point
			for i, vertex := range vertices {
				outline[i] = center.Add(vertex)
			}
			overlandPolygon(clipped.NRGBA, outline[:], overviewTerrain[tile.Ground()])
		}
		roadInk := color.NRGBA{166, 137, 82, 255}
		for at, tile := range m.terrain {
			if !tile.Road {
				continue
			}
			from := project(at)
			for _, near := range frontier.Neighborhood(at)[:3] {
				if m.terrain[near].Road {
					overlandLine(clipped.NRGBA, from, project(near), p.u(1), roadInk)
				}
			}
		}
	}
	from := project(origin)
	frame.trail = marchRoute{points: []image.Point{from}, spacing: p.u(14), radius: p.u(2), clip: panel}
	for _, at := range route {
		to := project(at)
		overlandLine(clipped.NRGBA, from, to, p.u(4), founderWell)
		overlandLine(clipped.NRGBA, from, to, p.u(2), overlandTrail)
		frame.trail.points = append(frame.trail.points, to)
		from = to
	}
	if cursor.hex != origin && (home == nil || cursor.hex != home.At) {
		at := project(cursor.hex)
		if at.In(panel) {
			paintFounderDiamond(&clipped, at, p.u(4), founderGold)
		}
	}
	for at, site := range m.sites {
		if home != nil && at == home.At {
			continue
		}
		if _, known := m.terrain[at]; known && (site.Kind == world.SettlementTown || site.Kind == world.SettlementOutpost) {
			paintOverlandTown(&clipped, project(at), p.u(6), overlandAllegiance(site, false))
		}
	}
	if home != nil {
		paintOverlandTown(&clipped, project(home.At), p.u(10), overlandYours)
		if home.At != origin {
			paintOverviewLabel(&clipped, frame.chart, project(home.At), home.Name, founderGold, names)
		}
	}
	paintOverlandPin(&clipped, project(origin))
	partyLabel := "Party"
	if home != nil && home.At == origin {
		partyLabel = "Party at home"
	}
	paintOverviewLabel(&clipped, frame.chart, project(origin), partyLabel, overlandPin, names)
}

// paintOverviewLabel writes a plate under a pin. On the painted map a plate
// that would cover a place name is left off; the pin still shows.
func paintOverviewLabel(p *founderPainter, chart image.Rectangle, at image.Point, label string, ink color.NRGBA, names []image.Rectangle) {
	height := p.u(17)
	width := min(chart.Dx()-p.u(12), p.u(175), font.MeasureString(p.face(12, true), label).Ceil()+p.u(10))
	x := max(chart.Min.X+p.u(5), min(at.X+1-width/2, chart.Max.X-width-p.u(5)))
	top := at.Y + p.u(10)
	if top+height > chart.Max.Y {
		top = at.Y - p.u(19) - height
	}
	box := image.Rect(x, top, x+width, top+height)
	if slices.ContainsFunc(names, box.Overlaps) {
		return
	}
	p.fill(box, founderWell)
	p.write(box, label, 12, true, ink, true)
}
