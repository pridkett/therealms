package lobby

import (
	"image"
	"image/color"

	"github.com/pridkett/therealms/internal/realmspaint"
)

var (
	founderLandscape = realmspaint.Landscape
	founderBrass     = realmspaint.Brass
	founderBronze    = realmspaint.Bronze
)

func paintFounderBackdrop(p *founderPainter) {
	realmspaint.Backdrop(p.NRGBA, p.u)
}

func paintFounderPanel(p *founderPainter, box image.Rectangle) {
	realmspaint.Panel(p.NRGBA, box, p.u)
}

func paintFounderEdge(p *founderPainter, box image.Rectangle, ink color.Color) {
	realmspaint.Edge(p.NRGBA, box, ink)
}

func paintFounderDiamond(p *founderPainter, center image.Point, radius int, ink color.Color) {
	realmspaint.Diamond(p.NRGBA, center, radius, ink)
}

func paintFounderRule(p *founderPainter, from, to, y int) {
	realmspaint.Rule(p.NRGBA, from, to, y, p.u)
}
