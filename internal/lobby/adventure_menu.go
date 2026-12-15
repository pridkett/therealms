package lobby

import (
	"errors"
	"fmt"
	"image"
	"slices"
	"strings"
	"unicode"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/doorsound"
	"golang.org/x/image/font"
)

type adventureArtwork func(screen.Item) image.Image

func chooseAdventure(terminal *door.Session, next func() (door.Key, error), menu screen.Menu) (int, error) {
	return chooseAdventureArt(terminal, next, menu, nil)
}

// chooseAdventureArt keeps selection indices and shortcut behavior compatible
// with screen.Choose, including caller-supplied timed readers.
func chooseAdventureArt(terminal *door.Session, next func() (door.Key, error), menu screen.Menu, art adventureArtwork) (int, error) {
	return chooseAdventureWorkspace(terminal, next, menu, art, (*adventureMenu).paint)
}

func chooseAdventureWorkspace(terminal *door.Session, next func() (door.Key, error), menu screen.Menu, art adventureArtwork,
	paint func(*adventureMenu, image.Point) adventureMenuFrame,
) (int, error) {
	return (menuDisplay{Session: terminal}).workspace(next, menu, art, paint)
}

func (d menuDisplay) chooseAdventure(menu screen.Menu) (int, error) {
	return d.chooseAdventureArt(menu, nil)
}

func (d menuDisplay) chooseAdventureArt(menu screen.Menu, art adventureArtwork) (int, error) {
	return d.workspace(d.GetKey, menu, art, (*adventureMenu).paint)
}

func (terminal menuDisplay) workspace(next func() (door.Key, error), menu screen.Menu, art adventureArtwork, paint func(*adventureMenu, image.Point) adventureMenuFrame) (int, error) {
	state := adventureMenu{Menu: menu, art: art, focused: -1}
	for i, item := range menu.Items {
		if item.Hidden {
			continue
		}
		if i == menu.Default && !item.Disabled {
			state.focused = len(state.visible)
		}
		state.visible = append(state.visible, i)
	}
	selected := -1
	err := terminal.withCanvas(func(canvas *founderCanvas) (err error) {
		for {
			view := canvas.Viewport()
			if view.Cells.X < 44 || view.Cells.Y < 15 {
				return screen.ErrUnavailable
			}
			frame := paint(&state, view.Pixels)
			if err := paintFounderFrame(terminal.Session, canvas, view, frame.founderFrame); errors.Is(err, screen.ErrRedraw) {
				continue
			} else if err != nil {
				return err
			}
			for {
				key, err := next()
				if err != nil {
					return err
				}
				if key == door.KeyResize || key == screen.Redraw || view != canvas.Viewport() {
					canvas.redraw()
					break
				}
				before := state.focused
				index, done, redraw := state.read(key, view, frame)
				switch _, _, hover := key.MouseHover(); {
				case done && index < 0:
					doorsound.Cue("ui-back")
				case done:
					doorsound.Cue("ui-select")
				case state.focused != before && !hover:
					doorsound.Cue("ui-move")
				}
				if done {
					selected = index
					return nil
				}
				if redraw {
					break
				}
			}
		}
	})
	if errors.Is(err, screen.ErrUnavailable) {
		return screen.Choose(menuPort{terminal.Session}, next, menu)
	}
	return selected, err
}

func confirmAdventure(terminal *door.Session, next func() (door.Key, error), title, question string, defaultYes bool) (bool, error) {
	return (menuDisplay{Session: terminal}).confirm(next, title, question, defaultYes)
}

func (d menuDisplay) confirmAdventure(title, question string, defaultYes bool) (bool, error) {
	return d.confirm(d.GetKey, title, question, defaultYes)
}

func (d menuDisplay) confirm(next func() (door.Key, error), title, question string, defaultYes bool) (bool, error) {
	items := []screen.Item{{Key: 'Y', Label: "Yes"}, {Key: 'N', Label: "No"}, {Key: '1', Hidden: true}, {Key: '0', Hidden: true}}
	def := 1
	if defaultYes {
		def = 0
	}
	i, err := d.workspace(next, screen.Menu{Title: title, Info: []string{question}, Items: items, Default: def, Dialog: true, Theme: screen.Amber}, nil, (*adventureMenu).paint)
	return i == 0 || i == 2, err
}

