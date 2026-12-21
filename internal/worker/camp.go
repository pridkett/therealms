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

const campMigration = `
	CREATE TABLE expedition_camps (
		world_id TEXT NOT NULL,
		ruler_id TEXT NOT NULL,
		revision INTEGER NOT NULL CHECK (revision > 0),
		state BLOB NOT NULL,
		PRIMARY KEY (world_id, ruler_id),
		FOREIGN KEY (world_id, ruler_id) REFERENCES rulers(world_id, ruler_id)
	) STRICT;
`

var errCampRevision = errors.New("the camp changed; refresh before giving another order")

// A change in travel, tactics, or the company makes an old recovery plan
// inapplicable. Later camps never reuse a revision or overwrite living sheets.
type campAnchor struct {
	Travel, Encounter, Cycle, Company int64
}

type savedCamp struct {
	revision int64
	Anchor   campAnchor
	Site     camp.Site
	State    camp.State
}

type campGround struct {
	anchor    campAnchor
	site      camp.Site
	reason    string
	party     []camp.Member
	company   founder.State
	encounter savedWestgate
	location  world.Location
}

func readCamp(ctx context.Context, tx *sql.Tx, scope world.Scope) (savedCamp, error) {
	var saved savedCamp
	var data []byte
	err := tx.QueryRowContext(ctx, `SELECT revision, state FROM expedition_camps
		WHERE world_id = ? AND ruler_id = ?`, scope.WorldID, scope.RulerID).Scan(&saved.revision, &data)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return saved, nil
	case err != nil:
		return saved, err
	default:
		err := json.Unmarshal(data, &saved)
		return saved, err
	}
}

