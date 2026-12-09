package realmsmail

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"
)

// QueueForRolloverTx records a pending world notice in the same transaction
// as the mission or civic event. The caller uses the next board boundary
// after the action commits, independent of the player's pinned session day.
func (s *Store) QueueForRolloverTx(ctx context.Context, tx *sql.Tx, boundary time.Time, in NoticeInput) error {
	in.ReceivedAt = boundary.UTC()
	if (in.Kind != "mission" && in.Kind != "campaign") || !validNotice(in) {
		return ErrInvalid
	}
	payload, err := json.Marshal(in)
	if err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `
		INSERT INTO realm_mail_rollover (world_id, ruler_id, event_key, due_ns, notice_json)
		VALUES (?, ?, ?, ?, ?) ON CONFLICT (world_id, ruler_id, event_key) DO NOTHING`, s.worldID,
		in.RulerID, in.EventKey, boundary.UnixNano(), string(payload))
	if err != nil {
		return err
	}
	inserted, err := result.RowsAffected()
	if err != nil || inserted > 0 {
		return err
	}
	var saved string
	err = tx.QueryRowContext(ctx, `
		SELECT notice_json FROM realm_mail_rollover WHERE world_id = ? AND ruler_id = ? AND event_key = ?`,
		s.worldID, in.RulerID, in.EventKey).Scan(&saved)
	if err == nil && saved != string(payload) {
		return ErrConflict
	}
	return err
}

// PublishRolloverTx installs due notices and their eligible copies in the
// calendar checkpoint transaction. Each draft retains its original due date.
func (s *Store) PublishRolloverTx(ctx context.Context, tx *sql.Tx, boundary time.Time) error {
	rows, err := tx.QueryContext(ctx, `
		SELECT notice_json FROM realm_mail_rollover WHERE world_id = ? AND published = 0 AND due_ns <= ?
		ORDER BY due_ns, ruler_id, event_key`, s.worldID, boundary.UnixNano())
	if err != nil {
		return err
	}
	var notices []NoticeInput
	for rows.Next() {
		var payload string
		var in NoticeInput
		if err := rows.Scan(&payload); err != nil {
			rows.Close()
			return err
		}
		if err := json.Unmarshal([]byte(payload), &in); err != nil {
			rows.Close()
			return err
		}
		notices = append(notices, in)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, in := range notices {
		if _, err := s.PublishTx(ctx, tx, in); err != nil {
			return err
		}
	}
	if len(notices) == 0 {
		return nil
	}
	_, err = tx.ExecContext(ctx, "UPDATE realm_mail_rollover SET published = 1 WHERE world_id = ? AND published = 0 AND due_ns <= ?", s.worldID, boundary.UnixNano())
	return err
}
