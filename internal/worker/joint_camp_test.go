package worker

import (
	"context"
	"database/sql"
	"slices"
	"testing"

	"github.com/pridkett/therealms/internal/camp"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

func stageJointCamp(t *testing.T, f sharedWestgateFixture, lead, ally world.Scope, skip bool) {
	t.Helper()
	editCampFixture(t, f.config, func(ctx context.Context, tx *sql.Tx) error {
		scene, err := loadWestgate(ctx, tx, lead)
		if err != nil {
			return err
		}
		wounded := make(map[string]bool)
		foeStarts := []expedition.Point{{X: 7, Y: 3}, {X: 8, Y: 3}, {X: 12, Y: 3}, {X: 14, Y: 3}, {X: 15, Y: 3}}
		for i := range scene.state.Actors {
			a := &scene.state.Actors[i]
			if a.Team == expedition.Foes {
				a.At, foeStarts = foeStarts[0], foeStarts[1:]
			}
			if a.Team != expedition.Party {
				continue
			}
			a.HP, a.Escaped = a.MaxHP, false
			if a.Kind == "wizard" {
				a.Binds = 0
			}
			if a.Kind == "cleric" {
				a.Cures = 1
			}
			if skip && a.RulerID == lead.RulerID && a.At == (expedition.Point{X: 2, Y: 7}) {
				a.At = expedition.Point{X: 5, Y: 9}
			}
			if a.RulerID == ally.RulerID && skip {
				if !wounded[a.RulerID] {
					a.At, a.AP = expedition.Point{X: 2, Y: 7}, 8
					wounded[a.RulerID] = true
				} else {
					a.HP = 0
				}
			} else if a.Kind == "fighter" && !wounded[a.RulerID] {
				a.HP = a.MaxHP - 2
				wounded[a.RulerID] = true
			}
			if a.RulerID == lead.RulerID && a.Kind == "fighter" {
				scene.state.Active = a.ID
			}
		}
		scene.state.Threat = nil
		scene.state.Turn = slices.Index(scene.state.Initiative, scene.state.Active)
		if err := scene.save(ctx, tx, lead); err != nil {
			return err
		}
		for _, member := range []world.Scope{lead, ally} {
			if err := saveCompanyConsequences(ctx, tx, member, expedition.State{}, scene.state); err != nil {
				return err
			}
		}
		return nil
	})
}

func sharedCampSeed(t *testing.T, f sharedWestgateFixture, lead world.Scope) {
	t.Helper()
	editCampFixture(t, f.config, func(ctx context.Context, tx *sql.Tx) error {
		scene, err := loadWestgate(ctx, tx, lead)
		if err != nil {
			return err
		}
		saved, err := loadJointCamp(ctx, tx, lead.WorldID, scene)
		if err != nil {
			return err
		}
		saved.state.Seed = 2
		return saved.write(ctx, tx, lead.WorldID, scene)
	})
}

func TestJointCampUsesOneAmbushAndPreservesBothCures(t *testing.T) {
	f, lead, ally := startSharedWestgateFixture(t)
	stageJointCamp(t, f, lead, ally, false)
	client, stop, ctx := runTimedWorld(t, f.config)
	lead, ally = startJointCampControllers(t, ctx, client, f)
	proposal := campOrder(t, ctx, client, ally, readCampView(t, ctx, client, ally), "ally-proposes-camp", camp.Begin)
	if proposal.Phase != camp.Proposed || !proposal.Shared {
		t.Fatalf("guest could not propose a shared camp: %+v", proposal)
	}
	invite := readCampView(t, ctx, client, lead)
	if invite.Attendance != camp.Invited || invite.Revision != proposal.Revision || invite.Site != camp.Passage {
		t.Fatalf("leader did not see the same campsite: %+v", invite)
	}
	joined := campOrder(t, ctx, client, lead, invite, "leader-joins-camp", camp.Join)
	first := campOrder(t, ctx, client, ally, joined, "first-shared-cure", camp.Step)
	if first.Last.Kind != "cure" || first.Last.Amount != 2 || first.Elapsed != 0 {
		t.Fatalf("shared camp did not resolve one cure: %+v", first)
	}
	second := campOrder(t, ctx, client, lead, first, "second-shared-cure", camp.Step)
	if second.Last.Kind != "cure" || second.Last.Amount != 2 || second.Elapsed != 0 {
		t.Fatalf("the other company's cure was not independent: %+v", second)
	}
	paused := campOrder(t, ctx, client, ally, second, "pause-shared-camp", camp.Pause)
	stop()
	sharedCampSeed(t, f, lead)

	client, _, ctx = runTimedWorld(t, f.config)
	lead, ally = startJointCampControllers(t, ctx, client, f)
	if durable := readCampView(t, ctx, client, ally); durable.LocalPhase != camp.Paused || durable.Revision != paused.Revision {
		t.Fatalf("joint camp resumed unexpectedly after restart: %+v", durable)
	}
	resumed := campOrder(t, ctx, client, ally, paused, "resume-shared-camp", camp.Resume)
	attacked := campOrder(t, ctx, client, lead, resumed, "shared-patrol-check", camp.Step)
	if attacked.Phase != camp.Ambushed || attacked.Elapsed != camp.StretchSeconds/2 {
		t.Fatalf("interrupted group received a complete stretch: %+v", attacked)
	}
	for _, scope := range []world.Scope{lead, ally} {
		movement := 87
		if scope.RulerID == ally.RulerID {
			movement = 92
		}
		assertCampClocks(t, ctx, client, scope, instant("2026-12-09T12:00:00Z"), movement, camp.StretchSeconds/2)
		view := readCampView(t, ctx, client, scope)
		clock, err := client.Snapshot(ctx, scope)
		if err != nil || clock.ExpeditionSeconds != camp.StretchSeconds/2 || view.Phase != camp.Ambushed {
			t.Fatalf("the same patrol did not interrupt both camps: clock=%+v camp=%+v error=%v", clock, view, err)
		}
		for _, hero := range view.Party {
			for _, use := range hero.Prepared {
				if use.Remaining != 0 {
					t.Fatalf("interrupted stretch restored %s's spell: %+v", hero.Name, use)
				}
			}
		}
		scene, err := client.Westgate(ctx, scope)
		if err != nil || len(scene.Participants) != 2 ||
			!slices.ContainsFunc(scene.Actors, func(a expedition.Actor) bool { return a.Name == "Reed patrol" }) {
			t.Fatalf("both parties did not receive the same patrol: %+v, %v", scene, err)
		}
	}
}

func startJointCampControllers(t *testing.T, ctx context.Context, client *world.Client, f sharedWestgateFixture) (world.Scope, world.Scope) {
	t.Helper()
	lead, err := client.StartSession(ctx, f.leader)
	if err != nil {
		t.Fatal(err)
	}
	ally, err := client.StartSession(ctx, f.guest)
	if err != nil {
		t.Fatal(err)
	}
	return lead, ally
}

func TestJointCampSkipUsesExitAndLeavesThatCompanyOutsideThePatrol(t *testing.T) {
	f, lead, ally := startSharedWestgateFixture(t)
	stageJointCamp(t, f, lead, ally, true)
	client, stop, ctx := runTimedWorld(t, f.config)
	lead, ally = startJointCampControllers(t, ctx, client, f)
	proposed := campOrder(t, ctx, client, lead, readCampView(t, ctx, client, lead), "offers-camp", camp.Begin)
	skipped := campOrder(t, ctx, client, ally, proposed, "misses-camp", camp.Skip)
	if skipped.Attendance != camp.Departed || skipped.Elapsed != 0 {
		t.Fatalf("the guest did not leave before the first stretch: %+v", skipped)
	}
	outside, err := client.Travel(ctx, ally)
	if err != nil || outside.Location.Interior != "" || outside.Location.Hex.At != travel.PumpHouse {
		t.Fatalf("the departing company stayed in the room: %+v, %v", outside, err)
	}
	follow, err := client.Rendezvous(ctx, ally)
	if err != nil || follow.Leader != "" {
		t.Fatalf("the departing company could not leave Follow: %+v, %v", follow, err)
	}
	cured := campOrder(t, ctx, client, lead, skipped, "cure-the-staying-company", camp.Step)
	stop()
	sharedCampSeed(t, f, lead)

	client, _, ctx = runTimedWorld(t, f.config)
	lead, ally = startJointCampControllers(t, ctx, client, f)
	ambush := campOrder(t, ctx, client, lead, cured, "patrol-finds-only-the-camp", camp.Step)
	if ambush.Phase != camp.Ambushed {
		t.Fatalf("the camp did not trigger the expected patrol: %+v", ambush)
	}
	guestClock, err := client.Snapshot(ctx, ally)
	if err != nil || guestClock.ExpeditionSeconds != 0 {
		t.Fatalf("the absent company advanced through an interrupted stretch: %+v, %v", guestClock, err)
	}
	scene, err := client.Westgate(ctx, lead)
	if err != nil {
		t.Fatal(err)
	}
	for _, actor := range scene.Actors {
		if actor.RulerID == ally.RulerID && (!actor.Escaped || slices.Contains(scene.Initiative, actor.ID)) {
			t.Fatalf("ambush included a party that had already left: %+v", actor)
		}
	}
}
