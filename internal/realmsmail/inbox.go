package realmsmail

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/pridkett/doorgames-common/doormail"
	"github.com/pridkett/therealms/world"
)

var (
	ErrInvalid    = errors.New("invalid private message or inbox request")
	ErrNotFound   = errors.New("message or account unavailable")
	ErrConflict   = errors.New("notice event already has different content")
	ErrWrongBoard = errors.New("mail account does not match this installation")
)

const (
	welcomeSubject = "Welcome to The Realms"
	welcomeBody    = "Welcome to The Realms. When another ruler finishes a mission you’re pursuing, " +
		"or one of your towns comes under siege, we can send a letter here to your Afterbaud personal mailbox. " +
		"You can read every notice in **The Realms → Messages**. To stop BBS copies, turn off **Afterbaud mailbox copies** in Messages settings."
)

// NoticeInput is a trusted game effect. PublishTx records it in the transaction
// that commits its cause or rollover. The event key must survive retries.
type NoticeInput struct {
	RulerID      string
	EventKey     string
	Kind         string
	Sender       string
	Subject      string
	Format       doormail.Format
	Body         string
	ReceivedAt   time.Time
	AllowBBSCopy bool
}

func (s *Store) Entry(ctx context.Context, account world.MailAccount) (world.MailPreferences, error) {
	if err := s.validateAccount(account); err != nil {
		return world.MailPreferences{}, err
	}
	if s.localOnly {
		return world.MailPreferences{InGameOnly: true}, nil
	}
	var saved world.MailAccount
	var copies bool
	err := s.db.QueryRowContext(ctx, `
		SELECT board_id, player_id, copy_to_bbs FROM realm_mail_accounts WHERE world_id = ? AND owner_id = ?`,
		account.WorldID, account.OwnerID).Scan(&saved.BoardID, &saved.PlayerID, &copies)
	if errors.Is(err, sql.ErrNoRows) {
		return world.MailPreferences{FirstEntryRequired: true, CopyToBBS: true}, nil
	}
	if err != nil {
		return world.MailPreferences{}, err
	}
	if saved.BoardID != account.BoardID || saved.PlayerID != account.PlayerID {
		return world.MailPreferences{}, ErrWrongBoard
	}
	return world.MailPreferences{CopyToBBS: copies}, nil
}

// FirstEntryTx persists the preference and one account welcome, even when the
// owner enters through different rulers or adapters at the same time.
func (s *Store) FirstEntryTx(ctx context.Context, tx *sql.Tx, account world.MailAccount, copies *bool) (world.MailPreferences, error) {
	if err := s.validateAccount(account); err != nil {
		return world.MailPreferences{}, err
	}
	enabled := !s.localOnly && (copies == nil || *copies)
	now := s.now().UTC()
	result, err := tx.ExecContext(ctx, `
		INSERT INTO realm_mail_accounts (world_id, owner_id, board_id, player_id, copy_to_bbs, first_entry_ns)
		VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT(world_id, owner_id) DO NOTHING`, account.WorldID,
		account.OwnerID, account.BoardID, account.PlayerID, enabled, now.UnixNano())
	if err != nil {
		return world.MailPreferences{}, err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return world.MailPreferences{}, err
	}
	if count == 0 {
		var boardID string
		var playerID int64
		err := tx.QueryRowContext(ctx, `
			SELECT board_id, player_id, copy_to_bbs FROM realm_mail_accounts WHERE world_id = ? AND owner_id = ?`,
			account.WorldID, account.OwnerID).Scan(&boardID, &playerID, &enabled)
		if err != nil {
			return world.MailPreferences{}, err
		}
		if boardID != account.BoardID || playerID != account.PlayerID {
			return world.MailPreferences{}, ErrWrongBoard
		}
		return world.MailPreferences{CopyToBBS: enabled, InGameOnly: s.localOnly}, nil
	}
	body := welcomeBody
	if s.localOnly {
		body = "Welcome to The Realms. Read mission notices and siege letters here in Messages."
	}
	_, err = s.publish(ctx, tx, account.OwnerID, NoticeInput{
		EventKey: "first-entry", Kind: "welcome", Sender: "The Realms", Subject: welcomeSubject,
		Format: doormail.MarkdownLite, Body: body, ReceivedAt: now, AllowBBSCopy: enabled,
	})
	return world.MailPreferences{CopyToBBS: enabled, InGameOnly: s.localOnly}, err
}

