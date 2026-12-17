package lobby

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pridkett/therealms/internal/worker"
	"github.com/pridkett/therealms/world"
)

func TestHostedFounderResumesDraftAndReopensLineup(t *testing.T) {
	t.Setenv("RENEGADE_CONTEXT_JSON", `{"version":1,"board_id":"board","player_id":42,"alias":"Keeper","kitty_graphics":true}`)
	client, ctx := founderTestWorker(t)
	owner := world.OwnerRef{WorldID: "westgate", OwnerID: world.BBSOwnerID("board", 42)}
	ruler, err := client.CreateRuler(ctx, world.CreateRuler{OwnerRef: owner, RequestID: "founder-pty", Name: "Millward"})
	if err != nil {
		t.Fatal(err)
	}

	terminal := openTerminal(t, client)
	landed := terminal.waitFor(t, 0, firstLandingFrame)
	pressed := func(keys, want string) string {
		t.Helper()
		terminal.send(t, keys)
		landed = terminal.waitFor(t, len(landed), want)
		return landed
	}
	pressed("P", "Your rulers")
	pressed("1", "Continue with Afterbaud mailbox copies")
	pressed("N", "Choose your town")
	pressed("V", "Founding survey near Westgate")
	pressed("\r", "Choose your town")
	pressed("1", "Found your company")
	pressed("A", "Choose a class")
	pressed("1", "Edit hero")
	if !strings.Contains(landed, "Weapon +5 to hit, 1d8+3 damage, 3 AP.") {
		t.Fatal("founder editor did not display the worked fighter sheet")
	}
	pressed("S", "Found your company")
	pressed("A", "Choose a class")
	pressed("1", "Edit hero")
	pressed("N", "Hero name:")
	pressed("\x15Sella\r", "Sella / Fighter")
	pressed("K", "Starting kit")
	pressed("2", "Edit hero")
	pressed("H", "Appearance")
	pressed("S", "Visible")
	pressed("P", "Ember")
	pressed("2", "Appearance")
	pressed("B", "Edit hero")
	pressed("B", "Movement remaining: 96")
	pressed("B", "Your rulers")
	terminal.send(t, "Q")
	terminal.waitExit(t)

	terminal = openTerminal(t, client)
	landed = terminal.waitFor(t, 0, firstLandingFrame)
	pressed("P", "Your rulers")
	resumed := pressed("1", "Edit hero")
	if !strings.Contains(resumed, "Sella / Fighter") {
		t.Fatal("founder editor did not reopen the pending draft")
	}
	pressed("V", "\x1b_G")
	pressed("\r", "Edit hero")
	pressed("S", "Found your company")
	pressed("O", "Formation")
	pressed("2", "Move in marching order")
	pressed("U", "Formation")
	pressed("B", "Found your company")
	pressed("C", "Confirm company?")
	pressed("Y", "Movement remaining: 96")
	pressed("Y", "Company purse 24 gold.")
	pressed("B", "Movement remaining: 96")
	pressed("P", "Your party")
	pressed("B", "Movement remaining: 96")
	pressed("W", "Loading doors")
	pressed("B", "Movement remaining: 96")
	pressed("W", "Field your company")
	pressed("F", "Choose your company's approach")
	pressed("G", "[E End turn]")
	pressed("Q", "Resume Westgate Pump House")
	pressed("N", "Party purse  24 gold")
	pressed("A", "Retinue and formations")
	pressed("F", "Field battles")
	pressed("X", "Retinue and formations")
	pressed("S", "Sieges and holdings")
	pressed("O", "Occupation and refugees")
	pressed("X", "Sieges and holdings")
	pressed("X", "Retinue and formations")
	pressed("B", "Party purse  24 gold")
	pressed("F", "Temple infirmary")
	pressed("1", "Fund from town stores")
	pressed("F", "Reserved 0 grain, 8 timber, 6 stone, 80 gold")
	pressed("V", "Routes and caravans")
	pressed("1", "Scout and return")
	pressed("S", "Plot the wagon route")
	pressed("1,0\r", "Your route order was recorded.")
	pressed("B", "Party purse  24 gold")
	pressed("B", "Resume Westgate Pump House")
	pressed("B", "Your rulers")
	terminal.send(t, "Q")
	terminal.waitExit(t)

	scope, err := client.StartSession(ctx, world.RulerRef{WorldID: owner.WorldID, OwnerID: owner.OwnerID, RulerID: ruler.ID})
	if err != nil {
		t.Fatal(err)
	}
	state, err := client.Founder(ctx, scope)
	if err != nil || !state.Confirmed || len(state.Heroes) != 2 ||
		state.Heroes[0].Name != "Sella" || state.Heroes[0].Gear.Weapon.ID != "axe" ||
		!state.Heroes[0].Appearance.HasScar() || state.Heroes[0].Appearance.Palette != "ember" ||
		state.Heroes[1].Name != "Ida" || state.Purse != 24 || state.Heroes[0].Location != "westgate-pump-house" {
		t.Fatalf("confirmed terminal lineup = %+v, %v", state, err)
	}
	ledger, err := client.Town(ctx, scope)
	if err != nil || len(ledger.State.Queue) != 1 || ledger.State.Queue[0].Project.ID != "infirmary" || ledger.Purse != 24 {
		t.Fatalf("town order from the hosted dungeon = %+v, %v", ledger, err)
	}
	routes, err := client.Trade(ctx, scope)
	if err != nil || len(routes.Wagons) != 1 || len(routes.Wagons[0].Path) != 2 || !routes.Wagons[0].AutoReturn {
		t.Fatalf("plotted route from the hosted dungeon = %+v, %v", routes, err)
	}
}

func founderTestWorker(t *testing.T) (*world.Client, context.Context) {
	t.Helper()
	return founderTestRealm(t, "")
}

func founderTestRealm(t *testing.T, ancestries string) (*world.Client, context.Context) {
	t.Helper()
	root, err := os.MkdirTemp("/tmp", "rlm-found-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	config := worker.Config{WorldID: "westgate", Socket: filepath.Join(root, "w.sock"), Database: filepath.Join(root, "world.db"), AllowedAncestries: ancestries}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- worker.Run(ctx, config) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	client := world.NewClient(config.Socket)
	t.Cleanup(client.Close)
	deadline := time.Now().Add(3 * time.Second)
	for {
		if _, err := client.Status(ctx, config.WorldID); err == nil {
			return client, ctx
		}
		if time.Now().After(deadline) {
			t.Fatal("worker did not start")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
