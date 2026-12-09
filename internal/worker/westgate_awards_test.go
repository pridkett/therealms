package worker

import (
	"context"
	"database/sql"
	"reflect"
	"slices"
	"testing"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/world"
)

func TestWestgateSharedExperienceIncludesNonkillersAndOneBowOwner(t *testing.T) {
	f, lead, guest := startSharedWestgateFixture(t)
	killer, killerKey, expected := stageWestgateAwardTrial(t, f.config, lead, guest)
	client, stop, ctx := runTimedWorld(t, f.config)
	lead = resumeTradeRuler(t, ctx, client, f.leader)
	guest = resumeTradeRuler(t, ctx, client, f.guest)
	scene, err := client.Westgate(ctx, lead)
	if err != nil {
		t.Fatal(err)
	}
	hit, err := client.OrderWestgate(ctx, world.WestgateOrder{Scope: lead, CommandID: "win-bow",
		Revision: scene.Revision, Order: expedition.Command{Kind: expedition.Attack, Actor: killer, Target: "reed-slinger-2"}})
	if err != nil || !slices.ContainsFunc(hit.Events, func(event expedition.Event) bool {
		return event.Kind == "enemy_defeated" && event.Actor == killer && event.Target == "reed-slinger-2"
	}) {
		t.Fatalf("the real attack did not defeat the bearer: %+v, %v", hit.Events, err)
	}
	order := world.WestgateOrder{Scope: lead, CommandID: "share-combat-and-mission", Revision: hit.Scene.Revision,
		Order: expedition.Command{Kind: expedition.Leave, Actor: killer}}
	fin, err := client.OrderWestgate(ctx, order)
	if err != nil || fin.Scene.Result == nil || !fin.Scene.Result.FreightReady || len(fin.Scene.Result.Awards) != 3 {
		t.Fatalf("the joint rescue did not settle: %+v, %v", fin.Scene.Result, err)
	}
	if !slices.ContainsFunc(fin.Scene.Result.Items, func(item expedition.Item) bool {
		return item.ID == "lamplighters-bow" && item.Holder == killer
	}) {
		t.Fatalf("the killing adventurer missed the named bow: %+v", fin.Scene.Result.Items)
	}
	ally, err := client.Westgate(ctx, guest)
	if err != nil || ally.Result == nil || len(ally.Result.Items) != 0 || len(ally.Result.Awards) != 1 ||
		ally.Result.Awards[0].CombatExperience() != (founder.Experience{Numerator: 15, Denominator: 2}) ||
		ally.Result.Awards[0].MissionXP != 120 {
		t.Fatalf("the allied nonkiller's independent result is wrong: %+v, %v", ally.Result, err)
	}
	for _, award := range fin.Scene.Result.Awards {
		if award.CombatExperience() != (founder.Experience{Numerator: 15, Denominator: 2}) || award.MissionXP != 40 {
			t.Fatalf("combat pool was not divided equally across both parties: %+v", award)
		}
	}
	stop()

	client, _, ctx = runTimedWorld(t, f.config)
	lead = resumeTradeRuler(t, ctx, client, f.leader)
	guest = resumeTradeRuler(t, ctx, client, f.guest)
	order.Scope = lead
	replay, err := client.OrderWestgate(ctx, order)
	if err != nil || !reflect.DeepEqual(replay, fin) {
		t.Fatalf("settlement replay changed the receipt: %+v, %v", replay, err)
	}
	bowReward := fin.Scene.Result.Items[0]
	for _, scope := range []world.Scope{lead, guest} {
		gear := readEquipmentView(t, ctx, client, scope)
		if scope.RulerID == lead.RulerID {
			if len(gear.Items) != 1 || gear.Items[0].ID != bowReward.Instance || gear.Items[0].Seed != bowReward.Seed ||
				gear.Items[0].Definition != founder.LamplightersBow {
				t.Fatalf("the bearer’s bow did not persist as the awarded instance: %+v", gear.Items)
			}
		} else if len(gear.Items) != 0 {
			t.Fatalf("another company received the named bow: %+v", gear.Items)
		}
		company, err := client.Founder(ctx, scope)
		if err != nil {
			t.Fatal(err)
		}
		for _, hero := range company.Heroes {
			key := scope.RulerID + "/" + hero.ID
			want := expected[key]
			if want.Denominator == 0 {
				want.Denominator = 1
			}
			if hero.Experience != want {
				t.Fatalf("%s (%s) experience = %s; want %s", key, hero.Condition(), hero.Experience, want)
			}
			for _, stack := range hero.Gear.Pack {
				if stack.ID == "lamplighters-bow" && (stack.Quantity != 1 || key != killerKey) {
					t.Fatalf("bow custody escaped its named killer: %s %+v", key, stack)
				}
			}
			if key == killerKey && !slices.ContainsFunc(hero.Gear.Pack, func(item founder.Item) bool {
				return item.ID == "lamplighters-bow" && item.Quantity == 1
			}) {
				t.Fatalf("the bow was not saved in the killer’s pack: %+v", hero.Gear.Pack)
			}
		}
		status, err := client.WestgateSiteStatus(ctx, scope)
		if err != nil || len(status.Claims) != 1 {
			t.Fatalf("a company did not receive exactly one mission claim: %+v, %v", status, err)
		}
	}
}

func stageWestgateAwardTrial(t *testing.T, config Config, lead, guest world.Scope) (string, string, map[string]founder.Experience) {
	t.Helper()
	var killer, killerKey string
	expected := map[string]founder.Experience{}
	editCampFixture(t, config, func(ctx context.Context, tx *sql.Tx) error {
		current, err := loadWestgate(ctx, tx, lead)
		if err != nil {
			return err
		}
		leadCount, guestCount := 0, 0
		var actors []expedition.Actor
		for _, actor := range current.state.Actors {
			switch actor.Team {
			case expedition.Foes:
				actor.HP, actor.Concealed = 0, false
				if actor.ID == "reed-slinger-2" {
					actor.HP, actor.Defense, actor.At = 1, 1, expedition.Point{X: 3, Y: 7}
				}
			case expedition.Crew:
				actor.Crew, actor.Escaped = expedition.Safe, true
			case expedition.Party:
				actor.Escaped = true
				key := actor.RulerID + "/" + actor.SavedHeroID()
				if actor.RulerID == lead.RulerID {
					leadCount++
					switch leadCount {
					case 1, 2, 3:
						expected[key] = founder.Experience{Numerator: 95, Denominator: 2}
						if killer == "" {
							killer, killerKey = actor.ID, key
							actor.At, actor.AP, actor.Escaped = expedition.Point{X: 2, Y: 7}, 8, false
						}
					case 4:
						actor.HP = 0
					case 5:
						actor.HP = -10
					case 6:
						continue
					}
				} else if actor.RulerID == guest.RulerID {
					guestCount++
					if guestCount == 1 {
						expected[key] = founder.Experience{Numerator: 255, Denominator: 2}
					} else if guestCount == 2 {
						continue
					} else {
						actor.HP = 0
					}
				}
			}
			actors = append(actors, actor)
		}
		current.state.Actors = actors
		current.state.Active, current.state.Seed = killer, 2
		current.state.Turn = slices.Index(current.state.Initiative, killer)
		current.state.PinFreed, current.state.CrossingOpen = true, true
		return current.save(ctx, tx, lead)
	})
	return killer, killerKey, expected
}
