package worker

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"time"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

func (s *store) operatorRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/people", westgateHandler(s.people))
	mux.HandleFunc("POST /v1/people/order", westgateHandler(s.converse))
	mux.HandleFunc("POST /v1/admin/people", westgateHandler(s.socialAdmin))
	mux.HandleFunc("POST /v1/admin/inference", westgateHandler(s.inferenceAdmin))
	mux.HandleFunc("POST /v1/admin/npcs/memories", westgateHandler(s.npcMemories))
	mux.HandleFunc("POST /v1/admin/npcs", westgateHandler(s.operatorNPCs))
	mux.HandleFunc("POST /v1/admin/npcs/edit", westgateHandler(s.editNPC))
	mux.HandleFunc("GET /v1/admin/status", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("world_id") != s.worldID {
			writeResponse(w, nil, errWorld)
			return
		}
		status, err := s.operatorStatus(r.Context())
		writeResponse(w, status, err)
	})
}

func (s *store) operatorStatus(ctx context.Context) (world.OperatorStatus, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return world.OperatorStatus{}, err
	}
	defer tx.Rollback()
	status := world.OperatorStatus{
		Status: world.Status{WorldID: s.worldID, SchemaVersion: len(migrations)},
	}
	calendar, offset, err := s.loadCalendarState(ctx, tx)
	if err != nil {
		return world.OperatorStatus{}, err
	}
	status.Calendar = calendar
	status.MovementRules, err = rulesOn(ctx, tx, s.worldID, status.Calendar.BoardDay)
	if err != nil {
		return world.OperatorStatus{}, err
	}
	status.DailyMovement = status.MovementRules.Allowance()
	var scheduled world.MovementRules
	err = tx.QueryRowContext(ctx, `
		SELECT effective_day, units_per_hex, daily_hexes FROM movement_rules
		WHERE world_id = ? AND effective_day > ? ORDER BY effective_day LIMIT 1`, s.worldID, status.Calendar.BoardDay).
		Scan(&scheduled.EffectiveOn, &scheduled.UnitsPerHex, &scheduled.DailyHexes)
	if err == nil {
		status.NextMovementRules = &scheduled
	} else if !errors.Is(err, sql.ErrNoRows) {
		return world.OperatorStatus{}, err
	}
	if err := tx.QueryRowContext(ctx, `
		SELECT MAX(CASE WHEN owner_id = '' THEN maximum END), COUNT(CASE WHEN owner_id <> '' THEN 1 END)
		FROM ruler_limits WHERE world_id = ?`, s.worldID).Scan(&status.DefaultRulerLimit, &status.RulerOverrides); err != nil {
		return world.OperatorStatus{}, err
	}
	var next sql.NullInt64
	now := s.clock.logicalTime(s.now(), offset)
	if now.Before(status.Calendar.CampaignTime) {
		now = status.Calendar.CampaignTime
	}
	if err := tx.QueryRowContext(ctx, `
		SELECT COUNT(*), COUNT(CASE WHEN effective_ns <= ? THEN 1 END), MIN(effective_ns)
		FROM campaign_effects WHERE world_id = ? AND applied = 0`, now.UnixNano(), s.worldID).
		Scan(&status.PendingCampaign, &status.OverdueCampaign, &next); err != nil {
		return world.OperatorStatus{}, err
	}
	if next.Valid {
		at := time.Unix(0, next.Int64).UTC()
		status.NextCampaign = &at
	}
	status.Controllers, err = s.activeControllers(ctx, tx)
	if err != nil {
		return world.OperatorStatus{}, err
	}
	if err := tx.Commit(); err != nil {
		return world.OperatorStatus{}, err
	}
	pack, packErr := expedition.BuiltInContent()
	content := world.ContentPackStatus{Namespace: pack.Namespace, Version: pack.Version, Rules: pack.Rules}
	if packErr != nil {
		content.Error = packErr.Error()
	}
	status.ContentPacks = []world.ContentPackStatus{content}
	if s.mail != nil {
		status.Mail, err = s.mail.Diagnostics(ctx)
	}
	return status, err
}

func (s *store) activeControllers(ctx context.Context, tx *sql.Tx) ([]world.ControllerInfo, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT s.ruler_id, COALESCE(NULLIF(r.display_name, ''), 'Founding ruler'), s.board_day, s.started_ns
		FROM sessions s JOIN rulers r USING (world_id, ruler_id)
		WHERE s.world_id = ? AND s.ended_ns IS NULL ORDER BY s.started_ns, s.ruler_id`, s.worldID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	controllers := []world.ControllerInfo{}
	for rows.Next() {
		var controller world.ControllerInfo
		var started int64
		if err := rows.Scan(&controller.RulerID, &controller.RulerName, &controller.BoardDay, &started); err != nil {
			return nil, err
		}
		controller.StartedAt = time.Unix(0, started).UTC()
		controllers = append(controllers, controller)
	}
	return controllers, rows.Err()
}
