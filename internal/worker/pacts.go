package worker

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/pridkett/doorgames-common/doormail"
	"github.com/pridkett/therealms/internal/realmsmail"
	"github.com/pridkett/therealms/world"
)

const socialMigration = `
	CREATE TABLE ruler_pacts (
		world_id TEXT NOT NULL,
		id TEXT NOT NULL,
		proposer TEXT NOT NULL,
		recipient TEXT NOT NULL,
		a TEXT NOT NULL,
		b TEXT NOT NULL,
		revision INTEGER NOT NULL,
		chest INTEGER NOT NULL,
		status TEXT NOT NULL CHECK(status IN ('offered','active','declined','ended')),
		PRIMARY KEY(world_id,id),
		FOREIGN KEY(world_id,proposer) REFERENCES rulers(world_id,ruler_id),
		FOREIGN KEY(world_id,recipient) REFERENCES rulers(world_id,ruler_id),
		CHECK(a<b)
	) STRICT;
	CREATE UNIQUE INDEX current_pact_pair ON ruler_pacts(world_id,a,b) WHERE status IN ('offered','active');
	CREATE TABLE public_deeds (
		world_id TEXT NOT NULL, ruler_id TEXT NOT NULL, id TEXT NOT NULL,
		board_day TEXT NOT NULL, text TEXT NOT NULL,
		PRIMARY KEY(world_id,ruler_id,id),
		FOREIGN KEY(world_id,ruler_id) REFERENCES rulers(world_id,ruler_id)
	) STRICT;
	CREATE TABLE ruler_endorsements (
		world_id TEXT NOT NULL, author TEXT NOT NULL, recipient TEXT NOT NULL,
		board_day TEXT NOT NULL, text TEXT NOT NULL,
		PRIMARY KEY(world_id,author,recipient),
		FOREIGN KEY(world_id,author) REFERENCES rulers(world_id,ruler_id),
		FOREIGN KEY(world_id,recipient) REFERENCES rulers(world_id,ruler_id)
	) STRICT;
`

var (
	errPactAccess   = errors.New("that pact or ruler is unavailable")
	errPactRevision = errors.New("the pact has changed; reopen your contacts")
	errPactState    = errors.New("the current terms do not allow that pact action")
)

const pactProjection = `
	SELECT p.id, p.revision, p.proposer, sender.display_name, p.recipient, recipient.display_name, p.chest, p.status
	FROM ruler_pacts p
	JOIN rulers sender ON sender.world_id=p.world_id AND sender.ruler_id=p.proposer
	JOIN rulers recipient ON recipient.world_id=p.world_id AND recipient.ruler_id=p.recipient
`

func contact(ctx context.Context, tx *sql.Tx, worldID, id string) (world.PublicRuler, error) {
	var out world.PublicRuler
	if !validID.MatchString(id) {
		return out, errPactAccess
	}
	err := tx.QueryRowContext(ctx, "SELECT ruler_id, display_name FROM rulers WHERE world_id=? AND ruler_id=? AND display_name<>''",
		worldID, id).Scan(&out.ID, &out.Name)
	if errors.Is(err, sql.ErrNoRows) {
		err = errPactAccess
	}
	return out, err
}

func scanPact(scan func(...any) error) (world.Pact, error) {
	var pact world.Pact
	err := scan(&pact.ID, &pact.Revision, &pact.Proposer.ID, &pact.Proposer.Name, &pact.Recipient.ID,
		&pact.Recipient.Name, &pact.Chest, &pact.Status)
	if errors.Is(err, sql.ErrNoRows) {
		err = errPactAccess
	}
	return pact, err
}

func (s *store) contacts(ctx context.Context, query world.ContactsQuery) (world.Contacts, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return world.Contacts{}, err
	}
	defer tx.Rollback()
	if err := s.resolveSession(ctx, tx, &query.Scope, true); err != nil {
		return world.Contacts{}, err
	}
	out := world.Contacts{Self: query.RulerID, Rulers: []world.PublicRuler{}, Pacts: []world.Pact{}}
	people, err := tx.QueryContext(ctx, `
		SELECT ruler_id,display_name FROM rulers WHERE world_id=? AND ruler_id<>? AND display_name<>''
		AND instr(lower(display_name),lower(?))>0 ORDER BY display_name,ruler_id LIMIT 25`,
		query.WorldID, query.RulerID, strings.TrimSpace(query.Name))
	if err != nil {
		return world.Contacts{}, err
	}
	defer people.Close()
	for people.Next() {
		var ruler world.PublicRuler
		if err := people.Scan(&ruler.ID, &ruler.Name); err != nil {
			return world.Contacts{}, err
		}
		out.Rulers = append(out.Rulers, ruler)
	}
	if err := people.Err(); err != nil {
		return world.Contacts{}, err
	}
	pacts, err := tx.QueryContext(ctx, pactProjection+`
		WHERE p.world_id=? AND (p.proposer=? OR p.recipient=?)
		ORDER BY p.rowid DESC LIMIT 40`, query.WorldID, query.RulerID, query.RulerID)
	if err != nil {
		return world.Contacts{}, err
	}
	defer pacts.Close()
	for pacts.Next() {
		pact, err := scanPact(pacts.Scan)
		if err != nil {
			return world.Contacts{}, err
		}
		out.Pacts = append(out.Pacts, pact)
	}
	if err := pacts.Err(); err != nil {
		return world.Contacts{}, err
	}
	return out, tx.Commit()
}