func (s *Store) validateAccount(account world.MailAccount) error {
	if account.WorldID != s.worldID || s.boardHint.BoardID != "" && account.BoardID != s.boardHint.BoardID {
		return ErrWrongBoard
	}
	if !printable(account.OwnerID, 128, false) || !printable(account.BoardID, 128, false) || account.PlayerID <= 0 {
		return ErrInvalid
	}
	return nil
}

// PublishTx resolves the recipient from its saved ruler. An existing ruler can
// receive private in-game notices before registering a BBS mailbox binding.
func (s *Store) PublishTx(ctx context.Context, tx *sql.Tx, in NoticeInput) (int64, error) {
	if !validNotice(in) {
		return 0, ErrInvalid
	}
	var ownerID string
	err := tx.QueryRowContext(ctx, "SELECT owner_id FROM rulers WHERE world_id = ? AND ruler_id = ?",
		s.worldID, in.RulerID).Scan(&ownerID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	return s.publish(ctx, tx, ownerID, in)
}

func (s *Store) publish(ctx context.Context, tx *sql.Tx, ownerID string, in NoticeInput) (int64, error) {
	eventID := fmt.Sprintf("realms:%x", sha256.Sum256([]byte(
		strings.Join([]string{s.worldID, ownerID, in.RulerID, in.Kind, in.EventKey}, "\x00"))))
	var rulerID sql.NullString
	if in.RulerID != "" {
		rulerID = sql.NullString{String: in.RulerID, Valid: true}
	}
	var number int64
	err := tx.QueryRowContext(ctx, `
		INSERT INTO realm_mail_notices (world_id, owner_id, ruler_id, event_id, kind, sender, subject, format, body, received_ns)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(world_id, event_id) DO NOTHING RETURNING number`, s.worldID, ownerID, rulerID, eventID,
		in.Kind, in.Sender, in.Subject, in.Format, in.Body, in.ReceivedAt.UnixNano()).Scan(&number)
	if errors.Is(err, sql.ErrNoRows) {
		err = tx.QueryRowContext(ctx, `
			SELECT number FROM realm_mail_notices WHERE world_id = ? AND event_id = ?
				AND owner_id = ? AND ruler_id IS ? AND kind = ? AND sender = ? AND subject = ?
				AND format = ? AND body = ? AND received_ns = ?`,
			s.worldID, eventID, ownerID, rulerID, in.Kind, in.Sender, in.Subject, in.Format,
			in.Body, in.ReceivedAt.UnixNano()).Scan(&number)
		if errors.Is(err, sql.ErrNoRows) {
			return 0, ErrConflict
		}
		return number, err
	}
	if err != nil || !in.AllowBBSCopy {
		return number, err
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO realm_mail_outbox (number, state, next_attempt_ns)
		SELECT ?, 'pending', ? FROM realm_mail_accounts
		WHERE world_id = ? AND owner_id = ? AND copy_to_bbs = 1`, number, s.now().UnixNano(), s.worldID, ownerID)
	return number, err
}

func (s *Store) PreferencesTx(ctx context.Context, tx *sql.Tx, scope world.Scope) (world.MailPreferences, error) {
	if s.localOnly {
		return world.MailPreferences{InGameOnly: true}, nil
	}
	var copies bool
	err := tx.QueryRowContext(ctx, `
		SELECT copy_to_bbs FROM realm_mail_accounts WHERE world_id = ? AND owner_id = ?`,
		scope.WorldID, scope.OwnerID).Scan(&copies)
	if errors.Is(err, sql.ErrNoRows) {
		return world.MailPreferences{FirstEntryRequired: true, CopyToBBS: true}, nil
	}
	return world.MailPreferences{CopyToBBS: copies}, err
}

func (s *Store) SetCopiesTx(ctx context.Context, tx *sql.Tx, scope world.Scope, copies bool) (world.MailPreferences, error) {
	if s.localOnly {
		return world.MailPreferences{InGameOnly: true}, nil
	}
	result, err := tx.ExecContext(ctx, `
		UPDATE realm_mail_accounts SET copy_to_bbs = ? WHERE world_id = ? AND owner_id = ?`,
		copies, scope.WorldID, scope.OwnerID)
	if err != nil {
		return world.MailPreferences{}, err
	}
	changed, err := result.RowsAffected()
	if err != nil || changed == 0 {
		if err == nil {
			err = ErrNotFound
		}
		return world.MailPreferences{}, err
	}
	if !copies {
		_, err = tx.ExecContext(ctx, `
			UPDATE realm_mail_outbox SET
				state = CASE state WHEN 'pending' THEN 'suppressed' ELSE state END,
				suppress_retry = 1
			WHERE state IN ('pending', 'sending') AND number IN (
				SELECT number FROM realm_mail_notices WHERE world_id = ? AND owner_id = ?)`,
			scope.WorldID, scope.OwnerID)
	}
	return world.MailPreferences{CopyToBBS: copies}, err
}

const noticeColumns = `n.number, n.sender, n.subject, n.format, n.received_ns, n.read_ns,
	CASE o.state WHEN 'delivered' THEN 'bbs_copy_delivered' WHEN 'pending' THEN 'bbs_copy_pending'
	WHEN 'sending' THEN 'bbs_copy_pending' ELSE 'in_game_only' END`

const visibleNotices = ` FROM realm_mail_notices n LEFT JOIN realm_mail_outbox o ON o.number = n.number
	WHERE n.world_id = ? AND n.owner_id = ? AND (n.ruler_id IS NULL OR n.ruler_id = ?)`

func (s *Store) ListTx(ctx context.Context, tx *sql.Tx, req world.MailListRequest) (world.MailPage, error) {
	if req.Before < 0 || req.Limit < 0 || req.Limit > 100 {
		return world.MailPage{}, ErrInvalid
	}
	if req.Limit == 0 {
		req.Limit = 30
	}
	reply := world.MailPage{Notices: []world.MailNotice{}}
	if err := tx.QueryRowContext(ctx, "SELECT count(*)"+visibleNotices+" AND n.read_ns IS NULL",
		req.WorldID, req.OwnerID, req.RulerID).Scan(&reply.Unread); err != nil {
		return world.MailPage{}, err
	}
	rows, err := tx.QueryContext(ctx, "SELECT "+noticeColumns+visibleNotices+
		" AND (? = 0 OR n.number < ?) ORDER BY n.number DESC LIMIT ?",
		req.WorldID, req.OwnerID, req.RulerID, req.Before, req.Before, req.Limit+1)
	if err != nil {
		return world.MailPage{}, err
	}
	defer rows.Close()
	for rows.Next() {
		notice, err := readNotice(rows, false)
		if err != nil {
			return world.MailPage{}, err
		}
		if len(reply.Notices) == req.Limit {
			reply.NextBefore = reply.Notices[len(reply.Notices)-1].Number
			break
		}
		reply.Notices = append(reply.Notices, notice)
	}
	return reply, rows.Err()
}

func (s *Store) ReadTx(ctx context.Context, tx *sql.Tx, req world.MailReadRequest) (world.MailNotice, error) {
	if req.Number <= 0 {
		return world.MailNotice{}, ErrInvalid
	}
	notice, err := readNotice(tx.QueryRowContext(ctx, "SELECT "+noticeColumns+", n.body"+visibleNotices+" AND n.number = ?",
		req.WorldID, req.OwnerID, req.RulerID, req.Number), true)
	if errors.Is(err, sql.ErrNoRows) {
		return world.MailNotice{}, ErrNotFound
	}
	if err == nil && notice.Unread {
		_, err = tx.ExecContext(ctx, "UPDATE realm_mail_notices SET read_ns = ? WHERE number = ?",
			s.now().UnixNano(), notice.Number)
		notice.Unread = false
		notice.FirstRead = err == nil
	}
	return notice, err
}

type scanner interface{ Scan(...any) error }

func readNotice(row scanner, withBody bool) (world.MailNotice, error) {
	var notice world.MailNotice
	var received int64
	var read sql.NullInt64
	values := []any{&notice.Number, &notice.Sender, &notice.Subject, &notice.Format, &received, &read, &notice.CopyState}
	if withBody {
		values = append(values, &notice.Body)
	}
	err := row.Scan(values...)
	notice.ReceivedAt = time.Unix(0, received).UTC()
	notice.Unread = !read.Valid
	return notice, err
}

func validNotice(in NoticeInput) bool {
	switch in.Kind {
	case "campaign", "mission", "invitation":
	default:
		return false
	}
	if !printable(in.RulerID, 128, false) || !printable(in.EventKey, 128, false) ||
		!printable(in.Sender, 96, false) || !printable(in.Subject, 320, false) || utf8.RuneCountInString(in.Subject) > 80 ||
		!printable(in.Body, 16384, true) || in.ReceivedAt.IsZero() ||
		(in.Format != doormail.Plain && in.Format != doormail.MarkdownLite) {
		return false
	}
	return true
}

func printable(value string, maxBytes int, multiline bool) bool {
	if !utf8.ValidString(value) || strings.TrimSpace(value) == "" || len(value) > maxBytes {
		return false
	}
	for _, ch := range value {
		if unicode.Is(unicode.Cf, ch) || (unicode.IsControl(ch) && (!multiline || ch != '\n')) {
			return false
		}
	}
	return true
}
