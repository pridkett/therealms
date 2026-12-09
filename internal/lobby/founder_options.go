package lobby

import (
	"errors"
	"fmt"
	"image"
	"strings"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/art"
	imagescale "golang.org/x/image/draw"
)

type founderOptionArt struct{ id, label string }

type founderOptionFact struct{ label, value string }

type founderOption struct {
	label, description string
	art                []founderOptionArt
	facts              []founderOptionFact
}

func (o founderOption) details() []string {
	lines := []string{}
	if o.description != "" {
		lines = append(lines, o.description)
	}
	for _, fact := range o.facts {
		lines = append(lines, fact.label+": "+fact.value)
	}
	return lines
}

func (e *founderEditor) chooseFounderOption(title string, options []founderOption, initial int) (int, error) {
	if len(options) == 0 {
		return -1, nil
	}
	shown := max(initial, 0)
	key, _, err := founderGraphicChoice(e.terminal, door.Key('1'+shown), func(size image.Point, focus door.Key) (founderFrame, error) {
		if focus >= '1' && focus < door.Key('1'+len(options)) {
			shown = int(focus - '1')
		}
		return paintFounderOptions(size, title, options, shown, focus)
	}, nil, nil)
	if errors.Is(err, screen.ErrUnavailable) {
		items := make([]screen.Item, 0, len(options)+1)
		for i, option := range options {
			items = append(items, choice(byte('1'+i), option.label, strings.Join(option.details(), " · ")))
		}
		items = append(items, backChoice("Back"))
		index, err := e.choose(title, "", nil, items, shown)
		if err != nil || index >= len(options) {
			return -1, err
		}
		return index, nil
	}
	if err != nil || key < '1' || key >= door.Key('1'+len(options)) {
		return -1, err
	}
	return int(key - '1'), nil
}

func paintFounderOptions(size image.Point, title string, options []founderOption, shown int, focus door.Key) (founderFrame, error) {
	p := newFounderPainter(size)
	defer p.close()
	paintFounderBackdrop(p)
	pad, gutter := p.u(24), p.u(15)
	p.write(image.Rect(pad, p.u(14), size.X-pad, p.u(64)), title, 36, true, founderPaper, false)
	paintFounderRule(p, pad, size.X-pad, p.u(63))
	content := image.Rect(pad, p.u(77), size.X-pad, size.Y-p.u(43))
	list := image.Rect(content.Min.X, content.Min.Y, content.Min.X+content.Dx()*34/100, content.Max.Y)
	preview := image.Rect(list.Max.X+gutter, content.Min.Y, content.Max.X, content.Max.Y)
	frame := founderFrame{Image: p.NRGBA, text: []string{title}}
	step := min(p.u(54), list.Dy()/(len(options)+1))
	for i := range len(options) + 1 {
		key, label := door.Key('B'), "Back"
		if i < len(options) {
			key, label = door.Key('1'+i), options[i].label
		}
		y := list.Min.Y + i*step
		box := image.Rect(list.Min.X, y, list.Max.X, y+step-p.u(5))
		bg, edge, ink := founderPanel, founderBrass, founderPaper
		if focus == key {
			bg, edge, ink = founderFocus, founderGold, founderGold
		}
		p.panel(box, bg, edge)
		keyBox := image.Rect(box.Min.X+p.u(6), box.Min.Y+p.u(4), box.Min.X+p.u(32), box.Max.Y-p.u(4))
		p.panel(keyBox, founderWell, edge)
		p.write(keyBox, string(rune(key)), 15, true, ink, true)
		labelBox := image.Rect(keyBox.Max.X+p.u(8), box.Min.Y, box.Max.X-p.u(5), box.Max.Y)
		p.write(labelBox, label, 17, true, ink, false)
		frame.controls = append(frame.controls, founderControl{box, key, key})
		frame.order = append(frame.order, key)
		frame.text = append(frame.text, fmt.Sprintf("[%c] %s", key, label))
	}
	current := options[shown]
	if err := paintFounderOption(p, preview, current); err != nil {
		return founderFrame{}, err
	}
	p.write(image.Rect(pad, content.Max.Y+p.u(9), size.X-pad, size.Y-p.u(12)),
		"Hover or use arrows to preview   ·   Enter or click to choose", 14, false, founderMuted, false)
	frame.text = append(frame.text, current.label)
	frame.text = append(frame.text, current.details()...)
	return frame, nil
}

func paintFounderOption(p *founderPainter, preview image.Rectangle, option founderOption) error {
	paintFounderPanel(p, preview)
	inside := preview.Inset(p.u(14))
	heading := image.Rect(inside.Min.X, inside.Min.Y, inside.Max.X, inside.Min.Y+p.u(33))
	p.write(heading, option.label, 26, true, founderGold, false)
	rowHeight := p.u(23)
	factsTop := inside.Max.Y - len(option.facts)*rowHeight
	for i, fact := range option.facts {
		y := factsTop + i*rowHeight
		row := image.Rect(inside.Min.X, y, inside.Max.X, y+rowHeight-p.u(2))
		p.fill(row, founderWell)
		valueX := row.Min.X + row.Dx()*34/100
		p.write(image.Rect(row.Min.X+p.u(7), y, valueX-p.u(4), row.Max.Y), fact.label, 13, true, founderMuted, false)
		p.write(image.Rect(valueX, y, row.Max.X-p.u(5), row.Max.Y), fact.value, 15, false, founderPaper, false)
	}
	artBottom := factsTop - p.u(8)
	if option.description != "" {
		box := image.Rect(inside.Min.X, artBottom-p.u(38), inside.Max.X, artBottom+p.u(2))
		p.paragraph(box, option.description, 14, founderPaper)
		artBottom = box.Min.Y - p.u(3)
	}
	gallery := image.Rect(inside.Min.X, heading.Max.Y+p.u(4), inside.Max.X, artBottom)
	p.fill(gallery, founderWell)
	for i, reference := range option.art {
		img, err := art.FoundingItemReference(reference.id)
		if err != nil {
			return err
		}
		x1 := gallery.Min.X + i*gallery.Dx()/len(option.art)
		x2 := gallery.Min.X + (i+1)*gallery.Dx()/len(option.art)
		tile := image.Rect(x1, gallery.Min.Y, x2, gallery.Max.Y)
		figure := tile.Inset(p.u(6))
		if reference.label != "" {
			figure.Max.Y -= p.u(17)
			p.write(image.Rect(figure.Min.X, figure.Max.Y, figure.Max.X, tile.Max.Y), reference.label, 12, false, founderMuted, true)
		}
		if !figure.Empty() {
			p.illustration(figure, img, imagescale.ApproxBiLinear)
		}
	}
	return nil
}
