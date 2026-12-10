package lobby

import (
	"errors"
	"fmt"
	"github.com/pridkett/bbs-common/cells"
	"image"
	"image/color"
	"image/draw"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"golang.org/x/image/font"
)

type operatorField struct {
	Label string
	Value string
	Limit int
}

type operatorForm struct {
	Title         string
	Help          []string
	Fields        []operatorField
	Validate      func([]string) string
	Preview       func([]string) string
	SubmitLabel   string
	DefaultCancel bool
}

type operatorFormInput struct {
	form       operatorForm
	fields     []graphicalFieldInput
	focus      int
	selectAll  bool
	validation string
}

func newOperatorFormInput(form operatorForm) *operatorFormInput {
	if form.SubmitLabel == "" {
		form.SubmitLabel = "Save"
	}
	input := &operatorFormInput{form: form, fields: make([]graphicalFieldInput, len(form.Fields))}
	for i, field := range form.Fields {
		name := []rune(adventureLabel(field.Value))
		input.fields[i] = graphicalFieldInput{name: name, cursor: len(name), limit: field.Limit}
	}
	input.setFocus(0)
	if form.DefaultCancel {
		input.setFocus(len(input.fields) + 1)
	}
	return input
}

func (input *operatorFormInput) setFocus(focus int) {
	input.focus = focus
	input.selectAll = false
	if focus < len(input.fields) {
		field := &input.fields[focus]
		field.cursor = len(field.name)
		input.selectAll = len(field.name) > 0
	}
}

func (input *operatorFormInput) values() []string {
	values := make([]string, len(input.fields))
	for i, field := range input.fields {
		values[i] = strings.TrimSpace(string(field.name))
	}
	return values
}

func (input *operatorFormInput) feedback() string {
	if input.validation != "" {
		return input.validation
	}
	if input.form.Preview != nil {
		return input.form.Preview(input.values())
	}
	return ""
}

func (input *operatorFormInput) activate() (changed, done, saved bool) {
	if input.focus == len(input.fields)+1 {
		return false, true, false
	}
	if input.form.Validate != nil {
		input.validation = input.form.Validate(input.values())
		if input.validation != "" {
			return true, false, false
		}
	}
	return false, true, true
}

func (input *operatorFormInput) key(key door.Key) (changed, done, saved bool) {
	switch key {
	case door.KeyEsc:
		return false, true, false
	case door.KeyEnter:
		return input.activate()
	case door.KeyTab, door.KeyBackTab:
		count := len(input.fields) + 2
		step := 1
		if key == door.KeyBackTab {
			step = count - 1
		}
		input.setFocus((input.focus + step) % count)
		return true, false, false
	}
	if input.focus >= len(input.fields) {
		if key == ' ' {
			return input.activate()
		}
		return false, false, false
	}
	field := &input.fields[input.focus]
	before := string(field.name)
	if input.selectAll {
		switch {
		case key == door.KeyLeft || key == door.KeyRight || key == door.KeyHome || key == door.KeyEnd:
			input.selectAll = false
			if key == door.KeyLeft || key == door.KeyHome {
				field.cursor = 0
			}
			return true, false, false
		case key == door.KeyBackspace || key == door.KeyDelete:
			field.name, field.cursor, input.selectAll, input.validation = field.name[:0], 0, false, ""
			return true, false, false
		case key == 21 || key.IsRune() && unicode.IsPrint(key.Rune()):
			field.name, field.cursor, input.selectAll = field.name[:0], 0, false
		}
	}
	changed, _, _ = field.key(key)
	if string(field.name) != before {
		input.validation = ""
	}
	return changed, false, false
}

func (input *operatorFormInput) click(point image.Point, frame operatorFormFrame) (changed, done, saved bool) {
	for i, button := range frame.buttons {
		if point.In(button) {
			input.setFocus(len(input.fields) + i)
			return input.activate()
		}
	}
	for i, field := range frame.fields {
		if point.In(field) {
			input.setFocus(i)
			return true, false, false
		}
	}
	return false, false, false
}

func editOperatorForm(session *door.Session, backdrop func(image.Point) image.Image, form operatorForm) ([]string, bool, error) {
	input := newOperatorFormInput(form)
	for {
		saved, err := readKittyOperatorForm(session, backdrop, input)
		if !errors.Is(err, screen.ErrUnavailable) {
			return input.values(), saved, err
		}
		saved, grew, err := readTextOperatorForm(session, input)
		if !grew || err != nil {
			return input.values(), saved, err
		}
	}
}

