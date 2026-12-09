package worker

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/pridkett/therealms/internal/camp"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/world"
)

const jointCampMigration = `
	CREATE TABLE westgate_joint_camps (
		world_id TEXT NOT NULL,
		leader TEXT NOT NULL,
		cycle INTEGER NOT NULL,
		revision INTEGER NOT NULL CHECK (revision > 0),
		encounter_revision INTEGER NOT NULL CHECK (encounter_revision > 0),
		state BLOB NOT NULL,
		PRIMARY KEY (world_id, leader, cycle),
		FOREIGN KEY (world_id, leader) REFERENCES westgate_encounters(world_id, ruler_id)
	) STRICT;
`

type jointCamp struct {
	state    camp.Group
	revision int64
}

type jointCampGround struct {
	scene     savedWestgate
	members   []world.Scope
	companies map[string]founder.State
	rosters   map[string][]camp.Member
	site      camp.Site
	reason    string
}

func loadJointCamp(ctx context.Context, tx *sql.Tx, worldID string, scene savedWestgate) (jointCamp, error) {
	var saved jointCamp
	var encounterRev int64
	var serialized []byte
	err := tx.QueryRowContext(ctx, `
		SELECT revision, encounter_revision, state FROM westgate_joint_camps
		WHERE world_id = ? AND leader = ? AND cycle = ?`, worldID, scene.leader, scene.cycle).
		Scan(&saved.revision, &encounterRev, &serialized)
	if errors.Is(err, sql.ErrNoRows) {
		return saved, nil
	}
	if err != nil || encounterRev != scene.revision {
		return saved, err
	}
	err = json.Unmarshal(serialized, &saved.state)
	return saved, err
}

func (saved jointCamp) write(ctx context.Context, tx *sql.Tx, worldID string, scene savedWestgate) error {
	state, err := json.Marshal(saved.state)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO westgate_joint_camps (world_id,leader,cycle,revision,encounter_revision,state)
		VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT (world_id,leader,cycle) DO UPDATE SET
		revision=excluded.revision, encounter_revision=excluded.encounter_revision, state=excluded.state`,
		worldID, scene.leader, scene.cycle, saved.revision, scene.revision, state)
	return err
}

func newJointCampGround(ctx context.Context, tx *sql.Tx, scope world.Scope, scene savedWestgate) (jointCampGround, error) {
	ground := jointCampGround{scene: scene, companies: make(map[string]founder.State), rosters: make(map[string][]camp.Member)}
	members, err := westgateMemberScopes(ctx, tx, scope.WorldID, scene.leader, scene.cycle)
	if err != nil {
		return ground, err
	}
	ground.members = members
	if !matchesJointCompanies(members, scene.state.Participants) {
		return ground, errRosterLocked
	}
	ground.site, ground.reason = expedition.CampSite(scene.state)
	for _, member := range members {
		company, err := founder.Load(ctx, tx, founderRuler(member))
		if err != nil {
			return ground, err
		}
		ground.companies[member.RulerID] = company
		for _, actor := range scene.state.Actors {
			if actor.RulerID != member.RulerID || actor.Founder == nil || actor.Escaped || actor.Destroyed {
				continue
			}
			index := slices.IndexFunc(company.Heroes, func(hero founder.Hero) bool { return hero.ID == actor.SavedHeroID() })
			if index < 0 {
				return ground, fmt.Errorf("shared camp actor %q has no saved hero", actor.ID)
			}
			entry := camp.FromFounder(company.Heroes[index])
			entry.ID = actor.ID
			ground.rosters[member.RulerID] = append(ground.rosters[member.RulerID], entry)
		}
	}
	return ground, nil
}

func matchesJointCompanies(scopes []world.Scope, participants []expedition.Participant) bool {
	return slices.EqualFunc(scopes, participants, func(scope world.Scope, party expedition.Participant) bool {
		return scope.RulerID == party.RulerID
	})
}

func (saved jointCamp) view(ground jointCampGround, rulerID string) world.CampView {
	phase, site := saved.state.Phase, saved.state.Site
	if phase == "" || phase == camp.Closed {
		phase, site = camp.Ready, ground.site
	}
	out := world.CampView{
		Revision: saved.revision, Phase: phase, Site: site, Shared: true, Reason: ground.reason,
		Risk: site.Risk(), Elapsed: saved.state.Elapsed, Party: ground.rosters[rulerID], Last: saved.state.Last,
	}
	for _, member := range saved.state.Companies {
		if member.RulerID != rulerID {
			continue
		}
		out.Attendance, out.LocalPhase = member.Attendance, member.Camp.Phase
		out.Plans = member.Camp.Plans
		if member.Attendance == camp.Staying && (phase == camp.Resting || phase == camp.Paused) {
			out.Next = camp.NextStep(out.Party, out.Plans)
		}
	}
	return out
}

func (s *store) orderJointCamp(ctx context.Context, tx *sql.Tx, scope world.Scope, scene savedWestgate, req world.CampOrder) (world.CampReceipt, error) {
	saved, err := loadJointCamp(ctx, tx, scope.WorldID, scene)
	if err != nil {
		return world.CampReceipt{}, err
	}
	if req.Revision != saved.revision {
		return world.CampReceipt{}, errCampRevision
	}
	ground, err := newJointCampGround(ctx, tx, scope, scene)
	if err != nil {
		return world.CampReceipt{}, err
	}
	if ground.site == "" && req.Order.Action != camp.Pause && req.Order.Action != camp.Break {
		return world.CampReceipt{}, fmt.Errorf("%w: %s", camp.ErrAction, ground.reason)
	}
	before := saved.state
	rosters := ground.rosters
	switch {
	case req.Order.Action == camp.Begin && (before.Phase == "" || before.Phase == camp.Closed):
		saved.state, err = openJointCamp(ground, scope.RulerID)
	case req.Order.Action == camp.Break && before.Phase != "" && before.Phase != camp.Closed && before.Phase != camp.Ambushed:
		saved.state.Phase = camp.Closed
		saved.state.Last = camp.Event{Kind: "closed", Text: "The companies break camp and return to the room."}
	default:
		saved.state, rosters, err = before.Apply(scope.RulerID, req.Order, rosters)
	}
	if err != nil {
		return world.CampReceipt{}, err
	}
	saved.revision++
	if err := s.applyJointCampEffects(ctx, tx, scope, &ground, rosters, before, saved, req.Order.Action); err != nil {
		return world.CampReceipt{}, err
	}
	if err := saved.write(ctx, tx, scope.WorldID, ground.scene); err != nil {
		return world.CampReceipt{}, err
	}
	return world.CampReceipt{CommandID: req.CommandID, View: saved.view(ground, scope.RulerID)}, nil
}

func openJointCamp(ground jointCampGround, initiator string) (camp.Group, error) {
	var random [8]byte
	rand.Read(random[:])
	members := []string{ground.members[0].RulerID, ground.members[1].RulerID}
	group, err := camp.NewGroup(members, initiator, ground.site, binary.LittleEndian.Uint64(random[:]), ground.rosters)
	if err != nil {
		return group, err
	}
	for _, member := range members {
		if companyLeftWestgate(ground.scene.state, member) {
			group, _, err = group.Apply(member, camp.Command{Action: camp.Skip}, ground.rosters)
			if err != nil {
				return group, err
			}
		}
	}
	return group, nil
}