func (s *store) orderPact(ctx context.Context, in world.PactCommand) (world.PactReceipt, error) {
	payload := struct {
		world.PactCommand
		Family string `json:"family"`
	}{in, "social"}
	return commitGameCommand(ctx, s, in.Scope, in.CommandID, payload,
		func(tx *sql.Tx, scope world.Scope) (world.PactReceipt, error) {
			out := world.PactReceipt{CommandID: in.CommandID}
			switch in.Action {
			case "endorse":
				note, err := s.endorse(ctx, tx, scope, in.Target, in.Text)
				out.Endorsement = &note
				return out, err
			case "offer":
				pact, err := s.offerPact(ctx, tx, scope, in.Target, in.Chest)
				out.Pact = &pact
				return out, err
			case "accept", "decline", "end":
				pact, err := s.updatePact(ctx, tx, scope, in)
				out.Pact = &pact
				return out, err
			default:
				return world.PactReceipt{}, errInput
			}
		})
}

func (s *store) offerPact(ctx context.Context, tx *sql.Tx, scope world.Scope, target string, chest bool) (world.Pact, error) {
	if target == scope.RulerID {
		return world.Pact{}, errPactAccess
	}
	proposer, err := contact(ctx, tx, scope.WorldID, scope.RulerID)
	if err != nil {
		return world.Pact{}, err
	}
	recipient, err := contact(ctx, tx, scope.WorldID, target)
	if err != nil {
		return world.Pact{}, err
	}
	pact := world.Pact{ID: rand.Text(), Revision: 1, Proposer: proposer, Recipient: recipient, Chest: chest, Status: world.PactOffered}
	a, b := min(proposer.ID, recipient.ID), max(proposer.ID, recipient.ID)
	written, err := tx.ExecContext(ctx, `
		INSERT INTO ruler_pacts(world_id,id,proposer,recipient,a,b,revision,chest,status)
		VALUES(?,?,?,?,?,?,?,?,?) ON CONFLICT DO NOTHING`,
		scope.WorldID, pact.ID, proposer.ID, recipient.ID, a, b, pact.Revision, chest, pact.Status)
	if err != nil {
		return world.Pact{}, err
	}
	count, err := written.RowsAffected()
	if err != nil {
		return world.Pact{}, err
	}
	if count == 0 {
		return world.Pact{}, errPactState
	}
	return pact, s.sendPactNotice(ctx, tx, pact, recipient.ID)
}

func (s *store) updatePact(ctx context.Context, tx *sql.Tx, scope world.Scope, in world.PactCommand) (world.Pact, error) {
	row := tx.QueryRowContext(ctx, pactProjection+`
		WHERE p.world_id=? AND p.id=? AND (p.proposer=? OR p.recipient=?)`,
		scope.WorldID, in.PactID, scope.RulerID, scope.RulerID)
	pact, err := scanPact(row.Scan)
	if err != nil {
		return world.Pact{}, err
	}
	if pact.Revision != in.Revision {
		return world.Pact{}, errPactRevision
	}
	switch in.Action {
	case "accept", "decline":
		if pact.Status != world.PactOffered || scope.RulerID != pact.Recipient.ID {
			return world.Pact{}, errPactState
		}
		if in.Action == "accept" {
			pact.Status = world.PactActive
		} else {
			pact.Status = world.PactDeclined
		}
	case "end":
		if pact.Status != world.PactOffered && pact.Status != world.PactActive {
			return world.Pact{}, errPactState
		}
		pact.Status = world.PactEnded
	}
	pact.Revision++
	_, err = tx.ExecContext(ctx, `
		UPDATE ruler_pacts SET revision=?,status=? WHERE world_id=? AND id=?`,
		pact.Revision, pact.Status, scope.WorldID, pact.ID)
	if err != nil {
		return world.Pact{}, err
	}
	for _, recipient := range []string{pact.Proposer.ID, pact.Recipient.ID} {
		if err := s.sendPactNotice(ctx, tx, pact, recipient); err != nil {
			return world.Pact{}, err
		}
	}
	return pact, nil
}

func (s *store) sendPactNotice(ctx context.Context, tx *sql.Tx, pact world.Pact, recipient string) error {
	if s.mail == nil {
		return nil
	}
	calendar, err := s.loadCalendar(ctx, tx)
	if err != nil {
		return err
	}
	terms := "An active pact permits visits to allied temples."
	if pact.Chest {
		terms += " Shared town chests are included in its terms."
	}
	_, err = s.mail.PublishTx(ctx, tx, realmsmail.NoticeInput{
		EventKey: fmt.Sprintf("pact:%s:%d", pact.ID, pact.Revision), RulerID: recipient,
		Kind: "invitation", Sender: "The Realms", Format: doormail.Plain, ReceivedAt: calendar.CampaignTime,
		Subject: "Personal pact " + string(pact.Status), Body: fmt.Sprintf("Pact between %s and %s.\n\n%s", pact.Proposer.Name, pact.Recipient.Name, terms),
	})
	return err
}

func (s *store) endorse(ctx context.Context, tx *sql.Tx, scope world.Scope, target, text string) (world.Endorsement, error) {
	text = strings.TrimSpace(text)
	if target == scope.RulerID || text == "" || utf8.RuneCountInString(text) > 180 || strings.IndexFunc(text, unicode.IsControl) >= 0 {
		return world.Endorsement{}, errInput
	}
	if _, err := contact(ctx, tx, scope.WorldID, target); err != nil {
		return world.Endorsement{}, err
	}
	author, err := contact(ctx, tx, scope.WorldID, scope.RulerID)
	if err != nil {
		return world.Endorsement{}, err
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO ruler_endorsements(world_id,author,recipient,board_day,text) VALUES(?,?,?,?,?)
		ON CONFLICT(world_id,author,recipient) DO UPDATE SET board_day=excluded.board_day,text=excluded.text`,
		scope.WorldID, author.ID, target, scope.BoardDay, text)
	return world.Endorsement{Author: author, BoardDay: scope.BoardDay, Text: text}, err
}