func (saved savedCamp) save(ctx context.Context, tx *sql.Tx, scope world.Scope) error {
	data, err := json.Marshal(saved)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO expedition_camps(world_id, ruler_id, revision, state)
		VALUES (?, ?, ?, ?) ON CONFLICT(world_id, ruler_id) DO UPDATE
		SET revision = excluded.revision, state = excluded.state`, scope.WorldID, scope.RulerID, saved.revision, data)
	return err
}

func loadCampGround(ctx context.Context, tx *sql.Tx, scope world.Scope) (campGround, error) {
	var ground campGround
	location, err := loadLocation(ctx, tx, scope)
	if err != nil {
		return ground, err
	}
	ground.location, ground.anchor.Travel = location, location.Revision
	switch {
	case location.Interior == world.WestgateSite:
		encounter, err := loadWestgate(ctx, tx, scope)
		if err != nil {
			return ground, err
		}
		ground.anchor.Encounter, ground.anchor.Cycle = encounter.revision, encounter.cycle
		ground.encounter = encounter
		if encounter.revision == 0 || encounter.cycle != encounter.site.cycle {
			ground.reason = "The party has no current campsite in this room."
			return ground, nil
		}
		if len(encounter.state.Participants) > 0 {
			ground.reason = "The company is in a shared battle."
			return ground, nil
		}
		ground.site, ground.reason = expedition.CampSite(encounter.state)
		if slices.ContainsFunc(encounter.state.Actors, func(a expedition.Actor) bool { return a.Founder != nil }) {
			ground.company, err = founder.Load(ctx, tx, founderRuler(scope))
			if err != nil {
				return ground, err
			}
			ground.anchor.Company = ground.company.Revision
		}
		for _, actor := range encounter.state.Actors {
			if actor.Team != expedition.Party || actor.Escaped || actor.Destroyed {
				continue
			}
			if actor.Founder == nil {
				ground.party = append(ground.party, expedition.SampleCampMember(actor))
				continue
			}
			for _, hero := range ground.company.Heroes {
				if hero.ID == actor.ID {
					ground.party = append(ground.party, camp.FromFounder(hero))
					break
				}
			}
		}
	default:
		ground.reason = "At your home town or a safe pump house campsite, use camp_order with action begin."
		if location.Interior != "" {
			return ground, nil
		}
		home, err := settledAt(ctx, tx, scope)
		if err != nil || location.Hex.At != home {
			return ground, err
		}
		company, err := founder.Load(ctx, tx, founderRuler(scope))
		if err != nil {
			return ground, err
		}
		ground.company, ground.anchor.Company = company, company.Revision
		if !company.Confirmed || company.Town == nil {
			ground.reason = "Confirm your company before booking a room at the inn."
			return ground, nil
		}
		for _, hero := range company.Heroes {
			if hero.Location == company.Town.ID {
				ground.party = append(ground.party, camp.FromFounder(hero))
			}
		}
		ground.site, ground.reason = camp.Inn, "The company is under the inn's protection."
	}
	names := founder.DisplayNames{}
	for i := range ground.party {
		ground.party[i].Name = names.Next(ground.party[i].Name)
	}
	if ground.site != "" && !slices.ContainsFunc(ground.party, func(m camp.Member) bool { return m.HP > 0 }) {
		ground.site, ground.reason = "", "A conscious adventurer must make camp."
	}
	return ground, nil
}

func (saved savedCamp) at(ground campGround) savedCamp {
	if saved.Anchor != ground.anchor || saved.State.Phase == "" || saved.State.Phase == camp.Closed {
		return savedCamp{revision: saved.revision, Anchor: ground.anchor, Site: ground.site, State: camp.State{Phase: camp.Ready}}
	}
	return saved
}

func (saved savedCamp) view(ground campGround) world.CampView {
	view := world.CampView{
		Revision: saved.revision, Site: saved.Site, Phase: saved.State.Phase, Reason: ground.reason,
		Risk: saved.Site.Risk(), Elapsed: saved.State.Elapsed, Party: ground.party,
		Plans: saved.State.Plans, Last: saved.State.Last,
	}
	if view.Site == camp.Inn && (view.Phase == camp.Ready || view.Phase == camp.Recovered) {
		view.Reason = "At your home inn, use camp_order with begin and step to rest and refill bow quivers to 20 arrows."
	}
	if view.Phase == camp.Resting || view.Phase == camp.Paused {
		view.Next = camp.NextStep(ground.party, view.Plans)
	}
	return view
}

func (s *store) campView(ctx context.Context, scope world.Scope) (world.CampView, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return world.CampView{}, err
	}
	defer tx.Rollback()
	if err := s.resolveSession(ctx, tx, &scope, true); err != nil {
		return world.CampView{}, err
	}
	ground, err := loadCampGround(ctx, tx, scope)
	if err != nil {
		return world.CampView{}, err
	}
	if len(ground.encounter.state.Participants) > 0 {
		joint, err := newJointCampGround(ctx, tx, scope, ground.encounter)
		if err != nil {
			return world.CampView{}, err
		}
		saved, err := loadJointCamp(ctx, tx, scope.WorldID, joint.scene)
		if err != nil {
			return world.CampView{}, err
		}
		return saved.view(joint, scope.RulerID), tx.Commit()
	}
	saved, err := readCamp(ctx, tx, scope)
	if err != nil {
		return world.CampView{}, err
	}
	return saved.at(ground).view(ground), tx.Commit()
}

func (s *store) orderCamp(ctx context.Context, req world.CampOrder) (world.CampReceipt, error) {
	return commitGameCommand(ctx, s, req.Scope, req.CommandID, req,
		func(tx *sql.Tx, scope world.Scope) (world.CampReceipt, error) {
			ground, err := loadCampGround(ctx, tx, scope)
			if err != nil {
				return world.CampReceipt{}, err
			}
			if len(ground.encounter.state.Participants) > 0 {
				return s.orderJointCamp(ctx, tx, scope, ground.encounter, req)
			}
			return applyCampOrder(ctx, tx, scope, req, ground)
		})
}

func applyCampOrder(ctx context.Context, tx *sql.Tx, scope world.Scope, req world.CampOrder, ground campGround) (world.CampReceipt, error) {
	saved, err := readCamp(ctx, tx, scope)
	if err != nil {
		return world.CampReceipt{}, err
	}
	if req.Revision != saved.revision {
		return world.CampReceipt{}, errCampRevision
	}
	saved = saved.at(ground)
	if ground.site == "" && req.Order.Action != camp.Pause && req.Order.Action != camp.Break {
		return world.CampReceipt{}, fmt.Errorf("%w: %s", camp.ErrAction, ground.reason)
	}
	// At the inn, beginning again after recovery is equivalent to
	// breaking the old camp and making a new one at the same revision.
	if ground.site == camp.Inn && saved.State.Phase == camp.Recovered && req.Order.Action == camp.Begin {
		saved.State = camp.State{Phase: camp.Ready}
	}
	if saved.State.Phase == camp.Ready && (req.Order.Action == camp.Begin || req.Order.Action == camp.Prepare) {
		var seed [8]byte
		rand.Read(seed[:])
		saved.State.Seed = binary.LittleEndian.Uint64(seed[:])
	}
	next, party, err := camp.Apply(saved.State, ground.party, saved.Site, req.Order)
	if err != nil {
		return world.CampReceipt{}, err
	}
	saved.revision++
	if req.Order.Action == camp.Step {
		seconds := next.Elapsed - saved.State.Elapsed
		if seconds > 0 {
			snapshot, err := readSnapshot(ctx, tx, scope)
			if err != nil {
				return world.CampReceipt{}, err
			}
			if err := recordExpeditionAdvance(ctx, tx, &snapshot, seconds); err != nil {
				return world.CampReceipt{}, err
			}
		}
		restocked := false
		if ground.site == camp.Inn {
			for i := range ground.company.Heroes {
				hero := &ground.company.Heroes[i]
				if hero.Location == ground.company.Town.ID && hero.HP > 0 && hero.RestockArrows() {
					restocked = true
				}
			}
			if restocked {
				next.Last.Text += " The inn refills bow quivers to 20 arrows."
			}
		}
		if restocked || next.Last.Kind == "cure" || next.Last.Kind == "rest" || next.Last.Kind == "ambush" {
			if err := ground.apply(ctx, tx, scope, party, next.Last, saved.revision); err != nil {
				return world.CampReceipt{}, err
			}
		}
	}
	saved.State, saved.Anchor = next, ground.anchor
	if err := saved.save(ctx, tx, scope); err != nil {
		return world.CampReceipt{}, err
	}
	return world.CampReceipt{CommandID: req.CommandID, View: saved.view(ground)}, nil
}
