package worker

import (
	"context"
	"errors"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/world"
)

func (s *store) registerFounderTools(server *doormcp.Server) {
	doormcp.AddTool(server, "get_founder", "Read your town, company, marching order and any unfinished character draft.", false,
		func(ctx context.Context, caller doormcp.Caller, in mcpSessionInput) (world.FounderState, error) {
			state, err := s.founderState(ctx, mcpScope(caller, in.Session))
			return state, mcpGameError(err)
		})
	doormcp.AddTool(server, "founder_act", "Commit a founding or character editor command. Use survey_frontier to choose a currently offered town and get_founder for the editor revision.", true,
		func(ctx context.Context, caller doormcp.Caller, in struct {
			mcpSessionInput
			CommandID string               `json:"command_id"`
			Revision  int64                `json:"expected_revision"`
			Order     world.FounderCommand `json:"order"`
		}) (world.FounderReceipt, error) {
			receipt, err := s.orderFounder(ctx, world.FounderOrder{
				Scope: mcpScope(caller, in.Session), CommandID: in.CommandID, Revision: in.Revision, Order: in.Order,
			})
			switch {
			case errors.Is(err, errFoundingSurvey), errors.Is(err, founder.ErrInvalid),
				errors.Is(err, founder.ErrRevision), errors.Is(err, founder.ErrFoundingComplete):
				return world.FounderReceipt{}, doormcp.Refuse(err.Error())
			default:
				return receipt, mcpGameError(err)
			}
		})
}