type adventureMenu struct {
	screen.Menu
	art          adventureArtwork
	visible      []int
	focused, top int
	noteOffset   int
	// sectioned menus draw informative rows with no key as section
	// headings and show each row's detail beneath its label.
	sectioned bool
	// extra adds notes to the details panel for the focused item.
	extra func(screen.Item) []string
}

type adventureMenuFrame struct {
	founderFrame
	details                       image.Rectangle
	capacity, notes, noteCapacity int
}

func (m *adventureMenu) read(key door.Key, viewport screen.CanvasViewport, frame adventureMenuFrame) (index int, done, redraw bool) {
	focus, offset := m.focused, m.noteOffset
	if x, y, hover := key.MouseHover(); hover {
		if pt, ok := viewport.Point(x, y); ok {
			if hit, ok := frame.hit(pt); ok {
				m.focused = int(hit.focus)
			}
		}
	} else if x, y, wheel, mouse := key.Mouse(); mouse {
		if pt, ok := viewport.Point(x, y); ok {
			switch {
			case wheel != 0 && pt.In(frame.details):
				m.noteOffset += 3 * wheel
			case wheel != 0:
				m.seek(max(0, focus+wheel), wheel)
			default:
				if hit, ok := frame.hit(pt); ok {
					return m.visible[int(hit.focus)], true, false
				}
			}
		}
	} else {
		if key.IsRune() && key >= ' ' {
			upper := key.Upper()
			for i, item := range m.Items {
				if !item.Disabled && upper == door.Key(item.Key).Upper() {
					return i, true, false
				}
			}
			if strings.ContainsRune(strings.ToUpper(m.CancelKeys), rune(upper)) {
				return -1, true, false
			}
		}
		switch key {
		case door.KeyEsc:
			return -1, true, false
		case door.KeyEnter:
			if focus >= 0 {
				return m.visible[focus], true, false
			}
			return -1, !m.RequireSelection, false
		case door.KeyUp, door.KeyLeft:
			start := focus - 1
			if focus < 0 {
				start = len(m.visible) - 1
			}
			m.seek(start, -1)
		case door.KeyDown, door.KeyRight:
			m.seek(focus+1, 1)
		case door.KeyHome:
			m.seek(0, 1)
		case door.KeyEnd:
			m.seek(len(m.visible)-1, -1)
		case door.KeyPgUp:
			m.movePage(max(0, focus-frame.capacity), -1)
		case door.KeyPgDn:
			m.movePage(min(len(m.visible)-1, focus+frame.capacity), 1)
		case door.KeyTab, door.KeyBackTab:
			if frame.notes > frame.noteCapacity {
				m.noteOffset += frame.noteCapacity
				if key == door.KeyBackTab {
					m.noteOffset = offset - frame.noteCapacity
				} else if offset == frame.notes-frame.noteCapacity {
					m.noteOffset = 0
				}
			}
		}
	}
	if m.focused != focus {
		m.noteOffset = 0
	}
	m.noteOffset = max(0, min(m.noteOffset, frame.notes-frame.noteCapacity))
	return -1, false, focus != m.focused || offset != m.noteOffset
}

func (m *adventureMenu) seek(start, step int) {
	for i := start; i >= 0 && i < len(m.visible); i += step {
		if !m.Items[m.visible[i]].Disabled {
			m.focused = i
			return
		}
	}
}

func (m *adventureMenu) movePage(start, step int) {
	old := m.focused
	m.seek(start, step)
	if m.focused == old {
		m.seek(start, -step)
	}
}

