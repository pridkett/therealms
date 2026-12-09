package worker

import (
	"context"
	"database/sql"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/pridkett/therealms/internal/armybattle"
	"github.com/pridkett/therealms/internal/caravan"
	"github.com/pridkett/therealms/internal/formation"
	"github.com/pridkett/therealms/internal/outpost"
	"github.com/pridkett/therealms/internal/town"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

func TestConvoyPartyWatchChangesSameHexInterception(t *testing.T) {
	for _, scenario := range []struct {
		name  string
		watch bool
		win   bool
	}{{"passing company", false, false}, {"assigned offline defender", true, true}, {"assigned defender defeated", true, false}} {
		t.Run(scenario.name, func(t *testing.T) {
			now := instant("2026-12-09T12:00:00Z")
			config, clock := timedConfig(t, now)
			client, stop, ctx := runTimedWorld(t, config)
			shipper := foundTradeRuler(t, ctx, client, config.WorldID, "Wagonward")
			raider := foundTradeRuler(t, ctx, client, config.WorldID, "Raidward")
			stop()
			target, road, _ := settlerRaceRoad(t, config.WorldID)
			home, ford := road[0], road[1]
			enemyHome := travel.Hex{Q: home.Q - 1, R: home.R}
			stock := town.Goods{Gold: 100, Timber: 30, Grain: 30}
			configureTradeFixture(t, config, now.Add(30*town.Day), []tradeFixtureTown{
				{ref: shipper, home: home, stores: stock}, {ref: raider, home: enemyHome, stores: stock},
			})
			updateTradeFixture(t, config, func(tx *sql.Tx) error {
				scope := world.Scope{WorldID: config.WorldID, RulerID: shipper.RulerID}
				for _, at := range road {
					if err := recordExploration(t.Context(), tx, scope, at); err != nil {
						return err
					}
				}
				return nil
			})
			client, stop, ctx = runTimedWorld(t, config)
			owner, attack := resumeTradeRuler(t, ctx, client, shipper), resumeTradeRuler(t, ctx, client, raider)
			stores := getTown(t, ctx, client, owner)
			_, err := client.OrderTown(ctx, world.TownOrder{Scope: owner, CommandID: "fit-settlers", Directive: "fund",
				Revision: stores.State.Revision, Project: "settler-stores"})
			if err != nil {
				t.Fatal(err)
			}
			clock.Store(now.Add(town.Day).UnixNano())
			walkConvoyTest(t, ctx, client, owner, "wait-at-ford", ford)
			walkConvoyTest(t, ctx, client, attack, "enter-road", home)
			walkConvoyTest(t, ctx, client, attack, "find-ford", ford)
			wagon := getTrade(t, ctx, client, owner).Wagons[0].ID
			if scenario.watch {
				order := tradeOrder(t, ctx, client, owner, "stand-watch", world.TradeCommand{Directive: "guard_wagon", Wagon: wagon, RetreatAt: 25})
				if len(order.View.Watches) != 1 || order.View.Watches[0].At != ford {
					t.Fatalf("watch was not established at the reached hex: %+v", order)
				}
			}
			outgoing := tradeOrder(t, ctx, client, owner, "dispatch-settlers", world.TradeCommand{Directive: "settle", Wagon: wagon, Primary: &target, Path: road})
			if len(outgoing.View.Wagons) != 1 || outgoing.View.Wagons[0].Voyage.Purpose != outpost.Found {
				t.Fatal("physical settler voyage is missing")
			}
			if scenario.win {
				if err := client.EndSession(ctx, owner); err != nil {
					t.Fatal(err)
				}
			}
			interceptAt := now.Add(town.Day + 12*time.Hour)
			clock.Store(interceptAt.UnixNano())
			raid := tradeOrder(t, ctx, client, attack, "intercept-at-ford", world.TradeCommand{Directive: "intercept", Wagon: wagon})
			if (raid.Engagement != "") != scenario.watch {
				t.Fatalf("a passing company joined or an assigned one was missed: %+v", raid)
			}
			if scenario.watch {
				field := convoyField(t, ctx, client, attack, raid.Engagement)
				if field.Wagon != wagon || field.Scene.Active != armybattle.Defender || !field.Decision.Equal(interceptAt.Add(convoyDecisionTime)) {
					t.Fatalf("interception did not lock the wagon with a timed defense: %+v", field)
				}
				if scenario.win {
					clock.Store(interceptAt.Add(convoyDecisionTime).UnixNano())
					field = convoyField(t, ctx, client, attack, raid.Engagement)
					if field.Revision != 2 || field.Scene.Active != armybattle.Attacker {
						t.Fatalf("the offline assigned company did not take the published fallback turn: %+v", field)
					}
					owner = resumeTradeRuler(t, ctx, client, shipper)
				}
				loser := owner
				if scenario.win {
					loser = attack
				}
				order := world.FieldBattleOrder{Scope: loser, CommandID: "withdraw-convoy-battle", Battle: field.ID, Revision: field.Revision,
					Order: armybattle.Order{Action: armybattle.Retreat}}
				result, err := client.OrderFieldBattle(ctx, order)
				if err != nil {
					t.Fatal(err)
				}
				if again, err := client.OrderFieldBattle(ctx, order); err != nil || !reflect.DeepEqual(again, result) {
					t.Fatal("interception settlement did not replay")
				}
			}
			if scenario.win {
				ownerWagon := getTrade(t, ctx, client, owner).Wagons[0]
				if ownerWagon.ID != wagon || ownerWagon.Battle != "" || ownerWagon.Phase != caravan.Settlers ||
					ownerWagon.Voyage == nil || ownerWagon.Voyage.Households != 4 || !ownerWagon.Next.After(interceptAt) {
					t.Fatalf("a successful defense did not resume the same manifest and remaining leg: %+v", ownerWagon)
				}
				clock.Store(now.Add(4 * town.Day).UnixNano())
				out := getTrade(t, ctx, client, owner).Outposts
				if len(out) != 1 || out[0].At != target || out[0].Households != 4 {
					t.Fatalf("saved settlers did not found the original destination: %+v", out)
				}
				return
			}
			clock.Store(now.Add(4 * town.Day).UnixNano())
			lost := getTrade(t, ctx, client, owner)
			victor := getTrade(t, ctx, client, attack)
			if len(lost.Outposts) != 0 || len(lost.Wagons) != 0 || !slices.ContainsFunc(victor.Wagons, func(w world.TradeWagon) bool {
				return w.ID == wagon && w.Owner == raider.RulerID && w.Voyage == nil && w.SeizedFreight == outpost.Bundles(1)
			}) {
				t.Fatalf("defeat did not transfer goods or cancel the settler voyage: %+v, %+v", lost, victor)
			}
			again := tradeOrder(t, ctx, client, attack, "intercept-at-ford", world.TradeCommand{Directive: "intercept", Wagon: wagon})
			if !reflect.DeepEqual(again, raid) {
				t.Fatal("raiding receipt did not replay across settlement")
			}
			stop()
			updateTradeFixture(t, config, func(tx *sql.Tx) error {
				var count, households int
				if err := tx.QueryRowContext(t.Context(), "SELECT count(*),SUM(households) FROM displaced_settlers WHERE ruler_id=?", shipper.RulerID).
					Scan(&count, &households); err != nil {
					return err
				}
				if count != 1 || households != 4 {
					t.Fatalf("settlers registered twice or escaped the defeated manifest: %d, %d", count, households)
				}
				return nil
			})
		})
	}
}

func TestConvoyFormationRequiresActualOccupiedHex(t *testing.T) {
	wagon := caravan.Wagon{ID: "wagon", At: travel.Hex{Q: 1}}
	army := formation.Empty()
	army.Groups["late"] = formation.Group{ID: "late", Task: formation.Escort, Wagon: "wagon", Units: []string{"scout"}}
	army.Groups["spear"] = formation.Group{ID: "spear", Task: formation.Garrison, At: wagon.At, Units: []string{"spear"}}
	army.Groups["passing"] = formation.Group{ID: "passing", Task: formation.March, At: wagon.At, Units: []string{"passing"}}
	if defender := convoyFormation(army, wagon); defender.ID != "spear" {
		t.Fatalf("expected the actual garrison: %+v", defender)
	}
	escort := army.Groups["late"]
	escort.At = wagon.At
	army.Groups["late"] = escort
	if defender := convoyFormation(army, wagon); defender.ID != "late" {
		t.Fatalf("co-located escort did not take the defense: %+v", defender)
	}
}

func walkConvoyTest(t *testing.T, ctx context.Context, c *world.Client, s world.Scope, id string, at travel.Hex) {
	t.Helper()
	view, err := c.Travel(ctx, s)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.MoveOverland(ctx, world.TravelMove{Scope: s, CommandID: id, Revision: view.Location.Revision, To: at}); err != nil {
		t.Fatal(err)
	}
}

func convoyField(t *testing.T, ctx context.Context, c *world.Client, s world.Scope, id string) world.FieldBattle {
	t.Helper()
	view, err := c.FieldBattles(ctx, s)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range view.Battles {
		if f.ID == id {
			return f
		}
	}
	t.Fatalf("field battle %q was missing: %+v", id, view)
	return world.FieldBattle{}
}
