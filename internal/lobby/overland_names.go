package lobby

import (
	"image"
	"image/color"
	"slices"
	"sync"

	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
	"golang.org/x/image/font"
)

// Lettering on the painted map: dark ink with a pale halo, the way names are
// written on a printed atlas, rather than the brass plates of the hex chart.
var (
	paintedNameInk     = color.NRGBA{43, 31, 22, 255}
	paintedNameHalo    = color.NRGBA{240, 228, 200, 220}
	paintedRegionInk   = color.NRGBA{78, 52, 34, 235}
	paintedRegionHalo  = color.NRGBA{238, 226, 196, 150}
	paintedAreaAnchors = sync.OnceValue(func() map[string]travel.Hex {
		anchors := map[string]travel.Hex{}
		for _, area := range frontier.March.AreaNames() {
			cells := frontier.March.AreaHexes(area)
			if len(cells) == 0 {
				continue
			}
			// The hex of the area nearest the middle of all its hexes keeps
			// the name inside the area even when its shape is hollow.
			var sx, sy float64
			for _, h := range cells {
				sx, sy = sx+float64(h.Q), sy+float64(h.R)+float64(h.Q)/2
			}
			mx, my := sx/float64(len(cells)), sy/float64(len(cells))
			best, bestDistance := cells[0], -1.0
			for _, h := range cells {
				dx, dy := float64(h.Q)-mx, float64(h.R)+float64(h.Q)/2-my
				if d := dx*dx + dy*dy; bestDistance < 0 || d < bestDistance {
					best, bestDistance = h, d
				}
			}
			anchors[area] = best
		}
		return anchors
	})
)

// paintedPlaceName is the name a known hex carries on the painted map:
// settlements by their own names, then markets, temples, the fixed towns and
// the named places of the region map. Westgate's small landmarks are left to
// the closer zooms.
func paintedPlaceName(tile frontier.Tile, site world.Settlement, hasSite bool) (string, int) {
	switch {
	case hasSite && (site.Kind == world.SettlementTown || site.Kind == world.SettlementOutpost) && site.Name != "":
		return site.Name, 0
	case tile.Service == "market":
		return tile.Landmark, 1
	case tile.At == frontier.Westgate || tile.At == frontier.Stoneford:
		return tile.Landmark, 1
	case tile.Service == "temple":
		return tile.Landmark, 2
	}
	if place, ok := frontier.March.Place(tile.At); ok {
		return place.Name, 3
	}
	return "", -1
}

// paintPaintedNames letters the painted overview: region names over the
// areas the company has seen, then the places it knows, most important
// first. A name that would cover one already written is left off.
func (m overlandMap) paintPaintedNames(p *founderPainter, frame *overlandFrame, pins map[travel.Hex]bool) []image.Rectangle {
	project := frame.projection.point
	// Home and the party carry pins; keep names off the pins. Their plates
	// are written afterwards only where the names leave room.
	var drawn []image.Rectangle
	for at := range pins {
		c := project(at)
		drawn = append(drawn, image.Rect(c.X-p.u(12), c.Y-p.u(10), c.X+p.u(12), c.Y+p.u(10)))
	}
	fits := func(box image.Rectangle) bool {
		return box.In(frame.chart) && !slices.ContainsFunc(drawn, func(r image.Rectangle) bool { return r.Overlaps(box) })
	}

	type name struct {
		at    travel.Hex
		label string
		rank  int
	}
	var names []name
	for at, tile := range m.terrain {
		if !frontier.March.Contains(at) {
			continue
		}
		site, hasSite := m.sites[at]
		if label, rank := paintedPlaceName(tile, site, hasSite); label != "" {
			names = append(names, name{at, label, rank})
		}
	}
	slices.SortFunc(names, func(a, b name) int {
		if a.rank != b.rank {
			return a.rank - b.rank
		}
		if a.at.Q != b.at.Q {
			return a.at.Q - b.at.Q
		}
		return a.at.R - b.at.R
	})
	for _, n := range names {
		at := project(n.at)
		size := 9
		if n.rank == 3 {
			size = 8
		}
		face := p.face(size, true)
		width := font.MeasureString(face, n.label).Ceil() + p.u(4)
		height := face.Metrics().Height.Ceil() + p.u(2)
		gap := max(p.u(5), int(frame.projection.stepY*0.45))
		if pins[n.at] {
			gap = p.u(11)
		}
		// Below the place, then above it, then to either side, then on the
		// diagonals.
		candidates := []image.Rectangle{
			image.Rect(at.X-width/2, at.Y+gap, at.X-width/2+width, at.Y+gap+height),
			image.Rect(at.X-width/2, at.Y-gap-height, at.X-width/2+width, at.Y-gap),
			image.Rect(at.X+gap, at.Y-height/2, at.X+gap+width, at.Y-height/2+height),
			image.Rect(at.X-gap-width, at.Y-height/2, at.X-gap, at.Y-height/2+height),
			image.Rect(at.X+gap, at.Y-gap-height, at.X+gap+width, at.Y-gap),
			image.Rect(at.X+gap, at.Y+gap, at.X+gap+width, at.Y+gap+height),
			image.Rect(at.X-gap-width, at.Y-gap-height, at.X-gap, at.Y-gap),
			image.Rect(at.X-gap-width, at.Y+gap, at.X-gap, at.Y+gap+height),
		}
		i := slices.IndexFunc(candidates, fits)
		if i < 0 {
			continue
		}
		box := candidates[i]
		drawn = append(drawn, box)
		p.haloText(box, n.label, size, true, paintedNameInk, paintedNameHalo)
		frame.text = append(frame.text, "Map label: "+n.label)
	}

	// Region names go in last and only where they do not cover a place.
	areas := frontier.March.AreaNames()
	for _, area := range areas {
		anchor, ok := paintedAreaAnchors()[area]
		if !ok || !m.knowsArea(area) {
			continue
		}
		at := project(anchor)
		face := p.face(10, false)
		width := font.MeasureString(face, area).Ceil() + p.u(4)
		height := face.Metrics().Height.Ceil() + p.u(2)
		box := image.Rect(at.X-width/2, at.Y-height/2, at.X-width/2+width, at.Y-height/2+height)
		if !fits(box) {
			continue
		}
		drawn = append(drawn, box)
		p.haloText(box, area, 10, false, paintedRegionInk, paintedRegionHalo)
		frame.text = append(frame.text, "Map region: "+area)
	}
	return drawn
}

func (m overlandMap) knowsArea(area string) bool {
	for at := range m.terrain {
		if frontier.March.Area(at) == area {
			return true
		}
	}
	return false
}

// haloText writes a label with a soft outline in the halo colour so it reads
// on any part of the painting.
func (p *founderPainter) haloText(box image.Rectangle, label string, size int, bold bool, ink, halo color.NRGBA) {
	r := p.u(1)
	for _, d := range []image.Point{{-r, 0}, {r, 0}, {0, -r}, {0, r}, {-r, -r}, {r, r}, {-r, r}, {r, -r}} {
		p.write(box.Add(d), label, size, bold, halo, true)
	}
	p.write(box, label, size, bold, ink, true)
}
