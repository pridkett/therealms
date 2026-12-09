// Package lobby presents the game's first connection to its installed world.
package lobby

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"strings"
	"time"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/art"
	"github.com/pridkett/therealms/internal/doorsound"
	"github.com/pridkett/therealms/world"
	"golang.org/x/image/draw"
)

const kittyRequired = "The Realms requires Kitty graphics. Enable graphics on a compatible terminal and try again."
const workerUnavailable = "The Realms world is unavailable. Ask your sysop to check the world worker."

// Run checks the caller's terminal before connecting to the worker.
func Run(ctx context.Context, session *door.Session, client *world.Client, worldID string) error {
	supported, err := session.ProbeKitty()
	if err != nil {
		return normalExit(ctx, err)
	}
	if !supported || !screen.KittyAvailable(session) {
		return notice(session, kittyRequired)
	}

	checkCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	status, err := client.Status(checkCtx, worldID)
	cancel()
	if ctx.Err() != nil {
		return nil
	}
	if err != nil || status.WorldID != worldID {
		return notice(session, workerUnavailable)
	}
	sound := doorsound.New(session)
	for ctx.Err() == nil {
		var action door.Key
		err = screen.WithKitty(session, func(terminal *screen.KittyScreen) error {
			var err error
			action, err = show(ctx, terminal, session, status.WorldID)
			return err
		})
		if err != nil || action == 0 {
			break
		}
		switch action {
		case 'P':
			err = runRulerMenu(ctx, session, client, worldID, sound)
		case 'A':
			err = runAdministration(ctx, session, client, worldID)
		}
		if err != nil {
			break
		}
	}
	if errors.Is(err, screen.ErrUnavailable) {
		return notice(session, kittyRequired)
	}
	return normalExit(ctx, err)
}

func notice(session *door.Session, message string) error {
	if _, err := fmt.Fprintf(session, "\r\n%s\r\n", message); err != nil {
		return err
	}
	return session.Flush()
}

func normalExit(ctx context.Context, err error) error {
	if ctx.Err() != nil || errors.Is(err, door.ErrHangup) || errors.Is(err, door.ErrTimeUp) {
		return nil
	}
	return err
}

type layout struct {
	panel       screen.Placement
	button      image.Rectangle
	playButton  image.Rectangle
	adminButton image.Rectangle
	playLabel   string
	adminLabel  string
	buttonLabel string
	titleRow    int
	statusRow   int
}

func arrange(geometry door.Geometry, operator bool) layout {
	cols, rows := geometry.Cells.X, geometry.Cells.Y
	width := max(0, cols-2)
	artRows := min(25, max(0, rows-5))
	artCols := min(92, width)
	// The rendition is 3:2. Fit it using the geometry that also drives input.
	if artRows > 0 && artCols > 0 {
		cellAspect := float64(geometry.Pixels.Y) * float64(cols) / (float64(rows) * float64(geometry.Pixels.X))
		colsPerArtRow := 1.5 * cellAspect
		artCols = max(1, min(artCols, int(float64(artRows)*colsPerArtRow)))
		artRows = max(1, min(artRows, int(float64(artCols)/colsPerArtRow+0.5)))
	} else {
		artCols, artRows = 0, 0
	}
	top := max(1, (rows-artRows-5)/2+1)
	label := " Enter / Esc: Return to BBS "
	if len(label) > width {
		label = " Exit"
	}
	if len(label) > width {
		label = "Q"
	}
	label = clip(label, width)
	buttonX := center(cols, len(label))
	buttonRow := min(rows, top+artRows+4)
	const ruler = " P: Choose ruler "
	playLabel := clip(ruler, width)
	var adminLabel string
	gap := 0
	if operator && width > 2 {
		gap = 1
		playLabel = clip(ruler, (width-gap)/2)
		admin := " A: Administration "
		if width < len(ruler)+gap+len(admin) {
			admin = " A: Admin "
		}
		adminLabel = clip(admin, width-len(playLabel)-gap)
	}
	playX := center(cols, len(playLabel)+gap+len(adminLabel))
	adminX := playX + len(playLabel) + gap
	playRow := buttonRow - 1
	return layout{
		panel:       screen.Placement{Col: center(cols, artCols), Row: top + 3, Cols: artCols, Rows: artRows},
		button:      image.Rect(buttonX, buttonRow, buttonX+len(label), buttonRow+1),
		buttonLabel: label, titleRow: top, statusRow: top + 1,
		playButton: image.Rect(playX, playRow, playX+len(playLabel), playRow+1), playLabel: playLabel,
		adminButton: image.Rect(adminX, playRow, adminX+len(adminLabel), playRow+1), adminLabel: adminLabel,
	}
}

func clip(text string, width int) string { return text[:min(len(text), max(0, width))] }
func center(cols, width int) int         { return (cols-width)/2 + 1 }

func (l layout) paint(session *door.Session, geometry door.Geometry, worldID string) error {
	cols := geometry.Cells.X
	var output strings.Builder
	output.WriteString("\x1b[0m\x1b[2J")
	line := func(row int, style, text string) {
		text = clip(text, cols-2)
		if text != "" {
			fmt.Fprintf(&output, "\x1b[%d;%dH%s%s\x1b[0m", row, center(cols, len(text)), style, text)
		}
	}
	titleStyle := "\x1b[1m"
	if session.TerminalProfile().Colors >= 1<<24 {
		titleStyle = "\x1b[1;38;2;237;177;99m"
	}
	if l.titleRow < l.button.Min.Y {
		line(l.titleRow, titleStyle, "The Realms")
	}
	if l.statusRow < l.button.Min.Y {
		line(l.statusRow, "", "Connected world  "+worldID)
	}
	if l.playButton.Min.Y > l.statusRow {
		for _, button := range []struct {
			at    image.Point
			label string
		}{{l.playButton.Min, l.playLabel}, {l.adminButton.Min, l.adminLabel}} {
			if button.label != "" {
				fmt.Fprintf(&output, "\x1b[%d;%dH\x1b[7m%s\x1b[0m", button.at.Y, button.at.X, button.label)
			}
		}
	}
	line(l.button.Min.Y, "\x1b[7m", l.buttonLabel)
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
		current := arrange(geometry, operator)
		if placed {
			if err := terminal.Invalidate(picture, 1); err != nil {
				return 0, err
			}
			placed = false
		}
		if err := current.paint(session, geometry, worldID); err != nil {
			return 0, err
		}
		if current.panel.Cols > 0 && current.panel.Rows > 0 {
			if picture == 0 {
				encoded, err := illustration()
				if err != nil {
					return 0, err
				}
				picture, err = terminal.Upload(encoded)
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
			if mouse && wheel == 0 {
				point := image.Pt(x, y)
				if current.playButton.Min.Y > current.statusRow && point.In(current.playButton) {
					return 'P', nil
				}
				if operator && current.adminButton.Min.Y > current.statusRow && point.In(current.adminButton) {
					return 'A', nil
				}
				if point.In(current.button) {
					return 0, nil
				}
			}
		}
	}
	return 0, nil
}

func illustration() ([]byte, error) {
	full, err := png.Decode(art.PumpHouseReference())
	if err != nil {
		return nil, err
	}
	// Keep the in-band transfer small while retaining the full reference for artists.
	thumbnail := image.NewRGBA(image.Rect(0, 0, 324, 216))
	draw.ApproxBiLinear.Scale(thumbnail, thumbnail.Bounds(), full, full.Bounds(), draw.Src, nil)
	var output bytes.Buffer
	if err := png.Encode(&output, thumbnail); err != nil {
		return nil, err
	}
	return output.Bytes(), nil
}
