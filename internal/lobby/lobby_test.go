package lobby

import (
	"context"
	"encoding/json"
	"fmt"
	"image"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/creack/pty"
	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/kittytest"
	"github.com/pridkett/therealms/world"
)

const firstLandingFrame = "\x1b_Ga=T,"

func TestHostedTitleFillsTerminalAndContinuesByMouse(t *testing.T) {
	t.Setenv("RENEGADE_CONTEXT_JSON", `{"version":1,"board_id":"board","player_id":42,"alias":"Keeper","operator":true,"kitty_graphics":true}`)
	client, calls := testWorld(t, emptyRulerList)
	term := openTerminal(t, client)

	first := term.waitFor(t, 0, "c=80,r=24,z=10")
	if !strings.Contains(first, "Connected world  westgate") ||
		!strings.Contains(first, "Continue") ||
		strings.Contains(first, "Return to BBS") ||
		!strings.Contains(first, "A  Administration") {
		t.Fatal("title did not fill the terminal with a Kitty image and a Continue action")
	}
	if err := pty.Setsize(term.master, &pty.Winsize{Cols: 44, Rows: 16, X: 352, Y: 256}); err != nil {
		t.Fatal(err)
	}
	second := term.waitFor(t, len(first), "c=44,r=16,z=10")
	term.send(t, "\x1b[<0;22;8M")
	rulers := term.waitFor(t, len(second), "[Q] Return to BBS")
	layout := layoutRulerPicker(screen.CanvasViewport{Cells: image.Pt(44, 16), Pixels: image.Pt(352, 256)}, 0, 3)
	exit := layout.actions[2].Min.Add(layout.actions[2].Size().Div(2))
	term.send(t, fmt.Sprintf("\x1b[<0;%d;%dM", exit.X/8+1, exit.Y/16+1))
	final := term.waitFor(t, len(rulers), "\x1b[?25h")
	term.waitExit(t)
	if !strings.Contains(final[len(rulers):], "\x1b[?1006l") ||
		!strings.Contains(final[len(rulers):], "\x1b[?1049l") {
		t.Fatal("exiting from the ruler picker did not restore the terminal")
	}
	if calls.Load() != 1 {
		t.Fatalf("world status calls = %d; want 1", calls.Load())
	}
}

func TestHostedTitleAutomaticallyContinuesForRegularPlayers(t *testing.T) {
	t.Setenv("RENEGADE_CONTEXT_JSON", `{"version":1,"board_id":"board","player_id":42,"alias":"Keeper","kitty_graphics":true}`)
	client, _ := testWorld(t, emptyRulerList)
	term := openTerminal(t, client)
	landing := term.waitFor(t, 0, firstLandingFrame)
	picker := term.waitFor(t, len(landing), "[Q] Return to BBS")
	if strings.Contains(picker[len(landing):], "Back to title") {
		t.Fatal("regular player's picker linked back to the automatic splash")
	}
	term.send(t, "\x1b")
	final := term.waitFor(t, len(picker), "\x1b[?25h")
	term.waitExit(t)
	if strings.Contains(final[len(picker):], "Connected world") {
		t.Fatal("leaving the ruler picker reopened the title")
	}
}

func TestStandaloneDoorProbesAndAdvancesByKeyboard(t *testing.T) {
	t.Setenv("RENEGADE_CONTEXT_JSON", "")
	if err := os.Unsetenv("RENEGADE_CONTEXT_JSON"); err != nil {
		t.Fatal(err)
	}
	client, calls := testWorld(t, emptyRulerList)
	term := openTerminal(t, client)

	query := term.waitFor(t, 0, ";AAAA\x1b\\")
	id := regexp.MustCompile("\x1b_Gi=([0-9]+),").FindStringSubmatch(query)
	if len(id) != 2 || calls.Load() != 0 {
		t.Fatal("the world was contacted before a valid Kitty probe")
	}
	term.send(t, "\x1b_Gi="+id[1]+";OK\x1b\\")
	initial := term.waitFor(t, len(query), firstLandingFrame)
	term.send(t, "\r")
	rulers := term.waitFor(t, len(initial), "[Q] Return to BBS")
	term.send(t, "Q")
	term.waitFor(t, len(rulers), "\x1b[?25h")
	term.waitExit(t)
	if calls.Load() != 1 {
		t.Fatalf("world calls = %d; want 1", calls.Load())
	}
}

func TestHostedDoorAnyKeyAdvancesAndRulerQReturnsToBBS(t *testing.T) {
	t.Setenv("RENEGADE_CONTEXT_JSON", `{"version":1,"board_id":"board","player_id":42,"alias":"Keeper","kitty_graphics":true}`)
	for _, input := range []struct{ name, keys string }{
		{"punctuation", "?"},
		{"enter", "\r"},
		{"escape", "\x1b"},
		{"q", "q"},
		{"arrow", "\x1b[C"},
	} {
		t.Run(input.name, func(t *testing.T) {
			client, _ := testWorld(t, emptyRulerList)
			term := openTerminal(t, client)
			landing := term.waitFor(t, 0, firstLandingFrame)
			term.send(t, input.keys)
			rulers := term.waitFor(t, len(landing), "[Q] Return to BBS")
			term.send(t, "Q")
			term.waitFor(t, len(rulers), "\x1b[?25h")
			term.waitExit(t)
		})
	}
}

