package worker

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

func travelLeader(ctx context.Context, tx *sql.Tx, worldID, rulerID string) (string, error) {
	var leader string
	err := tx.QueryRowContext(ctx, "SELECT leader FROM travel_followers WHERE world_id=? AND guest=?", worldID, rulerID).Scan(&leader)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return leader, err
}

func travelFollowers(ctx context.Context, tx *sql.Tx, worldID, leader string) ([]world.PublicRuler, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT f.guest,r.display_name FROM travel_followers f JOIN rulers r ON (r.world_id,r.ruler_id)=(f.world_id,f.guest)
		WHERE f.world_id=? AND f.leader=? ORDER BY f.joined_ns,f.guest`, worldID, leader)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []world.PublicRuler{}
	for rows.Next() {
		var member world.PublicRuler
		if err := rows.Scan(&member.ID, &member.Name); err != nil {
			return nil, err
		}
		out = append(out, member)
	}
	return out, rows.Err()
}

func addFollower(ctx context.Context, tx *sql.Tx, scope world.Scope, inv world.Invitation, now time.Time) error {
	for _, ruler := range []string{inv.Guest.ID, inv.Leader.ID} {
		leading, err := travelLeader(ctx, tx, scope.WorldID, ruler)
		if err != nil {
			return err
		}
		if leading != "" {
			return errFollowing
		}
	}
	own, err := travelFollowers(ctx, tx, scope.WorldID, inv.Guest.ID)
	if err != nil {
		return err
	}
	if len(own) > 0 {
		return errFollowing
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO travel_followers(world_id,guest,leader,invitation,joined_ns,signal_floor)
		VALUES (?,?,?,?,?,(SELECT COALESCE(MAX(number),0) FROM rendezvous_signals WHERE world_id=? AND leader=?))`,
		scope.WorldID, inv.Guest.ID, inv.Leader.ID, inv.ID, now.UnixNano(), scope.WorldID, inv.Leader.ID)
	return err
}

func moveFollowers(ctx context.Context, tx *sql.Tx, scope world.Scope, from, to travel.Hex) error {
	followers, err := travelFollowers(ctx, tx, scope.WorldID, scope.RulerID)
	if err != nil {
		return err
	}
	for _, guest := range followers {
		traveler := world.Scope{WorldID: scope.WorldID, RulerID: guest.ID}
		loc, err := loadLocation(ctx, tx, traveler)
		if err != nil {
			return err
		}
		if loc.Interior != "" || loc.Hex.At != from {
			return errMeetFirst
		}
		if _, err := saveLocation(ctx, tx, traveler, loc, to, ""); err != nil {
			return err
		}
	}
	return nil
}

