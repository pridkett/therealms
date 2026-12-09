package worker

import (
	"context"
	"database/sql"
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/pridkett/therealms/internal/court"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/siege"
	"github.com/pridkett/therealms/internal/town"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

func TestCourtResettlementStaggersReservesAndKeepsOccupiedStores(t *testing.T) {
	now := instant("2026-12-09T12:00:00Z")
	config, clock := timedConfig(t, now)
	client, stop, ctx := runTimedWorld(t, config)
	defender, scope := foundCourtRuler(t, ctx, client, config.WorldID, "Larkwall")
	attacker := foundTradeRuler(t, ctx, client, config.WorldID, "Marshlord")
	company, err := client.Founder(ctx, scope)
	if err != nil {
		t.Fatal(err)
	}
	originalName := company.Town.Name
	original := getCourt(t, ctx, client, scope).Holdings[0]
	for i, hero := range company.Heroes[1:] {
		courtOrder(t, ctx, client, scope, fmt.Sprintf("station-%d", i), "station", original.ID, hero.ID)
	}
	if _, err := client.SetCourtDelay(ctx, world.CourtSettings{WorldID: config.WorldID, Days: 2}); err != nil {
		t.Fatal(err)
	}
	stop()
	originalStores := town.Goods{Grain: 25, Timber: 11, Stone: 9, Gold: 51}
	configureTradeFixture(t, config, now, []tradeFixtureTown{{ref: defender, home: original.At, stores: originalStores}})
	updateTradeFixture(t, config, func(tx *sql.Tx) error {
		s := courtFixtureStore(t, config)
		if err := s.captureOccupation(t.Context(), tx, siege.State{TownOrigin: defender.RulerID, Town: originalName, TownAt: original.At,
			Attacker: attacker.RulerID, Defender: defender.RulerID}, "first-conquest", now); err != nil {
			return err
		}
		// The physical pump house was secured before the town fell.
		_, err := tx.ExecContext(t.Context(), `INSERT INTO westgate_site(world_id,cycle,revision,last_action_ns,idle_until_ns,freight_ready)
			VALUES(?,1,1,0,0,1)`, scope.WorldID)
		return err
	})
	client, stop, ctx = runTimedWorld(t, config)
	scope = resumeTradeRuler(t, ctx, client, defender)
	exile := getCourt(t, ctx, client, scope)
	ready := instant("2026-12-11T07:00:00Z")
	if !exile.Exile.Active() || !exile.Exile.ReadyAt.Equal(ready) || len(exile.Holdings) != 0 || len(exile.Offers) != 0 || len(exile.Reserve) != 2 ||
		exile.Reserve[0].Status != court.Evacuating || !exile.Reserve[0].ETA.After(now) || exile.Reserve[0].GoingTo.Kind != "camp" {
		t.Fatalf("last town's loss did not evacuate the reserves and pin two board days: %+v", exile)
	}
	_, err = client.OrderRecruit(ctx, world.RecruitOrder{Scope: scope, CommandID: "dismiss-in-exile", Action: "dismiss", HeroID: company.Heroes[0].ID})
	checkRemoteError(t, err, "court_order_unavailable")
	current, err := client.Founder(ctx, scope)
	if err != nil || !reflect.DeepEqual(current.Heroes, company.Heroes[:1]) {
		t.Fatalf("the field lineup changed when the court went into exile: %+v, %v", current, err)
	}
	_, err = client.OrderFounder(ctx, world.FounderOrder{Scope: scope, CommandID: "reorder-in-exile", Revision: current.Revision,
		Order: founder.Command{Kind: founder.Reorder, Order: []string{current.Heroes[0].ID}}})
	checkRemoteError(t, err, "court_order_unavailable")
	clock.Store(ready.Add(-time.Second).UnixNano())
	before := getCourt(t, ctx, client, scope)
	if len(before.Offers) != 0 || before.Reserve[0].Status != court.Displaced || before.Reserve[0].At == original.At {
		t.Fatalf("the reserves did not physically evacuate before eligibility: %+v", before)
	}
	stop()
	clock.Store(ready.UnixNano())
	client, _, ctx = runTimedWorld(t, config)
	scope = resumeTradeRuler(t, ctx, client, defender)
	available := getCourt(t, ctx, client, scope)
	if len(available.Offers) < 2 || !available.Exile.Notified || !slices.ContainsFunc(available.Offers, func(site court.Site) bool {
		return site.Kind == "cleared interior" && site.At == travel.PumpHouse
	}) {
		t.Fatalf("offline recovery did not offer the frontier and cleared interior: %+v", available)
	}
	checkSiegeMail(t, ctx, client, scope, "Resettlement is available")
	offer := available.Offers[0]
	claim := world.CourtOrder{Scope: scope, CommandID: "found-once", Order: world.CourtCommand{Action: "found", Site: offer.ID}}
	founded, err := client.OrderCourt(ctx, claim)
	if err != nil || founded.View.Exile.Active() || len(founded.View.Holdings) != 1 || founded.View.Holdings[0].At != offer.At {
		t.Fatalf("the chosen site did not found a new court: %+v, %v", founded, err)
	}
	seat := founded.View.Holdings[0]
	if seat.ID == original.ID || seat.ID != founded.View.Exile.GrantedSite || founded.View.Reserve[0].Status != court.Returning ||
		!founded.View.Reserve[1].ETA.Equal(founded.View.Reserve[0].ETA.Add(6*time.Hour)) {
		t.Fatalf("new site reused the former site or failed to stagger arrivals: %+v", founded)
	}
	replayed, err := client.OrderCourt(ctx, claim)
	if err != nil || !reflect.DeepEqual(founded, replayed) {
		t.Fatalf("a repeated resettlement did not return its first receipt: %+v, %v", replayed, err)
	}
	claim.CommandID, claim.Order.Site = "different-grant", available.Offers[1].ID
	_, err = client.OrderCourt(ctx, claim)
	checkRemoteError(t, err, "court_order_unavailable")
	home, err := client.Town(ctx, scope)
	if err != nil || home.State.Name != offer.Name || home.State.Households != 6 || home.State.Citizens != 6 ||
		home.State.Stores != (town.Goods{Grain: 8, Timber: 4, Stone: 2, Gold: 30}) || home.Purse != company.Purse {
		t.Fatalf("the new governor did not use the new seat's stores and the original party purse: %+v, %v", home, err)
	}
	if trade, err := client.Trade(ctx, scope); err != nil || len(trade.Wagons) == 0 || trade.Wagons[0].Home != seat.At {
		t.Fatalf("trade did not recognize the new seat: %+v, %v", trade, err)
	}
	victor := resumeTradeRuler(t, ctx, client, attacker)
	conquests := getSiegeView(t, ctx, client, victor).Conquests
	if len(conquests) != 1 || conquests[0].Name != originalName || conquests[0].Controller != attacker.RulerID || conquests[0].Stores != originalStores {
		t.Fatalf("resettlement altered the captured town: %+v", conquests)
	}
	_, err = client.OrderCourt(ctx, world.CourtOrder{Scope: scope, CommandID: "field-too-soon",
		Order: world.CourtCommand{Action: "field", Site: seat.ID, Hero: company.Heroes[1].ID}})
	checkRemoteError(t, err, "court_order_unavailable")
	clock.Store(founded.View.Reserve[0].ETA.UnixNano())
	first := getCourt(t, ctx, client, scope)
	if first.Reserve[0].Status != court.Stationed || first.Reserve[1].Status != court.Returning {
		t.Fatalf("the second reserve arrived simultaneously with the first: %+v", first.Reserve)
	}
	courtOrder(t, ctx, client, scope, "field-first", "field", seat.ID, company.Heroes[1].ID)
	clock.Store(founded.View.Reserve[1].ETA.UnixNano())
	courtOrder(t, ctx, client, scope, "field-second", "field", seat.ID, company.Heroes[2].ID)
	current, err = client.Founder(ctx, scope)
	if err != nil || current.Town.Name != offer.Name || len(current.Heroes) != 3 || current.Heroes[1].ID != company.Heroes[1].ID ||
		current.Heroes[2].ID != company.Heroes[2].ID || !reflect.DeepEqual(current.Heroes[2].Gear, company.Heroes[2].Gear) {
		t.Fatalf("reserve return replaced the adventurers or their gear: %+v, %v", current, err)
	}
}

func TestCourtEvacuatesReservesToOtherOwnedTown(t *testing.T) {
	now := instant("2026-12-09T12:00:00Z")
	config, clock := timedConfig(t, now)
	client, stop, ctx := runTimedWorld(t, config)
	defender, scope := foundCourtRuler(t, ctx, client, config.WorldID, "Lanternwall")
	attacker := foundTradeRuler(t, ctx, client, config.WorldID, "Westfolk")
	second := foundTradeRuler(t, ctx, client, config.WorldID, "Roadwatch")
	company, err := client.Founder(ctx, scope)
	if err != nil {
		t.Fatal(err)
	}
	original := getCourt(t, ctx, client, scope).Holdings[0]
	courtOrder(t, ctx, client, scope, "station-for-evacuation", "station", original.ID, company.Heroes[1].ID)
	stop()
	safeAt := travel.Hex{Q: original.At.Q + 2, R: original.At.R}
	configureTradeFixture(t, config, now, []tradeFixtureTown{{ref: defender, home: original.At}, {ref: attacker, home: travel.Hex{Q: 10}}, {ref: second, home: safeAt}})
	updateTradeFixture(t, config, func(tx *sql.Tx) error {
		s := courtFixtureStore(t, config)
		alternate, err := loadTown(t.Context(), tx, founder.Key{WorldID: config.WorldID, RulerID: second.RulerID})
		if err != nil {
			return err
		}
		if err := s.captureOccupation(t.Context(), tx, siege.State{TownOrigin: second.RulerID, Town: alternate.Name, TownAt: safeAt,
			Attacker: defender.RulerID, Defender: second.RulerID}, "earlier-capture", now.Add(-time.Hour)); err != nil {
			return err
		}
		return s.captureOccupation(t.Context(), tx, siege.State{TownOrigin: defender.RulerID, Town: original.Name, TownAt: original.At,
			Attacker: attacker.RulerID, Defender: defender.RulerID}, "capture-original", now)
	})
	client, _, ctx = runTimedWorld(t, config)
	scope = resumeTradeRuler(t, ctx, client, defender)
	fallback := getCourt(t, ctx, client, scope)
	reserve := fallback.Reserve[0]
	if fallback.Exile.Active() || fallback.Primary != second.RulerID || reserve.Status != court.Evacuating ||
		reserve.GoingTo.ID != second.RulerID || !reserve.ETA.After(now) || reserve.At != original.At {
		t.Fatalf("the reserve did not evacuate to the alternative town: %+v", fallback)
	}
	clock.Store(reserve.ETA.UnixNano())
	arrived := getCourt(t, ctx, client, scope)
	if arrived.Reserve[0].Status != court.Stationed || arrived.Reserve[0].At != safeAt || arrived.Reserve[0].Site != second.RulerID {
		t.Fatalf("reserve stayed at the defeated town after arrival: %+v", arrived)
	}
}

func foundCourtRuler(t *testing.T, ctx context.Context, client *world.Client, worldID, name string) (world.RulerRef, world.Scope) {
	t.Helper()
	owner := world.OwnerRef{WorldID: worldID, OwnerID: "court-" + name}
	r, scope := foundRecruitTown(t, ctx, client, owner, name, "westgate-ford", 3)
	return world.RulerRef{WorldID: worldID, OwnerID: owner.OwnerID, RulerID: r.ID}, scope
}

func getCourt(t *testing.T, ctx context.Context, client *world.Client, scope world.Scope) world.CourtView {
	t.Helper()
	view, err := client.Court(ctx, scope)
	if err != nil {
		t.Fatal(err)
	}
	return view
}

func courtOrder(t *testing.T, ctx context.Context, client *world.Client, scope world.Scope, id, action, site, hero string) {
	t.Helper()
	if _, err := client.OrderCourt(ctx, world.CourtOrder{Scope: scope, CommandID: id, Order: world.CourtCommand{Action: action, Site: site, Hero: hero}}); err != nil {
		t.Fatalf("%s: %v", id, err)
	}
}

func courtFixtureStore(t *testing.T, config Config) *store {
	t.Helper()
	clock, err := newBoardClock(config.BoardZone, config.BoardReset)
	if err != nil {
		t.Fatal(err)
	}
	return &store{worldID: config.WorldID, clock: clock}
}

func TestCourtUpgradeUsesRecordedConquestDate(t *testing.T) {
	now := instant("2026-12-09T12:00:00Z")
	config, clock := timedConfig(t, now)
	client, stop, ctx := runTimedWorld(t, config)
	defender, scope := foundCourtRuler(t, ctx, client, config.WorldID, "Highcourt")
	attacker := foundTradeRuler(t, ctx, client, config.WorldID, "Valeguard")
	original := getCourt(t, ctx, client, scope).Holdings[0]
	stop()
	updateTradeFixture(t, config, func(tx *sql.Tx) error {
		// A pre-court worker recorded the physical takeover without an exile.
		return recordOccupation(t.Context(), tx, scope.WorldID, original.ID, attacker.RulerID, defender.RulerID, "old-takeover", original.At, now)
	})
	clock.Store(now.Add(4 * town.Day).UnixNano())
	client, _, ctx = runTimedWorld(t, config)
	scope = resumeTradeRuler(t, ctx, client, defender)
	view := getCourt(t, ctx, client, scope)
	if !view.Exile.Begun.Equal(now) || !view.Exile.ReadyAt.Equal(instant("2026-12-12T07:00:00Z")) || !view.Exile.Notified || len(view.Offers) == 0 {
		t.Fatalf("the upgrade restarted or skipped the recorded exile: %+v", view)
	}
	checkSiegeMail(t, ctx, client, scope, "Resettlement is available")
}
