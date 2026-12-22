package worker

import (
	"context"
	"errors"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

func (s *store) registerTravelTools(server *doormcp.Server) {
	doormcp.AddTool(server, "survey_frontier", "Read initial founding offers or, after founding, offers on surveyed land and this ruler’s surveyed hexes. Set compact to omit landscape art hints. Limit known hexes and settlements by radius around the party.", false,
		func(ctx context.Context, caller doormcp.Caller, in struct {
			mcpSessionInput
			Radius  *int `json:"radius,omitempty" jsonschema:"Maximum distance from party, in hexes. Zero shows the current hex."`
			Compact bool `json:"compact,omitempty"`
		}) (world.FrontierSurvey, error) {
			if in.Radius != nil && *in.Radius < 0 {
				return world.FrontierSurvey{}, doormcp.Refuse("Radius must be nonnegative.")
			}
			survey, err := s.surveyWithin(ctx, mcpScope(caller, in.Session), in.Radius)
			if in.Compact {
				for i := range survey.Known {
					survey.Known[i].Landscape = nil
				}
			}
			return survey, mcpGameError(err)
		})

	doormcp.AddTool(server, "get_overland", "Read the party location, remaining movement, the cost of each adjacent passable hex, and all expedition sites, approaches and entry costs including travel. Unreachable sites have no entry cost.", false,
		func(ctx context.Context, caller doormcp.Caller, in mcpSessionInput) (world.TravelView, error) {
			view, err := s.travelView(ctx, mcpScope(caller, in.Session))
			return view, mcpGameError(err)
		})
	doormcp.AddTool(server, "move_overland", "Enter an adjacent known world hex at the quoted cost. Optionally follow additional adjacent hexes in then (128 steps total). Returns each step’s cost, terrain, road and named places entered. Stop on ambush. Invalid or unaffordable steps roll back the trip.", true,
		func(ctx context.Context, caller doormcp.Caller, in struct {
			mcpSessionInput
			Revision     int64        `json:"expected_revision" jsonschema:"Location revision from get_overland"`
			SafeSoloCost int          `json:"safe_solo_cost,omitempty" jsonschema:"Positive quote to require one step at that exact price without followers or ambush exposure"`
			OrderID      string       `json:"command_id" jsonschema:"Stable ID for this route"`
			Then         []travel.Hex `json:"then,omitempty" jsonschema:"Subsequent adjacent hexes in order"`
			FullScene    bool         `json:"full_scene,omitempty"`
			To           travel.Hex   `json:"to" jsonschema:"Axial coordinates of an adjacent hex from get_overland"`
		}) (mcpTravelReceipt, error) {
			out, err := s.moveOverland(ctx, world.TravelMove{
				Scope: mcpScope(caller, in.Session), Revision: in.Revision, CommandID: in.OrderID, To: in.To, Then: in.Then, SafeSoloCost: in.SafeSoloCost,
			})
			receipt := projectTravelReceipt(out)
			if receipt.Ambush != nil && !in.FullScene {
				receipt.Ambush.compact(nil)
			}
			return receipt, mcpTravelError(err)
		})
}

func mcpTravelError(err error) error {
	switch {
	case errors.Is(err, errTravelQuote), errors.Is(err, errTravelRevision), errors.Is(err, errTravelInterior),
		errors.Is(err, errTravelBudget), errors.Is(err, errUnsafeTravel), errors.Is(err, travel.ErrBlocked):
		return doormcp.Refuse(err.Error())
	default:
		return rendezvousError(err)
	}
}
