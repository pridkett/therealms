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
	"github.com/pridkett/therealms/world"
)

func TestHostedDoorResizesAndLeavesByMouse(t *testing.T) {
	t.Setenv("RENEGADE_CONTEXT_JSON", `{"version":1,"alias":"Westgate Keeper","kitty_graphics":true}`)
	client, calls := testWorld(t)
	term := openTerminal(t, client)

	initialGeometry := door.Geometry{Cells: image.Pt(80, 24), Pixels: image.Pt(640, 384)}
	initial := arrangeLanding(initialGeometry, false)
	first := term.waitFor(t, 0, fmt.Sprintf("c=%d,r=%d,z=-1", initial.panel.Cols, initial.panel.Rows))
	if !strings.Contains(first, "Connected world  westgate") ||
		!strings.Contains(first, "Press any key to continue") ||
		!strings.Contains(first, "Click: Return to BBS") ||
		strings.Count(first, "\x1b_Ga=t,") != 1 ||
		strings.Contains(first, "A: Administration") ||
		strings.Contains(first, "a=q,") {
		t.Fatal("expected a hosted connection frame and an uploaded illustration")
	}
	if len(first) > 192*1024 {
		t.Fatalf("initial terminal frame is %d bytes", len(first))
	}

	if err := pty.Setsize(term.master, &pty.Winsize{Cols: 44, Rows: 16, X: 352, Y: 256}); err != nil {
		t.Fatal(err)
	}
	// This click uses the former exit hit box and can arrive before the
	// worker sees the resize notification.
	oldExit := initial.buttons[len(initial.buttons)-1].bounds.Min
	term.send(t, fmt.Sprintf("\x1b[<0;%d;%dM", oldExit.X, oldExit.Y))
	resized := arrangeLanding(door.Geometry{Cells: image.Pt(44, 16), Pixels: image.Pt(352, 256)}, false)
	second := term.waitFor(t, len(first), fmt.Sprintf("c=%d,r=%d,z=-1", resized.panel.Cols, resized.panel.Rows))
	if strings.Count(second, "\x1b_Ga=t,") != 1 ||
		strings.Count(second[len(first):], "a=d,d=i") != 1 {
		t.Fatal("resize must replace the placement without re-uploading the illustration")
	}

	newExit := resized.buttons[len(resized.buttons)-1].bounds.Min
	term.send(t, fmt.Sprintf("\x1b[<0;%d;%dM", newExit.X, newExit.Y))
	final := term.waitFor(t, len(second), "\x1b[?25h")
	term.waitExit(t)
	if strings.Count(final[len(second):], "a=d,d=I") != 1 ||
		!strings.Contains(final[len(second):], "\x1b[?1006l") ||
		!strings.Contains(final[len(second):], "\x1b[?1049l") {
		t.Fatal("exiting must release the image and restore the terminal")
	}
	if calls.Load() != 1 {
		t.Fatalf("world calls = %d; want 1", calls.Load())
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
	initial := term.waitFor(t, len(query), "z=-1")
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
			landing := term.waitFor(t, 0, "z=-1")
			term.send(t, input.keys)
			rulers := term.waitFor(t, len(landing), "[Q] Return to BBS")
			term.send(t, "Q")
			term.waitFor(t, len(rulers), "\x1b[?25h")
			term.waitExit(t)
		})
	}
}

func TestHostedDoorPointerMotionAndFocusReportsStayOnTitle(t *testing.T) {
	t.Setenv("RENEGADE_CONTEXT_JSON", `{"version":1,"board_id":"board","player_id":42,"alias":"Keeper","kitty_graphics":true}`)
	var rulerRequests atomic.Int32
	client, _ := testWorld(t, func(mux *http.ServeMux) {
		mux.HandleFunc("POST /v1/rulers/list", func(w http.ResponseWriter, _ *http.Request) {
			rulerRequests.Add(1)
			w.WriteHeader(http.StatusBadRequest)
		})
	})
	term := openTerminal(t, client)
	landing := term.waitFor(t, 0, "z=-1")
	g := door.Geometry{Cells: image.Pt(80, 24), Pixels: image.Pt(640, 384)}
	p := arrangeLanding(g, false).buttons[0].bounds.Min
	const pointerReports = "\x1b[<35;%[1]d;%[2]dM" + // Hover
		"\x1b[<32;%[1]d;%[2]dM" + // Drag
		"\x1b[<0;%[1]d;%[2]dm" + // Release
		"\x1b[<64;%[1]d;%[2]dM" // Wheel
	term.send(t, fmt.Sprintf(pointerReports, p.X, p.Y))
	term.send(t, "\x1b[I\x1b[O")
	clickLandingExit(t, term, false)
	term.waitFor(t, len(landing), "\x1b[?25h")
	if count := rulerRequests.Load(); count != 0 {
		t.Fatalf("terminal reports opened the ruler picker in %d requests", count)
	}
	term.waitExit(t)
}

func emptyRulerList(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/rulers/list", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(world.RulerPage{})
	})
}

func clickLandingExit(t *testing.T, terminal *terminalHarness, operator bool) {
	t.Helper()
	size, err := pty.GetsizeFull(terminal.master)
	if err != nil {
		t.Fatal(err)
	}
	view := arrangeLanding(door.Geometry{
		Cells:  image.Pt(int(size.Cols), int(size.Rows)),
		Pixels: image.Pt(int(size.X), int(size.Y)),
	}, operator)
	exit := view.buttons[len(view.buttons)-1].bounds
	terminal.send(t, fmt.Sprintf("\x1b[<0;%d;%dM", exit.Min.X, exit.Min.Y))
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
	done   chan struct{}
	err    error
}

func openTerminal(t *testing.T, client *world.Client) *terminalHarness {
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
	session, err := door.Open(launch, slave, slave, door.Options{UTF8: true})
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
		h.err = Run(ctx, session, client, "westgate")
	}()
	return h
}

func (h *terminalHarness) waitFor(t *testing.T, offset int, fragment string) string {
	t.Helper()
	timeout := time.NewTimer(5 * time.Second)
	defer timeout.Stop()
	for !strings.Contains(h.output.String()[offset:], fragment) {
		select {
		case chunk, ok := <-h.chunks:
			if !ok {
				t.Fatalf("PTY closed waiting for %q", fragment)
			}
			h.output.WriteString(chunk)
		case <-timeout.C:
			output := h.output.String()
			t.Fatalf("PTY did not produce %q; tail: %q", fragment, output[max(0, len(output)-550):])
		}
	}
	return h.output.String()
}

func (h *terminalHarness) send(t *testing.T, data string) {
	t.Helper()
	if _, err := fmt.Fprint(h.master, data); err != nil {
		t.Fatal(err)
	}
}

func (h *terminalHarness) waitExit(t *testing.T) {
	t.Helper()
	select {
	case <-h.done:
		if h.err != nil {
			t.Fatal(h.err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("door did not exit")
	}
}
