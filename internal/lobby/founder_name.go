package lobby

import (
	"errors"
	"image"
	"image/color"
	"image/draw"
	"slices"
	"strings"
	"unicode"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/founder"
	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
	"golang.org/x/text/encoding/charmap"
)

const nameLimit = 32

type heroNameInput struct {
	name   []rune
	cursor int
	focus  int // field, save, cancel
}

func (m *heroNameInput) key(key door.Key) (changed, done, accepted bool) {
	switch key {
	case door.KeyEsc:
		return false, true, false
	case door.KeyEnter:
		return false, true, m.focus != 2
	case door.KeyTab, door.KeyBackTab:
		step := 1
		if key == door.KeyBackTab {
			step = 2
		}
		m.focus = (m.focus + step) % 3
		return true, false, false
	case door.KeyLeft:
		m.cursor = max(0, m.cursor-1)
	case door.KeyRight:
		m.cursor = min(len(m.name), m.cursor+1)
	case door.KeyHome:
		m.cursor = 0
	case door.KeyEnd:
		m.cursor = len(m.name)
	case door.KeyBackspace:
		if m.cursor > 0 {
			m.name = slices.Delete(m.name, m.cursor-1, m.cursor)
			m.cursor--
		}
	case door.KeyDelete:
		if m.cursor < len(m.name) {
			m.name = slices.Delete(m.name, m.cursor, m.cursor+1)
		}
	case 21: // Ctrl-U
		m.name, m.cursor = m.name[:0], 0
	default:
		if !key.IsByte() || key < 32 || key == 127 || len(m.name) >= nameLimit {
			return false, false, false
		}
		char := charmap.CodePage437.DecodeByte(byte(key))
		if !unicode.IsGraphic(char) {
			return false, false, false
		}
		m.name = slices.Insert(m.name, m.cursor, char)
		m.cursor++
	}
	m.focus = 0
	return true, false, false
}

func (e *founderEditor) editHeroName(draft founder.Draft) (string, bool, error) {
	name := []rune(draft.Name)
	model := heroNameInput{name: name, cursor: len(name)}
	stats, err := draft.Preview()
	if err != nil {
		return draft.Name, false, err
	}
	portrait, err := sheetPortrait(draft)
	if err != nil {
		return draft.Name, false, err
	}
	var accepted bool
	err = screen.WithKitty(menuPort{e.terminal}, func(ks *screen.KittyScreen) (err error) {
		canvas := ks.Canvas()
		defer func() { err = errors.Join(err, canvas.Close()) }()
		var geometry screen.CanvasViewport
		var backdrop image.Image
		for {
			view := canvas.Viewport()
			if view != geometry {
				geometry = view
				backdrop = paintCharacterSheet(view.Pixels, draft, stats, portrait, 'N', "").Image
			}
			frame, field, buttons := paintHeroName(view.Pixels, backdrop, model)
			if err := paintFounderFrame(e.terminal, canvas, view, frame); errors.Is(err, screen.ErrRedraw) {
				continue
			} else if err != nil {
				return err
			}
			for {
				key, err := e.terminal.GetKey()
				if err != nil {
					return err
				}
				if key == door.KeyResize || key == screen.Redraw || view != canvas.Viewport() {
					break
				}
				if col, row, wheel, click := key.Mouse(); click && wheel == 0 {
					point, ok := view.Point(col, row)
					if !ok {
						continue
					}
					switch {
					case point.In(buttons[0]):
						accepted = true
						return nil
					case point.In(buttons[1]):
						return nil
					case point.In(field):
						model.focus, model.cursor = 0, len(model.name)
					}
					break
				}
				changed, done, save := model.key(key)
				if done {
					accepted = save
					return nil
				}
				if changed {
					break
				}
			}
		}
	})
	updated := strings.TrimSpace(string(model.name))
	return updated, accepted && updated != draft.Name, err
}

func paintHeroName(size image.Point, backdrop image.Image, model heroNameInput) (founderFrame, image.Rectangle, [2]image.Rectangle) {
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
	edge := founderLine
	if model.focus == 0 {
		edge = founderGold
	}
	p.panel(field, founderWell, edge)
	textBox := field.Inset(p.u(9))
	face := p.face(21, false)
	start := 0
	for start < model.cursor && font.MeasureString(face, string(model.name[start:model.cursor])).Ceil() > textBox.Dx()-p.u(5) {
		start++
	}
	metrics := face.Metrics()
	writer := font.Drawer{Dst: p.NRGBA.SubImage(textBox.Intersect(p.Bounds())).(*image.NRGBA), Src: image.NewUniform(founderPaper),
		Face: face, Dot: fixed.P(textBox.Min.X, textBox.Min.Y+(textBox.Dy()-metrics.Height.Ceil())/2+metrics.Ascent.Ceil())}
	writer.DrawString(string(model.name[start:]))
	if model.focus == 0 {
		caret := textBox.Min.X + font.MeasureString(face, string(model.name[start:model.cursor])).Ceil()
		p.fill(image.Rect(caret, textBox.Min.Y+p.u(2), caret+p.u(2), textBox.Max.Y-p.u(2)), founderGold)
	}
	p.write(image.Rect(in.Min.X, field.Max.Y+p.u(5), in.Max.X, field.Max.Y+p.u(25)), "Up to 32 characters   •   Ctrl-U clears the field", 13, false, founderMuted, false)
	var buttons [2]image.Rectangle
	for i, label := range []string{"Save name", "Cancel"} {
		start := in.Min.X + i*p.u(118)
		buttons[i] = image.Rect(start, in.Max.Y-p.u(32), start+p.u(109), in.Max.Y)
		ink, bg := founderPaper, founderWell
		if model.focus == i+1 || (model.focus == 0 && i == 0) {
			ink, bg = founderInk, founderGold
		}
		p.panel(buttons[i], bg, founderLine)
		p.write(buttons[i], label, 15, true, ink, true)
	}
	return founderFrame{Image: p.NRGBA, text: []string{"Hero name: " + string(model.name), "Rename adventurer", "[Save name] [Cancel]"}}, field, buttons
}
