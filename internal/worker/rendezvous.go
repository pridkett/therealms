package worker

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/pridkett/doorgames-common/doormail"
	"github.com/pridkett/therealms/internal/realmsmail"
	"github.com/pridkett/therealms/world"
)

const rendezvousMigration = `
	CREATE TABLE rendezvous_invites (
		world_id TEXT NOT NULL,
		id TEXT NOT NULL,
		leader TEXT NOT NULL,
		guest TEXT NOT NULL,
		q INTEGER NOT NULL, r INTEGER NOT NULL,
		objective TEXT NOT NULL, terms TEXT NOT NULL,
		expiry_ns INTEGER NOT NULL,
		status TEXT NOT NULL CHECK(status IN ('offered','accepted','declined','following','ended')),
		revision INTEGER NOT NULL,
		PRIMARY KEY(world_id,id),
		FOREIGN KEY(world_id,leader) REFERENCES rulers(world_id,ruler_id),
		FOREIGN KEY(world_id,guest) REFERENCES rulers(world_id,ruler_id)
	) STRICT;
	CREATE TABLE travel_followers (
		world_id TEXT NOT NULL,
		guest TEXT NOT NULL,
		leader TEXT NOT NULL,
		invitation TEXT NOT NULL,
		joined_ns INTEGER NOT NULL,
		signal_floor INTEGER NOT NULL,
		PRIMARY KEY(world_id,guest),
		FOREIGN KEY(world_id,invitation) REFERENCES rendezvous_invites(world_id,id),
		CHECK(leader<>guest)
	) STRICT;
	CREATE INDEX followers_by_leader ON travel_followers(world_id,leader,joined_ns);
	CREATE TABLE expedition_roster (
		world_id TEXT NOT NULL, leader TEXT NOT NULL, cycle INTEGER NOT NULL,
		member TEXT NOT NULL, position INTEGER NOT NULL,
		PRIMARY KEY(world_id,leader,cycle,member),
		UNIQUE(world_id,leader,cycle,position),
		FOREIGN KEY(world_id,member) REFERENCES rulers(world_id,ruler_id)
	) STRICT;
	CREATE TABLE rendezvous_signals (
		number INTEGER PRIMARY KEY, world_id TEXT NOT NULL,
		leader TEXT NOT NULL, author TEXT NOT NULL, kind TEXT NOT NULL,
		text TEXT NOT NULL, q INTEGER NOT NULL, r INTEGER NOT NULL,
		FOREIGN KEY(world_id,author) REFERENCES rulers(world_id,ruler_id)
	) STRICT;
	CREATE INDEX signals_by_party ON rendezvous_signals(world_id,leader,number);
`

var (
	errInviteMissing = errors.New("that expedition invitation is unavailable")
	errInviteState   = errors.New("the invitation has changed or expired")
	errMeetFirst     = errors.New("both parties must travel to the meeting hex before joining")
	errRosterLocked  = errors.New("the expedition has started and its roster is locked")
	errFollowing     = errors.New("follow the leader or leave the group before moving independently")
)

const inviteProjection = `
	SELECT i.id,i.leader,l.display_name,i.guest,g.display_name,i.q,i.r,i.objective,i.terms,i.expiry_ns,i.status,i.revision
	FROM rendezvous_invites i
	JOIN rulers l ON l.world_id=i.world_id AND l.ruler_id=i.leader
	JOIN rulers g ON g.world_id=i.world_id AND g.ruler_id=i.guest
`

func scanInvite(scan func(...any) error, now time.Time) (world.Invitation, error) {
	var inv world.Invitation
	var expires int64
	err := scan(&inv.ID, &inv.Leader.ID, &inv.Leader.Name, &inv.Guest.ID, &inv.Guest.Name,
		&inv.Meeting.Q, &inv.Meeting.R, &inv.Objective, &inv.Terms, &expires, &inv.Status, &inv.Revision)
	if errors.Is(err, sql.ErrNoRows) {
		return world.Invitation{}, errInviteMissing
	}
	inv.Expiry = time.Unix(0, expires).UTC()
	if (inv.Status == "offered" || inv.Status == "accepted") && !inv.Expiry.After(now) {
		inv.Status = "expired"
	}
	return inv, err
}

func cleanSignal(value string, limit int) (string, bool) {
	text := strings.TrimSpace(value)
	return text, text != "" && utf8.ValidString(text) && utf8.RuneCountInString(text) <= limit &&
		strings.IndexFunc(text, func(ch rune) bool { return unicode.IsControl(ch) || unicode.Is(unicode.Cf, ch) }) < 0
}

func (s *store) rendezvousState(ctx context.Context, scope world.Scope) (world.RendezvousState, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return world.RendezvousState{}, err
	}
	defer tx.Rollback()
	if err := s.resolveSession(ctx, tx, &scope, true); err != nil {
		return world.RendezvousState{}, err
	}
	calendar, err := s.loadCalendar(ctx, tx)
	if err != nil {
		return world.RendezvousState{}, err
	}
	out, err := rendezvousView(ctx, tx, scope, calendar.CampaignTime)
	if err != nil {
		return world.RendezvousState{}, err
	}
	return out, tx.Commit()
}

