package worker

import (
	"context"
	"errors"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

type mcpSceneInput struct {
	mcpSessionInput
	Revision int64 `json:"expected_revision" jsonschema:"Scene revision from get_scene"`
}

func (s *store) registerExpeditionTools(server *doormcp.Server) {
	doormcp.AddTool(server, "start_expedition", "Enter Westgate Pump House. The gallery takes one novice; loading accepts up to four. Entering costs 37 daily movement units.", true,
		func(ctx context.Context, caller doormcp.Caller, in struct {
			mcpSessionInput
			CommandID string              `json:"command_id" jsonschema:"Stable ID for this entry request"`
			Approach  expedition.Approach `json:"approach" jsonschema:"loading or gallery"`
			PartySize int                 `json:"party_size" jsonschema:"Number of novices, from 1 to 4"`
		}) (world.WestgateReceipt, error) {
			receipt, err := s.startWestgate(ctx, world.WestgateStart{
				Scope: mcpScope(caller, in.Session), CommandID: in.CommandID,
				Approach: in.Approach, PartySize: in.PartySize,
			})
			return receipt, mcpExpeditionError(err)
		})
	doormcp.AddTool(server, "get_scene", "Read the current visible Westgate map, party, legal decisions and scene revision for your active ruler.", false,
		func(ctx context.Context, caller doormcp.Caller, in mcpSessionInput) (world.WestgateScene, error) {
			scene, err := s.westgate(ctx, mcpScope(caller, in.Session))
			return scene, mcpExpeditionError(err)
		})
	doormcp.AddTool(server, "preview_move", "Quote steps and action points for a destination from the current Westgate scene.", false,
		func(ctx context.Context, caller doormcp.Caller, in struct {
			mcpSceneInput
			At expedition.Point `json:"at" jsonschema:"One-based scene coordinates"`
		}) (expedition.MovePreview, error) {
			path, err := s.previewWestgate(ctx, world.WestgatePreview{
				Scope: mcpScope(caller, in.Session), Revision: in.Revision, At: in.At,
			})
			return path, mcpExpeditionError(err)
		})
	doormcp.AddTool(server, "act", "Commit a legal order from get_scene. Repeat its command ID and original revision to retrieve the same receipt after interruption.", true,
		func(ctx context.Context, caller doormcp.Caller, in struct {
			mcpSceneInput
			CommandID string             `json:"command_id" jsonschema:"Stable ID for this command"`
			Order     expedition.Command `json:"order" jsonschema:"Typed order from the current scene including actor and any target"`
		}) (world.WestgateReceipt, error) {
			receipt, err := s.orderWestgate(ctx, world.WestgateOrder{
				Scope: mcpScope(caller, in.Session), CommandID: in.CommandID, Revision: in.Revision, Order: in.Order,
			})
			return receipt, mcpExpeditionError(err)
		})
}

func mcpExpeditionError(err error) error {
	switch {
	case errors.Is(err, expedition.ErrIllegal), errors.Is(err, errWestgateNoMovement), errors.Is(err, errWestgateMissing):
		return doormcp.Refuse(err.Error())
	case errors.Is(err, errWestgateRevision):
		return doormcp.Refuse("The encounter changed. Call get_scene for its current revision and legal orders.")
	default:
		return mcpGameError(err)
	}
}
