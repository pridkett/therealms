package worker

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/world"
)

type mcpSessionInput struct {
	Session string `json:"session_id" jsonschema:"Session ID from start_session"`
}

func (s *store) playerMCP() http.Handler {
	server := doormcp.NewGameServer("therealms", "0.1.0",
		"Start a session for your ruler. Read the ruler's allowance and use its revision to spend movement.")
	doormcp.AddTool(server, "start_session", "Start a session for your ruler on the current board day.", true,
		func(ctx context.Context, c doormcp.Caller, _ struct{}) (world.Scope, error) {
			scope, err := s.startSession(ctx, mcpRuler(c))
			return scope, mcpGameError(err)
		})
	doormcp.AddTool(server, "end_session", "End your ruler's session.", true,
		func(ctx context.Context, c doormcp.Caller, in mcpSessionInput) (struct{}, error) {
			return struct{}{}, mcpGameError(s.endSession(ctx, mcpScope(c, in.Session)))
		})
	doormcp.AddTool(server, "get_ruler", "Read your ruler and current movement allowance.", false,
		func(ctx context.Context, c doormcp.Caller, in mcpSessionInput) (world.Snapshot, error) {
			out, err := s.snapshot(ctx, mcpScope(c, in.Session))
			return out, mcpGameError(err)
		})
	doormcp.AddTool(server, "spend_movement", "Spend movement for your ruler using the current revision.", true,
		func(ctx context.Context, c doormcp.Caller, in struct {
			mcpSessionInput
			CommandID string `json:"command_id" jsonschema:"A unique ID for this command; repeat it to recover the original receipt"`
			Revision  int64  `json:"expected_revision" jsonschema:"Revision from get_ruler"`
			Amount    int    `json:"amount" jsonschema:"Positive amount of movement to spend"`
		}) (world.Receipt, error) {
			receipt, err := s.spendMovement(ctx, world.SpendMovement{
				Scope: mcpScope(c, in.Session), CommandID: in.CommandID, ExpectedRevision: in.Revision, Amount: in.Amount,
			})
			return receipt, mcpGameError(err)
		})
	return doormcp.BrokerHandler(server, s.worldID)
}

func mcpGameError(err error) error {
	switch {
	case errors.Is(err, errInput), errors.Is(err, errCommandID):
		return doormcp.Refuse(err.Error())
	case errors.Is(err, errSession), errors.Is(err, errOwner):
		return doormcp.Refuse("That ruler session is unavailable for this account.")
	default:
		return err
	}
}

func mcpRuler(c doormcp.Caller) world.RulerRef {
	owner := fmt.Sprintf("bbs:%x", sha256.Sum256([]byte(c.PlayerKey())))
	return world.RulerRef{WorldID: c.World, OwnerID: owner, RulerID: "ruler:" + owner}
}

func mcpScope(c doormcp.Caller, session string) world.Scope {
	r := mcpRuler(c)
	return world.Scope{WorldID: r.WorldID, OwnerID: r.OwnerID, RulerID: r.RulerID, SessionID: session}
}