func readKittyOperatorForm(session *door.Session, backdrop func(image.Point) image.Image, input *operatorFormInput) (saved bool, err error) {
	err = screen.WithKitty(menuPort{session}, func(ks *screen.KittyScreen) (err error) {
		canvas := ks.Canvas()
		defer func() { err = errors.Join(err, canvas.Close()) }()
		var drawn screen.CanvasViewport
		var background image.Image
		var projectedError string
		for {
			view := canvas.Viewport()
			if !operatorFormUsable(view.Cells) {
				return screen.ErrUnavailable
			}
			if background == nil || view != drawn {
				background = operatorFormBackdrop(view.Pixels, backdrop)
			}
			projectText := view != drawn || projectedError != input.validation
			frame := paintOperatorForm(view, background, input, projectText)
			if frame.box.Empty() {
				return screen.ErrUnavailable
			}
			if projectText {
				err = paintFounderFrame(session, canvas, view, frame.founderFrame)
			} else {
				// Keep the dashboard intact as Kitty replaces the editable region.
				// Use whole rows to keep the host's patch edge at the viewport edge.
				band := image.Rect(0, frame.box.Min.Y, view.Pixels.X, frame.box.Max.Y)
				err = canvas.Overlay(view, band, func(dst draw.Image) {
					// Patches extend to cell boundaries, so fill the margin too.
					draw.Draw(dst, dst.Bounds(), background, dst.Bounds().Min, draw.Src)
					region := dst.Bounds().Intersect(frame.box)
					draw.Draw(dst, region, frame.Image, region.Min, draw.Src)
				})
			}
			if errors.Is(err, screen.ErrRedraw) {
				continue
			}
			if err != nil {
				return err
			}
			drawn, projectedError = view, input.validation
			var redrawBy time.Time
			for {
				var key door.Key
				if redrawBy.IsZero() {
					key, err = session.GetKey()
				} else if remaining := time.Until(redrawBy); remaining > 0 {
					// Buffered typing only needs one update to the visible form.
					var ready bool
					key, ready, err = session.KeyWithin(remaining)
					if err == nil && !ready {
						break
					}
				} else {
					break
				}
				if err != nil {
					return err
				}
				if key == door.KeyResize || key == screen.Redraw {
					drawn = screen.CanvasViewport{}
					break
				}
				var changed, done, accepted bool
				if col, row, wheel, click := key.Mouse(); click {
					point, valid := view.Point(col, row)
					if valid && wheel == 0 && view == canvas.Viewport() {
						changed, done, accepted = input.click(point, frame)
					}
				} else {
					changed, done, accepted = input.key(key)
				}
				if done {
					saved = accepted
					return nil
				}
				if view != canvas.Viewport() || projectedError != input.validation {
					break
				}
				if changed && redrawBy.IsZero() {
					redrawBy = time.Now().Add(12 * time.Millisecond)
				}
			}
		}
	})
	return saved, err
}

type operatorFormFrame struct {
	founderFrame
	box     image.Rectangle
	fields  []image.Rectangle
	buttons [2]image.Rectangle
}

func operatorFormUsable(cells image.Point) bool {
	return cells.X >= 34 && cells.Y >= 14
}

func operatorFormBackdrop(size image.Point, backdrop func(image.Point) image.Image) image.Image {
	p := newFounderPainter(size)
	defer p.close()
	var picture image.Image
	if backdrop != nil {
		picture = backdrop(size)
	}
	if picture == nil {
		paintFounderBackdrop(p)
	} else {
		draw.Draw(p.NRGBA, p.Bounds(), picture, picture.Bounds().Min, draw.Src)
	}
	p.fill(p.Bounds(), color.NRGBA{8, 14, 22, 129})
	return p.NRGBA
}

