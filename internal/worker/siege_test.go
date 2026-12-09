package worker

import (
	"context"
	"database/sql"
	"reflect"
	"testing"
	"time"

	"github.com/pridkett/therealms/internal/armybattle"
	"github.com/pridkett/therealms/internal/formation"
	"github.com/pridkett/therealms/internal/outpost"
	"github.com/pridkett/therealms/internal/siege"
	"github.com/pridkett/therealms/internal/town"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

func TestSiegeSupplyGapAndObjectiveGateOccupation(t *testing.T) {
	now := instant("2026-12-09T12:00:00Z")
	config, clock := timedConfig(t, now)
	client, stop, ctx := runTimedWorld(t, config)
	attacker := foundTradeRuler(t, ctx, client, config.WorldID, "Marchward")
	defender := foundTradeRuler(t, ctx, client, config.WorldID, "Gateward")
	stop()
	home, camp, target := travel.Home, travel.Hex{Q: 2}, travel.Hex{Q: 3}
	stock := town.Goods{Grain: 40, Timber: 12, Stone: 8, Gold: 140}
	configureTradeFixture(t, config, now.Add(30*town.Day), []tradeFixtureTown{{ref: attacker, home: home, stores: stock}, {ref: defender, home: target, stores: stock}})
	updateTradeFixture(t, config, func(tx *sql.Tx) error {
		if err := stageSiegeArmy(t.Context(), tx, attacker, camp, now, 2, 4); err != nil {
			return err
		}
		if err := stageSiegeArmy(t.Context(), tx, defender, target, now, 1, 0); err != nil {
			return err
		}
		scope := world.Scope{WorldID: config.WorldID, RulerID: attacker.RulerID}
		return recordExploration(t.Context(), tx, scope, camp)
	})
	client, stop, ctx = runTimedWorld(t, config)
	a, d := resumeTradeRuler(t, ctx, client, attacker), resumeTradeRuler(t, ctx, client, defender)
	initial := getSiegeView(t, ctx, client, a)
	if len(initial.Targets) != 1 || initial.Targets[0].At != target {
		t.Fatalf("nearby known settlement could not be targeted: %+v", initial)
	}
	start := siegeOrder(t, ctx, client, a, "declare-week", world.SiegeCommand{Directive: "declare", Army: "siege-army", Target: defender.RulerID, Origin: defender.RulerID})
	if start.Siege.Phase != siege.Maintaining || start.Siege.Required != 7*town.Day || start.Siege.Grain != 2 {
		t.Fatalf("the two formations did not commit only their first ration: %+v", start)
	}
	if _, err := client.SetSiegeDuration(ctx, world.SiegeSettings{WorldID: config.WorldID, Days: 3}); err != nil {
		t.Fatal(err)
	}
	walkConvoyTest(t, ctx, client, a, "party-leaves-army", travel.Hex{Q: 1})
	clock.Store(now.Add(2 * town.Day).UnixNano())
	dry := getSiege(t, ctx, client, a, start.Siege.ID)
	if dry.Phase != siege.Dry || dry.Elapsed != 48*time.Hour || dry.Grain != 0 || !dry.EarliestAssault.IsZero() || dry.Required != 7*town.Day {
		t.Fatalf("stock exhaustion did not freeze the original siege at elapsed 48 hours: %+v", dry)
	}
	w := getTrade(t, ctx, client, a).Wagons[0].ID
	supplies := tradeOrder(t, ctx, client, a, "twelve-grain", world.TradeCommand{Directive: "supply_siege", Site: dry.ID, Wagon: w, Grain: 12})
	if supplies.View.Wagons[0].Voyage.Purpose != outpost.SiegeSupply || supplies.View.Wagons[0].Voyage.Grain != 12 {
		t.Fatalf("resupply did not leave the treasury in a physical wagon: %+v", supplies.View)
	}
	stop()

	clock.Store(now.Add(3 * town.Day).UnixNano())
	client, stop, ctx = runTimedWorld(t, config)
	a, d = resumeTradeRuler(t, ctx, client, attacker), resumeTradeRuler(t, ctx, client, defender)
	resumed := getSiege(t, ctx, client, a, dry.ID)
	dawn := now.Add(8 * town.Day)
	if resumed.Phase != siege.Maintaining || resumed.Elapsed != 48*time.Hour || resumed.Grain != 10 || !resumed.EarliestAssault.Equal(dawn) {
		t.Fatalf("day-three grain failed to project day-eight assault: %+v", resumed)
	}
	checkSiegeMail(t, ctx, client, d, "Siege supply restored")
	clock.Store(dawn.Add(-time.Second).UnixNano())
	_, err := client.OrderSiege(ctx, world.SiegeOrder{Scope: a, CommandID: "too-soon", Order: world.SiegeCommand{Directive: "storm", ID: dry.ID}})
	checkRemoteError(t, err, "siege_order_unavailable")
	clock.Store(dawn.UnixNano())
	ready := getSiege(t, ctx, client, a, dry.ID)
	if ready.Phase != siege.Ready || ready.Elapsed != 168*time.Hour || ready.Grain != 2 {
		t.Fatalf("seven supplied days were not settled at the exact instant: %+v", ready)
	}
	storm := siegeOrder(t, ctx, client, a, "storm", world.SiegeCommand{Directive: "storm", ID: dry.ID})
	field := convoyField(t, ctx, client, a, storm.Siege.Battle)
	if storm.Siege.Phase != siege.Storming || field.Scene.Assault == nil || len(getSiegeView(t, ctx, client, d).Conquests) != 0 {
		t.Fatalf("the siege date or battle start captured the town prematurely: %+v", storm)
	}
	stop()

	unit := stageAssaultGate(t, config, a, field.ID)
	client, _, ctx = runTimedWorld(t, config)
	a, d = resumeTradeRuler(t, ctx, client, attacker), resumeTradeRuler(t, ctx, client, defender)
	step := func(scope world.Scope, id string, order armybattle.Order) world.FieldBattleReceipt {
		before := convoyField(t, ctx, client, scope, field.ID)
		reply, err := client.OrderFieldBattle(ctx, world.FieldBattleOrder{Scope: scope, CommandID: id, Battle: field.ID, Revision: before.Revision, Order: order})
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		return reply
	}
	step(d, "garrison-withdraws", armybattle.Order{Action: armybattle.Retreat})
	step(a, "open-gate", armybattle.Order{Action: armybattle.OpenGate, Actor: unit})
	step(a, "turn-after-gate", armybattle.Order{Action: armybattle.End})
	step(d, "garrison-turn-a", armybattle.Order{Action: armybattle.End})
	for i := 6; i <= 8; i++ {
		step(a, "cross-"+string(rune('0'+i)), armybattle.Order{Action: armybattle.Move, Actor: unit, To: armybattle.Point{X: i, Y: 4}})
	}
	step(a, "approach-square", armybattle.Order{Action: armybattle.End})
	step(d, "garrison-turn-b", armybattle.Order{Action: armybattle.End})
	step(a, "occupy-square", armybattle.Order{Action: armybattle.Move, Actor: unit, To: armybattle.Point{X: 9, Y: 4}})
	step(a, "hold-square", armybattle.Order{Action: armybattle.End})
	if len(getSiegeView(t, ctx, client, a).Conquests) != 0 {
		t.Fatal("the square transferred before a defending activation")
	}
	result := step(d, "end-garrison-activation", armybattle.Order{Action: armybattle.End})
	conquest := getSiegeView(t, ctx, client, a).Conquests
	if result.Battle.Scene.Winner != armybattle.Attacker || len(conquest) != 1 || conquest[0].Controller != attacker.RulerID ||
		conquest[0].Stores.Grain != stock.Grain || conquest[0].Battle != field.ID || getSiege(t, ctx, client, a, dry.ID).Phase != siege.Conquered {
		t.Fatalf("the decisive assault did not transfer the tracked settlement and its stores: %+v", conquest)
	}
	_, err = client.Town(ctx, d)
	checkRemoteError(t, err, "town_order_unavailable")
	replay, err := client.OrderFieldBattle(ctx, world.FieldBattleOrder{Scope: d, CommandID: "end-garrison-activation",
		Battle: field.ID, Revision: result.Battle.Revision - 1, Order: armybattle.Order{Action: armybattle.End}})
	if err != nil || !reflect.DeepEqual(replay, result) || len(getSiegeView(t, ctx, client, a).Conquests) != 1 {
		t.Fatal("final assault replay created another transfer")
	}
}

func stageSiegeArmy(ctx context.Context, tx *sql.Tx, ref world.RulerRef, at travel.Hex, now time.Time, units, grain int) error {
	state := formation.Empty()
	var refs []string
	for i := range units {
		id := string(rune('a' + i))
		state.Units[id] = formation.Unit{ID: id, Kind: formation.Spears, Name: "Veteran spears", Ready: true, HP: 24, At: at}
		refs = append(refs, id)
	}
	g, err := state.Company("siege-army", refs)
	if err != nil {
		return err
	}
	g.Grain = grain
	state.Groups[g.ID] = g
	return saveArmy(ctx, tx, founderRuler(world.Scope{WorldID: ref.WorldID, RulerID: ref.RulerID}), state)
}

func stageAssaultGate(t *testing.T, config Config, scope world.Scope, id string) string {
	t.Helper()
	var unit string
	updateTradeFixture(t, config, func(tx *sql.Tx) error {
		field, err := loadFieldBattle(t.Context(), tx, scope, id)
		if err != nil {
			return err
		}
		for i := range field.Scene.Pieces {
			p := &field.Scene.Pieces[i]
			if p.Side == armybattle.Attacker && unit == "" {
				unit = p.ID
				p.At = armybattle.Point{X: 5, Y: 4}
			}
		}
		return saveFieldBattle(t.Context(), tx, config.WorldID, field)
	})
	return unit
}

func checkSiegeMail(t *testing.T, ctx context.Context, c *world.Client, sc world.Scope, subject string) {
	t.Helper()
	msg, err := c.ListMail(ctx, sc, 0, 60)
	if err != nil {
		t.Fatal(err)
	}
	for _, letter := range msg.Notices {
		if letter.Subject == subject {
			return
		}
	}
	t.Fatalf("missing %q in %+v", subject, msg)
}

func siegeOrder(t *testing.T, ctx context.Context, c *world.Client, sc world.Scope, id string, order world.SiegeCommand) world.SiegeReceipt {
	t.Helper()
	out, err := c.OrderSiege(ctx, world.SiegeOrder{Scope: sc, CommandID: id, Order: order})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func getSiegeView(t *testing.T, ctx context.Context, c *world.Client, sc world.Scope) world.SiegeView {
	t.Helper()
	out, err := c.Sieges(ctx, sc)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func getSiege(t *testing.T, ctx context.Context, c *world.Client, sc world.Scope, id string) world.SiegeProjection {
	t.Helper()
	view := getSiegeView(t, ctx, c, sc)
	for _, st := range view.Sieges {
		if st.ID == id {
			return st
		}
	}
	t.Fatalf("missing siege %s in %+v", id, view.Sieges)
	return world.SiegeProjection{}
}

func TestReliefArmyBreaksTheSiegeAndDoesNotReopenFromTime(t *testing.T) {
	now := instant("2026-12-09T12:00:00Z")
	config, clock := timedConfig(t, now)
	client, stop, ctx := runTimedWorld(t, config)
	besieger := foundTradeRuler(t, ctx, client, config.WorldID, "Besieger")
	townOwner := foundTradeRuler(t, ctx, client, config.WorldID, "Townward")
	relief := foundTradeRuler(t, ctx, client, config.WorldID, "Riverward")
	stop()
	home, camp, target := travel.Home, travel.Hex{Q: 2}, travel.Hex{Q: 3}
	stock := town.Goods{Grain: 40, Timber: 12, Stone: 8, Gold: 140}
	configureTradeFixture(t, config, now.Add(30*town.Day), []tradeFixtureTown{
		{ref: besieger, home: home, stores: stock}, {ref: townOwner, home: target, stores: stock},
		{ref: relief, home: travel.Hex{R: 4}, stores: stock},
	})
	updateTradeFixture(t, config, func(tx *sql.Tx) error {
		if err := stageSiegeArmy(t.Context(), tx, besieger, camp, now, 2, 4); err != nil {
			return err
		}
		if err := stageSiegeArmy(t.Context(), tx, relief, camp, now, 1, 0); err != nil {
			return err
		}
		return recordExploration(t.Context(), tx, world.Scope{WorldID: config.WorldID, RulerID: besieger.RulerID}, camp)
	})
	client, _, ctx = runTimedWorld(t, config)
	a, r := resumeTradeRuler(t, ctx, client, besieger), resumeTradeRuler(t, ctx, client, relief)
	start := siegeOrder(t, ctx, client, a, "besiege-before-relief", world.SiegeCommand{Directive: "declare", Army: "siege-army", Target: townOwner.RulerID})
	clock.Store(now.Add(11 * time.Hour).UnixNano())
	battle, err := client.StartFieldBattle(ctx, world.FieldBattleStart{Scope: r, CommandID: "relief-reaches-camp", Army: "siege-army", Opponent: besieger.RulerID, Target: "siege-army"})
	if err != nil {
		t.Fatal(err)
	}
	paused := getSiege(t, ctx, client, a, start.Siege.ID)
	if battle.Battle.Siege != start.Siege.ID || paused.Phase != siege.Relief || paused.Elapsed != 11*time.Hour {
		t.Fatalf("relief battle did not interrupt the funded interval: %+v", paused)
	}
	_, err = client.OrderFieldBattle(ctx, world.FieldBattleOrder{Scope: a, CommandID: "besieger-retreats", Battle: battle.Battle.ID,
		Revision: battle.Battle.Revision, Order: armybattle.Order{Action: armybattle.Retreat}})
	if err != nil {
		t.Fatal(err)
	}
	clock.Store(now.Add(9 * town.Day).UnixNano())
	lifted := getSiege(t, ctx, client, a, start.Siege.ID)
	if lifted.Phase != siege.Lifted || lifted.Elapsed != 11*time.Hour || len(getSiegeView(t, ctx, client, a).Conquests) != 0 {
		t.Fatalf("relief did not end the siege or an old interval restarted it: %+v", lifted)
	}
}
