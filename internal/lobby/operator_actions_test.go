package lobby

import (
	"encoding/json"
	"image"
	"image/color"
	"image/draw"
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/pridkett/therealms/world"
)

func TestOperatorCharacterPickerContainsTheWholePortrait(t *testing.T) {
	p := newFounderPainter(image.Pt(640, 400))
	defer p.close()
	portrait := image.NewNRGBA(image.Rect(0, 0, 80, 160))
	red := color.NRGBA{R: 255, A: 255}
	green := color.NRGBA{G: 255, A: 255}
	draw.Draw(portrait, portrait.Bounds(), image.NewUniform(green), image.Point{}, draw.Src)
	draw.Draw(portrait, image.Rect(0, 0, 80, 80), image.NewUniform(red), image.Point{}, draw.Src)

	paintAdventureIllustration(p, image.Rect(0, 0, 300, 170), fitOperatorPortrait(portrait))
	if top, bottom := p.NRGBA.NRGBAAt(150, 35), p.NRGBA.NRGBAAt(150, 135); top != red || bottom != green {
		t.Fatalf("expected both halves of the portrait, got %v and %v", top, bottom)
	}
}

func TestOperatorDayControlsDefaultToCancelAndDispatchByRealm(t *testing.T) {
	t.Setenv("RENEGADE_CONTEXT_JSON", `{"version":1,"board_id":"board","player_id":42,"alias":"Operator","operator":true,"kitty_graphics":true}`)
	const boardDay = "2026-12-09"
	const nextDay = "2026-12-10"
	var reset, advance atomic.Int32
	client, _ := testWorld(t, func(mux *http.ServeMux) {
		mux.HandleFunc("GET /v1/admin/status", func(w http.ResponseWriter, r *http.Request) {
			day := boardDay
			if advance.Load() > 0 {
				day = nextDay
			}
			_ = json.NewEncoder(w).Encode(world.OperatorStatus{Calendar: world.Calendar{BoardDay: day}})
		})
		register := func(path, date string, calls *atomic.Int32) {
			mux.HandleFunc("POST "+path, func(w http.ResponseWriter, r *http.Request) {
				var request world.OperatorDayRequest
				if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
					t.Error(err)
				}
				if request.WorldID != "westgate" || request.BoardDay != boardDay || request.RequestID == "" {
					t.Errorf("day action lost selected realm, date, or request identity: %+v", request)
				}
				calls.Add(1)
				_ = json.NewEncoder(w).Encode(world.Calendar{BoardDay: date})
			})
		}
		register("/v1/admin/day/reset", boardDay, &reset)
		register("/v1/admin/day/advance", nextDay, &advance)
		emptyRulerList(mux)
	})
	term := openTerminal(t, client)
	output := term.waitFor(t, 0, "A  Administration")
	press := actorTestPress(t, term, &output)
	press("A", "The Realms Administration")
	press("R", "[Reset day] [Cancel]")
	press("\r", "The Realms Administration")
	if reset.Load() != 0 {
		t.Fatal("Enter committed a reset with Cancel focused")
	}
	press("R", "[Reset day] [Cancel]")
	press("\t\r", "Daily movement reset for "+boardDay+".")
	press("A", "[Advance day] [Cancel]")
	press("\t\r", "Advanced to board day "+nextDay+".")
	if reset.Load() != 1 || advance.Load() != 1 {
		t.Fatalf("dispatched resets=%d advances=%d", reset.Load(), advance.Load())
	}
	press("B", "A  Administration")
	press("P", "[Q] Return to BBS")
	term.send(t, "Q")
	term.waitExit(t)
}

func TestOperatorEditsPickedPlayersBalances(t *testing.T) {
	t.Setenv("RENEGADE_CONTEXT_JSON", `{"version":1,"board_id":"board","player_id":42,"alias":"Operator","operator":true,"kitty_graphics":true}`)
	summary := world.OperatorPlayerSummary{ID: "mira", Name: "Mira of Westgate"}
	town := world.OperatorPlayerTown{ID: "town", Name: "Westgate", Gold: 20, Revision: 7}
	hero := world.OperatorPlayerHero{ID: "aren", Name: "Aren", Class: "Fighter", Level: 1, HP: 9, MaxHP: 9}
	player := world.OperatorPlayer{
		OperatorPlayerSummary: summary,
		WorldID:               "westgate", BoardDay: "2026-12-09",
		RemainingMovement: 60, MovementRevision: 3, CompanyGold: 24, CompanyRevision: 5,
		Town: &town, Heroes: []world.OperatorPlayerHero{hero},
	}
	edits := make(chan world.OperatorPlayerEdit, 1)
	client, _ := testWorld(t, func(mux *http.ServeMux) {
		mux.HandleFunc("GET /v1/admin/status", func(w http.ResponseWriter, _ *http.Request) {
			_ = json.NewEncoder(w).Encode(world.OperatorStatus{})
		})
		mux.HandleFunc("GET /v1/admin/players", func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("world_id") != "westgate" {
				t.Error("player list lost selected realm")
			}
			_ = json.NewEncoder(w).Encode(world.OperatorPlayerPage{Players: []world.OperatorPlayerSummary{summary}})
		})
		mux.HandleFunc("GET /v1/admin/player", func(w http.ResponseWriter, r *http.Request) {
			if query := r.URL.Query(); query.Get("world_id") != "westgate" || query.Get("ruler_id") != "mira" {
				t.Error("player editor lost selected ruler or realm")
			}
			_ = json.NewEncoder(w).Encode(player)
		})
		mux.HandleFunc("POST /v1/admin/player", func(w http.ResponseWriter, r *http.Request) {
			var edit world.OperatorPlayerEdit
			if err := json.NewDecoder(r.Body).Decode(&edit); err != nil {
				t.Error(err)
			}
			edits <- edit
			_ = json.NewEncoder(w).Encode(player)
		})
		emptyRulerList(mux)
	})
	term := openTerminal(t, client)
	output := term.waitFor(t, 0, "A  Administration")
	press := actorTestPress(t, term, &output)
	press("A", "The Realms Administration")
	press("E", "Mira of Westgate")
	press("1", "Edit movement and gold")
	press("M", "Town treasury gold  20")
	press("42\t85\t90\r", "Player changes saved.")
	balances := <-edits
	if balances.WorldID != player.WorldID || balances.RulerID != player.ID || balances.BoardDay != player.BoardDay ||
		balances.MovementRevision != 3 || balances.CompanyRevision != 5 || balances.TownRevision != 7 || balances.TownID != town.ID ||
		balances.RemainingMovement == nil || *balances.RemainingMovement != 42 ||
		balances.CompanyGold == nil || *balances.CompanyGold != 85 ||
		balances.TownGold == nil || *balances.TownGold != 90 {
		t.Fatalf("unexpected balance edit: %+v", balances)
	}
	press("B", "Mira of Westgate")
	press("B", "The Realms Administration")
	press("B", "A  Administration")
	press("P", "[Q] Return to BBS")
	term.send(t, "Q")
	term.waitExit(t)
}
