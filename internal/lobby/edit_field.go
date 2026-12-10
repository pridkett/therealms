package lobby

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
)

func editField(session *door.Session, title string, help []string, maxLength int) (string, bool, error) {
	title = adventureLabel(title)
	model := graphicalFieldInput{limit: maxLength}
	saved, err := readGraphicalField(session, &model, image.Pt(44, 15), func(size image.Point) (founderFrame, image.Rectangle, [2]image.Rectangle) {
		return paintAdventureField(size, title, help, model)
	})
	value := string(model.name)
	if errors.Is(err, screen.ErrUnavailable) {
		return editTextField(session, title, help, maxLength, value)
	}
	return strings.TrimSpace(value), saved, err
}

type graphicalFieldInput struct {
	name   []rune
	cursor int
	focus  int // field, save, cancel
	limit  int // characters
}

func (m *graphicalFieldInput) key(key door.Key) (changed, done, accepted bool) {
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
		if !key.IsRune() || len(m.name) >= m.limit {
			return false, false, false
		}
		char := key.Rune()
		if !unicode.IsPrint(char) {
			return false, false, false
		}
		m.name = slices.Insert(m.name, m.cursor, char)
		m.cursor++
	}
	m.focus = 0
	return true, false, false
}

func readGraphicalField(session *door.Session, input *graphicalFieldInput, minimum image.Point,
	paint func(image.Point) (founderFrame, image.Rectangle, [2]image.Rectangle),
) (saved bool, err error) {
	err = screen.WithKitty(menuPort{session}, func(ks *screen.KittyScreen) (err error) {
		canvas := ks.Canvas()
		defer func() { err = errors.Join(err, canvas.Close()) }()
		var painted screen.CanvasViewport
		for {
			view := canvas.Viewport()
			if view.Cells.X < minimum.X || view.Cells.Y < minimum.Y {
				return screen.ErrUnavailable
			}
			frame, field, buttons := paint(view.Pixels)
			if frame.Image == nil {
				return screen.ErrUnavailable
			}
			if view != painted {
				err = paintFounderFrame(session, canvas, view, frame)
			} else {
				// Rewriting the backing rows would erase Kitty cells outside this
				// patch in Renegade. Keep typing updates confined to the field art.
				damage := field.Union(buttons[0]).Union(buttons[1])
				err = canvas.Overlay(view, damage, func(dst draw.Image) {
					draw.Draw(dst, dst.Bounds(), frame.Image, dst.Bounds().Min, draw.Src)
				})
			}
			if errors.Is(err, screen.ErrRedraw) {
				continue
			} else if err != nil {
				return err
			}
			painted = view
			var redrawBy time.Time
			for {
				var key door.Key
				var err error
				if redrawBy.IsZero() {
					key, err = session.GetKey()
				} else {
					// Batch buffered typing or a paste into one input overlay.
					remaining := time.Until(redrawBy)
					if remaining <= 0 {
						break
					}
					var ready bool
					key, ready, err = session.KeyWithin(remaining)
					if err == nil && !ready {
						break
					}
				}
				if err != nil {
					return err
				}
				if key == door.KeyResize || key == screen.Redraw || view != canvas.Viewport() {
					painted = screen.CanvasViewport{}
					break
				}
				if col, row, wheel, click := key.Mouse(); click {
					point, valid := view.Point(col, row)
					if !valid || wheel != 0 {
						continue
					}
					switch {
					case point.In(buttons[0]):
						saved = true
						return nil
					case point.In(buttons[1]):
						return nil
					case point.In(field):
						input.focus, input.cursor = 0, len(input.name)
						break
					default:
						continue
					}
					break
				}
				changed, done, accept := input.key(key)
				if done {
					saved = accept
					return nil
				}
				if changed && redrawBy.IsZero() {
					redrawBy = time.Now().Add(12 * time.Millisecond)
				}
			}
		}
	})
	return saved, err
}

