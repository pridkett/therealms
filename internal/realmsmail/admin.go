package realmsmail

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/pridkett/doorgames-common/doormail"
	"github.com/pridkett/therealms/world"
)

func (s *Store) Check(ctx context.Context) (world.MailDiagnostics, error) {
	if _, err := s.checkBinding(ctx); err != nil {
		return world.MailDiagnostics{}, err
	}
	return s.Diagnostics(ctx)
}

func (s *Store) checkBinding(ctx context.Context) (doormail.Binding, error) {
	binding := s.boardHint
	if binding.InstallationID == "" {
		binding.InstallationID = s.worldID
	}
	if s.transport == nil {
		if binding.State == "" || binding.State == doormail.Ready {
			binding.State, binding.Identity = doormail.BoardUnavailable, nil
		}
	} else {
		probe, cancel := context.WithTimeout(ctx, deliveryTimeout)
		live, err := s.transport.Binding(probe)
		cancel()
		if err == nil {
			binding = live
		} else {
			binding.State, binding.Identity = doormail.BoardUnavailable, nil
		}
	}
	if binding.InstallationID != s.worldID || (s.boardHint.BoardID != "" && binding.BoardID != s.boardHint.BoardID) {
		binding.State, binding.Identity = doormail.WrongInstallation, nil
	}
	if ctx.Err() != nil {
		return binding, ctx.Err()
	}
	v, err := json.Marshal(binding)
	if err != nil {
		return binding, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return binding, err
	}
	defer tx.Rollback()
	var previousJSON string
	err = tx.QueryRowContext(ctx, "SELECT binding_json FROM realm_mail_delivery_health WHERE world_id = ?", s.worldID).Scan(&previousJSON)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return binding, err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO realm_mail_delivery_health (world_id, binding_json, checked_ns) VALUES (?, ?, ?)
		ON CONFLICT(world_id) DO UPDATE SET binding_json = excluded.binding_json, checked_ns = excluded.checked_ns`,
		s.worldID, string(v), s.now().UnixNano()); err != nil {
		return binding, err
	}
	var previous doormail.Binding
	_ = json.Unmarshal([]byte(previousJSON), &previous)
	if previous.State != doormail.Ready && binding.State == doormail.Ready {
		// Configuration was repaired. Pending copies can resume immediately.
		if _, err := tx.ExecContext(ctx, `
			UPDATE realm_mail_outbox SET next_attempt_ns = ?
			WHERE state = 'pending' AND last_problem <> '' AND number IN
				(SELECT number FROM realm_mail_notices WHERE world_id = ?)`, s.now().UnixNano(), s.worldID); err != nil {
			return binding, err
		}
	}
	if err := tx.Commit(); err != nil {
		return binding, err
	}
	if previous.State != binding.State {
		if binding.State == doormail.Ready {
			slog.Info("Realms board mail is ready", "world", s.worldID, "board", binding.BoardID)
		} else {
			slog.Warn(bindingMessage(binding.State), "world", s.worldID, "board", binding.BoardID, "binding", binding.State)
		}
	}
	return binding, nil
}

func bindingMessage(state doormail.State) string {
	switch state {
	case doormail.Ready:
		return "BBS sender is ready."
	case doormail.MissingBinding:
		return "BBS mail paused: assign a service identity to this installation in Afterbaud → Doors."
	case doormail.Disabled:
		return "BBS mail paused because the service identity is disabled."
	case doormail.MissingPermission:
		return "BBS mail paused because the service identity lacks personal-mail permission."
	case doormail.WrongInstallation:
		return "BBS mail paused because the board service refers to another installation."
	default:
		return "BBS mail paused because the board is unavailable."
	}
}

func (s *Store) Diagnostics(ctx context.Context) (world.MailDiagnostics, error) {
	var result world.MailDiagnostics
	result.Binding = doormail.Binding{BoardID: s.boardHint.BoardID, InstallationID: s.worldID, State: doormail.BoardUnavailable}
	if s.localOnly {
		result.Binding.State = doormail.Disabled
	}
	var value string
	var checked, ack, oldest sql.NullInt64
	err := s.db.QueryRowContext(ctx, `
		SELECT h.binding_json, h.checked_ns, h.last_ack_ns,
			min(CASE WHEN o.state IN ('pending', 'sending') THEN n.received_ns END),
			count(CASE WHEN o.state IN ('pending', 'sending') THEN 1 END),
			count(CASE WHEN o.state = 'failed' THEN 1 END)
		FROM realm_mail_delivery_health h
		LEFT JOIN realm_mail_notices n ON n.world_id = h.world_id
		LEFT JOIN realm_mail_outbox o ON o.number = n.number
		WHERE h.world_id = ? GROUP BY h.world_id`, s.worldID).
		Scan(&value, &checked, &ack, &oldest, &result.Pending, &result.Failed)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return world.MailDiagnostics{}, err
	}
	if err == nil {
		if err := json.Unmarshal([]byte(value), &result.Binding); err != nil {
			return world.MailDiagnostics{}, err
		}
	}
	result.CheckedAt, result.LastAck, result.OldestPending = clockValue(checked), clockValue(ack), clockValue(oldest)
	result.Message = bindingMessage(result.Binding.State)
	return result, nil
}

func clockValue(value sql.NullInt64) *time.Time {
	if !value.Valid {
		return nil
	}
	at := time.Unix(0, value.Int64).UTC()
	return &at
}

func (s *Store) Retry(ctx context.Context) (world.MailDiagnostics, error) {
	_, err := s.db.ExecContext(ctx, `
		UPDATE realm_mail_outbox SET next_attempt_ns = ? WHERE state = 'pending' AND number IN (
			SELECT n.number FROM realm_mail_notices n JOIN realm_mail_accounts a
				ON (a.world_id, a.owner_id) = (n.world_id, n.owner_id)
			WHERE n.world_id = ? AND a.copy_to_bbs = 1)`, s.now().UnixNano(), s.worldID)
	if err != nil {
		return world.MailDiagnostics{}, err
	}
	select {
	case s.wake <- struct{}{}:
	default:
	}
	return s.Diagnostics(ctx)
}

func (s *Store) SendTest(ctx context.Context, req world.MailTestRequest) (doormail.Receipt, error) {
	if req.RecipientID <= 0 || !printable(req.RequestID, 128, false) {
		return doormail.Receipt{}, ErrInvalid
	}
	binding, err := s.checkBinding(ctx)
	if err != nil {
		return doormail.Receipt{}, err
	}
	if binding.State != doormail.Ready {
		return doormail.Receipt{}, fmt.Errorf("%w: %s", doormail.ErrSenderUnavailable, bindingMessage(binding.State))
	}
	probe, cancel := context.WithTimeout(ctx, deliveryTimeout)
	defer cancel()
	receipt, err := s.transport.Send(probe, doormail.Notice{
		BoardID: binding.BoardID, RecipientID: req.RecipientID,
		EventID: fmt.Sprintf("realms:test:%x", sha256.Sum256([]byte(req.RequestID))),
		Subject: "The Realms BBS mail test", Body: "The Realms worker can deliver notices to this Afterbaud mailbox.",
		Format: doormail.Plain,
	})
	if err != nil {
		return receipt, err
	}
	saveCtx, cancelSave := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancelSave()
	_, err = s.db.ExecContext(saveCtx, "UPDATE realm_mail_delivery_health SET last_ack_ns = ? WHERE world_id = ?",
		s.now().UnixNano(), s.worldID)
	return receipt, err
}
