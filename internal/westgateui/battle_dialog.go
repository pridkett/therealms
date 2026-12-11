package westgateui

import (
	"fmt"
	"image"
	"image/color"
	"strings"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/realmspaint"
	"golang.org/x/image/draw"
	"golang.org/x/image/font"
)

const actionKeys = "123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ"

type battleDialog struct {
	screen.Modal
	title               string
	selected, top, rows int
	lines               int
	options             []image.Rectangle
	accept              image.Rectangle
}

func (b *board) dialogOpen() bool {
	return b.menuKind == "actions" || b.menuKind == "report" || b.menuKind == "notice"
}

// showNotice stops play on a moment the player should not miss.
func (b *board) showNotice(title string, lines ...string) {
	if b.menuKind != "" && b.menuKind != "notice" {
		return
	}
	b.notice, b.menuKind, b.dialog.top = append([]string{title}, lines...), "notice", 0
}

// textDialog is the title, lines and button of a report or notice.
func (b *board) textDialog() (string, []string, string) {
	if b.menuKind == "notice" {
		return b.notice[0], b.notice[1:], "Continue"
	}
	menu := resultMenu(b.data)
	return menu.Title, menu.Info, menu.Items[0].Label
}

func (b *board) paintDialog(field image.Image) image.Image {
	g := b.layout.geometry
	img := image.NewRGBA(image.Rectangle{Max: g.Pixels})
	p := dashboardPainter{RGBA: img, faces: make(map[[2]int]font.Face)}
	defer func() {
		for _, face := range p.faces {
			_ = face.Close()
		}
	}()
	if !b.layout.decorated() {
		realmspaint.Backdrop(img, p.u)
		placement := b.layout.panel
		box, _ := g.CellBox(image.Rect(placement.Col, placement.Row, placement.Col+placement.Cols, placement.Row+placement.Rows))
		draw.ApproxBiLinear.Scale(img, box, field, field.Bounds(), draw.Over, nil)
		field = img
	}
	d := &b.dialog
	title, height := d.title, min(10, len(b.menu))*23+100
	report := b.menuKind == "report" || b.menuKind == "notice"
	var lines []string
	next := ""
	if report {
		title, lines, next = b.textDialog()
		height = 290
		if b.menuKind == "notice" {
			height = 220
		}
	}
	d.Modal = screen.NewModal(g.Pixels, image.Pt(p.u(490), p.u(height)), image.Pt(p.u(12), p.u(10)))
	d.PaintBackdrop(img, field, color.NRGBA{A: 155})
	realmspaint.Panel(img, d.Bounds, p.u)
	inner := d.Bounds.Inset(p.u(15))
	header := image.Rect(inner.Min.X, inner.Min.Y, inner.Max.X, inner.Min.Y+p.u(30))
	p.text(header, title, 23, true, battlePaper, false)
	realmspaint.Rule(img, header.Min.X, header.Max.X, header.Max.Y, p.u)
	d.accept = image.Rect(inner.Min.X, inner.Max.Y-p.u(27), inner.Max.X, inner.Max.Y)
	rowHeight := p.u(23)
	start := header.Max.Y + p.u(7)
	d.rows = max(1, (d.accept.Min.Y-start-p.u(3))/rowHeight)
	d.options = d.options[:0]
	if report {
		width := inner.Dx() - p.u(8)
		lines = wrapReport(lines, p.typeface(15, false), width)
		d.lines = len(lines)
		d.top = min(d.top, max(0, d.lines-d.rows))
		for i, line := range lines[d.top:min(d.lines, d.top+d.rows)] {
			y := start + i*rowHeight
			p.text(image.Rect(inner.Min.X, y, inner.Max.X, y+rowHeight), line, 15, false, battlePaper, false)
		}
		realmspaint.Fill(img, d.accept, battleFocus)
		realmspaint.Edge(img, d.accept, battleGold)
		p.text(d.accept, next, 15, true, battleGold, true)
		return img
	}
	d.top = min(d.top, d.selected)
	d.top = max(d.top, d.selected-d.rows+1)
	for i := d.top; i < min(d.top+d.rows, len(b.menu)); i++ {
		y := start + (i-d.top)*rowHeight
		row := image.Rect(inner.Min.X, y, inner.Max.X, y+rowHeight-p.u(2))
		if i == d.selected {
			realmspaint.Fill(img, row, battleFocus)
			realmspaint.Edge(img, row, battleGold)
		}
		label := actionLabel(b.menu[i], b.data)
		if i < len(actionKeys) {
			p.text(image.Rect(row.Min.X, row.Min.Y, row.Min.X+p.u(25), row.Max.Y), actionKeys[i:i+1], 14, true, battleGold, true)
		}
		rowText := image.Rect(row.Min.X+p.u(28), row.Min.Y, row.Max.X, row.Max.Y)
		p.text(rowText, label, 15, i == d.selected, battlePaper, false)
		d.options = append(d.options, row)
	}
	p.text(d.accept, "↑ ↓ Browse   Enter Choose   Esc Close", 12, false, battleMuted, false)
	return img
}

