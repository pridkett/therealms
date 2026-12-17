package lobby

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/creack/pty"
	"github.com/pridkett/therealms/internal/worker"
	"github.com/pridkett/therealms/world"
)

func TestHostedDoorCreatesAndSelectsRuler(t *testing.T) {
	t.Setenv("RENEGADE_CONTEXT_JSON", `{"version":1,"board_id":"board","player_id":42,"alias":"Keeper","kitty_graphics":true,"audio":{"profile":"tap-clips-1","formats":["ogg/opus"]}}`)
	tmp, err := os.MkdirTemp("/tmp", "rlm-roster-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(tmp) })
	config := worker.Config{WorldID: "westgate", Socket: filepath.Join(tmp, "w.sock"), Database: filepath.Join(tmp, "world.db")}
	ctx, cancel := context.WithCancel(t.Context())
	workerDone := make(chan error, 1)
	go func() { workerDone <- worker.Run(ctx, config) }()
	t.Cleanup(func() {
		cancel()
		if err := <-workerDone; err != nil {
			t.Error(err)
		}
	})
	client := world.NewClient(config.Socket)
	t.Cleanup(client.Close)
	deadline := time.Now().Add(3 * time.Second)
	for {
		if _, err := client.Status(ctx, config.WorldID); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("worker did not start")
		}
		time.Sleep(10 * time.Millisecond)
	}

	_, err = client.CreateRuler(ctx, world.CreateRuler{
		OwnerRef:  world.OwnerRef{WorldID: config.WorldID, OwnerID: world.BBSOwnerID("board", 41)},
		RequestID: "offline-contact", Name: "Rene the Surveyor",
	})
	if err != nil {
		t.Fatal(err)
	}
	term := openTerminal(t, client)
	lobby := term.waitFor(t, 0, firstLandingFrame)
	term.send(t, "P")
	roster := term.waitFor(t, len(lobby), "Your rulers")
	term.send(t, "C")
	prompt := term.waitFor(t, len(roster), "Ruler name:")
	term.send(t, "Mara\r")
	welcome := term.waitFor(t, len(prompt), "Continue with Afterbaud mailbox copies")
	term.send(t, "N")
	founding := term.waitFor(t, len(welcome), "Choose your town")
	term.send(t, "B")
	opened := term.waitFor(t, len(founding), "Movement remaining: 96")
	page, err := client.ListRulers(ctx, world.RulerQuery{OwnerRef: world.OwnerRef{
		WorldID: config.WorldID, OwnerID: world.BBSOwnerID("board", 42),
	}})
	if err != nil || len(page.Rulers) != 1 || page.Rulers[0].Name != "Mara" || !page.Rulers[0].Occupied {
		t.Fatalf("selected ruler = %+v, %v", page, err)
	}
	term.send(t, "M")
	inbox := term.waitFor(t, len(opened), "Welcome to The Realms")
	term.send(t, "1")
	shown := term.waitFor(t, len(inbox), "In-game only")
	// The selection click may sound at once; the notification follows the
	// letter's first visible frame.
	message := term.waitFor(t, len(shown), "\x1b_Aa=p,")
	letter := message[len(inbox):]
	visible, soundAt := strings.Index(letter, "In-game only"), strings.LastIndex(letter, "\x1b_Aa=p,")
	if visible < 0 || visible >= soundAt || !strings.Contains(letter[visible:soundAt], "\x1b_Ga=T,") {
		t.Fatal("notification was played before the graphical letter became visible")
	}
	// Menu clicks also sound, so later checks look for this cue's own ID.
	notification := lastCuePlay(letter)
	if err := pty.Setsize(term.master, &pty.Winsize{Cols: 92, Rows: 24, X: 736, Y: 384}); err != nil {
		t.Fatal(err)
	}
	redrawn := term.waitFor(t, len(message), "In-game only")
	term.send(t, "\r")
	inboxAgain := term.waitFor(t, len(redrawn), "0 unread")
	if strings.Contains(inboxAgain[len(message):], notification) {
		t.Fatal("resizing a message replayed the notification")
	}
	term.send(t, "B")
	rulerAgain := term.waitFor(t, len(inboxAgain), "Movement remaining: 96")
	term.send(t, "B")
	reopened := term.waitFor(t, len(rulerAgain), "Your rulers")
	term.send(t, "1")
	founding = term.waitFor(t, len(reopened), "Choose your town")
	term.send(t, "B")
	sameRuler := term.waitFor(t, len(founding), "Movement remaining: 96")
	term.send(t, "M")
	readInbox := term.waitFor(t, len(sameRuler), "0 unread")
	term.send(t, "1")
	savedMessage := term.waitFor(t, len(readInbox), "In-game only")
	term.send(t, "\r")
	reclosed := term.waitFor(t, len(savedMessage), "0 unread")
	if strings.Contains(reclosed[len(sameRuler):], notification) {
		t.Fatal("reopening a saved message sent audio")
	}
	term.send(t, "B")
	sameRuler = term.waitFor(t, len(reclosed), "Movement remaining: 96")
	term.send(t, "B")
	reopened = term.waitFor(t, len(sameRuler), "Your rulers")
	term.send(t, "1")
	founding = term.waitFor(t, len(reopened), "Choose your town")
	term.send(t, "B")
	opened = term.waitFor(t, len(founding), "Movement remaining: 96")
	term.send(t, "U")
	contacts := term.waitFor(t, len(opened), "Rene the Surveyor")
	term.send(t, "1")
	profile := term.waitFor(t, len(contacts), "Offer a personal pact")
	term.send(t, "O")
	pact := term.waitFor(t, len(profile), "Personal pact offered.")
	term.send(t, "B")
	opened = term.waitFor(t, len(pact), "Movement remaining: 96")
	term.send(t, "J")
	rendezvous := term.waitFor(t, len(opened), "Invite a ruler")
	term.send(t, "I")
	inviteMenu := term.waitFor(t, len(rendezvous), "Invite to your current hex")
	term.send(t, "1")
	objective := term.waitFor(t, len(inviteMenu), "Expedition objective")
	term.send(t, "Rescue the engineers\r")
	terms := term.waitFor(t, len(objective), "Invitation terms")
	term.send(t, "Take the gallery\r")
	offered := term.waitFor(t, len(terms), "offered")
	term.send(t, "B")
	opened = term.waitFor(t, len(offered), "Movement remaining: 96")
	term.send(t, "T")
	mapView := term.waitFor(t, len(opened), "Old causeway")
	term.send(t, "1")
	found := term.waitFor(t, len(mapView), "Encounter found")
	term.send(t, "C")
	traveled := term.waitFor(t, len(found), "94 movement left")
	term.send(t, "B")
	opened = term.waitFor(t, len(traveled), "Movement remaining: 94")
	term.send(t, "W")
	approaches := term.waitFor(t, len(opened), "Travel and entry cost 7 movement.")
	term.send(t, "G")
	game := term.waitFor(t, len(approaches), "[E End turn]")
	term.send(t, "\x1b[D")
	arrow := term.waitFor(t, len(game), "10,3  boards / Move 1 AP")
	term.send(t, "\x1b[C")
	center := term.waitFor(t, len(arrow), "11,3  Ida conscious")
	// Hover over square 10,3 in the 92×24 dashboard's battlefield panel.
	term.send(t, "\x1b[<35;39;9M")
	hover := term.waitFor(t, len(center), "10,3  boards / Move 1 AP")
	term.send(t, "\x1b[B")
	pin := term.waitFor(t, len(hover), "Wedge chain")
	term.send(t, "\r")
	actions := term.waitFor(t, len(pin), "Westgate actions")
	term.send(t, "1")
	wedged := term.waitFor(t, len(actions), "The wedge holds")
	term.send(t, "\r")
	played := term.waitFor(t, len(wedged), "\x1b_Aa=p,")
	if visible, audio := strings.Index(played[len(wedged):], "The bent locking pin"), strings.Index(played[len(wedged):], "\x1b_Aa=p,"); visible < 0 || visible >= audio {
		t.Fatal("pin cue arrived before its visible result")
	}
	term.send(t, "q")
	paused := term.waitFor(t, len(played), "Resume Westgate Pump House")
	term.send(t, "B")
	reopened = term.waitFor(t, len(paused), "Your rulers")
	term.send(t, "Q")
	term.waitExit(t)
}

// lastCuePlay returns the TAP play prefix, with its cue ID, of the last cue
// played in output.
func lastCuePlay(output string) string {
	play := output[strings.LastIndex(output, "\x1b_Aa=p,"):]
	if end := strings.Index(play[len("\x1b_Aa=p,"):], ","); end >= 0 {
		return play[:len("\x1b_Aa=p,")+end+1]
	}
	return play
}
