package worker

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/pridkett/therealms/internal/caravan"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/town"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

func TestCampaignWeekRecoversLiveTradeAndCompetingClaims(t *testing.T) {
	t.Setenv("RENEGADE_MAIL_SOCKET", "")
	t.Setenv("RENEGADE_MAIL_CREDENTIAL", "")
	t.Setenv("RENEGADE_SERVICE_CONTEXT_JSON", "")
	rollover := instant("2026-12-10T07:00:00Z")
	dispatch := rollover.Add(-5 * time.Second)
	config, clock := timedConfig(t, dispatch.Add(-2*town.Day))
	client, stop, ctx := runTimedWorld(t, config)
	sellerOwner := world.OwnerRef{WorldID: config.WorldID, OwnerID: world.BBSOwnerID("board", 71)}
	buyerOwner := world.OwnerRef{WorldID: config.WorldID, OwnerID: world.BBSOwnerID("board", 72)}
	sellerRuler, _ := foundRecruitTown(t, ctx, client, sellerOwner, "Millward", "westgate-ford", 1)
	buyerRuler, _ := foundRecruitTown(t, ctx, client, buyerOwner, "Marketward", "stoneford-rise", 1)
	seller := world.RulerRef{WorldID: config.WorldID, OwnerID: sellerOwner.OwnerID, RulerID: sellerRuler.ID}
	buyer := world.RulerRef{WorldID: config.WorldID, OwnerID: buyerOwner.OwnerID, RulerID: buyerRuler.ID}
	stop()

	sellerTown, ford, buyerTown := travel.Hex{}, travel.Hex{Q: 1}, travel.Hex{Q: 2}
	configureTradeFixture(t, config, dispatch, []tradeFixtureTown{
		{seller, sellerTown, town.Goods{Grain: 12, Timber: 12}, town.Goods{Grain: 2, Timber: 6}},
		{buyer, buyerTown, town.Goods{Grain: 12, Gold: 40}, town.Goods{Grain: 2}},
	})
	client, stop, ctx = runTimedWorld(t, config)
	buyerScope := resumeTradeRuler(t, ctx, client, buyer)
	scout := getTrade(t, ctx, client, buyerScope)
	tradeOrder(t, ctx, client, buyerScope, "week-scout", world.TradeCommand{
		Directive: "scout", Wagon: scout.Wagons[0].ID, Path: []travel.Hex{buyerTown, ford, sellerTown}, AutoReturn: true,
	})
	clock.Store(dispatch.UnixNano())
	sellerScope := weekMailbox(t, ctx, client, seller, 71)
	buyerScope = weekMailbox(t, ctx, client, buyer, 72)
	if sellerScope.BoardDay != buyerScope.BoardDay || sellerScope.BoardDay != "2026-12-09" {
		t.Fatalf("dispatch scopes = %q and %q", sellerScope.BoardDay, buyerScope.BoardDay)
	}
	if _, err := client.SetDungeonIdle(ctx, world.DungeonSettings{WorldID: config.WorldID, IdleDays: 1}); err != nil {
		t.Fatal(err)
	}
	wagon := getTrade(t, ctx, client, sellerScope).Wagons[0].ID
	funded := tradeOrder(t, ctx, client, buyerScope, "week-purchase", world.TradeCommand{
		Directive: "purchase", Target: seller.RulerID, Cargo: caravan.Cargo{Good: "timber", Units: 6}, Price: 2,
	})
	sale := funded.View.Offers[0].Sale
	ship := world.TradeCommand{Directive: "ship", Wagon: wagon, Sale: sale.ID, AutoReturn: true}
	shipped := tradeOrder(t, ctx, client, sellerScope, "week-shipment", ship)
	if sale.Escrow != 12 || shipped.View.Wagons[0].Cargo.Units != 6 {
		t.Fatalf("dispatch did not reserve the price and release six timber: %+v, %+v", sale, shipped)
	}
	for _, member := range []world.Scope{sellerScope, buyerScope} {
		if _, err := client.StartWestgate(ctx, world.WestgateStart{Scope: member, CommandID: "week-enter",
			Approach: expedition.ApproachGallery, PartySize: 1}); err != nil {
			t.Fatal(err)
		}
	}
	stop()
	for _, member := range []world.Scope{sellerScope, buyerScope} {
		stageWeekVictory(t, config, member)
	}
	client, stop, ctx = runTimedWorld(t, config)
	first, saleClaim := finishWeekCompany(t, ctx, client, sellerScope, "week-first-claim")
	if first.Scene.Result == nil || !first.Scene.Result.FreightReady {
		t.Fatalf("first completion did not open the crossing: %+v", first.Scene.Result)
	}
	backup := filepath.Join(t.TempDir(), "day-one.sqlite")
	if err := Backup(ctx, config.Database, backup, config.WorldID); err != nil {
		t.Fatal(err)
	}
	stop()
	restored := testConfig(t)
	restored.Now = config.Now
	if err := Restore(t.Context(), backup, restored.Database, restored.WorldID); err != nil {
		t.Fatal(err)
	}
	clock.Store(dispatch.Add(25 * time.Hour).UnixNano())
	client, stop, ctx = runTimedWorld(t, restored)
	// The company keeps its assigned day across both the board rollover and
	// the restored worker, while a new caller receives the fresh allowance.
	observerOwner := world.OwnerRef{WorldID: config.WorldID, OwnerID: world.BBSOwnerID("board", 73)}
	observer := createTestRuler(t, ctx, client, observerOwner, "Northwatch")
	observerScope := weekMailbox(t, ctx, client, world.RulerRef{WorldID: config.WorldID, OwnerID: observerOwner.OwnerID, RulerID: observer.ID}, 73)
	if observerScope.BoardDay <= buyerScope.BoardDay {
		t.Fatalf("old and new callers shared the same day: %q and %q", buyerScope.BoardDay, observerScope.BoardDay)
	}
	if firstAgain, err := client.OrderWestgate(ctx, saleClaim); err != nil || !reflect.DeepEqual(firstAgain, first) {
		t.Fatalf("restored first completion receipt changed: %+v, %v", firstAgain, err)
	}
	bought := getTown(t, ctx, client, buyerScope).State.Stores
	sold := getTown(t, ctx, client, sellerScope).State.Stores
	paid := getTrade(t, ctx, client, buyerScope).Offers[0].Sale
	if paid.State != caravan.Delivered || paid.Escrow != 0 || bought.Timber != 6 || bought.Gold != 28 ||
		sold.Timber != 6 || sold.Gold != 12 {
		t.Fatalf("restored trade ledger: settlement=%+v buyer=%+v seller=%+v", paid, bought, sold)
	}
	if replay := tradeOrder(t, ctx, client, sellerScope, "week-shipment", ship); !reflect.DeepEqual(replay, shipped) {
		t.Fatal("replaying the dispatch affected its restored settlement")
	}
	last, buyerClaim := finishWeekCompany(t, ctx, client, buyerScope, "week-other-claim")
	if last.Scene.Result == nil || !last.Scene.Result.FreightReady {
		t.Fatalf("second completion was lost across rollover: %+v", last.Scene.Result)
	}
	firstRecords, err := client.WestgateSiteStatus(ctx, sellerScope)
	if err != nil || len(firstRecords.Claims) != 1 || !firstRecords.Claims[0].FirstFreight {
		t.Fatalf("first freight record = %+v, %v", firstRecords, err)
	}
	secondRecords, err := client.WestgateSiteStatus(ctx, buyerScope)
	if err != nil || len(secondRecords.Claims) != 1 || secondRecords.Claims[0].FirstFreight ||
		secondRecords.Claims[0].BoardDay != buyerScope.BoardDay {
		t.Fatalf("second eligible claim moved to a different day or reopened freight: %+v, %v", secondRecords, err)
	}
	match := func(scope world.Scope) int {
		t.Helper()
		page, err := client.ListMail(ctx, scope, 0, 100)
		if err != nil {
			t.Fatal(err)
		}
		var notices int
		for _, note := range page.Notices {
			if strings.Contains(note.Subject, "completed the Westgate rescue") {
				notices++
				if !note.ReceivedAt.Equal(rollover) || note.CopyState != world.CopyPending {
					t.Fatalf("wrong delivery slot or outbox record: %+v", note)
				}
			}
		}
		return notices
	}
	if match(buyerScope) != 1 || match(observerScope) != 0 {
		t.Fatal("rollover completion was duplicated or exposed to an uninvolved ruler")
	}
	stop()
	clock.Store(dispatch.Add(51 * time.Hour).UnixNano())
	client, _, ctx = runTimedWorld(t, restored)
	freshBuyer := weekMailbox(t, ctx, client, buyer, 72)
	after, err := client.WestgateSiteStatus(ctx, freshBuyer)
	if err != nil || after.Cycle != secondRecords.Cycle+1 || after.CrossingOpen || len(after.Claims) != 1 {
		t.Fatalf("quiet site did not reset once while preserving the claim: %+v, %v", after, err)
	}
	buyerClaim.Scope = freshBuyer
	if replay, err := client.OrderWestgate(ctx, buyerClaim); err != nil || !reflect.DeepEqual(replay, last) ||
		getTown(t, ctx, client, freshBuyer).State.Stores != bought || match(freshBuyer) != 1 {
		t.Fatalf("second restart changed the receipt, stock or notice: %v", err)
	}
	t.Logf("assigned days %s/%s; six timber, twelve gold, two claims, one freight opener, one notice, reset %d → %d",
		buyerScope.BoardDay, observerScope.BoardDay, secondRecords.Cycle, after.Cycle)
}

