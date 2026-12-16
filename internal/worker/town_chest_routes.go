package worker

import (
	"context"
	"errors"
	"net/http"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

func (s *store) chestRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/town/chest", westgateHandler(s.townChest))
	mux.HandleFunc("POST /v1/town/chest/order", westgateHandler(s.orderChest))
}

func (s *store) registerChestTools(server *doormcp.Server) {
	doormcp.AddTool(server, "get_town_chest", "See the shared chest at the party's current town and its recorded transfers.", false,
		func(ctx context.Context, caller doormcp.Caller, in mcpSessionInput) (chestMCPView, error) {
			out, err := s.townChest(ctx, mcpScope(caller, in.Session))
			return visibleChest(in.Session, out), chestError(err)
		})
	doormcp.AddTool(server, "town_chest_order", "Deposit an owned weapon as a gift or withdraw one as a currently eligible visitor. Use an item ID from the matching list in get_town_chest. Refresh after reconnecting.", true,
		func(ctx context.Context, caller doormcp.Caller, in struct {
			mcpSessionInput
			CommandID    string     `json:"command_id"`
			Action       string     `json:"action" jsonschema:"deposit or withdraw"`
			Origin       string     `json:"town_origin"`
			At           travel.Hex `json:"at"`
			ItemID       string     `json:"item_id"`
			ItemRevision int64      `json:"expected_item_revision"`
			Revision     int64      `json:"expected_company_revision"`
			HeroID       string     `json:"hero_id,omitempty"`
		}) (chestMCPReceipt, error) {
			out, err := s.orderChest(ctx, world.ChestOrder{Scope: mcpScope(caller, in.Session), CommandID: in.CommandID, Action: in.Action,
				Origin: in.Origin, At: in.At, ItemID: in.ItemID, ItemRevision: in.ItemRevision, Revision: in.Revision, HeroID: in.HeroID})
			return chestMCPReceipt{out.CommandID, visibleTransfer(out.Transfer), visibleChest(in.Session, out.Chest)}, chestError(err)
		})
}

func chestError(err error) error {
	if errors.Is(err, errChestAccess) || errors.Is(err, errChestItem) {
		return doormcp.Refuse(err.Error())
	}
	return equipmentError(err)
}
