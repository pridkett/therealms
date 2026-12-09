package worker

import (
	"context"
	"errors"
	"net/http"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/world"
)

func (s *store) rendezvousRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/rendezvous/state", westgateHandler(s.rendezvousState))
	mux.HandleFunc("POST /v1/rendezvous/order", westgateHandler(s.orderRendezvous))
}

func (s *store) registerRendezvousTools(server *doormcp.Server) {
	doormcp.AddTool(server, "get_rendezvous", "Read private invitations, the current travel group and its recent signals.", false,
		func(ctx context.Context, caller doormcp.Caller, in mcpSessionInput) (world.RendezvousState, error) {
			state, err := s.rendezvousState(ctx, mcpScope(caller, in.Session))
			return state, rendezvousError(err)
		})
	doormcp.AddTool(server, "rendezvous_order", "Invite a ruler to the current hex, accept, decline, follow, leave, chat or ping. To accept and follow, reach the meeting hex using your own movement first.", true,
		func(ctx context.Context, caller doormcp.Caller, in struct {
			mcpSessionInput
			CommandID  string `json:"command_id"`
			Action     string `json:"action"`
			Invitation string `json:"invitation_id,omitempty"`
			Revision   int64  `json:"expected_revision,omitempty"`
			Target     string `json:"target_ruler_id,omitempty"`
			Objective  string `json:"objective,omitempty"`
			Terms      string `json:"terms,omitempty"`
			Minutes    int    `json:"expiry_minutes,omitempty"`
			Text       string `json:"text,omitempty"`
		}) (world.RendezvousReceipt, error) {
			receipt, err := s.orderRendezvous(ctx, world.RendezvousCommand{
				Scope: mcpScope(caller, in.Session), CommandID: in.CommandID, Action: in.Action,
				Invitation: in.Invitation, Revision: in.Revision, Target: in.Target,
				Objective: in.Objective, Terms: in.Terms, Minutes: in.Minutes, Text: in.Text,
			})
			return receipt, rendezvousError(err)
		})
}

func rendezvousError(err error) error {
	switch {
	case errors.Is(err, errInviteMissing), errors.Is(err, errInviteState), errors.Is(err, errFollowing),
		errors.Is(err, errMeetFirst), errors.Is(err, errRosterLocked):
		return doormcp.Refuse(err.Error())
	default:
		return socialError(err)
	}
}
