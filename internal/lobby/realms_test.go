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
	"strings"
	"sync/atomic"
	"testing"

	"github.com/creack/pty"
	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/therealms/world"
)

func TestDecodeRealmsDistinguishesEmptyAndInvalidLists(t *testing.T) {
	realms, err := DecodeRealms("[]")
	if err != nil || realms == nil || len(realms) != 0 {
		t.Fatalf("explicit empty realm list = %#v, %v", realms, err)
	}
	realms, err = DecodeRealms(`[
		{"id":"valley","name":"The Vale","socket":"/run/valley"},
		{"id":"isles","name":"The Vale","socket":"/run/isles"},
		{"id":"fen","socket":"/run/fen"}
	]`)
	if err != nil {
		t.Fatal(err)
	}
	if realms[0].Name != "The Vale (valley)" || realms[1].Name != "The Vale (isles)" || realms[2].Name != "fen" {
		t.Fatalf("realm display names: %#v", realms)
	}
	invalid := []string{
		"", "null", "{}", `[{"id":"valley","name":"Bad\u001b","socket":"/run/valley"}]`,
		`[{"id":"west gate","socket":"/run/valley"}]`, `[{"id":"valley","socket":"relative/socket"}]`,
		`[{"id":"valley","socket":"/run/first"},{"id":"valley","socket":"/run/second"}]`,
		`[{"id":"valley","socket":"/run/worker"},{"id":"isles","socket":"/run/./worker"}]`,
	}
	for _, raw := range invalid {
		if realms, err := DecodeRealms(raw); err == nil || realms != nil {
			t.Errorf("accepted invalid realm list %q", raw)
		}
	}
}

func TestHostedRealmPickerSwitchesBetweenSeparateRulers(t *testing.T) {
	t.Setenv("RENEGADE_CONTEXT_JSON", `{"version":1,"board_id":"board","player_id":42,"alias":"Keeper","kitty_graphics":true}`)
	vale, valeCalls := fixtureRealm(t, "vale", "The Vale", "Mira of the Vale")
	fen, fenCalls := fixtureRealm(t, "fen", "The Fen", "Aster of the Fen")
	missing := Realm{ID: "isles", Name: "The Isles", Socket: filepath.Join(t.TempDir(), "absent.sock")}
	realms := []Realm{vale, fen, missing}
	term := openLobbyTerminal(t, func(ctx context.Context, session *door.Session) error {
		return RunRealms(ctx, session, realms)
	})

	title := term.waitFor(t, 0, firstLandingFrame)
	if strings.Contains(title, "Connected world") {
		t.Fatal("multi-realm title claimed a worker connection")
	}
	term.send(t, "\r")
	menu := term.waitFor(t, len(title), "[3] The Isles")
	if strings.Contains(menu, vale.Socket) || strings.Contains(menu, fen.Socket) {
		t.Fatal("picker exposed private socket paths")
	}
	if valeCalls.status.Load() != 0 || fenCalls.status.Load() != 0 {
		t.Fatal("picker contacted a worker before the player chose a realm")
	}

	term.send(t, "3")
	unavailable := term.waitFor(t, len(menu), "The Isles is currently unavailable.")
	if err := pty.Setsize(term.master, &pty.Winsize{Cols: 80, Rows: 35, X: 640, Y: 560}); err != nil {
		t.Fatal(err)
	}
	resized := term.waitFor(t, len(unavailable), "c=80,r=35,z=10")
	menuModel := realmMenu(realms, false, 'P')
	menuModel.Subtitle = "The Isles is currently unavailable."
	layout := adventureMenu{Menu: menuModel, visible: []int{0, 1, 2, 3}, focused: 2}
	at := layout.paint(image.Pt(640, 560)).controls[1].box
	point := at.Min.Add(at.Size().Div(2))
	term.send(t, fmt.Sprintf("\x1b[<0;%d;%dM", point.X/8+1, point.Y/16+1))
	fenRulers := term.waitFor(t, len(resized), "Aster of the Fen")
	if strings.Contains(fenRulers[len(resized):], "Mira of the Vale") || fenCalls.list.Load() != 1 || valeCalls.list.Load() != 0 {
		t.Fatal("ruler picker did not stay with the selected worker")
	}

	term.send(t, "B")
	again := term.waitFor(t, len(fenRulers), "Choose a realm")
	term.send(t, "1")
	valeRulers := term.waitFor(t, len(again), "Mira of the Vale")
	if strings.Contains(valeRulers[len(again):], "Aster of the Fen") || valeCalls.list.Load() != 1 {
		t.Fatal("switching realms retained the previous worker's rulers")
	}
	term.send(t, "Q")
	term.waitExit(t)
}

