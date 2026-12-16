package worker

import (
	"context"
	"errors"
	"net/http"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/world"
)

func (s *store) recruitmentRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/recruitment", westgateHandler(s.recruitmentView))
	mux.HandleFunc("POST /v1/recruitment/order", westgateHandler(s.orderRecruit))
}

func (s *store) registerRecruitmentTools(server *doormcp.Server) {
	doormcp.AddTool(server, "get_recruitment", "Inspect the current guild or wandering contact, company vacancies and board-day reroll balance.", false,
		func(ctx context.Context, caller doormcp.Caller, input mcpSessionInput) (recruitMCPView, error) {
			view, err := s.recruitmentView(ctx, mcpScope(caller, input.Session))
			return visibleRecruitment(view), recruitmentError(err)
		})
	doormcp.AddTool(server, "recruit_order", "Request a class in a guild, reroll, hire, pass, or dismiss an adventurer at home.", true,
		func(ctx context.Context, caller doormcp.Caller, input struct {
			mcpSessionInput
			CommandID     string        `json:"command_id"`
			Action        string        `json:"action"`
			Class         founder.Class `json:"class,omitempty"`
			HeroID        string        `json:"hero_id,omitempty" jsonschema:"Offer hero ID for hire, reroll or pass. Company hero ID for dismiss."`
			Revision      int64         `json:"expected_company_revision"`
			OfferRevision int64         `json:"expected_offer_revision,omitempty" jsonschema:"Required for hire, reroll and pass."`
		}) (recruitMCPReceipt, error) {
			receipt, err := s.orderRecruit(ctx, world.RecruitOrder{
				Scope: mcpScope(caller, input.Session), CommandID: input.CommandID, Action: input.Action,
				Class: input.Class, HeroID: input.HeroID, Revision: input.Revision, OfferRevision: input.OfferRevision,
			})
			return recruitMCPReceipt{receipt.CommandID, visibleRecruitment(receipt.View)}, recruitmentError(err)
		})
}

func recruitmentError(err error) error {
	if errors.Is(err, errRecruitVenue) || errors.Is(err, errRecruitLimit) || errors.Is(err, errRecruitOffer) ||
		errors.Is(err, errRecruitRolls) || errors.Is(err, founder.ErrRevision) || errors.Is(err, founder.ErrInvalid) || errors.Is(err, errDuelRoster) {
		return doormcp.Refuse(err.Error())
	}
	return mcpGameError(err)
}
