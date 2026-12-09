package westgateui

import (
	"fmt"
	"image"
	"image/color"
	"slices"
	"strings"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/therealms/internal/expedition"
)

func drawRemembered(dst *image.RGBA, at image.Point) {
	edge := color.RGBA{R: 106, G: 137, B: 148, A: 255}
	for n := 2; n < tileSize-2; n++ {
		if n%5 < 3 {
			dst.SetRGBA(at.X+n, at.Y+2, edge)
			dst.SetRGBA(at.X+n, at.Y+tileSize-3, edge)
			dst.SetRGBA(at.X+2, at.Y+n, edge)
			dst.SetRGBA(at.X+tileSize-3, at.Y+n, edge)
		}
	}
}

func (b *board) paintInitiative(col, end, width int) {
	paint := func(row int, text string) {
		b.port.Print(fmt.Sprintf("\x1b[%d;%dH\x1b[K%s", row, col, fit(text, width)))
	}
	names := b.initiativeNames()
	if len(names) > 0 {
		paint(2, "Initiative")
	} else {
		paint(2, "")
	}
	for row := 3; row <= end; row++ {
		label := ""
		if i := row - 3; i < len(names) {
			label = names[i]
		}
		paint(row, label)
	}
}

func (b *board) initiativeNames() []string {
	order := b.data.Initiative
	start := max(0, slices.Index(order, b.data.Active))
	names := make([]string, 0, len(order))
	for offset := range order {
		id := order[(start+offset)%len(order)]
		for _, actor := range b.data.Actors {
			if actor.ID != id {
				continue
			}
			prefix := "  "
			if id == b.data.Active {
				prefix = "> "
			}
			names = append(names, prefix+terminalText(actor.Name))
			break
		}
	}
	return names
}

func (b *board) initiativeStrip() string {
	names := b.initiativeNames()
	if len(names) == 0 {
		return ""
	}
	return "Initiative   " + strings.Join(names, " / ")
}

func (b *board) stepInView(p expedition.Point, key door.Key) expedition.Point {
	forward := headings[0]
	if b.firstPerson {
		forward = headings[b.facing]
	}
	step := forward
	sign := 1
	switch key {
	case door.KeyLeft:
		step, sign = forward.right(), -1
	case door.KeyRight:
		step = forward.right()
	case door.KeyDown:
		sign = -1
	}
	return expedition.Point{
		X: max(1, min(expedition.Width, p.X+sign*int(step.x))),
		Y: max(1, min(expedition.Height, p.Y+sign*int(step.y))),
	}
}