func (s *store) orderRendezvous(ctx context.Context, cmd world.RendezvousCommand) (world.RendezvousReceipt, error) {
	payload := struct {
		world.RendezvousCommand
		Family string `json:"family"`
	}{cmd, "rendezvous"}
	return commitGameCommand(ctx, s, cmd.Scope, cmd.CommandID, payload,
		func(tx *sql.Tx, scope world.Scope) (world.RendezvousReceipt, error) {
			calendar, err := s.loadCalendar(ctx, tx)
			if err != nil {
				return world.RendezvousReceipt{}, err
			}
			now := calendar.CampaignTime
			switch cmd.Action {
			case "invite":
				err = s.inviteParty(ctx, tx, scope, cmd, now)
			case "accept", "decline", "follow", "leave":
				err = updateRendezvous(ctx, tx, scope, cmd, now)
			case "chat", "ping":
				err = recordPartySignal(ctx, tx, scope, cmd)
			default:
				err = errInput
			}
			if err != nil {
				return world.RendezvousReceipt{}, err
			}
			view, err := rendezvousView(ctx, tx, scope, now)
			return world.RendezvousReceipt{CommandID: cmd.CommandID, State: view}, err
		})
}

func (s *store) inviteParty(ctx context.Context, tx *sql.Tx, scope world.Scope, cmd world.RendezvousCommand, now time.Time) error {
	if cmd.Target == scope.RulerID || !validID.MatchString(cmd.Target) {
		return errInput
	}
	leader, err := contact(ctx, tx, scope.WorldID, scope.RulerID)
	if err != nil {
		return err
	}
	if _, err := contact(ctx, tx, scope.WorldID, cmd.Target); err != nil {
		return err
	}
	objective, ok := cleanSignal(cmd.Objective, 120)
	terms, validTerms := cleanSignal(cmd.Terms, 160)
	if !ok || !validTerms || cmd.Minutes < 0 || cmd.Minutes > 10080 {
		return errInput
	}
	if cmd.Minutes == 0 {
		cmd.Minutes = 240
	}
	loc, err := loadLocation(ctx, tx, scope)
	if err != nil {
		return err
	}
	if loc.Interior != "" {
		return errRosterLocked
	}
	if leading, err := travelLeader(ctx, tx, scope.WorldID, scope.RulerID); err != nil || leading != "" {
		if err != nil {
			return err
		}
		return errFollowing
	}
	id := rand.Text()
	expiry := now.Add(time.Duration(cmd.Minutes) * time.Minute)
	_, err = tx.ExecContext(ctx, `
		INSERT INTO rendezvous_invites(world_id,id,leader,guest,q,r,objective,terms,expiry_ns,status,revision)
		VALUES(?,?,?,?,?,?,?,?,?,'offered',1)`,
		scope.WorldID, id, scope.RulerID, cmd.Target, loc.Hex.At.Q, loc.Hex.At.R, objective, terms, expiry.UnixNano())
	if err != nil || s.mail == nil {
		return err
	}
	_, err = s.mail.PublishTx(ctx, tx, realmsmail.NoticeInput{
		RulerID: cmd.Target, EventKey: "rendezvous:" + id, Kind: "invitation", Sender: "The Realms",
		Subject: "Expedition invitation", Format: doormail.Plain, ReceivedAt: now,
		Body: fmt.Sprintf("%s invites your company to %s.\n\n%s\n\nTerms: %s\nExpires %s.",
			leader.Name, loc.Hex.Name, objective, terms, expiry.Format(time.RFC3339)),
	})
	return err
}

func updateRendezvous(ctx context.Context, tx *sql.Tx, scope world.Scope, cmd world.RendezvousCommand, now time.Time) error {
	row := tx.QueryRowContext(ctx, inviteProjection+`
		WHERE i.world_id=? AND i.id=? AND (i.leader=? OR i.guest=?)`,
		scope.WorldID, cmd.Invitation, scope.RulerID, scope.RulerID)
	inv, err := scanInvite(row.Scan, now)
	if err != nil {
		return err
	}
	if inv.Revision != cmd.Revision {
		return errInviteState
	}
	status := ""
	switch cmd.Action {
	case "accept", "decline":
		if inv.Guest.ID != scope.RulerID || inv.Status != "offered" {
			return errInviteState
		}
		if cmd.Action == "accept" {
			if err := checkMeeting(ctx, tx, scope, inv); err != nil {
				return err
			}
			status = "accepted"
		} else {
			status = "declined"
		}
	case "follow":
		if inv.Guest.ID != scope.RulerID || inv.Status != "accepted" {
			return errInviteState
		}
		if err := checkMeeting(ctx, tx, scope, inv); err != nil {
			return err
		}
		if err := addFollower(ctx, tx, scope, inv, now); err != nil {
			return err
		}
		status = "following"
	case "leave":
		if inv.Status != "offered" && inv.Status != "accepted" && inv.Status != "following" {
			return errInviteState
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM travel_followers WHERE world_id=? AND invitation=?", scope.WorldID, inv.ID); err != nil {
			return err
		}
		status = "ended"
	}
	_, err = tx.ExecContext(ctx, "UPDATE rendezvous_invites SET status=?,revision=revision+1 WHERE world_id=? AND id=?",
		status, scope.WorldID, inv.ID)
	return err
}

func checkMeeting(ctx context.Context, tx *sql.Tx, scope world.Scope, inv world.Invitation) error {
	leader, err := loadLocation(ctx, tx, world.Scope{WorldID: scope.WorldID, RulerID: inv.Leader.ID})
	if err != nil {
		return err
	}
	if leader.Interior != "" {
		return errRosterLocked
	}
	guest, err := loadLocation(ctx, tx, world.Scope{WorldID: scope.WorldID, RulerID: inv.Guest.ID})
	if err != nil {
		return err
	}
	if guest.Interior != "" || leader.Hex.At != guest.Hex.At || guest.Hex.At != inv.Meeting {
		return errMeetFirst
	}
	return nil
}