func paintAdventureField(size image.Point, title string, help []string, model graphicalFieldInput) (founderFrame, image.Rectangle, [2]image.Rectangle) {
	p := newFounderPainter(size)
	defer p.close()
	width := min(p.u(590), size.X-p.u(26))
	inset := p.u(18)
	rowHeight := p.u(21)
	info := wrapAdventureNotes(p, help, width-2*inset)
	height := p.u(177) + len(info)*rowHeight
	if height > size.Y-p.u(24) {
		// The compact text prompt can scroll help that exceeds the available canvas.
		return founderFrame{}, image.Rectangle{}, [2]image.Rectangle{}
	}
	paintFounderBackdrop(p)
	p.fill(p.Bounds(), color.NRGBA{10, 18, 24, 120})
	box := image.Rect(0, 0, width, height).Add(image.Pt((size.X-width)/2, (size.Y-height)/2))
	paintFounderPanel(p, box)
	in := box.Inset(inset)
	titleBox := image.Rect(in.Min.X, in.Min.Y, in.Max.X, in.Min.Y+p.u(34))
	p.write(titleBox, title, 26, true, founderPaper, false)
	paintFounderRule(p, in.Min.X, in.Max.X, titleBox.Max.Y)
	y := titleBox.Max.Y + p.u(7)
	for _, line := range info {
		p.write(image.Rect(in.Min.X, y, in.Max.X, y+rowHeight), line, 15, false, founderMuted, false)
		y += rowHeight
	}
	field := image.Rect(in.Min.X, y+p.u(6), in.Max.X, y+p.u(48))
	paintGraphicalFieldValue(p, field, model)
	count := fmt.Sprintf("%d / %d", len(model.name), model.limit)
	p.write(image.Rect(in.Max.X-p.u(74), field.Max.Y, in.Max.X, field.Max.Y+p.u(19)), count, 12, false, founderMuted, true)
	buttons := paintGraphicalFieldButtons(p, in, model.focus, "Save")
	text := append([]string{title}, info...)
	text = append(text, "> "+string(model.name), "[Save] [Cancel]")
	return founderFrame{Image: p.NRGBA, text: text}, field, buttons
}

func paintGraphicalFieldValue(p *founderPainter, field image.Rectangle, model graphicalFieldInput) {
	edge := founderLine
	if model.focus == 0 {
		edge = founderGold
	}
	p.panel(field, founderWell, edge)
	face := p.face(21, false)
	metrics := face.Metrics()
	horizontal := p.u(9)
	vertical := min(horizontal, max(0, (field.Dy()-metrics.Height.Ceil())/2))
	textBox := image.Rect(field.Min.X+horizontal, field.Min.Y+vertical, field.Max.X-horizontal, field.Max.Y-vertical)
	start := 0
	for start < model.cursor && font.MeasureString(face, string(model.name[start:model.cursor])).Ceil() > textBox.Dx()-p.u(5) {
		start++
	}
	writer := font.Drawer{Dst: p.NRGBA.SubImage(textBox.Intersect(p.Bounds())).(*image.NRGBA), Src: image.NewUniform(founderPaper),
		Face: face, Dot: fixed.P(textBox.Min.X, textBox.Min.Y+(textBox.Dy()-metrics.Height.Ceil())/2+metrics.Ascent.Ceil())}
	writer.DrawString(string(model.name[start:]))
	if model.focus == 0 {
		caret := textBox.Min.X + font.MeasureString(face, string(model.name[start:model.cursor])).Ceil()
		p.fill(image.Rect(caret, textBox.Min.Y+p.u(2), caret+p.u(2), textBox.Max.Y-p.u(2)), founderGold)
	}
}

func paintGraphicalFieldButtons(p *founderPainter, in image.Rectangle, focus int, saveLabel string) [2]image.Rectangle {
	var buttons [2]image.Rectangle
	for i, label := range []string{saveLabel, "Cancel"} {
		start := in.Min.X + i*p.u(118)
		buttons[i] = image.Rect(start, in.Max.Y-p.u(32), start+p.u(109), in.Max.Y)
		ink, bg := founderPaper, founderWell
		if focus == i+1 || (focus == 0 && i == 0) {
			ink, bg = founderInk, founderGold
		}
		p.panel(buttons[i], bg, founderLine)
		p.write(buttons[i], label, 15, true, ink, true)
	}
	return buttons
}

func editTextField(session *door.Session, title string, help []string, maxLength int, value string) (string, bool, error) {
	prompt := screen.Prompt{
		Title: title, Lines: help, Field: value, Theme: screen.Amber, Editing: true,
		Buttons: []screen.PromptButton{{Label: "Save", Key: door.KeyEnter}, {Label: "Cancel", Key: door.KeyEsc}},
	}
	var saved bool
	err := screen.WithKitty(session, func(terminal *screen.KittyScreen) error {
		for {
			key, err := terminal.Panels().ReadPrompt(session.GetKey, &prompt)
			if err != nil {
				return err
			}
			switch key {
			case door.KeyEnter:
				saved = true
				return nil
			case door.KeyEsc:
				return nil
			case door.KeyBackspace:
				if field := []rune(prompt.Field); len(field) > 0 {
					prompt.Field = string(field[:len(field)-1])
				}
			default:
				if key.IsRune() && unicode.IsPrint(key.Rune()) && utf8.RuneCountInString(prompt.Field) < maxLength {
					prompt.Field += string(key.Rune())
				}
			}
		}
	})
	return strings.TrimSpace(prompt.Field), saved, err
}
