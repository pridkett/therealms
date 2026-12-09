package lobby

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"slices"
	"sync"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/art"
	"github.com/pridkett/therealms/internal/founder"
	imagescale "golang.org/x/image/draw"
)

var classDescriptions = map[founder.Class]string{
	founder.Fighter: "Hold the front rank with mail and shield. Choose a sword for steady strikes or an axe for heavier blows.",
	founder.Thief:   "Scout ahead, search for traps and open locks. Strike quickly with a dagger or keep distance with a shortbow.",
	founder.Cleric:  "Keep the company standing with Cure. Carry a mace and shield when the front rank needs support.",
	founder.Wizard:  "Cast Spark at will. Prepare Binding to stop enemies before they reach the company.",
	founder.Ranger:  "Scout the wilds and cover the company with a shortbow. Dexterity sharpens your aim and defense.",
}

var classTints = map[founder.Class]color.NRGBA{
	founder.Fighter: {148, 74, 55, 255}, founder.Thief: {100, 70, 119, 255},
	founder.Cleric: {151, 113, 65, 255}, founder.Wizard: {74, 94, 148, 255}, founder.Ranger: {79, 119, 94, 255},
}

var classIllustrations = func() map[founder.Class]func() (image.Image, error) {
	portraits := make(map[founder.Class]func() (image.Image, error))
	for _, option := range founder.Classes() {
		portraits[option.ID] = sync.OnceValues(func() (image.Image, error) {
			return loadClassIllustration(option.ID)
		})
	}
	return portraits
}()

func loadClassIllustration(class founder.Class) (image.Image, error) {
	img, err := art.ClassReference(string(class))
	if err != nil {
		return nil, err
	}
	rgba, ok := img.(*image.NRGBA)
	if !ok {
		rgba = image.NewNRGBA(img.Bounds())
		draw.Draw(rgba, rgba.Bounds(), img, img.Bounds().Min, draw.Src)
	}
	bounds := opaqueClassBounds(rgba)
	if bounds.Empty() {
		return nil, fmt.Errorf("empty art for %s", class)
	}
	factor := min(1, 560.0/float64(max(bounds.Dx(), bounds.Dy())))
	thumb := image.NewNRGBA(image.Rect(0, 0, int(float64(bounds.Dx())*factor), int(float64(bounds.Dy())*factor)))
	imagescale.ApproxBiLinear.Scale(thumb, thumb.Bounds(), rgba, bounds, draw.Src, nil)
	return thumb, nil
}

func opaqueClassBounds(img *image.NRGBA) image.Rectangle {
	limit := img.Bounds()
	left, top, right, bottom := limit.Max.X, limit.Max.Y, limit.Min.X, limit.Min.Y
	for y := limit.Min.Y; y < limit.Max.Y; y++ {
		index := img.PixOffset(limit.Min.X, y) + 3
		for x := limit.Min.X; x < limit.Max.X; x++ {
			if img.Pix[index] > 0x44 {
				left, top = min(left, x), min(top, y)
				right, bottom = max(right, x+1), y+1
			}
			index += 4
		}
	}
	if left >= right {
		return image.Rectangle{}
	}
	return image.Rect(left, top, right, bottom)
}

func (e *founderEditor) pickClass(active founder.Class) (founder.Class, bool, error) {
	options := founder.Classes()
	initial := slices.IndexFunc(options, func(option founder.ClassOption) bool { return option.ID == active })
	shown := max(0, initial)
	chosen, _, err := founderGraphicChoice(e.terminal, door.Key('1'+shown), func(size image.Point, focus door.Key) (founderFrame, error) {
		if focus >= '1' && focus < door.Key('1'+len(options)) {
			shown = int(focus - '1')
		}
		return paintClassPicker(size, options, shown, focus)
	}, nil, nil)
	if errors.Is(err, screen.ErrUnavailable) {
		var items []screen.Item
		for i, option := range options {
			items = append(items, choice(byte('1'+i), classLabel(option.ID), classStats(option)))
		}
		items = append(items, backChoice("Back"))
		i, err := e.choose("Choose a class", "", nil, items, initial)
		if err != nil || i < 0 || i >= len(options) {
			return "", false, err
		}
		return options[i].ID, true, nil
	}
	if err != nil || chosen < '1' || chosen >= door.Key('1'+len(options)) {
		return "", false, err
	}
	return options[chosen-'1'].ID, true, nil
}

func classStats(option founder.ClassOption) string {
	return fmt.Sprintf("d%d hit die. %d prepared spell slots.", option.HitDie, option.PreparationSlots)
}

