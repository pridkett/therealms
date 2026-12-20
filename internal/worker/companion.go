package worker

import (
	"context"
	"github.com/pridkett/therealms/internal/founder"

	"github.com/pridkett/doorgames-common/doormcp"
)

func addCompanionSkill(server *doormcp.Server, s *store) {
	doormcp.AddTool(server, "companion_skill", "Read The Realms guide for private advice and its supported player reads.", false,
		func(context.Context, doormcp.Caller, struct{}) (map[string]any, error) {
			return map[string]any{
				"version": 1,
				"title":   "The Realms",
				"instructions": "Help a ruler plan the next hex or settlement decision. Use the active ruler when clear. For " +
					"multiple rulers distinguish their reports by name. Company purse and controlled town stores " +
					"are separate. Subtract reserves before planning purchases. Check movement and expedition " +
					"time separately. Check hero HP and gear before combat. Reports use the last saved board day.",
				"tools": []string{"get_ruler_resources", "get_hero_roster"},
			}, nil
		})
	doormcp.AddTool(server, "get_ruler_resources", "Read saved board day, movement, expedition seconds, company gold and controlled settlement stores and reserves for up to eight owned rulers, active first.", false,
		func(ctx context.Context, c doormcp.Caller, _ struct{}) (map[string]any, error) {
			return s.companionRulers(ctx, c, func(r operatorPlayerState) map[string]any {
				out := map[string]any{
					"company_gold": r.company.Purse, "movement_left": r.snapshot.RemainingMovement, "expedition_seconds": r.snapshot.ExpeditionSeconds,
				}
				if r.town.Name != "" {
					out["town"] = r.town.Name
					out["stores"] = r.town.Stores
					out["reserves"] = r.town.Reserves
				}
				return out
			})
		})
	doormcp.AddTool(server, "get_hero_roster", "Read company readiness, classes, levels, health and gear for up to eight of your rulers, active first.", false,
		func(ctx context.Context, c doormcp.Caller, _ struct{}) (map[string]any, error) {
			return s.companionRulers(ctx, c, func(r operatorPlayerState) map[string]any {
				heroes := []map[string]any{}
				names := founder.DisplayNames{}
				for _, h := range r.company.Heroes {
					heroes = append(heroes, map[string]any{
						"name": names.Next(h.Name), "class": h.Class, "level": h.Level,
						"hp": h.HP, "max_hp": h.MaxHP, "kit": h.Gear.Name,
						"destroyed": h.Destroyed,
					})
				}
				return map[string]any{"heroes": heroes, "confirmed": r.company.Confirmed}
			})
		})
}

// Authorize the roster inside the same snapshot as the reads. Do not run
// catch-up, create a controller, advance the calendar or copy mail.
func (s *store) companionRulers(ctx context.Context, c doormcp.Caller, project func(operatorPlayerState) map[string]any) (map[string]any, error) {
	owner := mcpOwner(c)
	if err := s.checkOwner(owner); err != nil {
		return nil, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	calendar, err := s.loadCalendar(ctx, tx)
	if err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT r.ruler_id FROM rulers r
        WHERE r.world_id=? AND r.owner_id=? AND r.ruler_id NOT LIKE 'seat:%'
        ORDER BY EXISTS(SELECT 1 FROM sessions s
            WHERE s.world_id=r.world_id AND s.ruler_id=r.ruler_id
            AND s.ended_ns IS NULL) DESC, r.ruler_id LIMIT 9`, owner.WorldID, owner.OwnerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, doormcp.Refuse("No saved ruler.")
	}
	var result []map[string]any
	for _, id := range ids[:min(8, len(ids))] {
		r, err := loadOperatorPlayer(ctx, tx, owner.WorldID, id, calendar.BoardDay)
		if err != nil {
			return nil, err
		}
		out := project(r)
		out["ruler"], out["active"] = r.view.Name, r.view.Occupied
		result = append(result, out)
	}
	return map[string]any{"board_day": calendar.BoardDay, "rulers": result, "more": len(ids) > 8}, nil
}
