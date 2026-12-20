package worker

import (
	"context"
	"errors"
	"net/http"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/world"
)

func (s *store) equipmentRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/equipment", westgateHandler(s.equipment))
	mux.HandleFunc("POST /v1/equipment/order", westgateHandler(s.orderEquipment))
}

func (s *store) registerEquipmentTools(server *doormcp.Server) {
	doormcp.AddTool(server, "get_equipment", "See arrows (begin and step camp at the home inn to refill to 20), recovered weapons, current holder, workshop choices and personal enchantment points.", false,
		func(ctx context.Context, caller doormcp.Caller, in mcpSessionInput) (gearMCPView, error) {
			view, err := s.equipment(ctx, mcpScope(caller, in.Session))
			return visibleGear(in.Session, view), equipmentError(err)
		})
	doormcp.AddTool(server, "equipment_order", "Ready a recovered weapon, switch to issued gear, lend it, enchant it or salvage it at a workshop. Use an item ID from get_equipment. Refresh after reconnecting.", true,
		func(ctx context.Context, caller doormcp.Caller, in struct {
			mcpSessionInput
			CommandID    string `json:"command_id"`
			Action       string `json:"action" jsonschema:"ready, issued, lend, enchant or salvage"`
			Revision     int64  `json:"expected_company_revision"`
			ItemID       string `json:"item_id,omitempty"`
			ItemRevision int64  `json:"expected_item_revision,omitempty"`
			HeroID       string `json:"hero_id,omitempty"`
			Choice       string `json:"choice,omitempty"`
		}) (gearMCPReceipt, error) {
			out, err := s.orderEquipment(ctx, world.EquipmentOrder{
				Scope: mcpScope(caller, in.Session), CommandID: in.CommandID, Action: in.Action, Revision: in.Revision,
				ItemID: in.ItemID, ItemRevision: in.ItemRevision, HeroID: in.HeroID, Choice: in.Choice,
			})
			return gearMCPReceipt{out.CommandID, visibleGear(in.Session, out.View)}, equipmentError(err)
		})
}

func isEquipmentError(err error) bool {
	return errors.Is(err, errEquipmentAccess) || errors.Is(err, errEquipmentRevision) ||
		errors.Is(err, errEquipmentWorkshop) || errors.Is(err, errEquipmentAfield) || errors.Is(err, errEquipmentPoints)
}

func equipmentError(err error) error {
	if isEquipmentError(err) || errors.Is(err, founder.ErrRevision) || errors.Is(err, errDuelRoster) {
		return doormcp.Refuse(err.Error())
	}
	return mcpGameError(err)
}