func wrapReport(paragraphs []string, face font.Face, width int) []string {
	var lines []string
	for _, paragraph := range paragraphs {
		line := ""
		for _, word := range strings.Fields(paragraph) {
			next := strings.TrimSpace(line + " " + word)
			if line != "" && font.MeasureString(face, next).Ceil() > width {
				lines = append(lines, line)
				next = word
			}
			line = next
		}
		lines = append(lines, line)
	}
	return lines
}

func (b *board) dialogKey(key door.Key) (bool, error) {
	d := &b.dialog
	if b.menuKind == "report" || b.menuKind == "notice" {
		done := func() (bool, error) {
			if b.menuKind == "notice" {
				b.closeActions()
				return false, nil
			}
			return true, nil
		}
		switch key.Upper() {
		case 'B', 'Q', 'C', ' ', door.KeyEsc, door.KeyEnter:
			return done()
		case door.KeyUp:
			d.top = max(0, d.top-1)
		case door.KeyDown:
			d.top = min(max(0, d.lines-d.rows), d.top+1)
		default:
			if col, row, wheel, click := key.Mouse(); click {
				point, ok := b.placedView.pointer(col, row)
				if ok && wheel == 0 && point.In(d.accept) {
					return done()
				}
				if ok && point.In(d.Bounds) {
					d.top = min(max(0, d.lines-d.rows), max(0, d.top+wheel))
				}
			}
		}
		b.focusDirty = true
		return false, nil
	}
	index := -1
	switch key.Upper() {
	case door.KeyEsc:
		b.closeActions()
		return false, nil
	case door.KeyUp:
		d.selected = max(0, d.selected-1)
	case door.KeyDown:
		d.selected = min(len(b.menu)-1, d.selected+1)
	case door.KeyHome:
		d.selected = 0
	case door.KeyEnd:
		d.selected = len(b.menu) - 1
	case door.KeyPgUp:
		d.selected = max(0, d.selected-d.rows)
	case door.KeyPgDn:
		d.selected = min(len(b.menu)-1, d.selected+d.rows)
	case door.KeyEnter:
		index = d.selected
	default:
		if col, row, wheel, click := key.Mouse(); click {
			if point, ok := b.placedView.pointer(col, row); ok && point.In(d.Bounds) {
				if wheel != 0 {
					d.selected = min(len(b.menu)-1, max(0, d.selected+wheel))
				} else {
					for i, box := range d.options {
						if point.In(box) {
							index = d.top + i
							break
						}
					}
				}
			}
		} else if col, row, hover := key.MouseHover(); hover {
			if point, ok := b.placedView.pointer(col, row); ok {
				for i, box := range d.options {
					if point.In(box) && d.selected != d.top+i {
						d.selected, b.focusDirty = d.top+i, true
						break
					}
				}
			}
			return false, nil
		} else if hotkey := key.Upper(); hotkey >= '1' && hotkey <= 'Z' {
			index = strings.IndexByte(actionKeys, byte(hotkey))
		} else {
			return false, nil
		}
	}
	b.focusDirty = true
	if index < 0 || index >= len(b.menu) {
		return false, nil
	}
	order := b.menu[index]
	b.closeActions()
	return false, b.order(order)
}

func (b *board) closeActions() {
	b.menu, b.menuKind, b.focusDirty = nil, "", true
	if !b.layout.decorated() {
		b.clear()
	}
}

func (b *board) paintDialogText() error {
	cols, rows := b.layout.geometry.Cells.X, b.layout.geometry.Cells.Y
	lines := []string{b.dialog.title}
	if b.menuKind == "report" || b.menuKind == "notice" {
		title, info, next := b.textDialog()
		lines = append(append([]string{title}, info...), next)
	} else {
		for i := b.dialog.top; i < min(len(b.menu), b.dialog.top+b.dialog.rows); i++ {
			label := actionLabel(b.menu[i], b.data)
			if i < len(actionKeys) {
				label = fmt.Sprintf("[%c] %s", actionKeys[i], label)
			}
			lines = append(lines, label)
		}
	}
	// A report's ending reads in full under the board when the rows allow.
	lines = realmspaint.Rows(lines, cols-1, rows)
	for row := range rows {
		line := ""
		if row < len(lines) {
			line = lines[row]
		}
		b.text.Set(1, row+1, line)
	}
	return b.flushText()
}