func (m *adventureMenu) paint(size image.Point) adventureMenuFrame {
	p := newFounderPainter(size)
	defer p.close()
	paintFounderBackdrop(p)
	bounds := p.Bounds()
	if m.Dialog {
		bounds = image.Rect(size.X/9, size.Y/8, size.X*8/9, size.Y*7/8)
		paintFounderPanel(p, bounds)
	}
	left, right := bounds.Min.X+p.u(24), bounds.Max.X-p.u(24)
	header := bounds.Min.Y + p.u(13)
	p.write(image.Rect(left, header, right, header+p.u(45)), adventureLabel(m.Title), 33, true, founderPaper, false)
	if m.Subtitle != "" {
		p.write(image.Rect(left, header+p.u(46), right, header+p.u(67)), adventureLabel(m.Subtitle), 14, false, founderMuted, false)
		header += p.u(21)
	}
	divider := header + p.u(53)
	paintFounderRule(p, left, right, divider)
	top, bottom := divider+p.u(10), bounds.Max.Y-p.u(37)
	split := left + (right-left)*39/100
	gutter := p.u(13)
	rowsBox := image.Rect(left, top, split, bottom)
	panelBox := image.Rect(split+gutter, top, right, bottom)
	frame := adventureMenuFrame{founderFrame: founderFrame{Image: p.NRGBA}, details: panelBox}
	var count int
	if m.sectioned {
		count = m.paintSectionRows(p, rowsBox, &frame)
	} else {
		count = m.paintRows(p, rowsBox, &frame, paintAdventureMenuRow)
	}
	focus := m.focusedItem()
	paintFounderPanel(p, panelBox)
	inset := image.Rect(panelBox.Min.X+p.u(14), panelBox.Min.Y+p.u(11), panelBox.Max.X-p.u(14), panelBox.Max.Y-p.u(10))
	heading, notes := m.preview(focus)
	if heading != "" {
		p.write(image.Rect(inset.Min.X, inset.Min.Y, inset.Max.X, inset.Min.Y+p.u(30)), adventureLabel(heading), 22, true, founderGold, false)
		inset.Min.Y += p.u(32)
	}
	lineHeight := p.u(20)
	textLines := wrapAdventureNotes(p, notes, inset.Dx())
	artwork := founderLandscape()
	if m.art != nil {
		if illustration := m.art(focus); illustration != nil {
			artwork = illustration
		}
	}
	free := inset.Dy() - len(textLines)*lineHeight
	artHeight := min(inset.Dy()/2, free-p.u(7))
	if !m.Dialog && artwork != nil && artHeight >= p.u(58) {
		box := image.Rect(inset.Min.X, inset.Min.Y, inset.Max.X, inset.Min.Y+artHeight)
		paintAdventureIllustration(p, box, artwork)
		inset.Min.Y = box.Max.Y + p.u(8)
	}
	frame.notes, frame.noteCapacity = len(textLines), max(1, inset.Dy()/lineHeight)
	m.noteOffset = max(0, min(m.noteOffset, frame.notes-frame.noteCapacity))
	for i, text := range textLines[m.noteOffset:min(frame.notes, m.noteOffset+frame.noteCapacity)] {
		y := inset.Min.Y + i*lineHeight
		p.write(image.Rect(inset.Min.X, y, inset.Max.X, y+lineHeight), text, 15, false, founderPaper, false)
	}
	footer := "Arrows to browse  ·  Enter or click to choose  ·  Esc to return"
	if frame.notes > frame.noteCapacity {
		footer = "Tab or scroll for details  ·  Enter or click to choose  ·  Esc to return"
	}
	if len(m.visible) > frame.capacity {
		footer = fmt.Sprintf("%d–%d of %d  ·  %s", m.top+1, m.top+count, len(m.visible), footer)
	}
	p.write(image.Rect(left, bottom+p.u(6), right, bounds.Max.Y-p.u(9)), footer, 13, false, founderMuted, false)
	frame.text = adventureMenuProjection(m.Menu)
	return frame
}

// preview is the details panel's heading and notes for the focused item. A
// menu that opens with nothing focused (a permanent choice that a stray Enter
// must not make) explains its empty preview instead of leaving it blank.
func (m *adventureMenu) preview(focus screen.Item) (string, []string) {
	notes := adventureMenuNotes(m.Menu, focus)
	if m.extra != nil && m.focused >= 0 {
		more := m.extra(focus)
		notes = append(notes[:min(1, len(notes))], append(more, notes[min(1, len(notes)):]...)...)
	}
	if m.focused < 0 && len(m.visible) > 0 {
		return "Nothing selected", append([]string{unfocusedHint}, notes...)
	}
	return focus.Label, notes
}

const unfocusedHint = "Hover or use the arrows to preview a choice, then press its key, Enter or click to choose."

func (m *adventureMenu) focusedItem() screen.Item {
	if m.focused < 0 {
		return screen.Item{}
	}
	return m.Items[m.visible[m.focused]]
}