func weekMailbox(t *testing.T, ctx context.Context, client *world.Client, ref world.RulerRef, player int64) world.Scope {
	t.Helper()
	copy := true
	ref.MailEntry = &world.MailEntryOptions{BoardID: "board", PlayerID: player, CopyToBBS: &copy}
	return resumeTradeRuler(t, ctx, client, ref)
}

func stageWeekVictory(t *testing.T, config Config, scope world.Scope) {
	t.Helper()
	editCampFixture(t, config, func(ctx context.Context, tx *sql.Tx) error {
		scene, err := loadWestgate(ctx, tx, scope)
		if err != nil {
			return err
		}
		scene.state.CrossingOpen, scene.state.PinFreed, scene.state.LeverTested = true, true, true
		scene.state.CombatXP = 150
		if len(scene.state.Participants) > 0 {
			for _, actor := range scene.state.Actors {
				if actor.RulerID == scope.RulerID && actor.Condition() == expedition.Conscious {
					scene.state.Active = actor.ID
					scene.state.Turn = slices.Index(scene.state.Initiative, actor.ID)
					break
				}
			}
		}
		for i := range scene.state.Actors {
			a := &scene.state.Actors[i]
			switch a.Team {
			case expedition.Foes:
				a.HP = 0
			case expedition.Crew:
				a.Crew, a.Escaped = expedition.Safe, true
			}
			if a.ID == scene.state.Active {
				a.At, a.AP = expedition.Point{X: 11, Y: 2}, 8
			} else if a.Team == expedition.Party {
				a.Escaped = true
			}
		}
		return scene.save(ctx, tx, scope)
	})
}