func freezeExpeditionRoster(ctx context.Context, tx *sql.Tx, scope world.Scope, cycle int64, loc world.Location) error {
	followers, err := travelFollowers(ctx, tx, scope.WorldID, scope.RulerID)
	if err != nil {
		return err
	}
	members := append([]world.PublicRuler{{ID: scope.RulerID}}, followers...)
	for i, member := range members {
		at, err := loadLocation(ctx, tx, world.Scope{WorldID: scope.WorldID, RulerID: member.ID})
		if err != nil {
			return err
		}
		if at.Hex.At != loc.Hex.At || at.Interior != "" {
			return errMeetFirst
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO expedition_roster(world_id,leader,cycle,member,position) VALUES(?,?,?,?,?)`,
			scope.WorldID, scope.RulerID, cycle, member.ID, i+1); err != nil {
			return err
		}
	}
	return nil
}

func clearRendezvousOnLogout(ctx context.Context, tx *sql.Tx, scope world.Scope) error {
	if _, err := tx.ExecContext(ctx, `
		UPDATE rendezvous_invites SET status='ended', revision=revision+1
		WHERE world_id=? AND id IN (
			SELECT invitation FROM travel_followers WHERE world_id=? AND (leader=? OR guest=?)
		)`, scope.WorldID, scope.WorldID, scope.RulerID, scope.RulerID); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, "DELETE FROM travel_followers WHERE world_id=? AND (leader=? OR guest=?)",
		scope.WorldID, scope.RulerID, scope.RulerID)
	return err
}

func rendezvousView(ctx context.Context, tx *sql.Tx, scope world.Scope, now time.Time) (world.RendezvousState, error) {
	out := world.RendezvousState{Self: scope.RulerID, Invitations: []world.Invitation{}, Signals: []world.PartySignal{}}
	var err error
	out.Leader, err = travelLeader(ctx, tx, scope.WorldID, scope.RulerID)
	if err != nil {
		return out, err
	}
	leader := out.Leader
	if leader == "" {
		leader = scope.RulerID
	} else {
		ruler, err := contact(ctx, tx, scope.WorldID, leader)
		if err != nil {
			return out, err
		}
		out.LeaderName = ruler.Name
	}
	out.Followers, err = travelFollowers(ctx, tx, scope.WorldID, leader)
	if err != nil {
		return out, err
	}
	loc, err := loadLocation(ctx, tx, world.Scope{WorldID: scope.WorldID, RulerID: leader})
	if err != nil {
		return out, err
	}
	out.Locked = loc.Interior != ""
	offers, err := tx.QueryContext(ctx, inviteProjection+`
		WHERE i.world_id=? AND (i.leader=? OR i.guest=?) ORDER BY i.rowid DESC LIMIT 40`,
		scope.WorldID, scope.RulerID, scope.RulerID)
	if err != nil {
		return out, err
	}
	defer offers.Close()
	for offers.Next() {
		invite, err := scanInvite(offers.Scan, now)
		if err != nil {
			return out, err
		}
		out.Invitations = append(out.Invitations, invite)
	}
	if err := offers.Err(); err != nil {
		return out, err
	}
	if len(out.Followers) == 0 {
		return out, nil
	}
	var floor int64
	if out.Leader != "" {
		if err := tx.QueryRowContext(ctx, "SELECT signal_floor FROM travel_followers WHERE world_id=? AND guest=?",
			scope.WorldID, scope.RulerID).Scan(&floor); err != nil {
			return out, err
		}
	}
	out.Signals, err = partySignals(ctx, tx, scope.WorldID, leader, floor)
	return out, err
}

func recordPartySignal(ctx context.Context, tx *sql.Tx, scope world.Scope, cmd world.RendezvousCommand) error {
	leader, err := travelLeader(ctx, tx, scope.WorldID, scope.RulerID)
	if err != nil {
		return err
	}
	if leader == "" {
		leader = scope.RulerID
		followers, err := travelFollowers(ctx, tx, scope.WorldID, leader)
		if err != nil {
			return err
		}
		if len(followers) == 0 {
			return errInviteState
		}
	}
	loc, err := loadLocation(ctx, tx, scope)
	if err != nil {
		return err
	}
	text := ""
	if cmd.Action == "chat" {
		var ok bool
		text, ok = cleanSignal(cmd.Text, 240)
		if !ok {
			return errInput
		}
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO rendezvous_signals(world_id,leader,author,kind,text,q,r) VALUES(?,?,?,?,?,?,?)`,
		scope.WorldID, leader, scope.RulerID, cmd.Action, text, loc.Hex.At.Q, loc.Hex.At.R)
	return err
}

func partySignals(ctx context.Context, tx *sql.Tx, worldID, leader string, floor int64) ([]world.PartySignal, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT s.author,r.display_name,s.kind,s.text,s.q,s.r FROM rendezvous_signals s
		JOIN rulers r ON (r.world_id,r.ruler_id)=(s.world_id,s.author)
		WHERE s.world_id=? AND s.leader=? AND s.number>? ORDER BY s.number DESC LIMIT 30`, worldID, leader, floor)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []world.PartySignal{}
	for rows.Next() {
		var signal world.PartySignal
		if err := rows.Scan(&signal.Author.ID, &signal.Author.Name, &signal.Kind, &signal.Text, &signal.At.Q, &signal.At.R); err != nil {
			return nil, err
		}
		out = append(out, signal)
	}
	return out, rows.Err()
}