func (m *adventureMenu) paintRows(p *founderPainter, rowsBox image.Rectangle, frame *adventureMenuFrame,
	paintRow func(*founderPainter, image.Rectangle, screen.Item, bool),
) int {
	frame.capacity = max(1, rowsBox.Dy()/p.u(44))
	count := min(len(m.visible), frame.capacity)
	rowHeight := min(p.u(52), rowsBox.Dy()/max(1, count))
	if m.focused >= 0 {
		m.top = max(min(m.top, m.focused), m.focused-frame.capacity+1)
	}
	m.top = min(m.top, max(0, len(m.visible)-frame.capacity))
	for visible := m.top; visible < m.top+count; visible++ {
		item := m.Items[m.visible[visible]]
		y := rowsBox.Min.Y + (visible-m.top)*rowHeight
		box := image.Rect(rowsBox.Min.X, y, rowsBox.Max.X, y+rowHeight-p.u(4))
		paintRow(p, box, item, visible == m.focused)
		if !item.Disabled {
			frame.controls = append(frame.controls, founderControl{box: box, focus: door.Key(visible)})
		}
	}
	return count
}

func paintAdventureMenuRow(p *founderPainter, box image.Rectangle, item screen.Item, focused bool) {
	paintAdventureMenuRowDetail(p, box, item, focused, "")
}

func paintAdventureMenuRowDetail(p *founderPainter, box image.Rectangle, item screen.Item, focused bool, detail string) {
	paper, edge, ink := founderPanel, founderLine, founderPaper
	switch {
	case item.Disabled:
		paper, ink = founderWell, founderDim
	case focused:
		paper, edge, ink = founderFocus, founderGold, founderGold
	}
	p.panel(box, paper, edge)
	x := box.Min.X + p.u(8)
	if item.Key >= ' ' && item.Key < 127 {
		badge := image.Rect(x, box.Min.Y+p.u(5), x+p.u(24), box.Max.Y-p.u(5))
		p.panel(badge, founderWell, edge)
		p.write(badge, string(item.Key), 14, true, ink, true)
		x = badge.Max.X + p.u(8)
	}
	caption := image.Rect(x, box.Min.Y, box.Max.X-p.u(5), box.Max.Y)
	if detail != "" {
		caption.Min.Y += p.u(3)
		caption.Max.Y = box.Min.Y + box.Dy()*53/100
		p.write(image.Rect(caption.Min.X, caption.Max.Y, caption.Max.X, box.Max.Y-p.u(3)), detail, 12, false, founderMuted, false)
	}
	p.write(caption, adventureLabel(item.Label), 16, true, ink, false)
}

func adventureMenuNotes(menu screen.Menu, focus screen.Item) []string {
	notes := []string{focus.Detail}
	for _, metric := range menu.Metrics {
		notes = append(notes, metric.Label+" "+metric.Value)
	}
	notes = append(notes, menu.Info...)
	for _, item := range menu.Items {
		if !item.Hidden && item.Disabled && item.Detail != "" {
			notes = append(notes, item.Label+" · "+item.Detail)
		}
	}
	notes = append(notes, menu.Footer)
	return slices.DeleteFunc(notes, func(s string) bool { return strings.TrimSpace(s) == "" })
}

func adventureMenuProjection(menu screen.Menu) []string {
	lines := []string{menu.Title, menu.Subtitle}
	lines = append(lines, adventureMenuNotes(menu, screen.Item{})...)
	for _, item := range menu.Items {
		if !item.Hidden {
			label := item.Label
			if item.Key >= ' ' && item.Key < 127 {
				label = fmt.Sprintf("[%c] %s", item.Key, label)
			}
			lines = append(lines, strings.TrimSpace(label+"  "+item.Detail))
		}
	}
	for i, line := range lines {
		lines[i] = adventureLabel(line)
	}
	return slices.DeleteFunc(lines, func(s string) bool { return strings.TrimSpace(s) == "" })
}

func wrapAdventureNotes(p *founderPainter, notes []string, width int) []string {
	var lines []string
	face := p.face(15, false)
	for _, note := range notes {
		var line string
		for _, word := range strings.Fields(adventureLabel(note)) {
			candidate := strings.TrimSpace(line + " " + word)
			if line != "" && font.MeasureString(face, candidate).Ceil() > width {
				lines = append(lines, line)
				line = word
			} else {
				line = candidate
			}
		}
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

// adventureLabel keeps terminal control characters out of the backing.
func adventureLabel(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, text)
}
