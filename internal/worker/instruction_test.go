package worker

import (
	"context"
	"database/sql"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/internal/town"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

func TestGuildProjectsExpandLevelsAndReserveOnlyTwoMasterSchools(t *testing.T) {
	initial := instant("2026-12-09T12:00:00Z")
	config, clock := timedConfig(t, initial)
	client, stop, ctx := runTimedWorld(t, config)
	owner := world.OwnerRef{WorldID: config.WorldID, OwnerID: "governor"}
	ruler, scope := foundRecruitTown(t, ctx, client, owner, "Mara", "westgate-ford", 1)
	stop()
	seedInstruction(t, config, scope, founder.Fighter, 1)
	client, _, ctx = runTimedWorld(t, config)
	scope = instructionSession(t, ctx, client, owner, ruler.ID)
	view := readInstruction(t, ctx, client, scope)
	if guide := visibleGuild(view).Guidance; !strings.Contains(guide, "temple services") || !strings.Contains(guide, "duel wagers") {
		t.Fatalf("missing uses for the party purse: %s", guide)
	}
	first := instructionCommand(scope, view, "first-level", "train", "")
	result, err := client.OrderInstruction(ctx, first)
	if err != nil || result.Paid != 20 || result.Guild.Lessons[0].Hero.Level != 2 {
		t.Fatalf("starting guild tuition or level = %+v, %v", result, err)
	}
	if replay, err := client.OrderInstruction(ctx, first); err != nil || !reflect.DeepEqual(result, replay) {
		t.Fatalf("tuition replay changed the paid result: %+v, %v", replay, err)
	}
	for _, phase := range []struct {
		cap  int
		next string
		days int
	}{{4, "guild-extension", 3}, {8, "guild-academy", 4}, {12, "guild-mastery", 5}, {20, "", 0}} {
		view = readInstruction(t, ctx, client, scope)
		if view.Ceiling != phase.cap {
			t.Fatalf("guild ceiling = %d, want %d", view.Ceiling, phase.cap)
		}
		for view.Lessons[0].Hero.Level < phase.cap {
			level := view.Lessons[0].NextLevel
			receipt, err := client.OrderInstruction(ctx, instructionCommand(scope, view, fmt.Sprintf("train-%d", level), "train", ""))
			if err != nil || receipt.Paid != level*10 {
				t.Fatalf("train to level %d = %+v, %v", level, receipt, err)
			}
			view = receipt.Guild
		}
		if view.Lessons[0].Unavailable == "" {
			t.Fatalf("level %d should have reached this guild's ceiling", phase.cap)
		}
		if phase.next == "" {
			break
		}
		fundGuildProject(t, ctx, client, scope, phase.next)
		initial = initial.Add(time.Duration(phase.days) * 24 * time.Hour)
		clock.Store(initial.UnixNano())
		if phase.cap == 12 {
			fundGuildProject(t, ctx, client, scope, "school-illusionist")
			fundGuildProject(t, ctx, client, scope, "school-assassin")
			ledger := getTown(t, ctx, client, scope)
			_, err := client.OrderTown(ctx, world.TownOrder{Scope: scope, CommandID: "third-school", Revision: ledger.State.Revision,
				Directive: "fund", Project: "school-dark-cleric"})
			checkRemoteError(t, err, "town_order_unavailable")
			if !strings.Contains(err.Error(), "master-school slots") {
				t.Fatalf("the funded school slots did not explain the refusal: %v", err)
			}
			initial = initial.Add(4 * 24 * time.Hour)
			clock.Store(initial.UnixNano())
		}
	}
	resultView := readInstruction(t, ctx, client, scope)
	if resultView.Slots != 0 || len(resultView.Schools) != 2 || resultView.Lessons[0].Hero.Level != 20 ||
		resultView.Lessons[0].Hero.Specialty != nil || resultView.Lessons[0].Hero.Experience.Numerator != founder.MinimumExperience(20) {
		t.Fatalf("max-level generalist or school count changed: %+v", resultView)
	}
}

func TestIllusionistRetainsLearnedMagicAndNeedsAnAccessibleMatchingSchool(t *testing.T) {
	config := testConfig(t)
	client, stop, ctx := runTimedWorld(t, config)
	caller := doormcp.Caller{BoardID: "board", PlayerID: 77, World: config.WorldID, Grant: "guild-instruction-test", Play: true}
	owner := mcpOwner(caller)
	ruler, learner := foundRecruitTown(t, ctx, client, owner, "Mara", "westgate-ford", 1)
	allyOwner := world.OwnerRef{WorldID: config.WorldID, OwnerID: "instructors"}
	allyRuler, ally := foundRecruitTown(t, ctx, client, allyOwner, "Asha", "stoneford-rise", 1)
	stop()
	seedInstruction(t, config, learner, founder.Wizard, 14, "guild-mastery")
	seedInstruction(t, config, ally, founder.Fighter, 1, "guild-mastery", "school-illusionist")
	client, _, ctx = runTimedWorld(t, config)
	learner, ally = instructionSession(t, ctx, client, owner, ruler.ID), instructionSession(t, ctx, client, allyOwner, allyRuler.ID)
	offered, err := client.OrderPact(ctx, world.PactCommand{Scope: learner, CommandID: "study-access", Action: "offer", Target: ally.RulerID})
	if err != nil {
		t.Fatal(err)
	}
	accepted, err := client.OrderPact(ctx, world.PactCommand{Scope: ally, CommandID: "open-school", Action: "accept", PactID: offered.Pact.ID, Revision: offered.Pact.Revision})
	if err != nil {
		t.Fatal(err)
	}
	if err := client.EndSession(ctx, ally); err != nil {
		t.Fatal(err)
	}
	walkRecruitment(t, ctx, client, learner, "go-to-school", frontier.Stoneford)
	before := readInstruction(t, ctx, client, learner)
	if before.Hall == nil || before.Hall.ID != ally.RulerID || before.Lessons[0].Tuition != 150 || len(before.Lessons[0].Inductions) != 1 {
		t.Fatalf("offline allied guild did not supply its own school and normal tuition: %+v", before)
	}
	inducted, err := client.OrderInstruction(ctx, instructionCommand(learner, before, "join-illusion", "induct", founder.Illusionist))
	if err != nil {
		t.Fatal(err)
	}
	lesson := inducted.Guild.Lessons[0]
	if lesson.Hero.Specialty == nil || lesson.Hero.Specialty.Rank != 1 || lesson.Hero.Level != 14 || lesson.Hero.DecoyDefense() != 1 ||
		!reflect.DeepEqual(lesson.Hero.KnownSpells, before.Lessons[0].Hero.KnownSpells) || lesson.Hero.Experience != before.Lessons[0].Hero.Experience ||
		lesson.Tuition != 300 || len(lesson.Inductions) != 0 {
		t.Fatalf("induction changed learned magic or did not use permanent rank-one pricing: %+v", lesson)
	}
	next := instructionCommand(learner, inducted.Guild, "train-illusion", "train", "")
	trained, err := client.OrderInstruction(ctx, next)
	if err != nil || trained.Paid != 300 || trained.Guild.Gold != before.Gold-300 || trained.Guild.Lessons[0].Hero.Specialty.Rank != 2 {
		t.Fatalf("specialty fee was not exact and atomic: %+v, %v", trained, err)
	}
	if replay, err := client.OrderInstruction(ctx, next); err != nil || !reflect.DeepEqual(replay, trained) {
		t.Fatalf("specialist fee replay changed the receipt: %+v, %v", replay, err)
	}
	_, err = client.OrderPact(ctx, world.PactCommand{Scope: learner, CommandID: "end-study-pact", Action: "end", PactID: accepted.Pact.ID, Revision: accepted.Pact.Revision})
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.OrderInstruction(ctx, instructionCommand(learner, trained.Guild, "train-after-ending", "train", ""))
	checkRemoteError(t, err, "instruction_location")
	walkRecruitment(t, ctx, client, learner, "return-from-school", travel.Hex{R: 3}, travel.Hex{R: 2}, travel.Hex{R: 1}, travel.Hex{})
	home := readInstruction(t, ctx, client, learner)
	if home.Lessons[0].Hero.Specialty.Rank != 2 || !strings.Contains(home.Lessons[0].Unavailable, "permanent specialty") ||
		!slices.Contains(home.Lessons[0].Hero.KnownSpells, founder.Spell("chain-lightning")) {
		t.Fatalf("the generalist home hall ignored school access or erased learned magic: %+v", home)
	}
	a := connectRulerMCP(t, ctx, config.Socket, caller)
	var controlled world.Scope
	callRulerMCP(t, ctx, a, "start_session", map[string]any{"ruler_id": ruler.ID}, &controlled, false)
	var party founderMCPState
	callRulerMCP(t, ctx, a, "get_founder", map[string]any{"session_id": controlled.SessionID}, &party, false)
	if len(party.ReadyToTrain) != 1 || party.ReadyToTrain[0] != home.Lessons[0].Hero.ID || party.Heroes[0].Level != 15 {
		t.Fatalf("controller did not inherit indicated readiness and attained training: %+v", party)
	}
}

func TestGuildOrdersRespectTheFrozenDuelRoster(t *testing.T) {
	fixture, lead, guest := duelTestFixture(t)
	client, _, ctx := runTimedWorld(t, fixture.config)
	view := readInstruction(t, ctx, client, lead)
	if view.Hall == nil {
		t.Fatal("the duel fixture did not start in the lead company's town")
	}
	offer := duelOffer(t, ctx, client, lead, guest.RulerID, "offer-during-training", world.DuelTerms{})
	duelOrder(t, ctx, client, guest, offer, "begin-at-guild", "accept", nil)
	_, err := client.OrderInstruction(ctx, instructionCommand(lead, view, "train-during-duel", "train", ""))
	checkRemoteError(t, err, "party_locked")
	_, err = client.OrderRecruit(ctx, world.RecruitOrder{Scope: lead, CommandID: "dismiss-during-duel", Action: "dismiss",
		HeroID: view.Lessons[0].Hero.ID, Revision: view.Revision})
	checkRemoteError(t, err, "party_locked")
}

func seedInstruction(t *testing.T, config Config, scope world.Scope, class founder.Class, level int, projects ...string) {
	t.Helper()
	editCampFixture(t, config, func(ctx context.Context, tx *sql.Tx) error {
		key := founderRuler(scope)
		company, err := founder.Load(ctx, tx, key)
		if err != nil {
			return err
		}
		hero, err := founder.NewRecruit(class, company.Heroes[0].ID, company.Heroes[0].Name, company.Town.ID, level)
		if err != nil {
			return err
		}
		hero.Experience = founder.Experience{Numerator: founder.MinimumExperience(20), Denominator: 1}
		if class == founder.Wizard {
			hero.KnownSpells = append(hero.KnownSpells, founder.Spell("chain-lightning"))
		}
		company.Heroes[0] = hero
		if _, err := founder.Save(ctx, tx, key, company); err != nil {
			return err
		}
		ledger, err := loadTown(ctx, tx, key)
		if err != nil {
			return err
		}
		ledger.Credit(town.Goods{Gold: 5000, Grain: 200, Timber: 150, Stone: 150})
		ledger.Completed = append(ledger.Completed, projects...)
		return saveTown(ctx, tx, key, ledger)
	})
}

func fundGuildProject(t *testing.T, ctx context.Context, client *world.Client, scope world.Scope, project string) {
	t.Helper()
	ledger := getTown(t, ctx, client, scope)
	if _, err := client.OrderTown(ctx, world.TownOrder{Scope: scope, CommandID: "fund-" + project, Revision: ledger.State.Revision,
		Directive: "fund", Project: project}); err != nil {
		t.Fatal(err)
	}
}

func instructionCommand(scope world.Scope, lesson world.GuildInstruction, command, action string, discipline founder.Discipline) world.InstructionOrder {
	return world.InstructionOrder{Scope: scope, CommandID: command, Action: action, HeroID: lesson.Lessons[0].Hero.ID,
		Revision: lesson.Revision, Discipline: discipline}
}

func readInstruction(t *testing.T, ctx context.Context, client *world.Client, scope world.Scope) world.GuildInstruction {
	t.Helper()
	view, err := client.GuildInstruction(ctx, scope)
	if err != nil {
		t.Fatal(err)
	}
	return view
}

func instructionSession(t *testing.T, ctx context.Context, client *world.Client, owner world.OwnerRef, ruler string) world.Scope {
	t.Helper()
	scope, err := client.StartSession(ctx, world.RulerRef{WorldID: owner.WorldID, OwnerID: owner.OwnerID, RulerID: ruler})
	if err != nil {
		t.Fatal(err)
	}
	return scope
}
