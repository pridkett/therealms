package worker

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/world"
)

func TestOperatorPlayerListPagesAcrossOwnersInsideOneWorld(t *testing.T) {
	config, _ := timedConfig(t, instant("2026-12-09T12:00:00Z"))
	client, _, ctx := runTimedWorld(t, config)
	fixture, err := openStore(ctx, config.Database, config.WorldID)
	if err != nil {
		t.Fatal(err)
	}
	_, insertErr := fixture.db.ExecContext(ctx, `INSERT INTO rulers(world_id,ruler_id,owner_id) VALUES(?,?,?)`, config.WorldID, "seat:fixture", "reserved-seat")
	closeErr := fixture.db.Close()
	if insertErr != nil || closeErr != nil {
		t.Fatalf("seed a synthetic seat: insert %v, close %v", insertErr, closeErr)
	}
	var known []string
	for i, name := range []string{"Edda the Elder", "Finn of the Marches", "Carys Stonehand"} {
		owner := world.OwnerRef{WorldID: config.WorldID, OwnerID: world.BBSOwnerID("test-board", int64(i+1))}
		ruler, err := client.CreateRuler(ctx, world.CreateRuler{OwnerRef: owner, Name: name, RequestID: "create"})
		if err != nil {
			t.Fatal(err)
		}
		known = append(known, ruler.ID)
	}
	slices.Sort(known)
	var actual []string
	query := world.OperatorPlayerQuery{WorldID: config.WorldID, Limit: 1}
	for range len(known) {
		page, err := client.ListOperatorPlayers(ctx, query)
		if err != nil || len(page.Players) != 1 {
			t.Fatalf("page after %q = %+v, %v", query.After, page, err)
		}
		actual = append(actual, page.Players[0].ID)
		query.After = page.Next
	}
	if !slices.Equal(actual, known) || query.After != "" {
		t.Fatalf("pagination returned %q with remaining cursor %q, want %q", actual, query.After, known)
	}
	query.Search = "  fInN Of  "
	page, err := client.ListOperatorPlayers(ctx, query)
	if err != nil || len(page.Players) != 1 || page.Players[0].Name != "Finn of the Marches" {
		t.Fatalf("partial-name search = %+v, %v", page, err)
	}
	query.Search = page.Players[0].ID
	page, err = client.ListOperatorPlayers(ctx, query)
	if err != nil || len(page.Players) != 1 || page.Players[0].Name != "Finn of the Marches" {
		t.Fatalf("ID search = %+v, %v", page, err)
	}
	query.WorldID = "wrong-realm"
	_, err = client.ListOperatorPlayers(ctx, query)
	checkRemoteError(t, err, "wrong_world")
	_, err = client.OperatorPlayer(ctx, "wrong-realm", known[0])
	checkRemoteError(t, err, "wrong_world")
	_, err = client.OperatorPlayer(ctx, config.WorldID, "absent-ruler")
	checkRemoteError(t, err, "player_unavailable")
	_, err = client.OperatorPlayer(ctx, config.WorldID, "seat:fixture")
	checkRemoteError(t, err, "player_unavailable")
}

func TestOperatorPlayerEditsPersistWithoutChangingPlayReceipts(t *testing.T) {
	config, _ := timedConfig(t, instant("2026-12-09T12:00:00Z"))
	client, _, ctx := runTimedWorld(t, config)
	ref, scope := createWestgateFounder(t, ctx, client, config.WorldID)
	company := buildWestgateCompany(t, ctx, client, scope, []founder.Class{founder.Fighter})
	initial, err := client.OperatorPlayer(ctx, ref.WorldID, ref.RulerID)
	if err != nil || initial.Town == nil || len(initial.Heroes) != 1 || initial.MovementRevision != 0 ||
		initial.RemainingMovement != 96 || initial.CompanyGold != founder.FoundingPurse || !initial.Occupied {
		t.Fatalf("initial player detail = %+v, %v", initial, err)
	}
	command := world.SpendMovement{Scope: scope, CommandID: "old-spend", Amount: 12}
	prior, err := client.SpendMovement(ctx, command)
	if err != nil || prior.Outcome != world.Spent {
		t.Fatalf("normal movement spend = %+v, %v", prior, err)
	}
	before, err := client.OperatorPlayer(ctx, ref.WorldID, ref.RulerID)
	if err != nil || before.RemainingMovement != 84 || before.MovementRevision != 1 {
		t.Fatalf("player detail after spend = %+v, %v", before, err)
	}
	townBefore := getTown(t, ctx, client, scope).State
	movement, companyGold, townGold := 126, 0, 654
	request := world.OperatorPlayerEdit{
		WorldID: ref.WorldID, RulerID: ref.RulerID, BoardDay: before.BoardDay,
		MovementRevision: before.MovementRevision, CompanyRevision: before.CompanyRevision,
		TownID: before.Town.ID, TownRevision: before.Town.Revision,
		RemainingMovement: &movement, CompanyGold: &companyGold, TownGold: &townGold,
		Hero: &world.OperatorHeroEdit{ID: before.Heroes[0].ID, Name: "  Idris Élan  "},
	}
	updated, err := client.EditOperatorPlayer(ctx, request)
	if err != nil || updated.RemainingMovement != movement || updated.MovementRevision != before.MovementRevision+1 ||
		updated.CompanyGold != companyGold || updated.CompanyRevision != before.CompanyRevision+1 ||
		updated.Town == nil || updated.Town.Gold != townGold || updated.Town.Revision != before.Town.Revision+1 || updated.Heroes[0].Name != "Idris Élan" {
		t.Fatalf("player edit = %+v, %v", updated, err)
	}
	company.Revision++
	company.Purse, company.Heroes[0].Name = companyGold, "Idris Élan"
	gotCompany, err := client.Founder(ctx, scope)
	if err != nil || !reflect.DeepEqual(gotCompany, company) {
		t.Fatalf("player edit changed unrelated company state: got %+v, want %+v, error %v", gotCompany, company, err)
	}
	townBefore.Stores.Gold = townGold
	townBefore.Revision++
	gotTown := getTown(t, ctx, client, scope).State
	if !reflect.DeepEqual(gotTown, townBefore) {
		t.Fatalf("player edit changed unrelated town state: got %+v, want %+v", gotTown, townBefore)
	}
	replay, err := client.SpendMovement(ctx, command)
	if err != nil || !reflect.DeepEqual(replay, prior) {
		t.Fatalf("ordinary receipt after operator edit = %+v, want %+v, error %v", replay, prior, err)
	}
	next, err := client.SpendMovement(ctx, world.SpendMovement{Scope: scope, CommandID: "after-edit", ExpectedRevision: updated.MovementRevision, Amount: 6})
	if err != nil || next.Outcome != world.Spent || next.Snapshot.RemainingMovement != movement-6 || next.EventCursor != prior.EventCursor+1 {
		t.Fatalf("next ordinary spend = %+v, %v", next, err)
	}
}