func finishWeekCompany(t *testing.T, ctx context.Context, client *world.Client, scope world.Scope, command string) (world.WestgateReceipt, world.WestgateOrder) {
	t.Helper()
	scene, err := client.Westgate(ctx, scope)
	if err != nil {
		t.Fatal(err)
	}
	order := world.WestgateOrder{Scope: scope, CommandID: command, Revision: scene.Revision, Order: expedition.Command{Kind: expedition.Leave}}
	receipt, err := client.OrderWestgate(ctx, order)
	if err != nil {
		t.Fatal(err)
	}
	return receipt, order
}

func TestCampaignFirstWeekExactPartyExperienceAndGuildFees(t *testing.T) {
	for _, plan := range []struct {
		name       string
		count      int
		allied     bool
		eligible   int
		experience founder.Experience
		tuition    int
	}{
		{"four", 4, false, 5, founder.Experience{Numerator: 945, Denominator: 2}, 80},
		{"six", 6, false, 7, founder.Experience{Numerator: 315, Denominator: 1}, 120},
		{"two-company-alliance", 6, true, 0, founder.Experience{Numerator: 455, Denominator: 2}, 120},
	} {
		t.Run(plan.name, func(t *testing.T) {
			opening := instant("2026-12-09T12:00:00Z")
			config, clock := timedConfig(t, opening)
			client, stop, ctx := runTimedWorld(t, config)
			owner := world.OwnerRef{WorldID: config.WorldID, OwnerID: "week-leader"}
			ruler, lead := foundRecruitTown(t, ctx, client, owner, "Mara", "westgate-ford", plan.count)
			refs := []world.RulerRef{{WorldID: config.WorldID, RulerID: ruler.ID, OwnerID: owner.OwnerID}}
			scopes := []world.Scope{lead}
			if plan.allied {
				otherOwner := world.OwnerRef{WorldID: config.WorldID, OwnerID: "week-ally"}
				guest, other := foundRecruitTown(t, ctx, client, otherOwner, "Ilen", "stoneford-rise", plan.count)
				refs = append(refs, world.RulerRef{WorldID: config.WorldID, RulerID: guest.ID, OwnerID: otherOwner.OwnerID})
				scopes = append(scopes, other)
				walkRecruitment(t, ctx, client, other, "week-rendezvous-road",
					travel.Hex{R: 3}, travel.Hex{R: 2}, travel.Hex{R: 1}, travel.Home)
			}
			if _, err := client.SetDungeonIdle(ctx, world.DungeonSettings{WorldID: config.WorldID, IdleDays: 1}); err != nil {
				t.Fatal(err)
			}
			earliest := 0
			var rendezvous world.Invitation
			for day := 1; day <= 7; day++ {
				if day > 1 {
					clock.Store(opening.Add(time.Duration(day-1) * town.Day).UnixNano())
					client, stop, ctx = runTimedWorld(t, config)
					for i, ref := range refs {
						scopes[i] = resumeTradeRuler(t, ctx, client, ref)
					}
				}
				if plan.allied {
					rendezvous = weekRendezvous(t, ctx, client, day, scopes[0], scopes[1])
				}
				entered, err := client.StartWestgate(ctx, world.WestgateStart{Scope: scopes[0], CommandID: fmt.Sprintf("week-threshold-%d", day),
					Approach: expedition.ApproachGallery, UseCompany: true})
				if err != nil || entered.Scene.Revision == 0 || plan.allied && len(entered.Scene.Participants) != 2 {
					t.Fatalf("day %d failed to assemble actual companies: %+v, %v", day, entered.Scene.Participants, err)
				}
				stop()
				stageWeekVictory(t, config, scopes[0])
				client, stop, ctx = runTimedWorld(t, config)
				dayResult, _ := finishWeekCompany(t, ctx, client, scopes[0], fmt.Sprintf("week-victory-%d", day))
				if dayResult.Scene.Result == nil || !dayResult.Scene.Result.FreightReady {
					t.Fatalf("day %d did not settle a rescue", day)
				}
				for _, scope := range scopes {
					active, err := client.Founder(ctx, scope)
					if err != nil || len(active.Heroes) != plan.count {
						t.Fatalf("day %d settled outside its selected roster: %+v, %v", day, active, err)
					}
					for _, hero := range active.Heroes {
						if hero.Experience.Numerator >= founder.MinimumExperience(2)*hero.Experience.Denominator && earliest == 0 {
							earliest = day
						}
					}
					if day < 7 {
						if err := client.EndSession(ctx, scope); err != nil {
							t.Fatal(err)
						}
					}
				}
				if day < 7 {
					stop()
				}
			}
			if earliest != plan.eligible {
				t.Fatalf("first eligible day = %d, want %d", earliest, plan.eligible)
			}
			if plan.allied {
				if _, err := client.OrderRendezvous(ctx, world.RendezvousCommand{Scope: scopes[1], CommandID: "week-leave-follow",
					Action: "leave", Invitation: rendezvous.ID, Revision: rendezvous.Revision}); err != nil {
					t.Fatal(err)
				}
			}
			for i, scope := range scopes {
				walkRecruitment(t, ctx, client, scope, "week-home-road", travel.Hex{Q: 2}, travel.Hex{Q: 1}, travel.Home)
				if i > 0 {
					walkRecruitment(t, ctx, client, scope, "week-ally-guild", travel.Hex{R: 1}, travel.Hex{R: 2}, travel.Hex{R: 3}, travel.Hex{R: 4})
				}
				view := readInstruction(t, ctx, client, scope)
				if view.Hall == nil || view.Hall.ID != scope.RulerID {
					t.Fatalf("company did not reach its home guild: %+v", view)
				}
				gold, quoted, paid := view.Gold, 0, 0
				for _, lesson := range view.Lessons {
					if lesson.Hero.Experience != plan.experience || lesson.Tuition != 20 || (earliest > 0) != lesson.Ready {
						t.Fatalf("first-week guild lesson = %+v, want XP %s", lesson, plan.experience)
					}
					quoted += lesson.Tuition
				}
				ids := make([]string, len(view.Lessons))
				for i, lesson := range view.Lessons {
					ids[i] = lesson.Hero.ID
				}
				if earliest > 0 {
					for j, id := range ids {
						order := world.InstructionOrder{Scope: scope, CommandID: fmt.Sprintf("week-train-%d", j), HeroID: id,
							Action: "train", Revision: view.Revision}
						receipt, err := client.OrderInstruction(ctx, order)
						if err != nil || receipt.Paid != 20 {
							t.Fatalf("training did not pay twenty from the town treasury: %+v, %v", receipt, err)
						}
						if replay, err := client.OrderInstruction(ctx, order); err != nil || !reflect.DeepEqual(replay, receipt) {
							t.Fatal("training retry charged more than one tuition")
						}
						paid += receipt.Paid
						view = receipt.Guild
					}
				} else {
					_, err := client.OrderInstruction(ctx, world.InstructionOrder{Scope: scope, CommandID: "week-before-eligibility",
						HeroID: ids[0], Action: "train", Revision: view.Revision})
					if err == nil {
						t.Fatal("an allied company trained before reaching the XP threshold")
					}
				}
				after := readInstruction(t, ctx, client, scope)
				if quoted != plan.tuition || gold-after.Gold != paid || earliest > 0 && paid != quoted {
					t.Fatalf("guild reconciliation: before=%d after=%d quoted=%d paid=%d", gold, after.Gold, quoted, paid)
				}
				for _, lesson := range after.Lessons {
					level := 1
					if earliest > 0 {
						level = 2
					}
					if lesson.Hero.Level != level {
						t.Fatalf("wrong attained level after tuition: %+v", lesson)
					}
				}
				t.Logf("%s company: %s XP per hero after seven days; first eligible day %d; %d gold quoted, %d paid; treasury %d → %d",
					plan.name, plan.experience, earliest, quoted, paid, gold, after.Gold)
			}
			stop()
		})
	}
}

func weekRendezvous(t *testing.T, ctx context.Context, client *world.Client, day int, lead, ally world.Scope) world.Invitation {
	t.Helper()
	out, err := client.OrderRendezvous(ctx, world.RendezvousCommand{Scope: lead, CommandID: fmt.Sprintf("week-invitation-%d", day),
		Action: "invite", Target: ally.RulerID, Objective: "Escort both engineers.", Terms: "Both parties enter together."})
	if err != nil {
		t.Fatal(err)
	}
	offer := out.State.Invitations[0]
	for _, action := range []string{"accept", "follow"} {
		out, err = client.OrderRendezvous(ctx, world.RendezvousCommand{Scope: ally, CommandID: fmt.Sprintf("week-%s-%d", action, day),
			Action: action, Invitation: offer.ID, Revision: offer.Revision})
		if err != nil {
			t.Fatal(err)
		}
		index := slices.IndexFunc(out.State.Invitations, func(inv world.Invitation) bool { return inv.ID == offer.ID })
		if index < 0 {
			t.Fatal("the co-located invitation disappeared")
		}
		offer = out.State.Invitations[index]
	}
	return offer
}