func TestHostedRealmPickersPreserveSingleRealmAndOperatorFlow(t *testing.T) {
	t.Setenv("RENEGADE_CONTEXT_JSON", `{"version":1,"board_id":"board","player_id":42,"alias":"Keeper","kitty_graphics":true}`)
	vale, valeCalls := fixtureRealm(t, "vale", "The Vale", "Mira of the Vale")
	term := openLobbyTerminal(t, func(ctx context.Context, session *door.Session) error {
		return RunRealms(ctx, session, []Realm{vale})
	})
	title := term.waitFor(t, 0, firstLandingFrame)
	term.send(t, "P")
	rulers := term.waitFor(t, len(title), "Mira of the Vale")
	if strings.Contains(rulers, "Choose a realm") || strings.Contains(rulers, "Choose another realm") {
		t.Fatal("a single eligible realm opened the realm picker")
	}
	term.send(t, "Q")
	term.waitExit(t)

	t.Setenv("RENEGADE_CONTEXT_JSON", `{"version":1,"board_id":"board","player_id":42,"alias":"Keeper","operator":true,"kitty_graphics":true}`)
	fen, fenCalls := fixtureRealm(t, "fen", "The Fen", "Aster of the Fen")
	term = openLobbyTerminal(t, func(ctx context.Context, session *door.Session) error {
		return RunRealms(ctx, session, []Realm{vale, fen})
	})
	title = term.waitFor(t, 0, "A  Administration")
	term.send(t, "A")
	adminMenu := term.waitFor(t, len(title), "Choose a realm to administer")
	term.send(t, "2")
	admin := term.waitFor(t, len(adminMenu), "The Realms Administration")
	if fenCalls.admin.Load() != 1 || valeCalls.admin.Load() != 0 {
		t.Fatal("administration did not use the selected worker")
	}
	term.send(t, "B")
	term.waitFor(t, len(admin), "Choose a realm to administer")
	term.send(t, "Q")
	term.waitExit(t)
}

func TestHostedExplicitEmptyRealmListDeniesEntry(t *testing.T) {
	t.Setenv("RENEGADE_CONTEXT_JSON", `{"version":1,"board_id":"board","player_id":42,"alias":"Keeper","kitty_graphics":true}`)
	term := openLobbyTerminal(t, func(ctx context.Context, session *door.Session) error {
		return RunRealms(ctx, session, []Realm{})
	})
	term.waitFor(t, 0, "No realms are available for your account.")
	term.waitExit(t)
}

type realmCalls struct{ status, list, admin atomic.Int32 }

func fixtureRealm(t *testing.T, id, name, ruler string) (Realm, *realmCalls) {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "rlm-pane-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	sock := filepath.Join(dir, "worker.sock")
	listener, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	calls := new(realmCalls)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/status", func(w http.ResponseWriter, request *http.Request) {
		calls.status.Add(1)
		if request.URL.Query().Get("world_id") != id {
			t.Error("status requested with another realm ID")
		}
		_ = json.NewEncoder(w).Encode(world.Status{WorldID: id, SchemaVersion: 1})
	})
	mux.HandleFunc("POST /v1/rulers/list", func(w http.ResponseWriter, request *http.Request) {
		var query world.RulerQuery
		if err := json.NewDecoder(request.Body).Decode(&query); err != nil || query.WorldID != id ||
			query.OwnerID != world.BBSOwnerID("board", 42) {
			t.Errorf("worker %s received invalid ruler query %#v (%v)", id, query, err)
		}
		if query.IncludePreview {
			calls.list.Add(1)
		}
		_ = json.NewEncoder(w).Encode(world.RulerPage{Rulers: []world.Ruler{{ID: "first", Name: ruler}}})
	})
	mux.HandleFunc("GET /v1/admin/status", func(w http.ResponseWriter, request *http.Request) {
		calls.admin.Add(1)
		if request.URL.Query().Get("world_id") != id {
			t.Error("operator status requested with another realm ID")
		}
		_ = json.NewEncoder(w).Encode(world.OperatorStatus{})
	})
	server := &http.Server{Handler: mux}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	return Realm{ID: id, Name: name, Socket: sock}, calls
}
