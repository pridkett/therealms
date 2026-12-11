package lobby

import (
	"image"
	"strings"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
)

// sectionHeading is an informative row that names the group of rows
// below it. ANSI menus show it as a dim caption; Kitty menus draw it as a
// heading with a rule.
func sectionHeading(label string) screen.Item {
	return screen.Item{Label: label, Disabled: true}
}

func isSectionHeading(item screen.Item) bool {
	return item.Disabled && item.Key == 0 && item.Detail == ""
}

// chooseAdventureSections is chooseAdventureArt for a menu grouped by
// section headings, with each row's detail shown under its label and extra
// notes for the focused row in the details panel.
func chooseAdventureSections(terminal *door.Session, next func() (door.Key, error), menu screen.Menu,
	art adventureArtwork, extra func(screen.Item) []string) (int, error) {
	return chooseAdventureWorkspace(terminal, next, menu, art, func(m *adventureMenu, size image.Point) adventureMenuFrame {
		m.sectioned, m.extra = true, extra
		return m.paint(size)
	})
}

// paintSectionRows fits headings and two-line rows into the list, keeping
// the focused row in view along with the heading of its section.
func (m *adventureMenu) paintSectionRows(p *founderPainter, rowsBox image.Rectangle, frame *adventureMenuFrame) int {
	heading, row := p.u(26), p.u(50)
	height := func(i int) int {
		if isSectionHeading(m.Items[m.visible[i]]) {
			return heading
		}
		return row
	}
	span := func(from, to int) int {
		total := 0
		for i := from; i <= to; i++ {
			total += height(i)
		}
		return total
	}
	if m.focused >= 0 {
		m.top = min(m.top, m.focused)
		for m.top < m.focused && span(m.top, m.focused) > rowsBox.Dy() {
			m.top++
		}
		for m.top > 0 && isSectionHeading(m.Items[m.visible[m.top-1]]) && span(m.top-1, m.focused) <= rowsBox.Dy() {
			m.top--
		}
	}
	m.top = max(0, min(m.top, len(m.visible)-1))
	y, count := rowsBox.Min.Y, 0
	for visible := m.top; visible < len(m.visible) && y+height(visible) <= rowsBox.Max.Y; visible++ {
		item := m.Items[m.visible[visible]]
		box := image.Rect(rowsBox.Min.X, y, rowsBox.Max.X, y+height(visible)-p.u(4))
		if isSectionHeading(item) {
			text := image.Rect(box.Min.X+p.u(2), box.Min.Y+p.u(4), box.Max.X, box.Max.Y)
			p.write(text, strings.ToUpper(adventureLabel(item.Label)), 12, true, founderGold, false)
			p.fill(image.Rect(box.Min.X, box.Max.Y-p.u(1), box.Max.X, box.Max.Y), founderLine)
		} else {
			paintAdventureMenuRowDetail(p, box, item, visible == m.focused, item.Detail)
			if !item.Disabled {
				frame.controls = append(frame.controls, founderControl{box: box, focus: door.Key(visible)})
			}
		}
		y += height(visible)
		count++
	}
	frame.capacity = max(1, count)
	return count
}
