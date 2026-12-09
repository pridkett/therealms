package worker

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

const westgateClaimsMigration = `
	CREATE TABLE westgate_mission_claims (
		world_id TEXT NOT NULL, ruler_id TEXT NOT NULL, site_cycle INTEGER NOT NULL,
		mission_day TEXT NOT NULL, lead_ruler_id TEXT NOT NULL,
		first_freight INTEGER NOT NULL CHECK (first_freight IN (0, 1)),
		awards_json TEXT NOT NULL,
		PRIMARY KEY (world_id, ruler_id, site_cycle),
		FOREIGN KEY (world_id, ruler_id, site_cycle) REFERENCES westgate_pursuits(world_id, ruler_id, site_cycle),
		FOREIGN KEY (world_id, lead_ruler_id) REFERENCES rulers(world_id, ruler_id)
	) STRICT;
	CREATE INDEX westgate_claims_cycle ON westgate_mission_claims(world_id, site_cycle);
	CREATE UNIQUE INDEX westgate_first_freight ON westgate_mission_claims(world_id) WHERE first_freight = 1;
	INSERT INTO westgate_mission_claims
		(world_id, ruler_id, site_cycle, mission_day, lead_ruler_id, first_freight, awards_json)
	SELECT p.world_id, p.ruler_id, p.site_cycle, p.mission_day, p.ruler_id, 0,
		COALESCE(json_extract(CAST(e.state AS TEXT), '$.result.awards'), '[]')
	FROM westgate_pursuits p JOIN westgate_encounters e
		ON e.world_id = p.world_id AND e.ruler_id = p.ruler_id AND e.cycle = p.site_cycle
	WHERE p.closed = 1 AND json_extract(CAST(e.state AS TEXT), '$.result.outcome') = 'departed'
		AND json_extract(CAST(e.state AS TEXT), '$.result.freight_ready') = 1;
`

type westgateContribution struct {
	scope  world.Scope
	awards []expedition.Award
}

// settleWestgateMission accepts parties from the committed encounter roster.
// Each company's awards are separate, even when several companies contributed.
func (s *store) settleWestgateMission(ctx context.Context, tx *sql.Tx, cycle int64, outcome expedition.Result, firstFreight bool,
	parties ...westgateContribution) error {
	if len(parties) == 0 {
		return errInput
	}
	lead := parties[0].scope
	seen := make(map[string]bool, len(parties))
	for _, party := range parties {
		if party.scope.WorldID != lead.WorldID {
			return errWorld
		}
		if seen[party.scope.RulerID] {
			return errInput
		}
		seen[party.scope.RulerID] = true
	}
	var missionDay string
	err := tx.QueryRowContext(ctx, `SELECT mission_day FROM westgate_pursuits
		WHERE (world_id, ruler_id, site_cycle) = (?, ?, ?) AND closed = 0`, lead.WorldID, lead.RulerID, cycle).
		Scan(&missionDay)
	if errors.Is(err, sql.ErrNoRows) {
		for _, party := range parties {
			excludeWestgateMissionXP(party.awards)
		}
		return nil
	}
	if err != nil {
		return err
	}
	complete := outcome.Outcome == expedition.Departed && outcome.FreightReady
	credited := make([]string, 0, len(parties))
	for _, party := range parties {
		entry, err := tx.ExecContext(ctx, `UPDATE westgate_pursuits SET closed = 1
			WHERE world_id = ? AND ruler_id = ? AND site_cycle = ? AND mission_day = ? AND closed = 0`,
			lead.WorldID, party.scope.RulerID, cycle, missionDay)
		if err != nil {
			return err
		}
		changed, err := entry.RowsAffected()
		if err != nil {
			return err
		}
		if !complete {
			continue
		}
		if changed == 0 {
			excludeWestgateMissionXP(party.awards)
			continue
		}
		expedition.GrantWestgateMissionXP(party.awards)
		awards, err := json.Marshal(party.awards)
		if err != nil {
			return err
		}
		reopened := firstFreight && len(credited) == 0
		if _, err := tx.ExecContext(ctx, `INSERT INTO westgate_mission_claims
			(world_id, ruler_id, site_cycle, mission_day, lead_ruler_id, first_freight, awards_json, claimed_ns)
			SELECT world_id, ?, ?, ?, ?, ?, ?, campaign_time_ns FROM board_calendar WHERE world_id = ?`,
			party.scope.RulerID, cycle, missionDay, lead.RulerID, reopened, string(awards), lead.WorldID); err != nil {
			return err
		}
		if err := recordWestgateDeed(ctx, tx, party.scope, cycle, missionDay, reopened, party.scope.RulerID != lead.RulerID); err != nil {
			return err
		}
		credited = append(credited, party.scope.RulerID)
	}
	return s.queueWestgateMissionMail(ctx, tx, lead, cycle, missionDay, credited, firstFreight)
}

func excludeWestgateMissionXP(awards []expedition.Award) {
	for i := range awards {
		awards[i].ClearMissionExperience()
	}
}

func westgateHasRescue(ctx context.Context, tx *sql.Tx, worldID string, cycle int64) (bool, error) {
	var result bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS(
		SELECT 1 FROM westgate_mission_claims WHERE world_id = ? AND site_cycle = ?
	) OR EXISTS(
		SELECT 1 FROM westgate_encounters WHERE world_id = ? AND cycle = ?
		AND json_extract(CAST(state AS TEXT), '$.result.outcome') = 'departed'
		AND json_extract(CAST(state AS TEXT), '$.result.freight_ready') = 1
	)`, worldID, cycle, worldID, cycle).Scan(&result)
	return result, err
}

func westgateClaims(ctx context.Context, tx *sql.Tx, scope world.Scope) ([]world.WestgateMissionClaim, error) {
	rows, err := tx.QueryContext(ctx, `SELECT site_cycle, mission_day, lead_ruler_id, first_freight, awards_json
		FROM westgate_mission_claims WHERE world_id = ? AND ruler_id = ? ORDER BY site_cycle DESC`, scope.WorldID, scope.RulerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	claims := []world.WestgateMissionClaim{}
	for rows.Next() {
		var claim world.WestgateMissionClaim
		var awardsJSON string
		if err := rows.Scan(&claim.Cycle, &claim.BoardDay, &claim.LeadRulerID, &claim.FirstFreight, &awardsJSON); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(awardsJSON), &claim.Awards); err != nil {
			return nil, fmt.Errorf("decode Westgate mission awards: %w", err)
		}
		claims = append(claims, claim)
	}
	return claims, rows.Err()
}