func paintClassPicker(size image.Point, options []founder.ClassOption, shown int, focus door.Key) (founderFrame, error) {
	current := options[shown]
	portrait, err := classIllustrations[current.ID]()
	if err != nil {
		return founderFrame{}, err
	}
	p := newFounderPainter(size)
	defer p.close()
	pad, gap := p.u(24), p.u(18)
	body := image.Rect(pad, p.u(84), size.X-pad, size.Y-p.u(42))
	list := image.Rect(body.Min.X, body.Min.Y, body.Min.X+body.Dx()*31/100, body.Max.Y)
	preview := image.Rect(list.Max.X+gap, body.Min.Y, body.Max.X, body.Max.Y)
	p.write(image.Rect(pad, p.u(12), body.Max.X, p.u(30)), "FOUND YOUR COMPANY", 13, true, founderGold, false)
	p.write(image.Rect(pad, p.u(32), body.Max.X, p.u(73)), "Choose a class", 36, true, founderPaper, false)
	p.fill(image.Rect(body.Min.X, p.u(73), body.Max.X, p.u(74)), founderLine)

	frame := founderFrame{Image: p.NRGBA, text: []string{"Choose a class"}}
	step := list.Dy() / (len(options) + 1)
	for i := range len(options) + 1 {
		key, label := door.Key('B'), "Back"
		if i < len(options) {
			key, label = door.Key('1'+i), classLabel(options[i].ID)
		}
		box := image.Rect(list.Min.X, list.Min.Y+i*step, list.Max.X, list.Min.Y+(i+1)*step-p.u(5))
		bg, edge, textInk := founderPanel, founderLine, founderPaper
		if key == focus {
			bg, edge, textInk = founderFocus, founderGold, founderGold
		}
		p.panel(box, bg, edge)
		keyBox := image.Rect(box.Min.X+p.u(7), box.Min.Y+p.u(4), box.Min.X+p.u(34), box.Max.Y-p.u(4))
		p.panel(keyBox, founderWell, edge)
		p.write(keyBox, string(rune(key)), 16, true, textInk, true)
		p.write(image.Rect(keyBox.Max.X+p.u(8), box.Min.Y, box.Max.X-p.u(7), box.Max.Y), label, 20, true, textInk, false)
		frame.controls = append(frame.controls, founderControl{box, key, key})
		frame.order = append(frame.order, key)
		frame.text = append(frame.text, fmt.Sprintf("[%c] %s", key, label))
	}

	accent := classTints[current.ID]
	p.panel(preview, founderPanel, founderLine)
	figure := image.Rect(preview.Min.X+p.u(4), preview.Min.Y+p.u(4), preview.Min.X+preview.Dx()*46/100, preview.Max.Y-p.u(4))
	p.fill(figure, founderWell)
	for ring := 0; ring < 3; ring++ {
		box := figure.Inset(p.u(9 + ring*5))
		if !box.Empty() {
			p.panel(box, founderWell, color.NRGBA{accent.R, accent.G, accent.B, uint8(150 - ring*43)})
		}
	}
	p.illustration(figure.Inset(p.u(21)), portrait, imagescale.ApproxBiLinear)
	copyBox := image.Rect(figure.Max.X+p.u(15), preview.Min.Y+p.u(16), preview.Max.X-p.u(12), preview.Max.Y-p.u(10))
	p.write(image.Rect(copyBox.Min.X, copyBox.Min.Y, copyBox.Max.X, copyBox.Min.Y+p.u(43)), classLabel(current.ID), 32, true, founderGold, false)
	intro := image.Rect(copyBox.Min.X, copyBox.Min.Y+p.u(51), copyBox.Max.X, copyBox.Max.Y-p.u(90))
	p.paragraph(intro, classDescriptions[current.ID], 17, founderPaper)
	for i, metric := range [][2]string{{"HIT DIE", fmt.Sprintf("d%d", current.HitDie)}, {"PREPARED SPELL SLOTS", fmt.Sprint(current.PreparationSlots)}} {
		y := copyBox.Max.Y - p.u(76-i*39)
		row := image.Rect(copyBox.Min.X, y, copyBox.Max.X, y+p.u(35))
		p.fill(row, founderWell)
		p.write(image.Rect(row.Min.X+p.u(8), row.Min.Y, row.Max.X-p.u(46), row.Max.Y), metric[0], 11, true, founderMuted, false)
		p.write(image.Rect(row.Max.X-p.u(48), row.Min.Y, row.Max.X-p.u(5), row.Max.Y), metric[1], 20, true, founderPaper, true)
	}
	p.write(image.Rect(pad, size.Y-p.u(34), size.X-pad, size.Y-p.u(10)), "Hover or use arrows to preview   •   Enter or click to choose", 13, false, founderMuted, false)
	frame.text = append(frame.text, classLabel(current.ID), classDescriptions[current.ID], classStats(current))
	return frame, nil
}