func TestHostedDoorPointerMotionAndFocusReportsStayOnTitle(t *testing.T) {
	t.Setenv("RENEGADE_CONTEXT_JSON", `{"version":1,"board_id":"board","player_id":42,"alias":"Keeper","operator":true,"kitty_graphics":true}`)
	var rulerRequests atomic.Int32
	client, _ := testWorld(t, func(mux *http.ServeMux) {
		mux.HandleFunc("POST /v1/rulers/list", func(w http.ResponseWriter, _ *http.Request) {
			rulerRequests.Add(1)
			_ = json.NewEncoder(w).Encode(world.RulerPage{})
		})
	})
	term := openTerminal(t, client)
	landing := term.waitFor(t, 0, "A  Administration")
	const pointerReports = "\x1b[<35;40;18M" + // Hover
		"\x1b[<32;40;18M" + // Drag
		"\x1b[<0;40;18m" + // Release
		"\x1b[<64;40;18M" // Wheel
	term.send(t, pointerReports+"\x1b[I\x1b[O")
	time.Sleep(150 * time.Millisecond)
	if count := rulerRequests.Load(); count != 0 {
		t.Fatalf("terminal reports opened the ruler picker in %d requests", count)
	}
	term.send(t, "P")
	term.waitFor(t, len(landing), "[Q] Return to BBS")
	term.send(t, "Q")
	term.waitExit(t)
}

func emptyRulerList(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/rulers/list", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(world.RulerPage{})
	})
}

func TestUnsupportedHostedDoorNeverContactsWorld(t *testing.T) {
	t.Setenv("RENEGADE_CONTEXT_JSON", `{"version":1,"alias":"Westgate Keeper","kitty_graphics":false,"audio":{"profile":"tap-clips-1","formats":["ogg/opus"]}}`)
	client, calls := testWorld(t)
	term := openTerminal(t, client)
	output := term.waitFor(t, 0, kittyRequired)
	term.waitExit(t)
	if calls.Load() != 0 || strings.Contains(output, "\x1b") {
		t.Fatal("unsupported callers should get a plain notice without a probe or world request")
	}
}

func testWorld(t *testing.T, routes ...func(*http.ServeMux)) (*world.Client, *atomic.Int32) {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "rlmd-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "worker.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/status", func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Query().Get("world_id") != "westgate" {
			t.Error("worker request omitted the world ID")
		}
		_ = json.NewEncoder(w).Encode(world.Status{WorldID: "westgate", SchemaVersion: 1})
	})
	for _, add := range routes {
		add(mux)
	}
	server := &http.Server{Handler: mux}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	client := world.NewClient(socket)
	t.Cleanup(client.Close)
	return client, &calls
}

type terminalHarness struct {
	master *os.File
	chunks chan string
	output strings.Builder
	screen *kittytest.Screen
	done   chan struct{}
	err    error
}

func openTerminal(t *testing.T, client *world.Client) *terminalHarness {
	t.Helper()
	return openLobbyTerminal(t, func(ctx context.Context, session *door.Session) error {
		return Run(ctx, session, client, "westgate")
	})
}

func openLobbyTerminal(t *testing.T, run func(context.Context, *door.Session) error) *terminalHarness {
	t.Helper()
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("RENEGADE_CONTEXT", "")
	t.Setenv("RENEGADE_KITTY_GRAPHICS", "")
	if err := os.Unsetenv("RENEGADE_KITTY_GRAPHICS"); err != nil {
		t.Fatal(err)
	}
	master, slave, err := pty.Open()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = slave.Close()
		_ = master.Close()
	})
	if err := pty.Setsize(master, &pty.Winsize{Cols: 80, Rows: 24, X: 640, Y: 384}); err != nil {
		t.Fatal(err)
	}
	launch, err := door.LoadContext()
	if err != nil {
		t.Fatal(err)
	}
	session, err := door.Open(launch, slave, slave, door.Options{})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	h := &terminalHarness{master: master, chunks: make(chan string, 16), done: make(chan struct{})}
	t.Cleanup(func() {
		cancel()
		_ = slave.Close()
		_ = master.Close()
		timer := time.NewTimer(2 * time.Second)
		defer timer.Stop()
		select {
		case <-h.done:
		case <-timer.C:
			t.Error("hosted door did not close after its PTY was released")
		}
	})
	go func() {
		defer close(h.chunks)
		var buf [8192]byte
		for {
			n, err := master.Read(buf[:])
			if n > 0 {
				select {
				case h.chunks <- string(buf[:n]):
				case <-ctx.Done():
					return
				}
			}
			if err != nil {
				return
			}
		}
	}()
	go func() {
		defer close(h.done)
		defer session.Close()
		h.err = run(ctx, session)
	}()
	return h
}

