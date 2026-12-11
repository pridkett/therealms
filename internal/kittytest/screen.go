// Package kittytest shows door output the way a player's Kitty terminal
// would, using agentterm's emulator, so tests can check composed frames that
// arrive as a full image followed by patches.
package kittytest

import (
	"image"
	"regexp"
	"strings"
	"time"

	"github.com/pridkett/agentterm/kitty"
	"github.com/pridkett/agentterm/render"
	"github.com/pridkett/agentterm/vt"
)

// Screen is an emulated terminal with Kitty graphics.
type Screen struct {
	term  *vt.Terminal
	store *kitty.Store
}

// New opens a terminal of the given size and cell pixels.
func New(cols, rows int, cell image.Point) *Screen {
	s := &Screen{store: kitty.NewStore(kitty.Limits{Bytes: 256 << 20})}
	s.term = vt.New(cols, rows, vt.Options{CellSize: cell, Hooks: vt.Hooks{
		APC:    func(data []byte) { s.store.APC(s.term, data) },
		Scroll: s.store.Scroll,
		Clear:  s.store.Clear,
	}})
	return s
}

// Write feeds program output to the terminal.
func (s *Screen) Write(output string) { s.term.WriteString(output) }

// Image renders the screen with its text and images.
func (s *Screen) Image() *image.RGBA { return s.ImageAt(s.store.Clock()) }

// SetClock sets the clock the terminal plays animations by, so a test can
// render frames at chosen moments.
func (s *Screen) SetClock(now func() time.Time) { s.store.SetClock(now) }

// ImageAt renders the screen as it shows at, with each animation on the
// frame it would be playing then.
func (s *Screen) ImageAt(at time.Time) *image.RGBA {
	snap := s.term.Snapshot()
	layers := s.store.LayersAt(snap.Alt, snap.CellSize, at)
	imgs := make([]render.Image, len(layers))
	for i, l := range layers {
		imgs[i] = render.Image(l)
	}
	return render.Render(snap, imgs, render.Options{})
}

// Errors counts Kitty commands the terminal rejected.
func (s *Screen) Errors() int { return s.store.Errors() }

// Render shows output on a new terminal whose pixel size is size, using 8×16
// cells unless size divides otherwise.
func Render(output string, cols, rows int, size image.Point) *image.RGBA {
	s := New(cols, rows, image.Pt(size.X/cols, size.Y/rows))
	s.Write(output)
	return s.Image()
}

var upload = regexp.MustCompile("\x1b_G[^;\x1b]*m=0[^;\x1b]*;[A-Za-z0-9+/=]*\x1b\\\\")

// Uploaded reports whether output holds a complete Kitty image upload.
func Uploaded(output string) bool { return upload.MatchString(output) }

// UploadEnd returns the index just past the first complete upload, or -1.
func UploadEnd(output string) int {
	at := upload.FindStringIndex(output)
	if at == nil {
		return -1
	}
	return at[1]
}

// Bytes counts the Kitty graphics bytes in output.
func Bytes(output string) int {
	total := 0
	for rest := output; ; {
		start := strings.Index(rest, "\x1b_G")
		if start < 0 {
			return total
		}
		end := strings.Index(rest[start:], "\x1b\\")
		if end < 0 {
			return total + len(rest) - start
		}
		total += end + 2
		rest = rest[start+end+2:]
	}
}

// Text returns the visible screen text, one line per row.
func (s *Screen) Text() string { return s.term.Text() }

// Resize follows a terminal size change.
func (s *Screen) Resize(cols, rows int, cell image.Point) {
	if c, r := s.term.Size(); c != cols || r != rows {
		s.term.Resize(cols, rows)
	}
	if cell.X > 0 && cell.Y > 0 && s.term.CellSize() != cell {
		s.term.SetCellSize(cell)
	}
}
