package lobby

import (
	"context"
	"fmt"
	"image"
	"math"
	"strings"
	"time"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/art"
)

type landingButton struct {
	label  string
	key    door.Key
	bounds image.Rectangle
}

type landingLayout struct {
	panel     screen.Placement
	buttons   []landingButton
	titleRow  int
	statusRow int
}

func arrangeLanding(g door.Geometry, operator bool) landingLayout {
	cols, rows := g.Cells.X, g.Cells.Y
	width := max(0, cols-2)
	controls := landingControls(width, rows, operator)

	var l landingLayout
	if cols >= 24 && rows >= 10 && g.Pixels.X > 0 && g.Pixels.Y > 0 {
		// Fit the 8:5 rendition using the pixel aspect ratio of the caller's cells.
		colsPerRow := 1.6 * float64(g.Pixels.Y) * float64(cols) / (float64(g.Pixels.X) * float64(rows))
		artCols := min(width, 110, int(math.Floor(float64(rows-2)*colsPerRow)))
		artRows := int(math.Round(float64(artCols) / colsPerRow))
		if artCols >= 20 && artRows >= len(controls)+2 {
			top := (rows-artRows)/2 + 1
			l.panel = screen.Placement{Col: center(cols, artCols), Row: top, Cols: artCols, Rows: artRows, Z: -1}
			l.statusRow = top + artRows
		}
	}
	firstButtonRow := l.statusRow - len(controls)
	if l.panel.Cols == 0 {
		top := max(1, (rows-2-len(controls))/2+1)
		l.titleRow = top
		l.statusRow = top + 1
		firstButtonRow = top + 2
	}
	for i, buttons := range controls {
		row := firstButtonRow + i
		if row > rows {
			continue
		}
		buttonX := center(cols, buttonRowWidth(buttons))
		for _, b := range buttons {
			b.bounds = image.Rect(buttonX, row, buttonX+len(b.label), row+1)
			l.buttons = append(l.buttons, b)
			buttonX = b.bounds.Max.X + landingButtonGap
		}
	}
	return l
}

const landingButtonGap = 2

func landingControls(width, rows int, operator bool) [][]landingButton {
	if width < 1 {
		return nil
	}
	keyLabel := func(full, shorter, key string) string {
		if len(full) <= width {
			return full
		}
		if len(shorter) <= width {
			return shorter
		}
		return key
	}
	play := landingButton{label: keyLabel(" P: Choose ruler ", " P: Rulers ", "P"), key: 'P'}
	exit := landingButton{label: keyLabel(" Enter / Esc: Return to BBS ", " Esc: Exit ", "Q"), key: door.KeyEsc}
	destinations := []landingButton{play}
	var admin landingButton
	if operator {
		admin = landingButton{label: keyLabel(" A: Administration ", " A: Admin ", "A"), key: 'A'}
		destinations = append(destinations, admin)
	}
	all := append(destinations, exit)
	if buttonRowWidth(all) <= width {
		return [][]landingButton{all}
	}
	if operator && buttonRowWidth(destinations) > width && rows >= 5 {
		return [][]landingButton{{play}, {admin}, {exit}}
	}
	if buttonRowWidth(destinations) > width {
		destinations = []landingButton{play}
	}
	return [][]landingButton{destinations, {exit}}
}

func buttonRowWidth(buttons []landingButton) int {
	width := (len(buttons) - 1) * landingButtonGap
	for _, b := range buttons {
		width += len(b.label)
	}
	return width
}

func (l landingLayout) paint(session *door.Session, geometry door.Geometry, worldID string) error {
	cols, rows := geometry.Cells.X, geometry.Cells.Y
	var output strings.Builder
	output.WriteString("\x1b[0m\x1b[2J")
	line := func(row int, style, label string) {
		label = clip(label, cols-2)
		if row > 0 && row <= rows && label != "" {
			fmt.Fprintf(&output, "\x1b[%d;%dH%s%s\x1b[0m", row, center(cols, len(label)), style, label)
		}
	}
	titleStyle, statusStyle := "\x1b[1m", ""
	primaryStyle, otherStyle := "\x1b[1;7m", "\x1b[7m"
	if session.TerminalProfile().Colors >= 1<<24 {
		titleStyle, statusStyle = "\x1b[1;38;2;246;212;145m", "\x1b[38;2;195;179;160m"
		primaryStyle = "\x1b[1;38;2;35;23;18;48;2;246;212;145m"
		otherStyle = "\x1b[1;38;2;255;237;200;48;2;45;32;38m"
	}
	line(l.titleRow, titleStyle, "The Realms")
	line(l.statusRow, statusStyle, "Connected world  "+worldID)
	for _, b := range l.buttons {
		style := otherStyle
		if b.key == 'P' {
			style = primaryStyle
		}
		fmt.Fprintf(&output, "\x1b[%d;%dH%s%s\x1b[0m", b.bounds.Min.Y, b.bounds.Min.X, style, b.label)
	}
	if _, err := session.Write([]byte(output.String())); err != nil {
		return err
	}
	return session.Flush()
}

func show(ctx context.Context, terminal *screen.KittyScreen, session *door.Session, worldID string) (door.Key, error) {
	operator := operatorAllowed(session.Ctx)
	var picture screen.ImageID
	var placed bool
	for ctx.Err() == nil {
		geometry := session.Geometry()
		current := arrangeLanding(geometry, operator)
		if placed {
			if err := terminal.Invalidate(picture, 1); err != nil {
				return 0, err
			}
			placed = false
		}
		if err := current.paint(session, geometry, worldID); err != nil {
			return 0, err
		}
		if current.panel.Cols > 0 {
			if picture == 0 {
				var err error
				picture, err = terminal.Upload(art.LandingScene())
				if err != nil {
					return 0, err
				}
			}
			// A font or window change can occur while the initial image uploads.
			if session.Geometry() != geometry {
				continue
			}
			if err := terminal.Place(picture, 1, current.panel); err != nil {
				if session.Geometry() != geometry {
					continue
				}
				return 0, err
			}
			placed = true
		}

		for ctx.Err() == nil {
			key, ok, err := session.KeyWithin(100 * time.Millisecond)
			if err != nil {
				return 0, err
			}
			if !ok {
				continue
			}
			switch key.Upper() {
			case 'P':
				return 'P', nil
			case 'A':
				if operator {
					return 'A', nil
				}
			case door.KeyEnter, door.KeyEsc, 'Q':
				return 0, nil
			}
			if key == door.KeyResize || key == screen.Redraw || key == 12 || session.Geometry() != geometry {
				break
			}
			x, y, wheel, mouse := key.Mouse()
			if !mouse || wheel != 0 {
				continue
			}
			for _, b := range current.buttons {
				if image.Pt(x, y).In(b.bounds) {
					if b.key == door.KeyEsc {
						return 0, nil
					}
					return b.key, nil
				}
			}
		}
	}
	return 0, nil
}
