package lobby

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"strings"
	"testing"

	"github.com/pridkett/bbs-common/doorctx"
)

func TestPrivateAdventureQuestionRestoresHub(t *testing.T) {
	client, ctx := founderTestWorker(t)
	scope := actorTestRuler(t, ctx, client)
	endActorTestSession(t, ctx, client, scope)
	dir, err := os.MkdirTemp("/tmp", "realms-ask-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	socket := dir + "/s"
	ln, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	left := make(chan bool, 1)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			var req doorctx.CompanionRequest
			if json.NewDecoder(c).Decode(&req) != nil || req.Character != scope.RulerID || req.Token != "test" || req.Context != nil {
				t.Error("unexpected private request or shared game state")
				c.Close()
				return
			}
			r := doorctx.CompanionResponse{Version: 1}
			switch req.Op {
			case "list":
				r.Helpers = []doorctx.CompanionInfo{{InstanceID: "helper", Name: "Guide", Status: "available"}}
			case "invite":
				r.Invite = "ticket"
			case "ask":
				if req.Text != "Which road?" || req.Invite != "ticket" {
					t.Error("wrong question")
				}
				r.QuestionID = "id"
				r.TTLSeconds = 5
			case "poll":
				r.Invite, r.QuestionID, r.Answer = "ticket", "id", "Try the causeway."
			case "leave":
				left <- req.Invite == "ticket"
			default:
				t.Error("unexpected operation")
			}
			json.NewEncoder(c).Encode(r)
			c.Close()
		}
	}()
	t.Setenv("RENEGADE_CONTEXT_JSON", fmt.Sprintf(`{"version":1,"board_id":"board","player_id":42,"alias":"Keeper","kitty_graphics":true,"installation_id":"westgate","companion":{"socket":%q,"token":"test"}}`, socket))
	term := openTerminal(t, client)
	output := term.waitFor(t, 0, firstLandingFrame)
	press := actorTestPress(t, term, &output)
	press("P", "Your rulers")
	press("1", "Continue with Afterbaud mailbox copies")
	press("N", "Choose your town")
	press("B", "Ask companion")
	press("2", "Choose a home town and finish creating")
	press("!", "Choose a helper")
	press("1", "Question >")
	press("Which road?\r", "Try the causeway.")
	select {
	case ok := <-left:
		if !ok {
			t.Fatal("wrong invitation withdrawn")
		}
	default:
		t.Fatal("invitation remained live")
	}
	start := len(output)
	press("\r", "Ask companion")
	output = term.waitUpload(t, start)
	if screen := term.screenText(); strings.Contains(screen, "Which road?") || strings.Contains(screen, "causeway.") || !strings.Contains(screen, "Choose a home town and finish creating") || !strings.Contains(screen, "Movement remaining: 96") {
		t.Fatalf("hub not restored: %s", screen)
	}
	leaveActorTestDoor(t, term, press)
}
