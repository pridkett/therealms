package worker

import (
	"context"
	"errors"
	"net/http"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/internal/camp"
	"github.com/pridkett/therealms/world"
)

func (s *store) campRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/camp/view", westgateHandler(s.campView))
	mux.HandleFunc("POST /v1/camp/order", westgateHandler(s.orderCamp))
}

func (s *store) registerCampTools(server *doormcp.Server) {
	doormcp.AddTool(server, "get_camp", "Read the current campsite, patrol risk, elapsed expedition time, health and prepared spells.", false,
		func(ctx context.Context, caller doormcp.Caller, input mcpSessionInput) (world.CampView, error) {
			view, err := s.campView(ctx, mcpScope(caller, input.Session))
			return view, mcpCampError(err)
		})
	doormcp.AddTool(server, "camp_order", "Use order.action begin at your home inn (even after recovery) or a safe pump house campsite. Inn quiver refills alone take no time. Join, skip, pause, resume or break camp, choose spell preparation, or step one cure or at most eight simulated hours.", true,
		func(ctx context.Context, caller doormcp.Caller, input struct {
			mcpSessionInput
			Revision int64        `json:"expected_revision" jsonschema:"Camp revision from get_camp or the previous receipt"`
			OrderID  string       `json:"command_id" jsonschema:"Stable ID for this camp order"`
			Order    camp.Command `json:"order" jsonschema:"Camp action: begin, join, skip, step, pause, resume, break or prepare"`
		}) (world.CampReceipt, error) {
			receipt, err := s.orderCamp(ctx, world.CampOrder{
				Scope: mcpScope(caller, input.Session), Revision: input.Revision, CommandID: input.OrderID, Order: input.Order,
			})
			return receipt, mcpCampError(err)
		})
}

func mcpCampError(err error) error {
	switch {
	case errors.Is(err, errCampRevision), errors.Is(err, camp.ErrAction):
		return doormcp.Refuse(err.Error())
	default:
		return mcpGameError(err)
	}
}