func paintOperatorForm(view screen.CanvasViewport, background image.Image, input *operatorFormInput, full bool) operatorFormFrame {
	size := view.Pixels
	p := newFounderPainter(size)
	defer p.close()
	width := min(p.u(602), size.X-p.u(30))
	inset := p.u(19)
	contentWidth := width - 2*inset
	row, fieldHeight, valueHeight := p.u(21), p.u(64), p.u(35)
	if len(input.fields) >= 4 {
		row, fieldHeight, valueHeight = p.u(18), p.u(48), p.u(25)
	}
	intro := wrapAdventureNotes(p, input.form.Help, contentWidth)
	feedbackHeight := 0
	if input.form.Validate != nil || input.form.Preview != nil {
		feedbackHeight = 2 * row
	}
	height := 2*inset + p.u(84) + len(input.fields)*fieldHeight + len(intro)*row + feedbackHeight
	if height > size.Y-p.u(18) {
		return operatorFormFrame{}
	}
	box := image.Rect(0, 0, width, height).Add(image.Pt((size.X-width)/2, (size.Y-height)/2))
	region := box
	if full {
		region = p.Bounds()
	}
	draw.Draw(p.NRGBA, region, background, region.Min, draw.Src)
	paintFounderPanel(p, box)
	in := box.Inset(inset)
	titleBox := image.Rect(in.Min.X, in.Min.Y, in.Max.X, in.Min.Y+p.u(34))
	title := adventureLabel(input.form.Title)
	titleSize := 26
	if font.MeasureString(p.face(titleSize, true), title).Ceil() > titleBox.Dx() {
		titleSize = 22
	}
	p.write(titleBox, title, titleSize, true, founderPaper, false)
	paintFounderRule(p, in.Min.X, in.Max.X, titleBox.Max.Y)
	y := titleBox.Max.Y + p.u(8)
	lines := append([]string{title}, intro...)
	for _, line := range intro {
		p.write(image.Rect(in.Min.X, y, in.Max.X, y+row), line, 15, false, founderMuted, false)
		y += row
	}
	fields := make([]image.Rectangle, len(input.fields))
	for i, field := range input.fields {
		y += p.u(4)
		label := adventureLabel(input.form.Fields[i].Label)
		labelInk := founderPaper
		if i == input.focus {
			labelInk = founderGold
		} else {
			field.focus = 1
		}
		p.write(image.Rect(in.Min.X, y, in.Max.X, y+row), label, 15, true, labelInk, false)
		fields[i] = image.Rect(in.Min.X, y+row, in.Max.X, y+row+valueHeight)
		if i == input.focus && input.selectAll {
			p.panel(fields[i], founderWell, founderGold)
			box := fields[i]
			text := image.Rect(box.Min.X+p.u(7), box.Min.Y+p.u(1), box.Max.X-p.u(7), box.Max.Y-p.u(1))
			value := string(field.name)
			text.Max.X = min(text.Max.X, text.Min.X+font.MeasureString(p.face(21, false), value).Ceil()+p.u(10))
			p.fill(text, founderGold)
			text.Min.X += p.u(3)
			p.write(text, value, 21, false, founderInk, false)
		} else {
			paintGraphicalFieldValue(p, fields[i], field)
		}
		y += fieldHeight - p.u(4)
		lines = append(lines, label+"  "+string(field.name))
	}
	feedback := input.feedback()
	feedbackInk := founderMuted
	if input.validation != "" {
		feedbackInk = color.NRGBA{255, 171, 142, 255}
	}
	if feedback != "" {
		wrapped := wrapAdventureNotes(p, []string{feedback}, contentWidth)
		for i, line := range wrapped[:min(len(wrapped), 2)] {
			top := y + i*row
			p.write(image.Rect(in.Min.X, top, in.Max.X, top+row), line, 15, false, feedbackInk, false)
		}
	}
	if feedbackHeight > 0 {
		lines = append(lines, feedback)
	}
	buttonFocus := max(0, input.focus-len(input.fields)+1)
	buttons := paintGraphicalFieldButtons(p, in, buttonFocus, input.form.SubmitLabel)
	if hintLeft := buttons[1].Max.X + p.u(12); hintLeft < in.Max.X {
		hint := image.Rect(hintLeft, buttons[1].Min.Y, in.Max.X, buttons[1].Max.Y)
		p.write(hint, "Tab to move · Esc to cancel", 13, false, founderMuted, false)
	}
	lines = append(lines, "["+input.form.SubmitLabel+"] [Cancel]  Tab to move. Esc to cancel.")
	return operatorFormFrame{founderFrame: founderFrame{Image: p.NRGBA, text: lines}, box: box, fields: fields, buttons: buttons}
}

