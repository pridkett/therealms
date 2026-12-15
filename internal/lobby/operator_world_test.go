package lobby

import (
	"context"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/therealms/internal/worker"
	"github.com/pridkett/therealms/world"
)

func TestOperatorCreatesAndConfiguresWorldFromAdministration(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "rlm-admin-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	config := worker.Config{WorldID: "the-realms", Socket: filepath.Join(dir, "world.sock"), Database: filepath.Join(dir, "world.db")}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- worker.Run(ctx, config) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	base := world.NewClient(config.Socket)
	t.Cleanup(base.Close)
	for deadline := time.Now().Add(5 * time.Second); ; {
		if _, err := base.Status(ctx, config.WorldID); err == nil {
			break
		} else if time.Now().After(deadline) {
			t.Fatal(err)
		}
		time.Sleep(10 * time.Millisecond)
	}

	t.Setenv("RENEGADE_CONTEXT_JSON", `{"version":1,"board_id":"board","player_id":42,"alias":"Keeper","operator":true,"kitty_graphics":true}`)
	roots := []Realm{{ID: config.WorldID, Name: "The Realms", Socket: config.Socket}}
	open := func() *terminalHarness {
		return openLobbyTerminal(t, func(ctx context.Context, session *door.Session) error {
			return RunRealms(ctx, session, roots)
		})
	}
	term := open()
	title := term.waitFor(t, 0, "A  Administration")
	term.send(t, "A")
	dashboard := term.waitFor(t, len(title), "[C] Create world")
	term.send(t, "C")
	form := term.waitFor(t, len(dashboard), "Maximum BBS accounts")
	term.send(t, "New Vale\t2\t7\t5\r")
	created := term.waitFor(t, len(form), "World created. You are now administering New Vale.")
	term.send(t, "S")
	options := term.waitFor(t, len(created), "[D] World cover")
	term.send(t, "D")
	covers := term.waitFor(t, len(options), "Stoneford Uplands")
	term.send(t, "3")
	saved := term.waitFor(t, len(covers), "World configuration saved.")
	term.send(t, "S")
	options = term.waitFor(t, len(saved), "[I] In-game art pack")
	term.send(t, "I")
	packs := term.waitFor(t, len(options), "Westgate Ford")
	term.send(t, "1")
	saved = term.waitFor(t, len(packs), "World configuration saved.")
	term.send(t, "B")
	title = term.waitFor(t, len(saved), "A  Administration")
	term.send(t, "P")
	picker := term.waitFor(t, len(title), "[2] New Vale")
	term.send(t, "2")
	term.waitFor(t, len(picker), "Page 1 · New Vale")
	term.send(t, "Q")
	term.waitExit(t)

	realms, err := base.RealmCatalog(ctx, config.WorldID)
	if err != nil || len(realms) != 2 || realms[1].Cover != world.UplandWorldCover {
		t.Fatalf("saved worlds = %+v, %v", realms, err)
	}
	child := base.ForRealm(realms[1].ID)
	savedConfig, err := child.RealmConfiguration(ctx, realms[1].ID)
	if err != nil || savedConfig.PlayerLimit == nil || *savedConfig.PlayerLimit != 2 {
		t.Fatalf("saved player cap = %+v, %v", savedConfig, err)
	}
	status, err := child.OperatorStatus(ctx, realms[1].ID)
	if err != nil || status.MovementRules.Allowance() != 35 {
		t.Fatalf("active movement = %+v, %v", status.MovementRules, err)
	}
	if worldCover(world.UplandWorldCover) == nil || worldCover(world.UplandWorldCover) == worldCover(world.DefaultWorldCover) {
		t.Fatal("alternate world cover did not load")
	}

	owner := world.OwnerRef{WorldID: realms[1].ID, OwnerID: world.BBSOwnerID("board", 41)}
	ruler, err := child.CreateRuler(ctx, world.CreateRuler{OwnerRef: owner, RequestID: "vale-keeper", Name: "Vale Keeper"})
	if err != nil {
		t.Fatal(err)
	}
	start, presence, err := child.OpenTerminalSession(ctx, world.RulerRef{WorldID: owner.WorldID, OwnerID: owner.OwnerID, RulerID: ruler.ID})
	if err != nil {
		t.Fatal(err)
	}
	defer presence.Close()
	if start.WorldID != owner.WorldID {
		t.Fatalf("terminal session opened in %s, want %s", start.WorldID, owner.WorldID)
	}

	t.Setenv("RENEGADE_CONTEXT_JSON", `{"version":1,"board_id":"board","player_id":41,"alias":"Caller","security":255,"kitty_graphics":true}`)
	term = open()
	title = term.waitFor(t, 0, firstLandingFrame)
	term.send(t, "P")
	picker = term.waitFor(t, len(title), "[2] New Vale · Terminal active")
	if strings.Contains(title+picker, "Create world") || strings.Contains(title, "Administration") {
		t.Fatal("ordinary caller saw world administration")
	}
	term.send(t, "2")
	busy := term.waitFor(t, len(picker), "Your terminal session is active in this realm.")
	term.send(t, "B")
	picker = term.waitFor(t, len(busy), "[2] New Vale · Terminal active")
	term.send(t, "1")
	term.waitFor(t, len(picker), "Your rulers")
	term.send(t, "Q")
	term.waitExit(t)
}

func TestWorldCoverChangesTheLandingArtwork(t *testing.T) {
	size := image.Pt(640, 384)
	first, err := paintLanding(size, "Westgate", true, world.DefaultWorldCover)
	if err != nil {
		t.Fatal(err)
	}
	second, err := paintLanding(size, "Westgate", true, world.RiverWorldCover)
	if err != nil {
		t.Fatal(err)
	}
	pixel := image.Pt(size.X/2, size.Y*3/5)
	if first.Image.At(pixel.X, pixel.Y) == second.Image.At(pixel.X, pixel.Y) {
		t.Fatal("selected world cover did not change the landing image")
	}
}
