package worker

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"

	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/world"
)

func (s *store) publicProfile(ctx context.Context, query world.RulerQueryScope) (world.PublicProfile, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return world.PublicProfile{}, err
	}
	defer tx.Rollback()
	if err := s.resolveSession(ctx, tx, &query.Scope, true); err != nil {
		return world.PublicProfile{}, err
	}
	target, err := contact(ctx, tx, query.WorldID, query.Target)
	if err != nil {
		return world.PublicProfile{}, err
	}
	out := world.PublicProfile{Ruler: target, Deeds: []world.PublicDeed{}, Endorsements: []world.Endorsement{}}
	deeds, err := tx.QueryContext(ctx, `
		SELECT id,board_day,text FROM public_deeds WHERE world_id=? AND ruler_id=?
		ORDER BY board_day DESC,id LIMIT 30`, query.WorldID, target.ID)
	if err != nil {
		return world.PublicProfile{}, err
	}
	defer deeds.Close()
	for deeds.Next() {
		var deed world.PublicDeed
		if err := deeds.Scan(&deed.ID, &deed.BoardDay, &deed.Text); err != nil {
			return world.PublicProfile{}, err
		}
		out.Deeds = append(out.Deeds, deed)
	}
	if err := deeds.Err(); err != nil {
		return world.PublicProfile{}, err
	}
	opinions, err := tx.QueryContext(ctx, `
		SELECT e.author,r.display_name,e.board_day,e.text FROM ruler_endorsements e
		JOIN rulers r ON r.world_id=e.world_id AND r.ruler_id=e.author
		WHERE e.world_id=? AND e.recipient=? ORDER BY e.board_day DESC,e.author LIMIT 30`, query.WorldID, target.ID)
	if err != nil {
		return world.PublicProfile{}, err
	}
	defer opinions.Close()
	for opinions.Next() {
		var note world.Endorsement
		if err := opinions.Scan(&note.Author.ID, &note.Author.Name, &note.BoardDay, &note.Text); err != nil {
			return world.PublicProfile{}, err
		}
		out.Endorsements = append(out.Endorsements, note)
	}
	if err := opinions.Err(); err != nil {
		return world.PublicProfile{}, err
	}
	return out, tx.Commit()
}

func recordWestgateDeed(ctx context.Context, tx *sql.Tx, scope world.Scope, cycle int64, missionDay string, firstFreight, joint bool) error {
	text := "Brought a mill crew to safety at the Westgate crossing."
	switch {
	case firstFreight:
		text = "Rescued the pump-house engineers and made the Westgate crossing ready for freight."
	case joint:
		text = "Helped escort a mill crew to safety at Westgate."
	}
	id := fmt.Sprintf("westgate-rescue:%d", cycle)
	_, err := tx.ExecContext(ctx, `
		INSERT INTO public_deeds(world_id,ruler_id,id,board_day,text) VALUES(?,?,?,?,?)
		ON CONFLICT(world_id,ruler_id,id) DO NOTHING`,
		scope.WorldID, scope.RulerID, id, missionDay, text)
	return err
}

func (s *store) alliedAccess(ctx context.Context, query world.RulerQueryScope) (world.FacilityAccess, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return world.FacilityAccess{}, err
	}
	defer tx.Rollback()
	if err := s.resolveSession(ctx, tx, &query.Scope, true); err != nil {
		return world.FacilityAccess{}, err
	}
	origin, err := homeOrigin(ctx, tx, query.Scope.WorldID, query.Target)
	if err != nil {
		return world.FacilityAccess{}, err
	}
	out, err := townAccess(ctx, tx, query.Scope, origin)
	if err != nil {
		return world.FacilityAccess{}, err
	}
	return out, tx.Commit()
}

// townAccess checks location and the live pact in the same transaction as a
// visit or custody change. A signed invitation is never a substitute.
func townAccess(ctx context.Context, tx *sql.Tx, scope world.Scope, host string) (world.FacilityAccess, error) {
	controller, err := settlementController(ctx, tx, scope.WorldID, host)
	if err != nil {
		return world.FacilityAccess{}, err
	}
	ruler, err := contact(ctx, tx, scope.WorldID, controller)
	if err != nil {
		return world.FacilityAccess{}, err
	}
	out := world.FacilityAccess{Host: ruler}
	founded, err := founder.Load(ctx, tx, founder.Key{WorldID: scope.WorldID, RulerID: host})
	if err != nil || founded.Town == nil || !founded.Confirmed {
		return out, err
	}
	var allowed, chest bool
	if controller == scope.RulerID {
		allowed, chest = true, true
	} else {
		a, b := min(controller, scope.RulerID), max(controller, scope.RulerID)
		err := tx.QueryRowContext(ctx, `
			SELECT chest FROM ruler_pacts WHERE world_id=? AND a=? AND b=? AND status='active'`,
			scope.WorldID, a, b).Scan(&chest)
		if errors.Is(err, sql.ErrNoRows) {
			return out, nil
		}
		if err != nil {
			return out, err
		}
		allowed = true
	}
	visitor, err := loadLocation(ctx, tx, scope)
	if err != nil {
		return out, err
	}
	home, err := settlementAtOrigin(ctx, tx, scope.WorldID, host)
	if err != nil {
		return out, err
	}
	out.Present = visitor.Interior == "" && visitor.Hex.At == home
	house, err := loadTown(ctx, tx, founder.Key{WorldID: scope.WorldID, RulerID: host})
	if err != nil {
		return out, err
	}
	if house.Ruins {
		return out, nil
	}
	out.Temple = allowed && out.Present && !slices.Contains(house.DamagedServices, "temple") && slices.Contains(founded.Town.Services, "temple")
	out.Guild = allowed && out.Present && !slices.Contains(house.DamagedServices, "guild") && slices.Contains(founded.Town.Services, "guild")
	out.Chest = chest && out.Present
	return out, nil
}
