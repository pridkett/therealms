package lobby

import (
	"fmt"
	"image"
	"image/color"
	"strings"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/town"
	imagescale "golang.org/x/image/draw"
)

type townPreview struct {
	title string
	art   string
	cost  *town.Goods
	paid  bool
	notes []string
}

func chooseTownWorkspace(session *door.Session, menu screen.Menu, stores town.Goods, preview func(screen.Item) townPreview) (int, error) {
	return chooseAdventureWorkspace(session, session.GetKey, menu, nil, func(m *adventureMenu, size image.Point) adventureMenuFrame {
		return paintTownWorkspace(m, size, stores, preview(m.focusedItem()))
	})
}

func paintTownWorkspace(m *adventureMenu, size image.Point, stores town.Goods, preview townPreview) adventureMenuFrame {
	p := newFounderPainter(size)
	defer p.close()
	paintFounderBackdrop(p)
	left, right := p.u(24), size.X-p.u(24)
	titleRight := right
	if m.Subtitle != "" {
		titleRight = left + (right-left)*70/100
		p.write(image.Rect(titleRight+p.u(8), p.u(18), right, p.u(47)), m.Subtitle, 15, false, founderMuted, true)
	}
	p.write(image.Rect(left, p.u(12), titleRight, p.u(52)), adventureLabel(m.Title), 30, true, founderPaper, false)
	storesBox := image.Rect(left, p.u(56), right, p.u(88))
	paintTownResourceBar(p, storesBox, "Town stores", stores, true)
	paintFounderRule(p, left, right, p.u(96))
	top, bottom := p.u(106), size.Y-p.u(35)
	split := left + (right-left)*39/100
	panel := image.Rect(split+p.u(13), top, right, bottom)
	frame := adventureMenuFrame{founderFrame: founderFrame{Image: p.NRGBA}, details: panel}
	count := m.paintRows(p, image.Rect(left, top, split, bottom), &frame, paintTownMenuRow)
	paintFounderPanel(p, panel)
	in := panel.Inset(p.u(11))
	if preview.title != "" {
		p.write(image.Rect(in.Min.X, in.Min.Y, in.Max.X, in.Min.Y+p.u(29)), preview.title, 22, true, founderGold, false)
		in.Min.Y += p.u(32)
	}
	lineHeight := p.u(20)
	lines := wrapAdventureNotes(p, preview.notes, in.Dx())
	costHeight := 0
	if preview.cost != nil {
		costHeight = p.u(29)
	}
	// Keep the subject visible while reserving room for the most important notes.
	artHeight := min(in.Dy()*58/100, in.Dy()-costHeight-min(len(lines), 3)*lineHeight-p.u(8))
	if artHeight >= p.u(56) {
		var picture image.Image
		if preview.art != "" {
			picture = constructionIllustration(preview.art)
		}
		box := image.Rect(in.Min.X, in.Min.Y, in.Max.X, in.Min.Y+artHeight)
		if picture == nil {
			paintAdventureIllustration(p, box, nil)
		} else {
			// Keep the whole building plate readable on wide terminals.
			p.fill(box, founderWell)
			p.illustration(box.Inset(p.u(2)), picture, imagescale.ApproxBiLinear)
			paintFounderEdge(p, box, founderBrass)
		}
		in.Min.Y += artHeight + p.u(6)
	}
	if preview.cost != nil {
		label := "Cost"
		if preview.paid {
			label = "Paid"
		}
		paintTownResourceBar(p, image.Rect(in.Min.X, in.Min.Y, in.Max.X, in.Min.Y+p.u(24)), label, *preview.cost, false)
		in.Min.Y += costHeight
	}
	frame.notes, frame.noteCapacity = len(lines), max(1, in.Dy()/lineHeight)
	m.noteOffset = max(0, min(m.noteOffset, frame.notes-frame.noteCapacity))
	for i, note := range lines[m.noteOffset:min(len(lines), m.noteOffset+frame.noteCapacity)] {
		y := in.Min.Y + i*lineHeight
		p.write(image.Rect(in.Min.X, y, in.Max.X, y+lineHeight), note, 15, false, founderPaper, false)
	}
	footer := "Arrows to browse  ·  Enter or click to choose  ·  Esc to return"
	if frame.notes > frame.noteCapacity {
		footer = "Tab or scroll for details  ·  Enter or click to choose  ·  Esc to return"
	}
	if count < len(m.visible) {
		footer = fmt.Sprintf("%d–%d of %d  ·  %s", m.top+1, m.top+count, len(m.visible), footer)
	}
	p.write(image.Rect(left, bottom+p.u(4), right, size.Y-p.u(8)), footer, 13, false, founderMuted, false)
	frame.text = adventureMenuProjection(m.Menu)
	return frame
}

