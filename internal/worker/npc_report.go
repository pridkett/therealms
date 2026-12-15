package worker

import (
	"context"
	"database/sql"
	"errors"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

const npcReportMigration = `
 CREATE TABLE npc_reports (
 cursor INTEGER PRIMARY KEY AUTOINCREMENT,
 world_id TEXT NOT NULL,
 recipient TEXT NOT NULL,
 sender TEXT NOT NULL,
 sender_name TEXT NOT NULL,
 ruler_id TEXT NOT NULL,
 board_day TEXT NOT NULL,
 event TEXT NOT NULL,
 orchard_revision INTEGER NOT NULL,
 UNIQUE(world_id,recipient,ruler_id,event),
 FOREIGN KEY(world_id,ruler_id) REFERENCES rulers(world_id,ruler_id)
 ) STRICT;
 CREATE INDEX npc_reports_page ON npc_reports(world_id,recipient,cursor);`

const rescueReport = "orchard_rescue"

// The first pruner reports the shared rescue once, when both workers
// have reached shelter and the party has successfully departed.
func reportRescue(ctx context.Context, tx *sql.Tx, scope world.Scope, state expedition.State, revision int64) error {
	witness, ok := state.Actor("pruner-1")
	if !ok || witness.Crew != expedition.Safe || state.ReliefCrew || state.Result == nil || !state.Result.HarvestReady {
		return nil
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO npc_reports
 (world_id,recipient,sender,sender_name,ruler_id,board_day,event,orchard_revision)
 VALUES(?,?,?,?,?,?,?,?) ON CONFLICT(world_id,recipient,ruler_id,event) DO NOTHING`,
		scope.WorldID, expedition.OrchardNPCID("orchard-keeper", false), expedition.OrchardNPCID(witness.ID, false),
		witness.Name, scope.RulerID, scope.BoardDay, rescueReport, revision)
	if err != nil {
		return err
	}
	if n, _ := result.RowsAffected(); n == 0 {
		return nil
	}
	v, err := bond(ctx, tx, scope.WorldID, scope.RulerID, keeper)
	if err != nil {
		return err
	}
	v.LastVisit = scope.BoardDay
	v.Trust += 25
	v.Respect += 15
	if v.Promise != "" {
		v.Promise = ""
		v.Trust += 10
	}
	recall(&v, scope.BoardDay, witness.Name, "Both pruners were rescued.", true)
	if err = saveBond(ctx, tx, scope.WorldID, v); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "INSERT OR IGNORE INTO npc_news VALUES(?,?,?,?,?,?,0)", scope.WorldID, "orchard-harvest", "orchard-pruner-1", keeper, "the orchard crew reached shelter.", scope.BoardDay)
	return err
}

// Pin the source as it was known at entry. A later name or pack edit
// must not rewrite an account of a past visit.
func rescueWitness(ctx context.Context, tx *sql.Tx, scope world.Scope) (string, error) {
	var name string
	err := tx.QueryRowContext(ctx, `SELECT sender_name FROM npc_reports
 WHERE world_id=? AND recipient=? AND ruler_id=? AND event=?`,
		scope.WorldID, expedition.OrchardNPCID("orchard-keeper", false), scope.RulerID, rescueReport).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return name, err
}

func (s *store) npcMemories(ctx context.Context, q world.NPCMemoryQuery) (world.NPCMemories, error) {
	result := world.NPCMemories{Entries: []world.NPCMemory{}, Next: q.After}
	if q.WorldID != s.worldID {
		return result, errWorld
	}
	if q.NPCID == "" || q.After < 0 {
		return result, errInput
	}
	rows, err := s.db.QueryContext(ctx, `SELECT cursor,recipient,sender,sender_name,ruler_id,board_day,event,orchard_revision
 FROM npc_reports WHERE world_id=? AND recipient=? AND cursor>? AND (?='' OR ruler_id=?)
 ORDER BY cursor LIMIT 26`, q.WorldID, q.NPCID, q.After, q.RulerID, q.RulerID)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		if len(result.Entries) == 25 {
			result.More = true
			break
		}
		var e world.NPCMemory
		if err := rows.Scan(&e.Cursor, &e.Recipient, &e.Sender, &e.SenderName, &e.RulerID, &e.Day, &e.Event, &e.Revision); err != nil {
			return result, err
		}
		result.Next = e.Cursor
		result.Entries = append(result.Entries, e)
	}
	return result, rows.Err()
}
