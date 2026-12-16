package worker

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/town"
	"github.com/pridkett/therealms/world"
)

const founderMigration = founder.Migration

func (s *store) founderState(ctx context.Context, scope world.Scope) (world.FounderState, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return world.FounderState{}, err
	}
	defer tx.Rollback()
	if err := s.resolveSession(ctx, tx, &scope, true); err != nil {
		return world.FounderState{}, err
	}
	key := founderRuler(scope)
	state, err := founder.Load(ctx, tx, key)
	if err != nil {
		return world.FounderState{}, err
	}
	seat, err := courtTownKey(ctx, tx, scope)
	if err != nil {
		return world.FounderState{}, err
	}
	if seat != key {
		charter, err := founder.Load(ctx, tx, seat)
		if err != nil {
			return world.FounderState{}, err
		}
		state.Town = charter.Town
	}
	return state, tx.Commit()
}

func (s *store) orderFounder(ctx context.Context, request world.FounderOrder) (world.FounderReceipt, error) {
	payload := struct {
		world.FounderOrder
		Family string `json:"family"`
	}{request, "founder"}
	return commitGameCommand(ctx, s, request.Scope, request.CommandID, payload,
		func(tx *sql.Tx, scope world.Scope) (world.FounderReceipt, error) {
			checkRoster := ensureDuelRosterFree
			if request.Order.Kind == founder.Reorder {
				checkRoster = ensureCourtRosterFree
			}
			if err := checkRoster(ctx, tx, scope); err != nil {
				return world.FounderReceipt{}, err
			}
			key := founderRuler(scope)
			current, err := founder.Load(ctx, tx, key)
			if err != nil {
				return world.FounderReceipt{}, err
			}
			if current.Revision != request.Revision {
				return world.FounderReceipt{}, founder.ErrRevision
			}
			var offers []founder.TownOffer
			if request.Order.Kind == founder.ChooseTown && current.Town == nil {
				town, err := surveyedTown(ctx, tx, scope, request.Order.TownID)
				if err != nil {
					return world.FounderReceipt{}, err
				}
				offers = []founder.TownOffer{town}
			}
			// Generate MCP rolls only for new orders, after the replay check.
			if request.ControllerGrant != "" {
				prepareRosterOrder(&request.Order, current)
			}
			next, err := founder.ApplySurveyed(current, request.Order, offers)
			if err != nil {
				return world.FounderReceipt{}, err
			}
			switch request.Order.Kind {
			case founder.BeginHero:
				if request.Order.HeroID == "" {
					next.Pending.Ancestry = s.newHeroAncestry()
				}
			case founder.UpdateDraft, founder.SaveHero:
				if draft := request.Order.Draft; draft != nil && draft.Ancestry != current.Pending.Ancestry && !includesAncestry(s.playableAncestries(), draft.Ancestry) {
					return world.FounderReceipt{}, fmt.Errorf("%w: %s ancestry is unavailable in this realm", founder.ErrInvalid, draft.Ancestry.Label())
				}
			}
			saved, err := founder.Save(ctx, tx, key, next)
			if err != nil {
				return world.FounderReceipt{}, err
			}
			if saved.Confirmed && !current.Confirmed && saved.Town != nil {
				cal, err := s.loadCalendar(ctx, tx)
				if err != nil {
					return world.FounderReceipt{}, err
				}
				if err := saveTown(ctx, tx, key, town.New(*saved.Town, cal.CampaignTime)); err != nil {
					return world.FounderReceipt{}, err
				}
			}
			return world.FounderReceipt{CommandID: request.CommandID, State: saved}, nil
		})
}

func ensureDuelRosterFree(ctx context.Context, tx *sql.Tx, scope world.Scope) error {
	var dueling bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM party_duels WHERE world_id=? AND status='live'
		AND (proposer=? OR recipient=?))`, scope.WorldID, scope.RulerID, scope.RulerID).Scan(&dueling); err != nil {
		return err
	}
	if dueling {
		return errDuelRoster
	}
	return nil
}

func founderRuler(scope world.Scope) founder.Key {
	return founder.Key{WorldID: scope.WorldID, RulerID: scope.RulerID}
}
