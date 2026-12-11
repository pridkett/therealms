package westgateui

import (
	"image"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/founder"
)

// composedIcon is a figure's battle icon, built from the heroes' parts and
// turned to face the way its pack says.
func composedIcon(actor expedition.Actor, look founder.VisualIdentity) *image.RGBA {
	icon := renderBattleIcon(look)
	dress(icon, actor.Figure, look)
	if actor.Figure != nil && actor.Figure.Faces == "west" {
		icon = mirrored(icon)
	}
	return icon
}

// figureIcon is the composed icon of a person a pack dresses, or nil.
func figureIcon(actor expedition.Actor) *image.RGBA {
	if actor.Figure == nil {
		return nil
	}
	look, ok := battleIdentity(actor)
	if !ok {
		return nil
	}
	return composedIcon(actor, look)
}

func mirrored(src *image.RGBA) *image.RGBA {
	b := src.Bounds()
	out := image.NewRGBA(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			out.SetRGBA(b.Max.X-1-(x-b.Min.X), y, src.RGBAAt(x, y))
		}
	}
	return out
}
