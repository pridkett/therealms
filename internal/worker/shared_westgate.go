package worker

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

var errSharedCompany = errors.New("both rulers must field their confirmed companies for a shared expedition")

func sharedWestgateLeader(ctx context.Context, tx *sql.Tx, scope world.Scope) (string, error) {
	var leader string
	err := tx.QueryRowContext(ctx, `
		SELECT r.leader FROM expedition_roster r
		JOIN westgate_encounters e ON (e.world_id, e.ruler_id, e.cycle) = (r.world_id, r.leader, r.cycle)
		JOIN westgate_site w ON (w.world_id, w.cycle) = (r.world_id, r.cycle)
		WHERE r.world_id = ? AND r.member = ? AND r.position > 1
		AND json_array_length(CAST(e.state AS TEXT), '$.participants') = 2
		ORDER BY r.leader LIMIT 1`, scope.WorldID, scope.RulerID).Scan(&leader)
	if errors.Is(err, sql.ErrNoRows) {
		return scope.RulerID, nil
	}
	return leader, err
}

func westgateMemberScopes(ctx context.Context, tx *sql.Tx, worldID, leader string, cycle int64) ([]world.Scope, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT r.member, owner.owner_id, COALESCE(s.board_day, '')
		FROM expedition_roster r
		JOIN rulers owner ON (owner.world_id, owner.ruler_id) = (r.world_id, r.member)
		LEFT JOIN sessions s ON (s.world_id, s.ruler_id) = (r.world_id, r.member) AND s.ended_ns IS NULL
		WHERE r.world_id = ? AND r.leader = ? AND r.cycle = ? ORDER BY r.position`, worldID, leader, cycle)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var members []world.Scope
	for rows.Next() {
		member := world.Scope{WorldID: worldID}
		if err := rows.Scan(&member.RulerID, &member.OwnerID, &member.BoardDay); err != nil {
			return nil, err
		}
		members = append(members, member)
	}
	return members, rows.Err()
}

func (s *store) openFrozenWestgate(ctx context.Context, tx *sql.Tx, scope world.Scope, req world.WestgateStart, cycle int64, seed uint64) (expedition.State, []world.Scope, error) {
	pack, err := activeWestgatePack(ctx, tx, scope.WorldID)
	if err != nil {
		return expedition.State{}, nil, err
	}
	members, err := westgateMemberScopes(ctx, tx, scope.WorldID, scope.RulerID, cycle)
	if err != nil {
		return expedition.State{}, nil, err
	}
	if len(members) == 1 {
		state, err := s.openWestgateParty(ctx, tx, scope, req, seed, pack...)
		return state, []world.Scope{scope}, err
	}
	if req.Explore {
		return expedition.State{}, nil, fmt.Errorf("%w: choose a battle entrance for both companies", expedition.ErrIllegal)
	}
	if len(members) != 2 || !req.UseCompany {
		return expedition.State{}, nil, errSharedCompany
	}
	members[0] = scope
	parties := make([]expedition.PartyInput, 0, len(members))
	for i, member := range members {
		if member.BoardDay == "" {
			return expedition.State{}, nil, errSession
		}
		if i > 0 {
			prior, err := loadWestgate(ctx, tx, member)
			if err != nil {
				return expedition.State{}, nil, err
			}
			if prior.revision > 0 && prior.cycle == cycle {
				return expedition.State{}, nil, errRosterLocked
			}
		}
		company, err := founder.Load(ctx, tx, founderRuler(member))
		if err != nil {
			return expedition.State{}, nil, err
		}
		if !company.Confirmed {
			return expedition.State{}, nil, errSharedCompany
		}
		parties = append(parties, expedition.PartyInput{
			RulerID: member.RulerID, Approach: req.Approach, Heroes: company.Heroes,
		})
	}
	state, err := expedition.NewWithParties(parties, seed, pack...)
	return state, members, err
}

func saveSharedWestgateLocations(ctx context.Context, tx *sql.Tx, members []world.Scope, state expedition.State, entering bool) error {
	for _, member := range members {
		from, err := loadLocation(ctx, tx, member)
		if err != nil {
			return err
		}
		if !entering && from.Interior == "" {
			continue
		}
		here := travel.PumpHouse
		interior := world.WestgateSite
		if state.Result != nil || !entering && companyLeftWestgate(state, member.RulerID) {
			interior = ""
			if result := westgateResultFor(state, member.RulerID); result != nil && result.Reprieved != "" {
				here, err = settledAt(ctx, tx, member)
				if err != nil {
					return err
				}
			}
		}
		if from.Hex.At != here || from.Interior != interior {
			if _, err := saveLocation(ctx, tx, member, from, here, interior); err != nil {
				return err
			}
		}
	}
	return nil
}

func companyLeftWestgate(state expedition.State, rulerID string) bool {
	left := false
	for _, a := range state.Actors {
		if a.RulerID != rulerID || a.Team != expedition.Party {
			continue
		}
		if !a.Escaped && !a.Destroyed {
			return false
		}
		left = left || a.Escaped
	}
	return left
}

func westgateResultFor(state expedition.State, rulerID string) *expedition.Result {
	if state.Result == nil || len(state.Participants) == 0 {
		return state.Result
	}
	ownActor := func(id string) bool {
		a, found := state.Actor(id)
		return found && a.RulerID == rulerID
	}
	out := *state.Result
	out.Awards = slices.DeleteFunc(slices.Clone(out.Awards), func(a expedition.Award) bool { return !ownActor(a.Actor) })
	out.Items = slices.DeleteFunc(slices.Clone(out.Items), func(item expedition.Item) bool { return !ownActor(item.Holder) })
	if !ownActor(out.Reprieved) {
		out.Reprieved = ""
	}
	return &out
}
