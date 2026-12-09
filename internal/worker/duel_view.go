package worker

import (
	"context"
	"database/sql"
	"time"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

func (d savedDuel) summary() world.Duel {
	return world.Duel{ID: d.ID, Revision: d.Revision, Status: d.Status, Terms: d.Terms,
		Parties: [2]world.DuelProfile{d.Parties[0].Profile, d.Parties[1].Profile}, Location: d.Parties[0].At.Hex.Name}
}

func (d savedDuel) view(viewer string, now time.Time, reconnect []world.ReconnectDeadline) world.Duel {
	view := d.summary()
	if d.Status != world.DuelLive && d.Status != world.DuelFinished {
		return view
	}
	scene := projectEncounterFor(d.Battle, viewer, d.Revision, 0, d.Recent)
	scene.Site, scene.Title = world.DuelSite, "Dueling Yard"
	for i := range scene.Actors {
		a := &scene.Actors[i]
		if a.RulerID != viewer && (a.Control == nil || a.Control.RulerID != viewer || a.Control.Spell != expedition.DominatePerson) {
			a.Spells, a.Cures, a.Binds, a.Ammunition = nil, 0, 0, 0
		}
	}
	if d.Status == world.DuelLive {
		deadlines := &world.BattleDeadlines{Reconnect: reconnect}
		if !d.Due.IsZero() {
			deadlines.DecisionBy, deadlines.DecisionSeconds = &d.Due, secondsUntil(now, d.Due)
			deadlines.Warn = d.Due.Sub(now) <= battleDecisionWarning
		}
		scene.BattleDeadlines = deadlines
	} else {
		result := d.Battle.Result.Duel
		view.Recap = &world.DuelRecap{
			Winner: result.Winner, Reason: result.Reason, PurseDelta: d.payout(viewer) - d.Terms.Wager,
			Restored: !d.Terms.Consequential,
		}
		for _, after := range d.Battle.Actors {
			if after.RulerID != viewer {
				continue
			}
			before, _ := d.Opening.Actor(after.ID)
			atBell := after.HP
			if view.Recap.Restored {
				after = before
			}
			view.Recap.Company = append(view.Recap.Company, world.DuelHero{
				Name: after.Name, Before: before.HP, AtBell: atBell, After: after.HP, MaxHP: after.MaxHP, Condition: string(after.Condition()),
			})
		}
	}
	view.Scene = &scene
	return view
}

func (s *store) refreshDuelOffer(ctx context.Context, tx *sql.Tx, worldID string, d *savedDuel) error {
	if d.Status != world.DuelOffered {
		return nil
	}
	_, err := d.validate(ctx, tx, worldID)
	if !expireDuelOffer(err) {
		return err
	}
	d.Status = world.DuelLapsed
	d.Revision++
	return d.save(ctx, tx, worldID)
}

func (s *store) duelView(ctx context.Context, req world.DuelQuery) (world.Duel, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return world.Duel{}, err
	}
	defer tx.Rollback()
	cal, err := s.catchUp(ctx, tx)
	if err != nil {
		return world.Duel{}, err
	}
	if err := s.resolveSession(ctx, tx, &req.Scope, true); err != nil {
		return world.Duel{}, err
	}
	d, err := loadDuel(ctx, tx, req.Scope, req.ID)
	if err != nil {
		return world.Duel{}, err
	}
	if err := s.refreshDuelOffer(ctx, tx, req.WorldID, &d); err != nil {
		return world.Duel{}, err
	}
	var reconnect []world.ReconnectDeadline
	if d.Status == world.DuelLive {
		reconnect, err = duelReconnectClocks(ctx, tx, req.WorldID, d.ID, cal.CampaignTime)
		if err != nil {
			return world.Duel{}, err
		}
	}
	return d.view(req.RulerID, cal.CampaignTime, reconnect), tx.Commit()
}

func (s *store) listDuels(ctx context.Context, scope world.Scope) (world.DuelList, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return world.DuelList{}, err
	}
	defer tx.Rollback()
	if _, err := s.catchUp(ctx, tx); err != nil {
		return world.DuelList{}, err
	}
	if err := s.resolveSession(ctx, tx, &scope, true); err != nil {
		return world.DuelList{}, err
	}
	matches, err := duelRows(ctx, tx, `SELECT document,due_ns FROM party_duels WHERE world_id=?
		AND (proposer=? OR recipient=?) ORDER BY status='live' DESC,status='offered' DESC,rowid DESC LIMIT 40`,
		scope.WorldID, scope.RulerID, scope.RulerID)
	if err != nil {
		return world.DuelList{}, err
	}
	out := world.DuelList{Candidates: []world.PublicRuler{}, Duels: []world.Duel{}}
	for _, d := range matches {
		if err := s.refreshDuelOffer(ctx, tx, scope.WorldID, &d); err != nil {
			return world.DuelList{}, err
		}
		out.Duels = append(out.Duels, d.summary())
	}
	at, err := loadLocation(ctx, tx, scope)
	if err != nil {
		return world.DuelList{}, err
	}
	if at.Interior == "" {
		out.Candidates, err = duelCandidates(ctx, tx, scope, at)
		if err != nil {
			return world.DuelList{}, err
		}
	}
	return out, tx.Commit()
}

func duelCandidates(ctx context.Context, tx *sql.Tx, scope world.Scope, at world.Location) ([]world.PublicRuler, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT r.ruler_id,r.display_name FROM rulers r
		JOIN founder_rosters f ON (f.world_id,f.ruler_id)=(r.world_id,r.ruler_id)
		LEFT JOIN travel_locations l ON (l.world_id,l.ruler_id)=(r.world_id,r.ruler_id)
		LEFT JOIN frontier_settlements h ON (h.world_id,h.ruler_id)=(r.world_id,r.ruler_id)
		WHERE r.world_id=? AND r.ruler_id<>? AND r.display_name<>'' AND COALESCE(l.interior,'')=''
		AND COALESCE(l.q,h.q,0)=? AND COALESCE(l.r,h.r,0)=?
		AND json_extract(CAST(f.state AS TEXT),'$.confirmed')=1
		ORDER BY r.display_name,r.ruler_id LIMIT 24`, scope.WorldID, scope.RulerID, at.Hex.At.Q, at.Hex.At.R)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	candidates := []world.PublicRuler{}
	for rows.Next() {
		var candidate world.PublicRuler
		if err := rows.Scan(&candidate.ID, &candidate.Name); err != nil {
			return nil, err
		}
		candidates = append(candidates, candidate)
	}
	return candidates, rows.Err()
}

func duelPreviewState(ctx context.Context, s *store, req world.DuelPreview) (expedition.State, string, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return expedition.State{}, "", err
	}
	defer tx.Rollback()
	if _, err := s.catchUp(ctx, tx); err != nil {
		return expedition.State{}, "", err
	}
	if err := s.resolveSession(ctx, tx, &req.Scope, true); err != nil {
		return expedition.State{}, "", err
	}
	d, err := loadDuel(ctx, tx, req.Scope, req.ID)
	if err != nil {
		return expedition.State{}, "", err
	}
	if d.Status != world.DuelLive || d.Revision != req.Revision {
		return expedition.State{}, "", errDuelRevision
	}
	return d.Battle, req.RulerID, tx.Commit()
}
