package lobby

import (
	"errors"
	"fmt"
	"image"
	"image/draw"
	"slices"
	"strconv"
	"strings"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/world"
)

func chooseRulerPage(session *door.Session, rulers []world.Ruler, items []screen.Item, page int, message, realmName string) (int, error) {
	selected, focus, preview := -1, 0, 0
	if len(rulers) == 0 {
		preview = -1
	}
	err := screen.WithKitty(session, func(terminal *screen.KittyScreen) error {
		canvas := terminal.Canvas()
		pictures := make(map[int]image.Image, len(rulers)+1)
		previewArt := func() (*world.Ruler, image.Image, error) {
			var ruler *world.Ruler
			if preview >= 0 {
				ruler = &rulers[preview]
			}
			picture := pictures[preview]
			if picture == nil {
				var err error
				picture, err = rulerIllustration(ruler)
				if err != nil {
					return nil, nil, err
				}
				pictures[preview] = picture
			}
			return ruler, picture, nil
		}
		var current screen.CanvasViewport
		var view rulerPickerLayout
		var base image.Image
		var damage image.Rectangle
		paintedFocus, paintedPreview := -1, -1
		for {
			viewport := canvas.Viewport()
			if viewport != current {
				view = layoutRulerPicker(viewport, len(rulers), len(items))
				if err := paintRulerText(session, view, rulers, items, preview, page, message, realmName, true); err != nil {
					return err
				}
				base = paintRulerBase(view, items, page, message, realmName)
				frame := base
				damage = image.Rectangle{}
				if view.usable {
					ruler, picture, err := previewArt()
					if err != nil {
						return err
					}
					composed := image.NewNRGBA(view.canvas)
					draw.Draw(composed, composed.Bounds(), base, image.Point{}, draw.Src)
					paintRulerAction(composed, view, focus, items[focus], true)
					paintRulerPreview(composed, view, ruler, picture)
					frame = composed
					damage = view.actions[focus].Union(view.preview)
				}
				if err := canvas.Paint(viewport, frame); errors.Is(err, screen.ErrRedraw) {
					continue
				} else if err != nil {
					return err
				}
				current, paintedFocus, paintedPreview = viewport, focus, preview
			}
			if view.usable && (focus != paintedFocus || preview != paintedPreview) {
				ruler, picture, err := previewArt()
				if err != nil {
					return err
				}
				if preview != paintedPreview {
					if err := paintRulerText(session, view, rulers, items, preview, page, message, realmName, false); err != nil {
						return err
					}
				}
				damage = damage.Union(view.actions[focus]).Union(view.preview)
				err = canvas.Overlay(viewport, damage, func(dst draw.Image) {
					// Restore the previous hot spot before drawing its replacement.
					draw.Draw(dst, dst.Bounds(), base, dst.Bounds().Min, draw.Src)
					paintRulerAction(dst, view, focus, items[focus], true)
					paintRulerPreview(dst, view, ruler, picture)
				})
				if errors.Is(err, screen.ErrRedraw) {
					current = screen.CanvasViewport{}
					continue
				}
				if err != nil {
					return err
				}
				paintedFocus, paintedPreview = focus, preview
			}

			key, err := session.GetKey()
			if err != nil {
				return err
			}
			if key == door.KeyEsc || key.Upper() == 'B' {
				return nil
			}
			if key == door.KeyResize || key == screen.Redraw || key == 12 || canvas.Viewport() != viewport {
				current = screen.CanvasViewport{}
				continue
			}
			if !view.usable {
				if key.Upper() == 'Q' {
					selected = slices.IndexFunc(items, func(item screen.Item) bool { return item.Key == 'Q' })
					return nil
				}
				continue
			}
			next, open := rulerPickerInput(view, focus, key, items)
			if open {
				selected = next
				return nil
			}
			focus = next
			if focus < len(rulers) {
				preview = focus
			}
		}
	})
	return selected, err
}

