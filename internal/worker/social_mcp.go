package worker

import (
	"context"
	"errors"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/world"
)

type mcpRulerTarget struct {
	mcpSessionInput
	Target string `json:"target_ruler_id"`
}

func (s *store) registerSocialTools(server *doormcp.Server) {
	doormcp.AddTool(server, "get_contacts", "Find named rulers and your active, offered or ended personal pacts.", false,
		func(ctx context.Context, c doormcp.Caller, in struct {
			mcpSessionInput
			Name string `json:"name,omitempty"`
		}) (world.Contacts, error) {
			out, err := s.contacts(ctx, world.ContactsQuery{Scope: mcpScope(c, in.Session), Name: in.Name})
			return out, socialError(err)
		})
	doormcp.AddTool(server, "get_ruler_profile", "Read a named ruler’s public deeds and signed endorsements.", false,
		func(ctx context.Context, c doormcp.Caller, in mcpRulerTarget) (world.PublicProfile, error) {
			out, err := s.publicProfile(ctx, world.RulerQueryScope{Scope: mcpScope(c, in.Session), Target: in.Target})
			return out, socialError(err)
		})
	doormcp.AddTool(server, "get_allied_access", "Check what facilities this ruler is authorized to use at a host’s town.", false,
		func(ctx context.Context, c doormcp.Caller, in mcpRulerTarget) (world.FacilityAccess, error) {
			out, err := s.alliedAccess(ctx, world.RulerQueryScope{Scope: mcpScope(c, in.Session), Target: in.Target})
			return out, socialError(err)
		})
	doormcp.AddTool(server, "pact_order", "Offer, accept, decline or end a personal pact, or sign a public endorsement. Accept, decline and end use the current pact ID and revision.", true,
		func(ctx context.Context, c doormcp.Caller, in struct {
			mcpSessionInput
			CommandID string `json:"command_id"`
			Action    string `json:"action"`
			Target    string `json:"target_ruler_id,omitempty"`
			PactID    string `json:"pact_id,omitempty"`
			Revision  int64  `json:"expected_revision,omitempty"`
			Chest     bool   `json:"shared_chest,omitempty"`
			Text      string `json:"text,omitempty"`
		}) (world.PactReceipt, error) {
			out, err := s.orderPact(ctx, world.PactCommand{
				Scope: mcpScope(c, in.Session), CommandID: in.CommandID, Action: in.Action, Target: in.Target,
				PactID: in.PactID, Revision: in.Revision, Chest: in.Chest, Text: in.Text,
			})
			return out, socialError(err)
		})
}

func socialError(err error) error {
	switch {
	case errors.Is(err, errPactAccess), errors.Is(err, errPactRevision), errors.Is(err, errPactState):
		return doormcp.Refuse(err.Error())
	default:
		return mcpGameError(err)
	}
}
