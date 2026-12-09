package lobby

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/pridkett/doorgames-common/doormail"
	"github.com/pridkett/therealms/world"
)

func TestMaximumSecurityDoesNotUnlockAdministration(t *testing.T) {
	t.Setenv("RENEGADE_CONTEXT_JSON", `{"version":1,"board_id":"board","player_id":42,"alias":"Keeper","security":255,"kitty_graphics":true}`)
	var adminCalls atomic.Int32
	client, _ := testWorld(t, func(mux *http.ServeMux) {
		mux.HandleFunc("/v1/admin/", func(w http.ResponseWriter, _ *http.Request) {
			adminCalls.Add(1)
			w.WriteHeader(http.StatusForbidden)
		})
		emptyRulerList(mux)
	})
	term := openTerminal(t, client)
	first := term.waitFor(t, 0, firstLandingFrame)
	if strings.Contains(first, "Administration") {
		t.Fatal("ordinary player saw the operator entry")
	}
	term.send(t, "A")
	term.waitFor(t, len(first), "[Q] Return to BBS")
	term.send(t, "Q")
	term.waitExit(t)
	if adminCalls.Load() != 0 {
		t.Fatal("ordinary player's key opened the operator route")
	}
}

func TestOperatorCanSendTestOnlyToTheirLaunchAccount(t *testing.T) {
	t.Setenv("RENEGADE_CONTEXT_JSON", `{"version":1,"board_id":"board","player_id":42,"alias":"Operator","security":50,"operator":true,"kitty_graphics":true}`)
	var recipient atomic.Int64
	var testRequests atomic.Int32
	var movementRequests atomic.Int32
	client, _ := testWorld(t, func(mux *http.ServeMux) {
		status := world.MailDiagnostics{
			Binding: doormail.Binding{BoardID: "board", InstallationID: "westgate", State: doormail.Disabled},
			Message: "The sender is disabled.",
		}
		mux.HandleFunc("GET /v1/admin/status", func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("world_id") != "westgate" {
				t.Error("the administration request lost the world ID")
			}
			_ = json.NewEncoder(w).Encode(world.OperatorStatus{
				MovementRules: world.MovementRules{DailyHexes: 8, UnitsPerHex: 12}, Mail: status,
			})
		})
		mux.HandleFunc("POST /v1/admin/movement", func(w http.ResponseWriter, r *http.Request) {
			var request world.TravelSettings
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				t.Error(err)
			}
			if request.WorldID != "westgate" || request.DailyHexes != 6 || request.UnitsPerHex != 11 || request.EffectiveOn != "" {
				t.Errorf("unexpected movement request: %+v", request)
			}
			movementRequests.Add(1)
			rules := request.MovementRules
			rules.EffectiveOn = "2026-12-10"
			_ = json.NewEncoder(w).Encode(rules)
		})
		mux.HandleFunc("GET /v1/admin/mail", func(w http.ResponseWriter, _ *http.Request) {
			_ = json.NewEncoder(w).Encode(status)
		})
		mux.HandleFunc("POST /v1/admin/mail/test", func(w http.ResponseWriter, r *http.Request) {
			var request world.MailTestRequest
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				t.Error(err)
			}
			if request.WorldID != "westgate" || request.RequestID == "" {
				t.Errorf("test mail lost its world or request ID: %+v", request)
			}
			testRequests.Add(1)
			recipient.Store(request.RecipientID)
			_ = json.NewEncoder(w).Encode(doormail.Receipt{MessageID: 7})
		})
		emptyRulerList(mux)
	})
	term := openTerminal(t, client)
	first := term.waitFor(t, 0, firstLandingFrame)
	if !strings.Contains(first, "Administration") {
		t.Fatal("verified operator did not see the administration entry")
	}
	term.send(t, "A")
	admin := term.waitFor(t, len(first), "The Realms Administration")
	term.send(t, "P")
	prompt := term.waitFor(t, len(admin), "Separate the two numbers with a space.")
	term.send(t, "6 11\r")
	policy := term.waitFor(t, len(prompt), "Movement policy saved for board day 2026-12-10.")
	if movementRequests.Load() != 1 {
		t.Fatalf("operator scheduled movement %d times", movementRequests.Load())
	}
	term.send(t, "M")
	mail := term.waitFor(t, len(policy), "Send test to my Renegade mailbox")
	term.send(t, "T")
	out := term.waitFor(t, len(mail), "Test delivered to your mailbox (message 7).")
	if recipient.Load() != 42 || testRequests.Load() != 1 {
		t.Fatalf("operator test used recipient %d in %d requests", recipient.Load(), testRequests.Load())
	}
	term.send(t, "B")
	admin = term.waitFor(t, len(out), "The Realms Administration")
	term.send(t, "B")
	title := term.waitFor(t, len(admin), firstLandingFrame)
	term.send(t, "P")
	term.waitFor(t, len(title), "[Q] Return to BBS")
	term.send(t, "Q")
	term.waitExit(t)
}
