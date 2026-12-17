package worker

import (
	"context"
	"database/sql"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/pridkett/therealms/internal/caravan"
	"github.com/pridkett/therealms/internal/outpost"
	"github.com/pridkett/therealms/internal/town"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

func TestSettlerRaceAndSevenSuppliedDaysAcrossRestarts(t *testing.T) {
	now := instant("2026-12-09T12:00:00Z")
	config, clock := timedConfig(t, now)
	client, stop, ctx := runTimedWorld(t, config)
	older := foundTradeRuler(t, ctx, client, config.WorldID, "Oldford")
	younger := foundTradeRuler(t, ctx, client, config.WorldID, "Newford")
	stop()

	location, west, east := settlerRaceRoad(t, config.WorldID)
	stock := town.Goods{Gold: 140, Grain: 50, Timber: 40, Stone: 8}
	configureTradeFixture(t, config, now.Add(20*town.Day), []tradeFixtureTown{
		{ref: older, home: west[0], stores: stock},
		{ref: younger, home: east[0], stores: stock},
	})
	updateTradeFixture(t, config, func(tx *sql.Tx) error {
		for i, ref := range []world.RulerRef{older, younger} {
			scope := world.Scope{WorldID: ref.WorldID, RulerID: ref.RulerID}
			for _, at := range [][]travel.Hex{west, east}[i] {
				if err := recordExploration(t.Context(), tx, scope, at); err != nil {
					return err
				}
			}
		}
		return nil
	})

	client, stop, ctx = runTimedWorld(t, config)
	a := resumeTradeRuler(t, ctx, client, older)
	b := resumeTradeRuler(t, ctx, client, younger)
	checkMapSite := func(kind string, developing bool) {
		t.Helper()
		survey, err := client.SurveyFrontier(ctx, a)
		if err != nil {
			t.Fatal(err)
		}
		index := slices.IndexFunc(survey.Settlements, func(site world.Settlement) bool { return site.At == location })
		if index < 0 || survey.Settlements[index].Kind != kind || survey.Settlements[index].Developing != developing {
			t.Fatalf("survey should identify %v as %s, got %+v", location, kind, survey.Settlements)
		}
	}
	checkMapSite(world.SettlementFounding, false)
	for _, scope := range []world.Scope{a, b} {
		view := getTown(t, ctx, client, scope)
		_, err := client.OrderTown(ctx, world.TownOrder{Scope: scope, CommandID: "prepare-settlers", Revision: view.State.Revision,
			Directive: "fund", Project: "settler-stores"})
		if err != nil {
			t.Fatal(err)
		}
	}
	dispatch := now.Add(town.Day)
	_, err := client.OrderTrade(ctx, world.TradeOrder{Scope: a, CommandID: "too-soon", Order: world.TradeCommand{Directive: "seek_outpost", Wagon: getTrade(t, ctx, client, a).Wagons[0].ID}})
	if err == nil || !strings.Contains(err.Error(), "queued") || !strings.Contains(err.Error(), dispatch.Format(time.RFC3339)) {
		t.Fatalf("queued stores: %v", err)
	}
	clock.Store(dispatch.UnixNano())
	// The younger ruler sends the lower wagon ID first within the same second.
	// The settled game creation order decides the tie at the destination.
	yw := getTrade(t, ctx, client, b).Wagons[0].ID
	ow := getTrade(t, ctx, client, a).Wagons[0].ID
	youngerOrder := world.TradeCommand{Directive: "settle", Primary: &location, Wagon: yw, Path: east}
	olderOrder := world.TradeCommand{Directive: "settle", Primary: &location, Wagon: ow, Path: west}
	startedB := tradeOrder(t, ctx, client, b, "settle-east", youngerOrder)
	startedA := tradeOrder(t, ctx, client, a, "settle-west", olderOrder)
	if len(startedA.View.Outposts) != 0 || len(startedB.View.Outposts) != 0 {
		t.Fatal("a departure claimed the contested site")
	}
	for _, scope := range []world.Scope{a, b} {
		state := getTown(t, ctx, client, scope).State
		if state.Households != 8 || state.Citizens != 8 {
			t.Fatalf("departing citizens remained at home: %+v", state)
		}
	}
	reached := dispatch.Add(2 * town.Day)
	clock.Store(reached.UnixNano())
	awarded := findOutpost(t, ctx, client, a)
	loser := getTrade(t, ctx, client, b)
	if awarded.At != location || !awarded.FoundedAt.Equal(reached) || awarded.Days != 0 ||
		len(loser.Outposts) != 0 || loser.Wagons[0].Voyage.Purpose != outpost.Return {
		t.Fatalf("tied arrival did not award the established ruler and send the loser home: %+v, %+v", awarded, loser)
	}
	checkMapSite(world.SettlementOutpost, true)
	clock.Store(reached.Add(town.Day).UnixNano())
	paused := findOutpost(t, ctx, client, a)
	if paused.Days != 1 || !paused.NextDay.IsZero() || paused.Waiting == "" {
		t.Fatalf("unfunded development should pause at one day: %+v", paused)
	}
	clock.Store(reached.Add(2 * town.Day).UnixNano())
	returned := getTrade(t, ctx, client, b).Wagons[0]
	loserTown := getTown(t, ctx, client, b).State
	winnerTown := getTown(t, ctx, client, a).State
	if !returned.Ready(east[0]) || len(getTrade(t, ctx, client, b).Outposts) != 0 ||
		loserTown.Stores.Grain != 42 || loserTown.Households != 12 || loserTown.Citizens != 12 || winnerTown.Households != 8 {
		t.Fatalf("losing settlers and their goods failed to return once: %+v", returned)
	}
	standing := world.TradeCommand{Directive: "stand_supply", Site: awarded.ID, Bundles: 2, Path: west}
	saved := tradeOrder(t, ctx, client, a, "supply-two", standing)
	shipping := getTrade(t, ctx, client, a).Wagons[0]
	if shipping.Phase != caravan.Supplies || shipping.Voyage.Grain != 8 || shipping.Voyage.Timber != 4 {
		t.Fatalf("the standing order did not send a physical supply wagon: %+v", shipping)
	}
	clock.Store(reached.Add(7 * town.Day).UnixNano())
	if middle := findOutpost(t, ctx, client, a); middle.Days != 3 || !middle.NextDay.IsZero() {
		t.Fatalf("second supply interruption miscounted elapsed days: %+v", middle)
	}
	stop()

	clock.Store(reached.Add(14*town.Day - time.Second).UnixNano())
	client, _, ctx = runTimedWorld(t, config)
	a = resumeTradeRuler(t, ctx, client, older)
	almost := findOutpost(t, ctx, client, a)
	if almost.Days != 6 || !almost.MaturedAt.IsZero() {
		t.Fatalf("an offline interval skipped a supported day: %+v", almost)
	}
	clock.Store(reached.Add(14 * town.Day).UnixNano())
	mature := findOutpost(t, ctx, client, a)
	if mature.Days != 7 || !mature.MaturedAt.Equal(reached.Add(14*town.Day)) || mature.Standing == nil || mature.Households != 4 {
		t.Fatalf("maturity did not occur at the seventh supplied day: %+v", mature)
	}
	checkMapSite(world.SettlementTown, false)
	if replay := tradeOrder(t, ctx, client, a, "supply-two", standing); !reflect.DeepEqual(saved, replay) {
		t.Fatal("replaying the standing order changed the finished settlement")
	}
	if after := findOutpost(t, ctx, client, a); !reflect.DeepEqual(mature, after) {
		t.Fatal("an old command reopened a mature town")
	}
}

func TestSettlerPriorityUsesDispatchSecondBeforeRulerOrder(t *testing.T) {
	now := instant("2026-12-09T12:00:00Z")
	earlier := caravan.Wagon{ID: "wagon-10", Next: now.Add(48 * time.Hour),
		Voyage: &outpost.Voyage{Purpose: outpost.Found, Started: now, RulerOrder: 2}}
	later := earlier
	later.ID = "wagon-1"
	later.Voyage = &outpost.Voyage{Purpose: outpost.Found, Started: now.Add(6 * time.Hour), RulerOrder: 1}
	if !voyagePriority(earlier, later) {
		t.Fatal("same arrival time did not favor the earlier dispatch second")
	}
	later.Voyage.Started = now.Add(800 * time.Millisecond)
	if !voyagePriority(later, earlier) {
		t.Fatal("dispatches in the same second did not favor the lower in-game ID")
	}
}

func settlerRaceRoad(t *testing.T, worldID string) (travel.Hex, []travel.Hex, []travel.Hex) {
	t.Helper()
	region := defaultRegion(worldID)
	// Past the atlas's east edge the road runs straight along r = 0.
	for q := 220; q < 400; q++ {
		at := travel.Hex{Q: q}
		var west, east []travel.Hex
		for d := 4; d >= 0; d-- {
			west = append(west, travel.Hex{Q: q - d})
			east = append(east, travel.Hex{Q: q + d})
		}
		if _, ok := region.OutpostOffer(at, []travel.Hex{west[0], east[0]}); ok {
			return at, west, east
		}
	}
	t.Fatal("generated world had no eligible road site")
	return travel.Hex{}, nil, nil
}

func findOutpost(t *testing.T, ctx context.Context, client *world.Client, scope world.Scope) outpost.State {
	t.Helper()
	view := getTrade(t, ctx, client, scope)
	if len(view.Outposts) != 1 {
		t.Fatalf("outpost count = %d: %+v", len(view.Outposts), view)
	}
	return view.Outposts[0]
}
