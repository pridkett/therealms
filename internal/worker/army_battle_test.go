package worker

import (
	"database/sql"
	"reflect"
	"slices"
	"testing"

	"github.com/pridkett/therealms/internal/armybattle"
	"github.com/pridkett/therealms/internal/formation"
	"github.com/pridkett/therealms/internal/town"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

func TestFieldBattleCleaveAndSurvivorsThroughWorkerRestart(t *testing.T) {
	now := instant("2026-12-09T12:00:00Z")
	config, _ := timedConfig(t, now)
	client, stop, ctx := runTimedWorld(t, config)
	challenger := foundTradeRuler(t, ctx, client, config.WorldID, "Fieldward")
	protector := foundTradeRuler(t, ctx, client, config.WorldID, "Shieldward")
	stop()
	const group = "field-army"
	const unit = "spears"
	updateTradeFixture(t, config, func(tx *sql.Tx) error {
		for _, ref := range []world.RulerRef{challenger, protector} {
			state := formation.Empty()
			state.Units[unit] = formation.Unit{ID: unit, Kind: formation.Spears, Name: "Ford spears", Ready: true,
				HP: 24, NextPay: now.Add(town.Day), QuietSince: now}
			if _, err := state.Company(group, []string{unit}); err != nil {
				return err
			}
			if err := saveArmy(t.Context(), tx, founderRuler(world.Scope{WorldID: ref.WorldID, RulerID: ref.RulerID}), state); err != nil {
				return err
			}
		}
		return nil
	})
	client, stop, ctx = runTimedWorld(t, config)
	a := resumeTradeRuler(t, ctx, client, challenger)
	d := resumeTradeRuler(t, ctx, client, protector)
	offers, err := client.FieldBattles(ctx, a)
	if err != nil || len(offers.Targets) != 1 || offers.Targets[0].Ruler.ID != d.RulerID {
		t.Fatalf("co-located enemy force not visible: %+v, %v", offers, err)
	}
	opened, err := client.StartFieldBattle(ctx, world.FieldBattleStart{Scope: a, CommandID: "take-the-field",
		Army: group, Opponent: d.RulerID, Target: group, Heroes: true})
	if err != nil || opened.Battle.Scene.Active != armybattle.Defender || len(opened.Battle.Scene.Pieces) != 3 {
		t.Fatalf("army, hero and defending spears did not muster together: %+v, %v", opened.Battle.Scene.Pieces, err)
	}
	_, err = client.OrderFieldBattle(ctx, world.FieldBattleOrder{Scope: a, CommandID: "intrude", Battle: opened.Battle.ID,
		Revision: opened.Battle.Revision, Order: armybattle.Order{Action: armybattle.End}})
	checkRemoteError(t, err, "field_order_unavailable")
	first, err := client.OrderFieldBattle(ctx, world.FieldBattleOrder{Scope: d, CommandID: "yield-initial-turn", Battle: opened.Battle.ID,
		Revision: opened.Battle.Revision, Order: armybattle.Order{Action: armybattle.End}})
	if err != nil {
		t.Fatal(err)
	}
	stop()

	hero, spear := positionCleaveTrial(t, config, a, first.Battle.ID)
	client, stop, ctx = runTimedWorld(t, config)
	a = resumeTradeRuler(t, ctx, client, challenger)
	d = resumeTradeRuler(t, ctx, client, protector)
	swing := world.FieldBattleOrder{Scope: a, CommandID: "cut-through-three", Battle: first.Battle.ID,
		Revision: first.Battle.Revision, Order: armybattle.Order{Action: armybattle.Attack, Actor: hero, Target: spear}}
	cleave, err := client.OrderFieldBattle(ctx, swing)
	if err != nil {
		t.Fatal(err)
	}
	wounded, _ := cleave.Battle.Scene.Piece(spear)
	attacker, _ := cleave.Battle.Scene.Piece(hero)
	log := cleave.Battle.Scene.Events[len(cleave.Battle.Scene.Events)-1]
	if wounded.HP != 12 || wounded.Figures() != 3 || log.Damage != 12 || log.Casualties != 3 ||
		attacker.AP != attacker.MaxAP-attacker.Hero.Weapon.AP {
		t.Fatalf("one melee swing did not cut through three figures: %+v, %+v", wounded, log)
	}
	second := swing
	second.CommandID, second.Revision = "repeat-swing", cleave.Battle.Revision
	next, err := client.OrderFieldBattle(ctx, second)
	if err != nil {
		t.Fatal(err)
	}
	survivor, _ := next.Battle.Scene.Piece(spear)
	if survivor.HP >= 12 || survivor.HP <= 0 || next.Battle.Scene.Winner != "" {
		t.Fatalf("the repeat strike did not consume AP and leave a damaged survivor: %+v", survivor)
	}
	ended, err := client.OrderFieldBattle(ctx, world.FieldBattleOrder{Scope: a, CommandID: "allow-retreat",
		Battle: first.Battle.ID, Revision: next.Battle.Revision, Order: armybattle.Order{Action: armybattle.End}})
	if err != nil {
		t.Fatal(err)
	}
	withdrawal := world.FieldBattleOrder{Scope: d, CommandID: "withdraw-spears", Battle: first.Battle.ID,
		Revision: ended.Battle.Revision, Order: armybattle.Order{Action: armybattle.Retreat}}
	result, err := client.OrderFieldBattle(ctx, withdrawal)
	if err != nil || result.Battle.Scene.Winner != armybattle.Attacker {
		t.Fatalf("withdrawal did not settle the field: %+v, %v", result, err)
	}
	stop()

	client, _, ctx = runTimedWorld(t, config)
	d = resumeTradeRuler(t, ctx, client, protector)
	withdrawal.Scope = d
	replay, err := client.OrderFieldBattle(ctx, withdrawal)
	defenders := getArmy(t, ctx, client, d)
	if err != nil || !reflect.DeepEqual(replay, result) || len(defenders.Units) != 1 ||
		defenders.Units[0].HP != survivor.HP || defenders.Units[0].Marks != 1 ||
		defenders.Groups[0].At == (travel.Hex{}) || defenders.Groups[0].Engagement != "" {
		t.Fatalf("survivors, loss and campaign movement were not settled once: %+v, %v", defenders, err)
	}
}

func positionCleaveTrial(t *testing.T, config Config, scope world.Scope, id string) (string, string) {
	t.Helper()
	var hero, spear string
	updateTradeFixture(t, config, func(tx *sql.Tx) error {
		field, err := loadFieldBattle(t.Context(), tx, scope, id)
		if err != nil {
			return err
		}
		for i := range field.Scene.Pieces {
			p := &field.Scene.Pieces[i]
			switch {
			case p.Hero != nil:
				hero = p.ID
				p.At = armybattle.Point{X: 4, Y: 4}
			case p.Side == armybattle.Defender:
				spear = p.ID
				p.At = armybattle.Point{X: 5, Y: 4}
			}
		}
		order := armybattle.Order{Action: armybattle.Attack, Actor: hero, Target: spear}
		for seed := uint64(1); seed < 10_000; seed++ {
			field.Scene.Seed = seed
			trial, err := armybattle.Apply(field.Scene, scope.RulerID, order)
			if err != nil {
				return err
			}
			log := trial.Events[len(trial.Events)-1]
			if log.Damage != 12 {
				continue
			}
			second, err := armybattle.Apply(trial, scope.RulerID, order)
			if err != nil {
				return err
			}
			after, _ := second.Piece(spear)
			if after.HP > 0 && after.HP < 12 && slices.ContainsFunc(trial.Pieces, func(p armybattle.Piece) bool { return p.ID == hero }) {
				field.Seed = seed
				return saveFieldBattle(t.Context(), tx, config.WorldID, field)
			}
		}
		t.Fatal("no two-swing seed for the saved fighter")
		return nil
	})
	return hero, spear
}
