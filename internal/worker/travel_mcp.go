package worker

import (
	"context"
	"errors"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

func (s *store) registerTravelTools(server *doormcp.Server) {
	doormcp.AddTool(server, "survey_frontier", "Read viable settlement offers and this ruler’s surveyed hexes.", false,
		func(ctx context.Context, caller doormcp.Caller, in mcpSessionInput) (world.FrontierSurvey, error) {
			survey, err := s.frontierSurvey(ctx, mcpScope(caller, in.Session))
			return survey, mcpGameError(err)
		})

	doormcp.AddTool(server, "get_overland", "Read the party location, remaining movement, the cost of each adjacent passable hex, and the cost to enter Westgate.", false,
		func(ctx context.Context, caller doormcp.Caller, in mcpSessionInput) (world.TravelView, error) {
			view, err := s.travelView(ctx, mcpScope(caller, in.Session))
			return view, mcpGameError(err)
		})
	doormcp.AddTool(server, "move_overland", "Enter an adjacent known world hex at the quoted cost. An ambush receipt includes its tactical scene.", true,
		func(ctx context.Context, caller doormcp.Caller, in struct {
			mcpSessionInput
			Revision int64      `json:"expected_revision" jsonschema:"Location revision from get_overland"`
			OrderID  string     `json:"command_id" jsonschema:"Stable ID for this step"`
			To       travel.Hex `json:"to" jsonschema:"Axial coordinates of an adjacent hex from get_overland"`
		}) (mcpTravelReceipt, error) {
			out, err := s.moveOverland(ctx, world.TravelMove{
				Scope: mcpScope(caller, in.Session), Revision: in.Revision, CommandID: in.OrderID, To: in.To,
			})
			return projectTravelReceipt(out), mcpTravelError(err)
		})
}

func mcpTravelError(err error) error {
	switch {
	case errors.Is(err, errTravelRevision), errors.Is(err, errTravelInterior),
		errors.Is(err, errTravelBudget), errors.Is(err, travel.ErrBlocked):
		return doormcp.Refuse(err.Error())
	default:
		return rendezvousError(err)
	}
}
