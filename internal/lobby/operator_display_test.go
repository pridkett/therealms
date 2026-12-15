package lobby

import (
	"bytes"
	"image"
	"strings"
	"testing"

	"github.com/creack/pty"
	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/kittytest"
	"github.com/pridkett/therealms/world"
)

func TestOperatorScreenTransitions(t *testing.T) {
	t.Setenv("RENEGADE_CONTEXT_JSON", `{"version":1,"board_id":"board","player_id":42,"alias":"Operator","operator":true,"kitty_graphics":true}`)
	client, _ := founderTestWorker(t)
	h := openTerminal(t, client)
	h.waitFor(t, 0, "A  Administration")
	out := h.settle(t)
	press := func(keys, want string) string {
		t.Helper()
		at := len(out)
		h.send(t, keys)
		h.waitFor(t, at, "\x1b[?2026l")
		out = h.settle(t)
		wire := out[at:]
		if !strings.Contains(h.screenText(), want) || h.screen.Errors() != 0 {
			t.Fatalf("after %q wanted %q, got %q (%d Kitty errors)", keys, want, h.screenText(), h.screen.Errors())
		}
		if strings.Contains(wire, "\x1b[?1049") || strings.Contains(wire, "\x1b[2J") || strings.Contains(wire, "d=a") {
			t.Fatalf("cleared the screen during %q", keys)
		}
		begin := strings.Index(wire, "\x1b[?2026h")
		if begin < 0 || strings.Contains(wire[:begin], "\x1b[K") || kittytest.Uploaded(wire[begin:]) {
			t.Fatalf("after %q, text and placements must follow all uploads in one synchronized update", keys)
		}
		t.Logf("%q => %d bytes, %d uploads", keys, len(wire), strings.Count(wire, "a=t,"))
		return wire
	}
	cold := press("A", "1–7 of 13")
	initial := h.screen.Image()
	scroll := press("\x1b[<65;12;8M", "2–8 of 13")
	// Only the new row, range and thumb need uploads. Existing actions move.
	if strings.Count(scroll, "a=t,") > 3 || len(scroll) > len(cold)/5 {
		t.Fatalf("scroll cost %d of %d bytes", len(scroll), len(cold))
	}
	reverse := press("\x1b[<64;12;8M", "1–7 of 13")
	if !bytes.Equal(initial.Pix, h.screen.Image().Pix) {
		t.Error("wheel round trip lost dashboard pixels")
	}
	press("\x1b[<0;33;6M", "2–8 of 13")
	press("\x1b[<0;31;6M", "1–7 of 13")
	press("\x1b[F", "7–13 of 13")
	press("\x1b[H", "1–7 of 13")
	press("\x1b[6~", "2–8 of 13")
	press("\x1b[5~", "1–7 of 13")
	press("\x1b[B", "")
	press("\x1b[B", "")
	if !bytes.Equal(initial.Pix, h.screen.Image().Pix) {
		t.Error("keyboard round trip lost dashboard pixels")
	}
	press("W", "View details")
	status := h.screen.Image()
	press("D", "World status details")
	back := press("B", "View details")
	if !bytes.Equal(status.Pix, h.screen.Image().Pix) {
		t.Error("cached status differs from first visit")
	}
	dashboard := press("B", "The Realms Administration")
	if !bytes.Equal(initial.Pix, h.screen.Image().Pix) {
		t.Error("cached dashboard differs from first visit")
	}
	press("P", "Daily allowance")
	firstForm := h.screen.Image()
	press("4", "Daily steps at maximum cost  4")
	if bytes.Equal(firstForm.Pix, h.screen.Image().Pix) {
		t.Error("form input did not update")
	}
	press("\x1b", "The Realms Administration")
	form := press("P", "Daily allowance")
	if !bytes.Equal(firstForm.Pix, h.screen.Image().Pix) {
		t.Error("reopening a cancelled form retained the draft")
	}
	press("\x1b", "The Realms Administration")
	// M is offscreen. Its shortcut must still work, and Back reveals it.
	press("M", "Mail administration")
	press("B", "3–9 of 13")
	title := press("B", "A  Administration")
	if kittytest.Uploaded(reverse+back+dashboard+form+title) || len(dashboard) >= len(cold)/3 {
		t.Error("retransmitted previously displayed art")
	}
	h.send(t, "P")
	h.waitFor(t, len(out), "[Q] Return to BBS")
	h.send(t, "Q")
	h.waitExit(t)
}

