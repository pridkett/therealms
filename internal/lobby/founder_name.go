package lobby

import (
	"image"
	"image/color"
	"image/draw"
	"strings"

	"github.com/pridkett/therealms/internal/founder"
)

const nameLimit = 32

func (e *founderEditor) editHeroName(draft founder.Draft) (string, bool, error) {
	name := []rune(draft.Name)
	model := graphicalFieldInput{name: name, cursor: len(name), limit: nameLimit}
	stats, err := draft.Preview()
	if err != nil {
		return draft.Name, false, err
	}
	portrait, err := sheetPortrait(draft)
	if err != nil {
		return draft.Name, false, err
	}
	var backdrop image.Image
	accepted, err := readGraphicalField(e.terminal.Session, &model, image.Point{}, func(size image.Point) (founderFrame, image.Rectangle, [2]image.Rectangle) {
		if backdrop == nil || backdrop.Bounds().Size() != size {
			backdrop = paintCharacterSheet(size, draft, stats, portrait, 'N', "").Image
		}
		return paintHeroName(size, backdrop, model)
	})
	updated := strings.TrimSpace(string(model.name))
	return updated, accepted && updated != draft.Name, err
}

func paintHeroName(size image.Point, backdrop image.Image, model graphicalFieldInput) (founderFrame, image.Rectangle, [2]image.Rectangle) {
	p := newFounderPainter(size)
	defer p.close()
	draw.Draw(p.NRGBA, p.Bounds(), backdrop, backdrop.Bounds().Min, draw.Src)
	p.fill(p.Bounds(), color.NRGBA{10, 18, 24, 178})
	width, height := min(p.u(505), size.X-p.u(24)), p.u(198)
	box := image.Rect(0, 0, width, height).Add(image.Pt((size.X-width)/2, (size.Y-height)/2))
	p.panel(box.Add(image.Pt(p.u(4), p.u(6))), founderInk, founderInk)
	p.panel(box, founderPanel, founderGold)
	in := box.Inset(p.u(17))
	p.write(image.Rect(in.Min.X, in.Min.Y, in.Max.X, in.Min.Y+p.u(35)), "Rename adventurer", 27, true, founderPaper, false)
	field := image.Rect(in.Min.X, in.Min.Y+p.u(45), in.Max.X, in.Min.Y+p.u(94))
	paintGraphicalFieldValue(p, field, model)
	p.write(image.Rect(in.Min.X, field.Max.Y+p.u(5), in.Max.X, field.Max.Y+p.u(25)), "Up to 32 characters   •   Ctrl-U clears the field", 13, false, founderMuted, false)
	buttons := paintGraphicalFieldButtons(p, in, model.focus, "Save name")
	return founderFrame{Image: p.NRGBA, text: []string{"Hero name: " + string(model.name), "Rename adventurer", "[Save name] [Cancel]"}}, field, buttons
}