func paintTownMenuRow(p *founderPainter, box image.Rectangle, item screen.Item, focused bool) {
	var detail string
	if status, label, ok := strings.Cut(item.Label, " · "); ok {
		item.Label, detail = label, status
	}
	paintAdventureMenuRowDetail(p, box, item, focused, detail)
}

type townResource struct {
	label  string
	amount int
	light  color.NRGBA
	shade  color.NRGBA
}

func townResources(g town.Goods) [4]townResource {
	return [4]townResource{
		{"Grain", g.Grain, color.NRGBA{241, 193, 106, 255}, color.NRGBA{152, 109, 56, 255}},
		{"Timber", g.Timber, color.NRGBA{224, 155, 103, 255}, color.NRGBA{126, 69, 48, 255}},
		{"Stone", g.Stone, color.NRGBA{203, 214, 215, 255}, color.NRGBA{110, 128, 136, 255}},
		{"Gold", g.Gold, color.NRGBA{250, 213, 118, 255}, color.NRGBA{174, 112, 44, 255}},
	}
}

func paintTownResourceBar(p *founderPainter, box image.Rectangle, title string, goods town.Goods, showLabels bool) {
	p.panel(box, founderWell, founderBrass)
	labelWidth := p.u(49)
	if showLabels {
		labelWidth = p.u(106)
	}
	p.write(image.Rect(box.Min.X+p.u(9), box.Min.Y, box.Min.X+labelWidth, box.Max.Y), title, 13, true, founderMuted, false)
	x0 := box.Min.X + labelWidth
	resources := townResources(goods)
	count := 0
	for _, resource := range resources {
		if showLabels || resource.amount != 0 {
			count++
		}
	}
	if count == 0 {
		p.write(image.Rect(x0, box.Min.Y, box.Max.X-p.u(9), box.Max.Y), "No supplies required", 13, false, founderPaper, false)
		return
	}
	column := (box.Max.X - x0 - p.u(5)) / count
	for i, resource := range resources {
		if !showLabels && resource.amount == 0 {
			continue
		}
		icon := image.Rect(x0+p.u(5), (box.Min.Y+box.Max.Y-p.u(16))/2, x0+p.u(21), (box.Min.Y+box.Max.Y-p.u(16))/2+p.u(16))
		paintTownResourceIcon(p, icon, i, resource)
		label := fmt.Sprintf("%d", resource.amount)
		if showLabels {
			label = fmt.Sprintf("%s %d", resource.label, resource.amount)
		}
		p.write(image.Rect(icon.Max.X+p.u(4), box.Min.Y, x0+column-p.u(3), box.Max.Y), label, 14, true, founderPaper, false)
		x0 += column
	}
}

func paintTownResourceIcon(p *founderPainter, box image.Rectangle, kind int, resource townResource) {
	mark := func(x0, y0, x1, y1 int, ink color.Color) {
		p.fill(image.Rect(box.Min.X+x0*box.Dx()/16, box.Min.Y+y0*box.Dy()/16,
			box.Min.X+x1*box.Dx()/16, box.Min.Y+y1*box.Dy()/16), ink)
	}
	switch kind {
	case 0:
		mark(7, 3, 9, 16, resource.shade)
		mark(6, 0, 10, 4, resource.light)
		mark(3, 4, 8, 7, resource.light)
		mark(8, 6, 13, 9, resource.light)
		mark(3, 9, 8, 12, resource.light)
	case 1:
		mark(4, 3, 15, 11, resource.shade)
		mark(4, 3, 14, 5, resource.light)
		mark(1, 6, 7, 13, resource.light)
		mark(2, 8, 6, 11, resource.shade)
	case 2:
		mark(4, 3, 12, 14, resource.shade)
		mark(1, 7, 15, 12, resource.shade)
		mark(5, 3, 11, 8, resource.light)
		mark(3, 6, 12, 8, resource.light)
	case 3:
		mark(1, 10, 15, 14, resource.shade)
		mark(3, 9, 13, 11, resource.light)
		mark(3, 4, 14, 9, resource.shade)
		mark(4, 3, 13, 6, resource.light)
	}
}