func TestOperatorPane(t *testing.T) {
	var items []screen.Item
	for _, k := range []byte("CSWPLRAEMNIYB") {
		items = append(items, screen.Item{Key: k, Label: "Set movement policy"})
	}
	for _, v := range []screen.CanvasViewport{
		{Cells: image.Pt(90, 22), Pixels: image.Pt(1440, 720)},
		{Cells: image.Pt(90, 22), Pixels: image.Pt(1440, 704)},
		{Cells: image.Pt(48, 16), Pixels: image.Pt(384, 256)},
		{Cells: image.Pt(60, 45), Pixels: image.Pt(480, 720)},
	} {
		var pane actionPane
		var tiles frameTiles
		status := world.OperatorStatus{Calendar: world.Calendar{BoardDay: "2026-12-15"}}
		term := kittytest.New(v.Cells.X, v.Cells.Y, image.Pt(v.Pixels.X/v.Cells.X, v.Pixels.Y/v.Cells.Y))
		d := operatorDashboard{items: items, status: status, realmName: "The Realms"}
		for i, item := range items {
			key := door.Key(item.Key)
			f := d.paint(&pane, v.Pixels, v.Cells, key)
			if len(f.order) != len(items) || len(f.controls) != pane.bar.Height || f.controls[i-pane.top].action != key {
				t.Fatalf("focus %c lost at %v", key, v)
			}
			if pane.track.Empty() != (len(items) == len(f.controls)) {
				t.Fatalf("scroll indicator at %v", v)
			}
			for j, c := range f.controls {
				center := c.box.Min.Add(c.box.Size().Div(2))
				hit, ok := f.hit(center)
				if !ok || hit.action != f.order[pane.top+j] || c.box.Dy() < min(v.Pixels.Y/16, v.Pixels.X/29) || !c.box.In(f.Bounds()) {
					t.Fatalf("bad visible control %v at %v", c, v)
				}
			}
			if f.regions == nil {
				if v.Pixels.Y%v.Cells.Y == 0 {
					t.Fatal("whole-cell rows not cached separately")
				}
				continue
			}
			wire, err := tiles.compose(v, f.Image, f.regions, "", []image.Rectangle{})
			if err != nil {
				t.Fatal(err)
			}
			term.Write(wire)
			if term.Errors() != 0 || !bytes.Equal(f.Image.(*image.NRGBA).Pix, term.Image().Pix) {
				t.Fatalf("render differs on %v at %d", v, i)
			}
		}
	}
}

func TestOperatorDisplayResize(t *testing.T) {
	t.Setenv("RENEGADE_CONTEXT_JSON", `{"version":1,"board_id":"board","player_id":42,"alias":"Operator","operator":true,"kitty_graphics":true}`)
	client, _ := founderTestWorker(t)
	h := openTerminal(t, client)
	h.waitFor(t, 0, "A  Administration")
	h.send(t, "A")
	h.waitFor(t, 0, "The Realms Administration")
	out := h.settle(t)
	for _, size := range []pty.Winsize{{Cols: 90, Rows: 22, X: 1800, Y: 880}, {Cols: 80, Rows: 24, X: 640, Y: 384}} {
		if err := pty.Setsize(h.master, &size); err != nil {
			t.Fatal(err)
		}
		h.waitFor(t, len(out), "The Realms Administration")
		at := len(out)
		out = h.settle(t)
		if !kittytest.Uploaded(out[at:]) || h.screen.Errors() != 0 {
			t.Fatalf("resize to %v did not refresh artwork", size)
		}
	}
	h.send(t, "B")
	h.waitFor(t, len(out), "A  Administration")
	h.send(t, "P")
	h.waitFor(t, len(out), "[Q] Return to BBS")
	h.send(t, "Q")
	h.waitExit(t)
}