// waitFor returns once the output after offset contains fragment. Screens
// that rewrite only the rows that changed may show new plain text without
// sending a whole row, so once the door answers, text on the settled screen
// also satisfies it.
func (h *terminalHarness) waitFor(t *testing.T, offset int, fragment string) string {
	t.Helper()
	timeout := time.NewTimer(5 * time.Second)
	defer timeout.Stop()
	// Text that is already on screen may stay unchanged, so wait longer for
	// the door to finish answering before trusting the screen.
	plain := !strings.ContainsAny(fragment, "\x1b\r\n")
	pause := 40 * time.Millisecond
	if strings.Contains(h.screenText(), fragment) {
		pause = 200 * time.Millisecond
	}
	var quiet <-chan time.Time
	for !strings.Contains(h.output.String()[offset:], fragment) {
		if quiet == nil && plain && h.output.Len() > offset {
			quiet = time.After(pause)
		}
		select {
		case chunk, ok := <-h.chunks:
			if !ok {
				t.Fatalf("PTY closed waiting for %q", fragment)
			}
			h.record(chunk)
			quiet = nil
		case <-quiet:
			if strings.Contains(h.screenText(), fragment) {
				return h.output.String()
			}
			quiet = make(chan time.Time) // Wait for more output.
		case <-timeout.C:
			output := h.output.String()
			t.Fatalf("PTY did not produce %q; tail: %q", fragment, output[max(0, len(output)-550):])
		}
	}
	return h.output.String()
}

// settle reads output until the door has been quiet briefly.
func (h *terminalHarness) settle(t *testing.T) string {
	t.Helper()
	timeout := time.NewTimer(5 * time.Second)
	defer timeout.Stop()
	for {
		select {
		case chunk, ok := <-h.chunks:
			if !ok {
				return h.output.String()
			}
			h.record(chunk)
		case <-time.After(60 * time.Millisecond):
			return h.output.String()
		case <-timeout.C:
			t.Fatal("door output did not settle")
		}
	}
}

func (h *terminalHarness) record(chunk string) {
	h.output.WriteString(chunk)
	if size, err := pty.GetsizeFull(h.master); err == nil && size.Cols > 0 && size.Rows > 0 {
		cell := image.Pt(8, 16)
		if size.X > 0 && size.Y > 0 {
			cell = image.Pt(int(size.X)/int(size.Cols), int(size.Y)/int(size.Rows))
		}
		if h.screen == nil {
			h.screen = kittytest.New(int(size.Cols), int(size.Rows), cell)
		}
		h.screen.Resize(int(size.Cols), int(size.Rows), cell)
	}
	if h.screen != nil {
		h.screen.Write(chunk)
	}
}

func (h *terminalHarness) screenText() string {
	if h.screen == nil {
		return ""
	}
	return h.screen.Text()
}

// screenPNG renders what a Kitty terminal shows after the output so far,
// once output[since:] has delivered an image or patch of the given size.
func (h *terminalHarness) screenPNG(t *testing.T, since int, size image.Point) image.Image {
	t.Helper()
	output := h.output.String()
	if !kittytest.Uploaded(output[since:]) {
		t.Fatalf("terminal did not update its %v Kitty frame", size)
	}
	if h.screen == nil || h.screen.Errors() != 0 {
		t.Fatal("the terminal rejected a Kitty command")
	}
	img := h.screen.Image()
	if img.Bounds().Size() != size {
		t.Fatalf("screen is %v, want %v", img.Bounds().Size(), size)
	}
	return img
}

// waitUpload waits for a complete Kitty upload after offset and the rest of
// that presentation.
func (h *terminalHarness) waitUpload(t *testing.T, offset int) string {
	t.Helper()
	timeout := time.NewTimer(5 * time.Second)
	defer timeout.Stop()
	for kittytest.UploadEnd(h.output.String()[offset:]) < 0 {
		select {
		case chunk, ok := <-h.chunks:
			if !ok {
				t.Fatal("PTY closed waiting for a Kitty upload")
			}
			h.record(chunk)
		case <-timeout.C:
			t.Fatal("terminal did not receive a Kitty upload")
		}
	}
	return h.settle(t)
}

func (h *terminalHarness) send(t *testing.T, data string) {
	t.Helper()
	if _, err := fmt.Fprint(h.master, data); err != nil {
		t.Fatal(err)
	}
}

func (h *terminalHarness) waitExit(t *testing.T) {
	t.Helper()
	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()
	chunks := h.chunks
	for {
		select {
		case <-h.done:
			if h.err != nil {
				t.Fatal(h.err)
			}
			return
		case chunk, ok := <-chunks:
			// A complete image can fill the PTY before the door reads Q.
			if !ok {
				chunks = nil
				continue
			}
			h.record(chunk)
		case <-timer.C:
			t.Fatal("door did not exit")
		}
	}
}