func rulerPickerInput(view rulerPickerLayout, focus int, key door.Key, items []screen.Item) (int, bool) {
	controls := func(col, row int) int {
		point, valid := view.viewport.Point(col, row)
		if !valid {
			return -1
		}
		return slices.IndexFunc(view.actions, func(box image.Rectangle) bool { return point.In(box) })
	}
	if col, row, hover := key.MouseHover(); hover {
		if next := controls(col, row); next >= 0 {
			return next, false
		}
		return focus, false
	}
	if col, row, wheel, click := key.Mouse(); click {
		if wheel != 0 {
			return min(len(items)-1, max(0, focus+wheel)), false
		}
		if next := controls(col, row); next >= 0 {
			return next, true
		}
		return focus, false
	}
	switch key {
	case door.KeyDown, door.KeyRight, door.KeyTab:
		return (focus + 1) % len(items), false
	case door.KeyUp, door.KeyLeft, door.KeyBackTab:
		return (focus + len(items) - 1) % len(items), false
	case door.KeyHome:
		return 0, false
	case door.KeyEnd:
		return len(items) - 1, false
	case door.KeyEnter:
		return focus, true
	case door.KeyPgDn:
		key = 'N'
	case door.KeyPgUp:
		key = 'P'
	}
	if key.IsByte() {
		if next := slices.IndexFunc(items, func(item screen.Item) bool { return door.Key(item.Key) == key.Upper() }); next >= 0 {
			return next, true
		}
	}
	return focus, false
}

type rulerCard struct{ name, settlement, count, levels string }

func summarizeRuler(ruler *world.Ruler) rulerCard {
	if ruler == nil {
		return rulerCard{name: "Create a ruler to begin"}
	}
	card := rulerCard{name: ruler.Name, settlement: "No settlement", count: "0 heroes"}
	if ruler.Preview == nil {
		return rulerCard{name: ruler.Name, settlement: "Company preview unavailable"}
	}
	if town := ruler.Preview.Settlement; town != nil {
		card.settlement = town.Name
	}
	if ruler.Preview.Exiled {
		card.settlement = "Court in exile · " + card.settlement
	}
	levels := ruler.Preview.HeroLevels
	card.count = fmt.Sprintf("%d heroes", len(levels))
	if len(levels) == 1 {
		card.count = "1 hero"
	}
	if ruler.Occupied {
		card.count += " · Active controller"
	}
	if len(levels) != 0 {
		numbers := make([]string, len(levels))
		for i, level := range levels {
			numbers[i] = strconv.Itoa(level)
		}
		card.levels = strings.Join(numbers, ", ")
	}
	return card
}

// Keep a readable text backing for terminal scrollback and host integrations.
// The visible Kitty frame follows the same choice order and focused ruler.
func paintRulerText(session *door.Session, view rulerPickerLayout, rulers []world.Ruler, items []screen.Item,
	preview, page int, message, realmName string, full bool) error {
	cols, rows := view.viewport.Cells.X, view.viewport.Cells.Y
	if cols < 2 || rows < 1 {
		return nil
	}
	var out strings.Builder
	line := func(col, row, width int, value string) {
		if row <= rows {
			fmt.Fprintf(&out, "\x1b[%d;%dH%s", row, col, clip(value, width))
		}
	}
	if full {
		out.WriteString("\x1b[0m\x1b[2J")
		line(2, 1, cols-2, "Your rulers")
		if !view.usable {
			line(2, 2, cols-2, "Resize to browse. Q returns to BBS.")
		} else {
			line(2, 2, cols-2, terminalText(rulerPageLabel(page, realmName)))
			for i, item := range items {
				line(2, i+4, cols/2-3, terminalText(fmt.Sprintf("[%c] %s", item.Key, item.Label)))
			}
			if message != "" {
				line(2, rows-1, cols-2, terminalText(message))
			}
			line(2, rows, cols-2, "Q: Return to BBS   Arrows to browse   Enter or click to choose")
		}
	}
	if view.usable {
		var ruler *world.Ruler
		if preview >= 0 {
			ruler = &rulers[preview]
		}
		card := summarizeRuler(ruler)
		// Printing a terminal cell can discard its Kitty image tile. Keep
		// these cells wholly within the preview patch painted immediately after.
		pixels := view.viewport.Pixels
		col := (view.preview.Min.X*cols+pixels.X-1)/pixels.X + 1
		row := (view.preview.Min.Y*rows+pixels.Y-1)/pixels.Y + 1
		width := view.preview.Max.X*cols/pixels.X - col + 1
		for i, entry := range []string{card.name, card.settlement, card.count, card.levels} {
			if i == 3 && entry != "" {
				entry = "Hero levels: " + entry
			}
			value := clip(terminalText(entry), width)
			line(col, row+i, width, value+strings.Repeat(" ", width-len(value)))
		}
	}
	if _, err := session.Write([]byte(out.String())); err != nil {
		return err
	}
	return session.Flush()
}
