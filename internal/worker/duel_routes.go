package worker

import (
	"context"
	"errors"
	"net/http"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

func duelRuleError(err error) bool {
	return errors.Is(err, errDuelAvailable) || errors.Is(err, errDuelMeeting) ||
		errors.Is(err, errDuelTerms) || errors.Is(err, errDuelFunds) || errors.Is(err, errDuelRoster)
}

func (s *store) duelRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/duels/list", westgateHandler(s.listDuels))
	mux.HandleFunc("POST /v1/duels/show", westgateHandler(s.duelView))
	mux.HandleFunc("POST /v1/duels/order", westgateHandler(s.orderDuel))
	mux.HandleFunc("POST /v1/duels/preview", westgateHandler(s.previewDuel))
	mux.HandleFunc("POST /v1/duels/preview-spell", westgateHandler(s.previewDuelSpell))
}

func (s *store) previewDuel(ctx context.Context, req world.DuelPreview) (expedition.MovePreview, error) {
	state, ruler, err := duelPreviewState(ctx, s, req)
	if err != nil {
		return expedition.MovePreview{}, err
	}
	return expedition.PreviewMoveFor(state, ruler, req.At)
}

func (s *store) previewDuelSpell(ctx context.Context, req world.DuelPreview) (expedition.SpellPreview, error) {
	state, ruler, err := duelPreviewState(ctx, s, req)
	if err != nil {
		return expedition.SpellPreview{}, err
	}
	return expedition.PreviewSpellFor(state, ruler, req.At)
}

type mcpDuelInput struct {
	mcpSessionInput
	ID string `json:"duel_id" jsonschema:"Duel ID from list_duels"`
}

type mcpDuelPreview struct {
	mcpDuelInput
	Revision int64            `json:"expected_revision" jsonschema:"Current duel revision from get_duel"`
	At       expedition.Point `json:"at" jsonschema:"One-based yard coordinates"`
}

func (s *store) registerDuelTools(server *doormcp.Server) {
	doormcp.AddTool(server, "list_duels", "See nearby companies, invitations and your duel history.", false,
		func(ctx context.Context, caller doormcp.Caller, in mcpSessionInput) (mcpDuelList, error) {
			out, err := s.listDuels(ctx, mcpScope(caller, in.Session))
			return projectDuelList(out), mcpDuelError(err)
		})
	doormcp.AddTool(server, "get_duel", "Read your invitation, visible tactical state or personal duel recap.", false,
		func(ctx context.Context, caller doormcp.Caller, in mcpDuelInput) (mcpDuel, error) {
			out, err := s.duelView(ctx, world.DuelQuery{Scope: mcpScope(caller, in.Session), ID: in.ID})
			return projectDuel(out), mcpDuelError(err)
		})
	doormcp.AddTool(server, "duel_order", "Offer, accept, decline, cancel, act or yield. Practice has no stakes and temporarily lends Charm Person and Dominate Person to your wizards. Consequential consent must repeat the agreed wager and persistent wounds.", true,
		func(ctx context.Context, caller doormcp.Caller, in struct {
			mcpSessionInput
			ID        string              `json:"duel_id,omitempty" jsonschema:"Duel ID for every action except offer"`
			CommandID string              `json:"command_id" jsonschema:"Stable command ID to recover the same receipt"`
			Revision  int64               `json:"expected_revision,omitempty" jsonschema:"Current duel revision except for a new offer"`
			Action    string              `json:"action" jsonschema:"offer, accept, decline, cancel, act or yield"`
			Opponent  string              `json:"opponent_ruler_id,omitempty" jsonschema:"Nearby company from list_duels when offering terms"`
			Terms     world.DuelTerms     `json:"terms,omitempty" jsonschema:"Terms for an offer or matching consent, in gold per company"`
			Order     *expedition.Command `json:"order,omitempty" jsonschema:"Ordinary legal tactical command when action is act"`
		}) (mcpDuelReceipt, error) {
			out, err := s.orderDuel(ctx, world.DuelCommand{
				DuelQuery: world.DuelQuery{Scope: mcpScope(caller, in.Session), ID: in.ID},
				CommandID: in.CommandID, Revision: in.Revision, Action: in.Action, Target: in.Opponent, Terms: in.Terms, Order: in.Order,
			})
			return projectDuelReceipt(out), mcpDuelError(err)
		})
	doormcp.AddTool(server, "preview_duel_move", "Quote a path and its action points in the current duel.", false,
		func(ctx context.Context, caller doormcp.Caller, in mcpDuelPreview) (expedition.MovePreview, error) {
			out, err := s.previewDuel(ctx, world.DuelPreview{DuelQuery: world.DuelQuery{Scope: mcpScope(caller, in.Session), ID: in.ID},
				Revision: in.Revision, At: in.At})
			return out, mcpDuelError(err)
		})
	doormcp.AddTool(server, "preview_duel_spell", "Preview the area and targets of a prepared spell in the current duel.", false,
		func(ctx context.Context, caller doormcp.Caller, in mcpDuelPreview) (expedition.SpellPreview, error) {
			out, err := s.previewDuelSpell(ctx, world.DuelPreview{DuelQuery: world.DuelQuery{Scope: mcpScope(caller, in.Session), ID: in.ID},
				Revision: in.Revision, At: in.At})
			return out, mcpDuelError(err)
		})
}

func mcpDuelError(err error) error {
	if duelRuleError(err) || errors.Is(err, errDuelRevision) || errors.Is(err, expedition.ErrIllegal) {
		return doormcp.Refuse(err.Error())
	}
	return mcpGameError(err)
}
