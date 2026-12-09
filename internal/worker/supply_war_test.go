package worker

import (
	"context"
	"database/sql"
	"fmt"
	"reflect"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pridkett/therealms/internal/armybattle"
	"github.com/pridkett/therealms/internal/caravan"
	"github.com/pridkett/therealms/internal/civic"
	"github.com/pridkett/therealms/internal/court"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/outpost"
	"github.com/pridkett/therealms/internal/siege"
	"github.com/pridkett/therealms/internal/town"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

type supplyWar struct {
	t                        *testing.T
	config                   Config
	clock                    *atomic.Int64
	now                      time.Time
	ctx                      context.Context
	client                   *world.Client
	stop                     func()
	march, court, shelter    world.RulerRef
	raider, defender, host   world.Scope
	home, town, ford, colony travel.Hex
	road                     []travel.Hex
	capturedWagon            string
	capturedStores           town.Goods
	capturedHouseholds       int
	conquest                 world.OccupiedTown
	guardHP                  int
	reserves                 []string
	exile                    court.Exile
}

func TestCampaignSupplyWarFromInterceptionToResettlement(t *testing.T) {
	war := newSupplyWar(t)
	war.stationReserves()
	war.interceptSettlers()
	war.supplyAndStorm()
	war.reopen()
	war.checkConquest()
	war.checkExile()
	war.razeAndAdmit()
	war.resettleCourt()
}

func newSupplyWar(t *testing.T) *supplyWar {
	t.Helper()
	now := instant("2026-12-09T12:00:00Z")
	config, clock := timedConfig(t, now)
	client, stop, ctx := runTimedWorld(t, config)
	w := &supplyWar{t: t, config: config, clock: clock, now: now}
	w.march = foundTradeRuler(t, ctx, client, config.WorldID, "Marchward")
	courtOwner := world.OwnerRef{WorldID: config.WorldID, OwnerID: "trade-Riverward"}
	court, courtScope := foundRecruitTown(t, ctx, client, courtOwner, "Riverward", "stoneford-rise", 3)
	w.court = world.RulerRef{WorldID: config.WorldID, OwnerID: courtOwner.OwnerID, RulerID: court.ID}
	w.shelter = foundTradeRuler(t, ctx, client, config.WorldID, "Harborward")
	opener, err := client.OrderPact(ctx, world.PactCommand{Scope: courtScope, CommandID: "ask-for-shelter", Action: "offer", Target: w.shelter.RulerID})
	if err != nil {
		t.Fatal(err)
	}
	host := resumeTradeRuler(t, ctx, client, w.shelter)
	if _, err := client.OrderPact(ctx, world.PactCommand{Scope: host, CommandID: "open-harbor", Action: "accept",
		PactID: opener.Pact.ID, Revision: opener.Pact.Revision}); err != nil {
		t.Fatal(err)
	}
	stop()
	w.colony, w.road, _ = settlerRaceRoad(t, config.WorldID)
	w.town, w.ford = w.road[0], w.road[1]
	w.home = travel.Hex{Q: w.town.Q - 1, R: w.town.R}
	stock := town.Goods{Gold: 180, Grain: 60, Timber: 30, Stone: 20}
	configureTradeFixture(t, config, now.Add(30*town.Day), []tradeFixtureTown{
		{ref: w.march, home: w.home, stores: stock}, {ref: w.court, home: w.town, stores: stock},
		{ref: w.shelter, home: travel.Hex{Q: w.town.Q - 4, R: w.town.R}, stores: stock},
	})
	updateTradeFixture(t, config, func(tx *sql.Tx) error {
		if err := stageSiegeArmy(t.Context(), tx, w.march, w.ford, now, 2, 4); err != nil {
			return err
		}
		if err := stageSiegeArmy(t.Context(), tx, w.court, w.town, now, 1, 0); err != nil {
			return err
		}
		for _, at := range w.road {
			if err := recordExploration(t.Context(), tx, world.Scope{WorldID: config.WorldID, RulerID: w.court.RulerID}, at); err != nil {
				return err
			}
		}
		// The guard begins the campaign wounded. Its published retreat threshold
		// is reached without relying on an attack roll or altering the battle.
		key := founder.Key{WorldID: config.WorldID, RulerID: w.court.RulerID}
		company, err := founder.Load(t.Context(), tx, key)
		if err != nil {
			return err
		}
		w.guardHP = max(1, company.Heroes[0].MaxHP/5)
		for i := range company.Heroes {
			hero := &company.Heroes[i]
			hero.HP = max(1, hero.MaxHP/5)
		}
		town, err := loadTown(t.Context(), tx, key)
		if err != nil {
			return err
		}
		town.Households, town.Citizens = 30, 30
		town.Completed = []string{"barracks", "timber-landing"}
		if err := saveTown(t.Context(), tx, key, town); err != nil {
			return err
		}
		if _, err := founder.Save(t.Context(), tx, key, company); err != nil {
			return err
		}
		garrison, err := loadArmy(t.Context(), tx, key)
		if err != nil {
			return err
		}
		low := garrison.Units["a"]
		low.HP = 1
		garrison.Units["a"] = low
		return saveArmy(t.Context(), tx, key, garrison)
	})
	w.resume()
	return w
}

func (w *supplyWar) resume() {
	w.client, w.stop, w.ctx = runTimedWorld(w.t, w.config)
	w.raider = resumeTradeRuler(w.t, w.ctx, w.client, w.march)
	w.defender = resumeTradeRuler(w.t, w.ctx, w.client, w.court)
	w.host = resumeTradeRuler(w.t, w.ctx, w.client, w.shelter)
}

func (w *supplyWar) reopen() {
	w.stop()
	w.resume()
}

func (w *supplyWar) at(when time.Time) {
	w.clock.Store(when.UnixNano())
}

func (w *supplyWar) interceptSettlers() {
	t := w.t
	stock := getTown(t, w.ctx, w.client, w.defender)
	_, err := w.client.OrderTown(w.ctx, world.TownOrder{Scope: w.defender, CommandID: "fund-settler-stores",
		Directive: "fund", Revision: stock.State.Revision, Project: "settler-stores"})
	if err != nil {
		t.Fatal(err)
	}
	w.at(w.now.Add(town.Day))
	walkConvoyTest(t, w.ctx, w.client, w.defender, "guard-at-ford", w.ford)
	walkConvoyTest(t, w.ctx, w.client, w.raider, "enter-court-road", w.town)
	walkConvoyTest(t, w.ctx, w.client, w.raider, "reach-ford", w.ford)
	w.capturedWagon = getTrade(t, w.ctx, w.client, w.defender).Wagons[0].ID
	guard := tradeOrder(t, w.ctx, w.client, w.defender, "publish-offline-watch",
		world.TradeCommand{Directive: "guard_wagon", Wagon: w.capturedWagon, RetreatAt: 25})
	if len(guard.View.Watches) != 1 || guard.View.Watches[0].At != w.ford || guard.View.Watches[0].RetreatAt != 25 {
		t.Fatalf("invalid committed guard orders: %+v", guard.View.Watches)
	}
	convoy := tradeOrder(t, w.ctx, w.client, w.defender, "dispatch-colonists",
		world.TradeCommand{Directive: "settle", Wagon: w.capturedWagon, Primary: &w.colony, Path: w.road})
	voyage := convoy.View.Wagons[0]
	if voyage.Voyage == nil || voyage.Voyage.Households != 4 {
		t.Fatalf("the founding convoy did not carry the expected people: %+v", voyage)
	}
	remaining := getTown(t, w.ctx, w.client, w.defender).State
	w.capturedStores, w.capturedHouseholds = remaining.Stores, remaining.Households
	if remaining.Households != stock.State.Households-voyage.Voyage.Households {
		t.Fatalf("the caravan's households stayed in the town: before=%d, after=%d", stock.State.Households, remaining.Households)
	}
	if err := w.client.EndSession(w.ctx, w.defender); err != nil {
		t.Fatal(err)
	}
	w.at(voyage.Next)
	type response struct {
		req     world.TradeOrder
		receipt world.TradeReceipt
		err     error
	}
	signal := make(chan struct{})
	results := make(chan response, 2)
	for _, commandID := range []string{"raid-at-ford-one", "raid-at-ford-two"} {
		go func() {
			<-signal
			req := world.TradeOrder{Scope: w.raider, CommandID: commandID,
				Order: world.TradeCommand{Directive: "intercept", Wagon: w.capturedWagon}}
			reply, err := w.client.OrderTrade(w.ctx, req)
			results <- response{req: req, receipt: reply, err: err}
		}()
	}
	close(signal)
	winner, other := <-results, <-results
	if winner.err != nil {
		winner, other = other, winner
	}
	if winner.err != nil || other.err == nil || winner.receipt.Engagement == "" {
		t.Fatalf("competing orders did not lock one interception: %+v vs %+v", winner, other)
	}
	checkRemoteError(t, other.err, "trade_order_unavailable")
	field := convoyField(t, w.ctx, w.client, w.raider, winner.receipt.Engagement)
	if field.At != w.ford || field.Scene.Active != armybattle.Defender || !field.Decision.Equal(voyage.Next.Add(convoyDecisionTime)) {
		t.Fatalf("the offline company received no ordinary defensive activation: %+v", field)
	}
	w.at(field.Decision)
	resolved := convoyField(t, w.ctx, w.client, w.raider, field.ID)
	if resolved.Revision != field.Revision+1 || resolved.Scene.Winner != armybattle.Attacker {
		t.Fatalf("the published offline threshold did not withdraw the wounded company: %+v", resolved)
	}
	if replay, err := w.client.OrderTrade(w.ctx, winner.req); err != nil || !reflect.DeepEqual(replay, winner.receipt) {
		t.Fatalf("interception replay altered the original command: %+v, %v", replay, err)
	}
	w.checkCargo()
	t.Logf("one interception displaced four settler households at %v and the offline guard withdrew with %d HP", w.ford, w.guardHP)
}

func (w *supplyWar) checkCargo() {
	view := getTrade(w.t, w.ctx, w.client, w.raider)
	got := slices.IndexFunc(view.Wagons, func(x world.TradeWagon) bool { return x.ID == w.capturedWagon })
	if got < 0 {
		w.t.Fatalf("the captured wagon is missing: %+v", view.Wagons)
	}
	wagon := view.Wagons[got]
	if wagon.Owner != w.raider.RulerID || wagon.At != w.ford || wagon.Phase != caravan.Captured || wagon.Voyage != nil ||
		wagon.SeizedFreight != outpost.Bundles(1) {
		w.t.Fatalf("the captured convoy changed the physical cargo or kept its prior founding order: %+v", wagon)
	}
}

func (w *supplyWar) supplyAndStorm() {
	t := w.t
	clockNow := time.Unix(0, w.clock.Load())
	start := siegeOrder(t, w.ctx, w.client, w.raider, "declare-occupation",
		world.SiegeCommand{Directive: "declare", Army: "siege-army", Target: w.court.RulerID, Origin: w.court.RulerID})
	if start.Siege.Phase != siege.Maintaining || start.Siege.Grain != 2 {
		t.Fatalf("siege did not apply its first ration: %+v", start)
	}
	w.at(clockNow.Add(2 * town.Day))
	dry := getSiege(t, w.ctx, w.client, w.raider, start.Siege.ID)
	if dry.Phase != siege.Dry || dry.Elapsed != 2*town.Day || !dry.EarliestAssault.IsZero() {
		t.Fatalf("the besieger ran without its supply wagon: %+v", dry)
	}
	wagon := getTrade(t, w.ctx, w.client, w.raider).Wagons
	index := slices.IndexFunc(wagon, func(wagon world.TradeWagon) bool { return wagon.Ready(w.home) })
	if index < 0 {
		t.Fatalf("the home supply wagon is missing: %+v", wagon)
	}
	before := getTown(t, w.ctx, w.client, w.raider).State.Stores
	sent := tradeOrder(t, w.ctx, w.client, w.raider, "grain-for-the-siege", world.TradeCommand{
		Directive: "supply_siege", Site: dry.ID, Wagon: wagon[index].ID, Grain: 12, Path: []travel.Hex{w.home, w.town, w.ford},
	})
	idx := slices.IndexFunc(sent.View.Wagons, func(loaded world.TradeWagon) bool { return loaded.ID == wagon[index].ID })
	if idx < 0 || sent.View.Wagons[idx].Voyage == nil || sent.View.Wagons[idx].Voyage.Grain != 12 {
		t.Fatalf("the castle did not receive a real scheduled shipment: %+v", sent)
	}
	arrival := sent.View.Wagons[idx].ETA
	if before.Grain-getTown(t, w.ctx, w.client, w.raider).State.Stores.Grain != 12 {
		t.Fatal("the supply manifest did not debit precisely twelve grain")
	}
	w.stop()
	w.at(arrival)
	w.resume()
	resumed := getSiege(t, w.ctx, w.client, w.raider, dry.ID)
	if resumed.Phase != siege.Maintaining || resumed.Grain != 10 || resumed.Elapsed != 2*town.Day ||
		!resumed.EarliestAssault.Equal(arrival.Add(5*town.Day)) {
		t.Fatalf("downtime changed the arrival or granted supplied time retroactively: %+v", resumed)
	}
	w.at(resumed.EarliestAssault.Add(-time.Second))
	_, err := w.client.OrderSiege(w.ctx, world.SiegeOrder{Scope: w.raider, CommandID: "premature-assault",
		Order: world.SiegeCommand{Directive: "storm", ID: dry.ID}})
	checkRemoteError(t, err, "siege_order_unavailable")
	w.at(resumed.EarliestAssault)
	if err := w.client.EndSession(w.ctx, w.defender); err != nil {
		t.Fatal(err)
	}
	storm := siegeOrder(t, w.ctx, w.client, w.raider, "storm-after-supplies",
		world.SiegeCommand{Directive: "storm", ID: dry.ID})
	if storm.Siege.Phase != siege.Storming || len(getSiegeView(t, w.ctx, w.client, w.raider).Conquests) != 0 {
		t.Fatalf("declaring an assault granted occupation: %+v", storm)
	}
	w.finishAssault(storm.Siege.Battle)
	occupied := getSiegeView(t, w.ctx, w.client, w.raider).Conquests
	if len(occupied) != 1 || occupied[0].Origin != w.court.RulerID || occupied[0].Battle != storm.Siege.Battle ||
		occupied[0].Controller != w.raider.RulerID || occupied[0].At != w.town || occupied[0].Stores != w.capturedStores {
		t.Fatalf("the completed assault did not transfer the one physical town and its stores: %+v", occupied)
	}
	w.conquest = occupied[0]
	t.Logf("the army delivered twelve grain during downtime and captured the town with %+v in stores", w.conquest.Stores)
}

func (w *supplyWar) finishAssault(id string) {
	t := w.t
	field := convoyField(t, w.ctx, w.client, w.raider, id)
	if field.Scene.Assault == nil || field.Scene.Active != armybattle.Defender {
		t.Fatalf("missing offline defense of gate and square: %+v", field)
	}
	w.at(field.Decision)
	field = convoyField(t, w.ctx, w.client, w.raider, id)
	if field.Scene.Winner != "" || field.Scene.Active != armybattle.Attacker {
		t.Fatalf("the timed garrison activation should not award the town: winner=%q active=%q", field.Scene.Winner, field.Scene.Active)
	}
	unit := field.Scene.Pieces[0].ID
	for step := 1; step <= 85 && field.Scene.Winner == ""; step++ {
		if field.Scene.Active == armybattle.Defender {
			w.at(field.Decision)
			field = convoyField(t, w.ctx, w.client, w.raider, id)
			continue
		}
		order := supplyWarAdvance(t, field.Scene, unit)
		req := world.FieldBattleOrder{Scope: w.raider, CommandID: fmt.Sprintf("advance-wall-%d", step), Battle: id,
			Revision: field.Revision, Order: order}
		receipt, err := w.client.OrderFieldBattle(w.ctx, req)
		if err != nil {
			t.Fatalf("assault %s at revision %d: %v", order.Action, field.Revision, err)
		}
		field = receipt.Battle
	}
	if field.Scene.Winner != armybattle.Attacker || !field.Scene.Assault.Held {
		t.Fatalf("attack never held the square in ordinary play: %+v", field.Scene.Assault)
	}
}

// The first spear crosses the actual map, with gate and hold orders at their
// ordinary action-point costs. The defending ruler stays offline.
func supplyWarAdvance(t *testing.T, scene armybattle.State, unit string) armybattle.Order {
	t.Helper()
	piece, found := scene.Piece(unit)
	if !found || piece.HP <= 0 {
		t.Fatal("the spear assigned to open the gate did not survive")
	}
	end := armybattle.Order{Action: armybattle.End}
	for _, target := range scene.Pieces {
		if target.Side == armybattle.Defender && target.HP > 0 {
			attack := armybattle.Order{Action: armybattle.Attack, Actor: unit, Target: target.ID}
			if _, err := armybattle.Apply(scene, scene.Attacker, attack); err == nil {
				return attack
			}
		}
	}
	goal := scene.Assault.Square
	if !scene.Assault.Opened {
		gate := armybattle.Order{Action: armybattle.OpenGate, Actor: unit}
		if _, err := armybattle.Apply(scene, scene.Attacker, gate); err == nil {
			return gate
		}
		goal = armybattle.Point{X: scene.Assault.Gate.X - 1, Y: scene.Assault.Gate.Y}
	}
	if piece.AP == 0 || piece.At == goal {
		return end
	}
	occupied := map[armybattle.Point]bool{}
	for _, p := range scene.Pieces {
		if p.ID != unit && p.HP > 0 {
			occupied[p.At] = true
		}
	}
	queue := []armybattle.Point{piece.At}
	first := map[armybattle.Point]armybattle.Point{piece.At: piece.At}
	for len(queue) > 0 {
		at := queue[0]
		queue = queue[1:]
		for _, offset := range []armybattle.Point{{X: 1}, {Y: 1}, {Y: -1}, {X: -1}} {
			next := armybattle.Point{X: at.X + offset.X, Y: at.Y + offset.Y}
			if _, seen := first[next]; seen || !next.Valid() || scene.Board[next.Y][next.X].Blocked || occupied[next] {
				continue
			}
			first[next] = first[at]
			if at == piece.At {
				first[next] = next
			}
			if next == goal {
				return armybattle.Order{Action: armybattle.Move, Actor: unit, To: first[next]}
			}
			queue = append(queue, next)
		}
	}
	t.Fatalf("the actual assault map has no path from %+v to %+v", piece.At, goal)
	return end
}

func (w *supplyWar) checkConquest() {
	t := w.t
	w.checkCargo()
	attacker := getSiegeView(t, w.ctx, w.client, w.raider)
	if len(attacker.Conquests) != 1 || !reflect.DeepEqual(attacker.Conquests[0], w.conquest) {
		t.Fatalf("a restart changed the captured town or stores: %+v", attacker.Conquests)
	}
	defender, err := w.client.Founder(w.ctx, w.defender)
	if err != nil || len(defender.Heroes) == 0 || defender.Heroes[0].HP != w.guardHP {
		t.Fatalf("the offline guard failed to keep its survival outcome: %+v, %v", defender.Heroes, err)
	}
	w.checkNotices(w.defender, map[string]int{"Wagon and cargo seized": 1, "Siege supply restored": 1})
}

func (w *supplyWar) checkNotices(scope world.Scope, expected map[string]int) {
	w.t.Helper()
	mail, err := w.client.ListMail(w.ctx, scope, 0, 60)
	if err != nil {
		w.t.Fatal(err)
	}
	counts := map[string]int{}
	for _, notice := range mail.Notices {
		counts[notice.Subject]++
	}
	for subject, count := range expected {
		if counts[subject] != count {
			w.t.Fatalf("notice %q appeared %d times; expected %d", subject, counts[subject], count)
		}
	}
}

func (w *supplyWar) civic(scope world.Scope) world.CivicView {
	w.t.Helper()
	view, err := w.client.Civic(w.ctx, scope)
	if err != nil {
		w.t.Fatal(err)
	}
	return view
}

func (w *supplyWar) razeAndAdmit() {
	t := w.t
	newOwner := w.civic(w.raider)
	if len(newOwner.Towns) != 1 || newOwner.Towns[0].Households != w.capturedHouseholds || newOwner.Towns[0].Citizens != 0 {
		t.Fatalf("the capture lost residents or immediately naturalized the defeated town: %+v", newOwner.Towns)
	}
	// The settlers who initially fled back home still need the controller's
	// permission after the town changes hands. Refusal sends them to their ally.
	cohort := slices.IndexFunc(newOwner.Refugees, func(r civic.Refugees) bool {
		return r.Origin == "settlers:"+w.capturedWagon
	})
	if cohort < 0 || newOwner.Refugees[cohort].Households != 4 || newOwner.Refugees[cohort].Status != civic.Waiting {
		t.Fatalf("the first interception lost its displaced households: %+v", newOwner.Refugees)
	}
	civicOrder(t, w.ctx, w.client, w.raider, "redirect-displaced-settlers", world.CivicCommand{
		Action: "refuse", Community: newOwner.Refugees[cohort].ID,
	})
	raze := world.CivicCommand{Action: "raze", Origin: w.court.RulerID}
	demolition := civicOrder(t, w.ctx, w.client, w.raider, "start-demolition", raze)
	firstDeadline := demolition.View.Towns[0].NextLoss
	w.at(firstDeadline)
	first := civicTown(t, w.ctx, w.client, w.raider, w.court.RulerID)
	if first.Phase != civic.Burning || first.Stage != 1 || len(first.History) != 1 ||
		first.Households+first.History[0].Households != w.capturedHouseholds || !slices.Contains(first.Damage, "barracks") {
		t.Fatalf("the first scheduled damage did not split residents and refugees: %+v", first)
	}
	w.stop()
	w.at(first.NextLoss)
	w.resume()
	ruins := civicTown(t, w.ctx, w.client, w.raider, w.court.RulerID)
	if ruins.Phase != civic.Ruins || ruins.Households != 0 || ruins.Rebels != 2 || len(ruins.History) != 2 ||
		ruins.History[0].Households+ruins.History[1].Households+ruins.Rebels != w.capturedHouseholds {
		t.Fatalf("the interrupted demolition duplicated or lost households and rebels: %+v", ruins)
	}
	if replay := civicOrder(t, w.ctx, w.client, w.raider, "start-demolition", raze); !reflect.DeepEqual(replay, demolition) {
		t.Fatal("a replay moved the first demolition deadline")
	}

	homeBefore := getTown(t, w.ctx, w.client, w.raider).State
	peace := civicOrder(t, w.ctx, w.client, w.raider, "peace-for-the-ruins", world.CivicCommand{
		Action: "parley_rebels", Community: "rebels:" + w.court.RulerID,
	})
	homeAfter := getTown(t, w.ctx, w.client, w.raider).State
	if peace.View.Towns[0].Rebels != 0 || homeAfter.Households-homeBefore.Households != 2 ||
		homeBefore.Stores.Grain-homeAfter.Stores.Grain != 2 || homeBefore.Stores.Timber-homeAfter.Stores.Timber != 1 {
		t.Fatalf("local rebels did not trade their resistance for two places in town: %+v", peace.View.Towns)
	}

	cohorts := w.civic(w.host).Refugees
	if len(cohorts) != 3 {
		t.Fatalf("friendly shelter did not receive the caravan and the two demolition groups: %+v", cohorts)
	}
	var arrival time.Time
	var admitted, grain, timber int
	for _, group := range cohorts {
		if !group.Friendly || group.Host != w.shelter.RulerID {
			t.Fatalf("the fleeing population missed its prior ally: %+v", group)
		}
		if arrival.Before(group.Arrive) {
			arrival = group.Arrive
		}
	}
	w.at(arrival)
	cohorts = w.civic(w.host).Refugees
	harborBefore := getTown(t, w.ctx, w.client, w.host).State
	for i, group := range cohorts {
		if group.Status != civic.Waiting {
			t.Fatalf("the shelter did not receive its displaced community: %+v", group)
		}
		command := world.CivicCommand{Action: "admit", Community: group.ID}
		id := fmt.Sprintf("grant-shelter-%d", i)
		receipt := civicOrder(t, w.ctx, w.client, w.host, id, command)
		if replay := civicOrder(t, w.ctx, w.client, w.host, id, command); !reflect.DeepEqual(replay, receipt) {
			t.Fatalf("a replay changed admission of %q", group.ID)
		}
		admitted += group.Households
		fee := group.Cost()
		grain, timber = grain+fee.Grain, timber+fee.Timber
	}
	w.reopen()
	harbor := getTown(t, w.ctx, w.client, w.host).State
	if admitted != w.capturedHouseholds+4-2 || harbor.Households != harborBefore.Households+admitted ||
		harborBefore.Stores.Grain-harbor.Stores.Grain != grain || harborBefore.Stores.Timber-harbor.Stores.Timber != timber {
		t.Fatalf("the admission ledger failed to reconcile displaced people and provisions: %d households, %d grain, %d timber", admitted, grain, timber)
	}
	w.checkNotices(w.defender, map[string]int{"A captured town is burning": 1, "Housing and workshops lost": 1, "The town has fallen to ruins": 1})
	w.checkNotices(w.raider, map[string]int{"A local resistance has formed": 1})
	w.checkNotices(w.host, map[string]int{"Displaced households seek shelter": 3})
	w.checkCargo()
	t.Logf("the ally housed %d displaced households for %d grain and %d timber, and two former rebels took shelter separately", admitted, grain, timber)
}
