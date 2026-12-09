package worker

import (
	"context"
	"time"

	"github.com/pridkett/therealms/internal/court"
	"github.com/pridkett/therealms/world"
)

func (s *store) initializeCourts(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `SELECT o.origin,o.q,o.r,json_extract(CAST(t.document AS TEXT),'$.name'),
		MAX(o.taken_ns,COALESCE((SELECT MAX(x.taken_ns) FROM occupied_towns x WHERE x.world_id=o.world_id AND x.former=o.origin),0))
		FROM occupied_towns o JOIN town_economies t ON t.world_id=o.world_id AND t.ruler_id=o.origin
		JOIN founder_rosters f ON f.world_id=o.world_id AND f.ruler_id=o.origin
		WHERE o.world_id=? AND o.origin<>o.controller AND json_extract(CAST(f.state AS TEXT),'$.confirmed')=1
		AND NOT EXISTS(SELECT 1 FROM ruler_courts c WHERE c.world_id=o.world_id AND c.ruler_id=o.origin)
		ORDER BY o.taken_ns,o.origin`, s.worldID)
	if err != nil {
		return err
	}
	type priorLoss struct {
		site court.Site
		at   time.Time
	}
	var losses []priorLoss
	for rows.Next() {
		var lost court.Site
		var stamp int64
		if err := rows.Scan(&lost.ID, &lost.At.Q, &lost.At.R, &lost.Name, &stamp); err != nil {
			rows.Close()
			return err
		}
		lost.Kind = "town"
		losses = append(losses, priorLoss{lost, time.Unix(0, stamp).UTC()})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, loss := range losses {
		scope := world.Scope{WorldID: s.worldID, RulerID: loss.site.ID}
		if err := s.evacuateCourt(ctx, tx, scope, loss.site, loss.at); err != nil {
			return err
		}
	}
	return tx.Commit()
}
