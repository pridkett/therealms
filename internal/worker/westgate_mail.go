package worker

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"strings"

	"github.com/pridkett/doorgames-common/doormail"
	"github.com/pridkett/therealms/internal/realmsmail"
	"github.com/pridkett/therealms/world"
)

const westgateMailMigration = `
	CREATE TABLE westgate_pursuits (
		world_id TEXT NOT NULL,
		ruler_id TEXT NOT NULL,
		site_cycle INTEGER NOT NULL CHECK (site_cycle > 0),
		mission_day TEXT NOT NULL,
		closed INTEGER NOT NULL DEFAULT 0 CHECK (closed IN (0, 1)),
		PRIMARY KEY (world_id, ruler_id, site_cycle),
		FOREIGN KEY (world_id, ruler_id) REFERENCES rulers(world_id, ruler_id)
	) STRICT;
	CREATE INDEX westgate_pursuits_open ON westgate_pursuits(world_id, site_cycle, mission_day, ruler_id) WHERE closed = 0;
`

// beginWestgatePursuit pins the opportunity's day when the ruler commits to it.
// Taking control again on a different day leaves the original pursuit intact.
func beginWestgatePursuit(ctx context.Context, tx *sql.Tx, scope world.Scope, cycle int64) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO westgate_pursuits (world_id, ruler_id, site_cycle, mission_day) VALUES (?, ?, ?, ?)
		ON CONFLICT (world_id, ruler_id, site_cycle) DO NOTHING`, scope.WorldID, scope.RulerID, cycle, scope.BoardDay)
	return err
}

func (s *store) queueWestgateMissionMail(ctx context.Context, tx *sql.Tx, lead world.Scope, cycle int64, missionDay string,
	credited []string, firstFreight bool) error {
	if s.mail == nil || len(credited) == 0 {
		return nil
	}
	peers, err := westgatePursuers(ctx, tx, lead.WorldID, cycle, missionDay)
	if err != nil || len(peers) == 0 {
		return err
	}
	calendar, err := s.loadCalendar(ctx, tx)
	if err != nil {
		return err
	}
	// A rollover can pass while the final action's transaction is in flight.
	if !calendar.NextWallRollover.After(s.now()) {
		calendar, err = s.catchUp(ctx, tx)
		if err != nil {
			return err
		}
	}
	var names []string
	for _, id := range credited {
		var name string
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(NULLIF(display_name, ''), 'A founding ruler')
			FROM rulers WHERE world_id = ? AND ruler_id = ?`, lead.WorldID, id).Scan(&name); err != nil {
			return err
		}
		names = append(names, name)
	}
	identity := sha256.Sum256([]byte(fmt.Sprintf("westgate-rescue\x00%d\x00%s\x00%s", cycle, missionDay, lead.RulerID)))
	subject, actor := names[0]+" completed the Westgate rescue", names[0]
	if len(names) > 1 {
		subject, actor = "A joint company completed the Westgate rescue", strings.Join(names, ", ")
	}
	result := "brought a mill crew to safety at the open Westgate crossing."
	if firstFreight {
		result = "brought both engineers to safety and reopened the crossing at Westgate."
	}
	notice := realmsmail.NoticeInput{
		EventKey: fmt.Sprintf("westgate-rescue:%x", identity), Kind: "mission", Sender: "Westgate Dispatch",
		Subject: subject, Format: doormail.Plain, AllowBBSCopy: true,
	}
	for _, peer := range peers {
		notice.RulerID = peer.ID
		notice.Body = fmt.Sprintf("While %s's company was pursuing the rescue, %s %s", peer.Name, actor, result)
		if err := s.mail.QueueForRolloverTx(ctx, tx, calendar.NextRollover, notice); err != nil {
			return err
		}
	}
	return nil
}

func westgatePursuers(ctx context.Context, tx *sql.Tx, worldID string, cycle int64, day string) ([]world.Ruler, error) {
	rows, err := tx.QueryContext(ctx, `SELECT p.ruler_id, COALESCE(NULLIF(r.display_name, ''), 'your ruler')
		FROM westgate_pursuits p JOIN rulers r USING (world_id, ruler_id)
		WHERE p.world_id = ? AND p.site_cycle = ? AND p.mission_day = ? AND p.closed = 0 ORDER BY p.ruler_id`, worldID, cycle, day)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var peers []world.Ruler
	for rows.Next() {
		var ruler world.Ruler
		if err := rows.Scan(&ruler.ID, &ruler.Name); err != nil {
			return nil, err
		}
		peers = append(peers, ruler)
	}
	return peers, rows.Err()
}