func TestOperatorPlayerRejectsStaleOrInvalidCompoundEdits(t *testing.T) {
	start := instant("2026-12-09T12:00:00Z")
	config, clock := timedConfig(t, start)
	client, _, ctx := runTimedWorld(t, config)
	ref, scope := createWestgateFounder(t, ctx, client, config.WorldID)
	buildWestgateCompany(t, ctx, client, scope, []founder.Class{founder.Fighter})
	before, err := client.OperatorPlayer(ctx, ref.WorldID, ref.RulerID)
	if err != nil {
		t.Fatal(err)
	}
	amount, gold := 0, 99
	_, err = client.SpendMovement(ctx, world.SpendMovement{Scope: scope, CommandID: "concurrent-play", Amount: 12})
	if err != nil {
		t.Fatal(err)
	}
	edit := world.OperatorPlayerEdit{
		WorldID: ref.WorldID, RulerID: ref.RulerID, BoardDay: before.BoardDay,
		MovementRevision: before.MovementRevision, CompanyRevision: before.CompanyRevision,
		RemainingMovement: &amount, CompanyGold: &gold,
	}
	_, err = client.EditOperatorPlayer(ctx, edit)
	checkRemoteError(t, err, "player_changed")
	current, err := client.OperatorPlayer(ctx, ref.WorldID, ref.RulerID)
	if err != nil || current.CompanyGold != before.CompanyGold || current.CompanyRevision != before.CompanyRevision || current.RemainingMovement != 84 {
		t.Fatalf("stale compound edit changed an unrelated balance: %+v, %v", current, err)
	}
	edit.MovementRevision = current.MovementRevision
	edit.Hero = &world.OperatorHeroEdit{ID: current.Heroes[0].ID, Name: strings.Repeat("é", world.MaxOperatorHeroName+1)}
	_, err = client.EditOperatorPlayer(ctx, edit)
	checkRemoteError(t, err, "invalid_player_edit")
	edit.Hero = &world.OperatorHeroEdit{ID: "not-my-hero", Name: "Somebody"}
	_, err = client.EditOperatorPlayer(ctx, edit)
	checkRemoteError(t, err, "player_hero_unavailable")
	edit.Hero = nil
	edit.TownID, edit.TownRevision, edit.TownGold = "other-seat", current.Town.Revision, &gold
	_, err = client.EditOperatorPlayer(ctx, edit)
	checkRemoteError(t, err, "player_changed")
	unchanged, err := client.OperatorPlayer(ctx, ref.WorldID, ref.RulerID)
	if err != nil || !reflect.DeepEqual(unchanged, current) {
		t.Fatalf("invalid requests changed player details: got %+v, want %+v, error %v", unchanged, current, err)
	}
	// An otherwise matching bulk edit must not overwrite a different day's row.
	clock.Store(start.Add(24 * time.Hour).UnixNano())
	edit.TownGold, edit.MovementRevision = nil, 0
	_, err = client.EditOperatorPlayer(ctx, edit)
	checkRemoteError(t, err, "player_changed")
	newDay, err := client.OperatorPlayer(ctx, ref.WorldID, ref.RulerID)
	if err != nil || newDay.BoardDay == before.BoardDay || newDay.RemainingMovement != 96 || newDay.MovementRevision != 0 || newDay.CompanyGold != before.CompanyGold {
		t.Fatalf("new board day after stale save = %+v, %v", newDay, err)
	}
	edit.BoardDay = newDay.BoardDay
	updated, err := client.EditOperatorPlayer(ctx, edit)
	if err != nil || updated.RemainingMovement != 0 || updated.MovementRevision != 1 || updated.CompanyGold != gold {
		t.Fatalf("valid balance override on a fresh day = %+v, %v", updated, err)
	}
}
