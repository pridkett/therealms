package worker

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"time"

	"github.com/pridkett/therealms/internal/civic"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/siege"
	"github.com/pridkett/therealms/internal/town"
	"github.com/pridkett/therealms/world"
)

func (s *store) captureOccupation(ctx context.Context, tx *sql.Tx, st siege.State, battle string, at time.Time) error {
	if err := recordOccupation(ctx, tx, s.worldID, st.TownOrigin, st.Attacker, st.Defender, battle, st.TownAt, at); err != nil {
		return err
	}
	record, err := loadOccupation(ctx, tx, s.worldID, st.TownOrigin)
	if err != nil {
		return err
	}
	if record.Origin == "" {
		record = civic.Occupation{Origin: st.TownOrigin, At: st.TownAt, Name: st.Town, Phase: civic.Occupied, History: []civic.Loss{}}
	}
	record.Pause(at, "")
	record.Controller, record.Previous = st.Attacker, st.Defender
	key := founder.Key{WorldID: s.worldID, RulerID: st.TownOrigin}
	settlement, err := loadTown(ctx, tx, key)
	if err != nil {
		return err
	}
	settlement.Occupy(st.Defender)
	if err := saveTown(ctx, tx, key, settlement); err != nil {
		return err
	}
	if err := saveOccupation(ctx, tx, s.worldID, record); err != nil {
		return err
	}
	return s.observeCourtCapture(ctx, tx, st, at)
}

func (s *store) expireDemolition(ctx context.Context, tx *sql.Tx, id string, at time.Time) error {
	st, err := loadOccupation(ctx, tx, s.worldID, id)
	if err != nil {
		return err
	}
	if st.Phase != civic.Burning || !st.NextLoss.Equal(at) {
		return nil
	}
	key := founder.Key{WorldID: s.worldID, RulerID: id}
	pop, err := loadTown(ctx, tx, key)
	if err != nil {
		return err
	}
	st.Stage++
	loss := civic.Loss{At: at}
	switch st.Stage {
	case 1:
		pop.WorkshopsDamaged = true
		loss.Buildings = []string{"workshops", "housing"}
		if len(pop.Completed) > 0 {
			service := pop.Completed[0]
			pop.DamagedServices = append(pop.DamagedServices, service)
			loss.Buildings = append(loss.Buildings, service)
		}
		loss.Households = pop.Depart((pop.Households + 4) / 5)
		st.NextLoss = at.Add(town.Day)
	default:
		st.Rebels += pop.Depart(min(2, pop.Households))
		if st.Rebels > 0 {
			revolt := civic.Refugees{ID: "rebels:" + id, Origin: id, Source: st.Name, Former: st.Previous, At: st.At,
				Households: st.Rebels, Status: civic.LocalRebels, Friendly: true}
			if err := saveRefugees(ctx, tx, s.worldID, revolt); err != nil {
				return err
			}
			if err := s.tradeNotice(ctx, tx, st.Controller, revolt.ID+":formed", "A local resistance has formed",
				"Some residents stayed to resist the destruction. Food and a place to settle can resolve their complaint.", at); err != nil {
				return err
			}
		}
		loss.Buildings = []string{"remaining civic buildings"}
		loss.Households = pop.Depart(pop.Households)
		pop.Ruins = true
		st.Phase, st.NextLoss = civic.Ruins, time.Time{}
	}
	for _, name := range loss.Buildings {
		if !slices.Contains(st.Damage, name) {
			st.Damage = append(st.Damage, name)
		}
	}
	st.History = append(st.History, loss)
	if err := saveTown(ctx, tx, key, pop); err != nil {
		return err
	}
	if err := saveOccupation(ctx, tx, s.worldID, st); err != nil {
		return err
	}
	if loss.Households > 0 {
		r := civic.Refugees{ID: fmt.Sprintf("displaced:%s:%d", id, st.Stage), Origin: id, Source: st.Name,
			Former: st.Previous, At: st.At, Households: loss.Households}
		if err := s.routeRefugees(ctx, tx, &r, at); err != nil {
			return err
		}
	}
	subject := "Housing and workshops lost"
	if st.Phase == civic.Ruins {
		subject = "The town has fallen to ruins"
	}
	body := fmt.Sprintf("%s lost %d resident households. The physical site and its history are retained.", st.Name, loss.Households)
	if err := s.tradeNotice(ctx, tx, st.Previous, fmt.Sprintf("raze:%s:%d:loss", id, st.Stage), subject, body, at); err != nil {
		return err
	}
	return s.tradeNotice(ctx, tx, st.Controller, fmt.Sprintf("raze:%s:%d:loss", id, st.Stage), subject, body, at)
}

func (s *store) runDistrictOperations(ctx context.Context, tx *sql.Tx, until time.Time) error {
	for {
		event, err := nextCivicEvent(ctx, tx, s.worldID, until)
		if err != nil {
			return err
		}
		if event.id == "" {
			return s.runConvoyOperations(ctx, tx, until)
		}
		if err := s.runConvoyOperations(ctx, tx, event.due); err != nil {
			return err
		}
		if event.demolition {
			if err := s.expireDemolition(ctx, tx, event.id, event.due); err != nil {
				return err
			}
		} else if err := s.arriveRefugees(ctx, tx, event.id, event.due); err != nil {
			return err
		}
	}
}

func (s *store) naturalizeTowns(ctx context.Context, tx *sql.Tx) error {
	rows, err := tx.QueryContext(ctx, `SELECT ruler_id FROM town_economies WHERE world_id=? AND
		COALESCE(json_array_length(json_extract(CAST(document AS TEXT),'$.citizenship_cohorts')),0)>0 ORDER BY ruler_id`, s.worldID)
	if err != nil {
		return err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, id := range ids {
		key := founder.Key{WorldID: s.worldID, RulerID: id}
		st, err := loadTown(ctx, tx, key)
		if err != nil {
			return err
		}
		if st.Naturalize() {
			if err := saveTown(ctx, tx, key, st); err != nil {
				return err
			}
		}
	}
	return nil
}

func completeRepairs(ctx context.Context, tx *sql.Tx, key founder.Key) error {
	// runTownProduction writes its updated state after recording the event.
	// The economic effect is applied by State.Step, while civic history commits here.
	st, err := loadOccupation(ctx, tx, key.WorldID, key.RulerID)
	if err != nil {
		return err
	}
	st.Damage = nil
	return saveOccupation(ctx, tx, key.WorldID, st)
}

func damagedSiteKnown(ctx context.Context, tx *sql.Tx, scope world.Scope, origin string) bool {
	var present bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM frontier_known k JOIN occupied_towns o
		ON o.world_id=k.world_id AND o.q=k.q AND o.r=k.r WHERE k.world_id=? AND k.ruler_id=? AND o.origin=?)`,
		scope.WorldID, scope.RulerID, origin).Scan(&present)
	return err == nil && present
}