func readTextOperatorForm(session *door.Session, input *operatorFormInput) (saved, grew bool, err error) {
	start := session.TerminalProfile()
	if start.Interactive {
		if err := writeOperatorFormText(session, "\x1b[?1049h\x1b[?25l\x1b[?1000h\x1b[?1006h"); err != nil {
			return false, false, err
		}
		defer func() {
			err = errors.Join(err, writeOperatorFormText(session, "\x1b[?1006l\x1b[?1000l\x1b[?1049l\x1b[0m\x1b[?25h"))
		}()
		defer session.WatchResize()()
	}
	for {
		profile := session.TerminalProfile()
		if (profile.Cols > start.Cols || profile.Rows > start.Rows) &&
			operatorFormUsable(image.Pt(profile.Cols, profile.Rows)) && screen.KittyAvailable(menuPort{session}) {
			return false, true, nil
		}
		body, frame := paintTextOperatorForm(profile, input)
		if err := writeOperatorFormText(session, body); err != nil {
			return false, false, err
		}
		for {
			key, err := session.GetKey()
			if err != nil {
				return false, false, err
			}
			if key == door.KeyResize || key == screen.Redraw {
				break
			}
			var changed, done, accepted bool
			if col, row, wheel, click := key.Mouse(); click {
				if wheel == 0 && profile == session.TerminalProfile() {
					changed, done, accepted = input.click(image.Pt(col, row), frame)
				}
			} else {
				changed, done, accepted = input.key(key)
			}
			if done {
				return accepted, false, nil
			}
			if changed {
				break
			}
		}
	}
}

func writeOperatorFormText(session *door.Session, text string) error {
	if _, err := session.Write([]byte(text)); err != nil {
		return err
	}
	return session.Flush()
}

func paintTextOperatorForm(profile door.ScreenProfile, input *operatorFormInput) (string, operatorFormFrame) {
	width, height := 76, 25
	if profile.Cols > 0 {
		width = min(width, max(1, profile.Cols-1))
	}
	if profile.Rows > 0 {
		height = profile.Rows
	}
	var body strings.Builder
	if profile.Interactive {
		body.WriteString("\x1b[0m\x1b[2J")
	}
	line := 1
	write := func(text, style string) {
		if line <= height {
			text = clip(text, width)
			if profile.Interactive {
				fmt.Fprintf(&body, "\x1b[%d;1H%s%s\x1b[0m", line, style, text)
			} else {
				body.WriteString(text + "\r\n")
			}
		}
		line++
	}
	write(adventureLabel(input.form.Title), "\x1b[1m")
	for _, help := range input.form.Help[:min(len(input.form.Help), max(0, height-len(input.fields)-4))] {
		write(adventureLabel(help), "")
	}
	frame := operatorFormFrame{fields: make([]image.Rectangle, len(input.fields))}
	for i, field := range input.fields {
		mark, style := "  ", ""
		value := string(field.name)
		valueWidth := max(1, min(width/2, width-5))
		if input.focus == i {
			mark = "> "
			style = "\x1b[7m"
			if !input.selectAll {
				typed := slices.Concat(field.name[:field.cursor], []rune{'|'}, field.name[field.cursor:])
				value = string(typed[max(0, field.cursor-valueWidth+1):])
			}
		}
		value = clip(value, valueWidth)
		label := clip(adventureLabel(input.form.Fields[i].Label), width-len(mark)-cells.Width(value)-4)
		if line <= height {
			frame.fields[i] = image.Rect(1, line, width+1, line+1)
		}
		write(mark+label+"  ["+value+"]", style)
	}
	if feedback := input.feedback(); feedback != "" && (line < height || input.validation != "") {
		write(adventureLabel(feedback), "\x1b[1m")
	}
	if line <= height {
		submit, cancel := "["+input.form.SubmitLabel+"]", "[Cancel]"
		buttonText := submit + " " + cancel
		cancelCol := len(submit) + 2
		frame.buttons = [2]image.Rectangle{image.Rect(1, line, min(len(submit)+1, width+1), line+1)}
		if width >= cancelCol {
			frame.buttons[1] = image.Rect(cancelCol, line, min(cancelCol+len(cancel), width+1), line+1)
		}
		if profile.Interactive && width >= len(buttonText) && input.focus >= len(input.fields) {
			if input.focus == len(input.fields) {
				fmt.Fprintf(&body, "\x1b[%d;1H\x1b[7m%s\x1b[0m %s", line, submit, cancel)
			} else {
				fmt.Fprintf(&body, "\x1b[%d;1H%s \x1b[7m%s\x1b[0m", line, submit, cancel)
			}
			line++
		} else {
			write(buttonText, "")
		}
	}
	write("Tab to move. Enter selects. Esc cancels.", "")
	return body.String(), frame
}
