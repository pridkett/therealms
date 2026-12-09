package realmsmail

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"time"

	"github.com/pridkett/doorgames-common/doormail"
)

const deliveryTimeout = 4 * time.Second

type pendingCopy struct {
	number   int64
	attempts int
	notice   doormail.Notice
}

// Run resumes pending BBS copies independently of terminal and MCP sessions.
// The caller holds the world writer lock and waits for Run before closing db.
func (s *Store) Run(ctx context.Context) {
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	for ctx.Err() == nil {
		// No prior send is active when this loop starts another batch. Recover
		// claims left by a restart or by a temporary failure saving a receipt.
		err := s.recoverClaims(ctx)
		if err == nil {
			err = s.deliverBatch(ctx)
		}
		if err != nil && ctx.Err() == nil {
			slog.Error("Realms board mail dispatch failed", "world", s.worldID, "error", err)
		}
		select {
		case <-ctx.Done():
		case <-s.wake:
		case <-tick.C:
		}
	}
}

func (s *Store) recoverClaims(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE realm_mail_outbox SET
			state = CASE suppress_retry WHEN 1 THEN 'suppressed' ELSE 'pending' END,
			next_attempt_ns = ?
		WHERE state = 'sending' AND number IN (SELECT number FROM realm_mail_notices WHERE world_id = ?)`,
		s.now().UnixNano(), s.worldID)
	return err
}

func (s *Store) deliverBatch(ctx context.Context) error {
	binding, err := s.checkBinding(ctx)
	if err != nil || binding.State != doormail.Ready {
		return err
	}
	for range 8 {
		copy, err := s.claim(ctx, binding.BoardID)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		requestCtx, cancel := context.WithTimeout(ctx, deliveryTimeout)
		receipt, deliveryErr := s.transport.Send(requestCtx, copy.notice)
		cancel()
		if err := s.finish(ctx, copy, receipt, deliveryErr); err != nil {
			return err
		}
		if errors.Is(deliveryErr, doormail.ErrSenderUnavailable) ||
			errors.Is(deliveryErr, doormail.ErrUnauthenticated) ||
			errors.Is(deliveryErr, doormail.ErrUnavailable) {
			return nil
		}
	}
	return nil
}

// claim rechecks the saved account choice before marking a copy in flight.
// A later opt-out leaves a successful in-flight acknowledgment recordable.
func (s *Store) claim(ctx context.Context, boardID string) (pendingCopy, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return pendingCopy{}, err
	}
	defer tx.Rollback()
	var copy pendingCopy
	err = tx.QueryRowContext(ctx, `
		SELECT o.number, o.attempts, a.board_id, a.player_id, n.event_id, n.subject, n.format, n.body
		FROM realm_mail_outbox o JOIN realm_mail_notices n ON n.number = o.number
		JOIN realm_mail_accounts a ON (a.world_id, a.owner_id) = (n.world_id, n.owner_id)
		WHERE n.world_id = ? AND a.board_id = ? AND a.copy_to_bbs = 1
			AND o.state = 'pending' AND o.next_attempt_ns <= ?
		ORDER BY o.next_attempt_ns, o.number LIMIT 1`, s.worldID, boardID, s.now().UnixNano()).Scan(
		&copy.number, &copy.attempts, &copy.notice.BoardID, &copy.notice.RecipientID, &copy.notice.EventID,
		&copy.notice.Subject, &copy.notice.Format, &copy.notice.Body)
	if err != nil {
		return pendingCopy{}, err
	}
	copy.attempts++
	if _, err := tx.ExecContext(ctx, "UPDATE realm_mail_outbox SET state = 'sending', attempts = ? WHERE number = ?",
		copy.attempts, copy.number); err != nil {
		return pendingCopy{}, err
	}
	return copy, tx.Commit()
}

func (s *Store) finish(ctx context.Context, copy pendingCopy, receipt doormail.Receipt, deliveryErr error) error {
	// Save an acknowledgment received at shutdown before releasing the world.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := s.now()
	if deliveryErr == nil {
		if receipt.MessageID < 1 {
			deliveryErr = doormail.ErrUnavailable
		} else {
			if _, err := tx.ExecContext(ctx, `
				UPDATE realm_mail_outbox SET state = 'delivered', bbs_message_id = ?, last_problem = '' WHERE number = ?`,
				receipt.MessageID, copy.number); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, "UPDATE realm_mail_delivery_health SET last_ack_ns = ? WHERE world_id = ?",
				now.UnixNano(), s.worldID); err != nil {
				return err
			}
			return tx.Commit()
		}
	}
	state, problem := classifyFailure(deliveryErr)
	next := now.Add(5 * time.Second * time.Duration(1<<min(6, copy.attempts-1)))
	_, err = tx.ExecContext(ctx, `
		UPDATE realm_mail_outbox SET state = CASE suppress_retry WHEN 1 THEN 'suppressed' ELSE ? END,
			last_problem = ?, next_attempt_ns = ? WHERE number = ?`,
		state, problem, next.UnixNano(), copy.number)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func classifyFailure(err error) (state, problem string) {
	switch {
	case errors.Is(err, doormail.ErrRecipient):
		return "failed", "recipient_unavailable"
	case errors.Is(err, doormail.ErrInvalid):
		return "failed", "invalid_notice"
	case errors.Is(err, doormail.ErrConflict):
		return "failed", "event_conflict"
	case errors.Is(err, doormail.ErrSenderUnavailable):
		return "pending", "sender_unavailable"
	case errors.Is(err, doormail.ErrUnauthenticated):
		return "pending", "credential_rejected"
	default:
		return "pending", "board_unavailable"
	}
}
