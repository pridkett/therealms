package world

import (
	"context"
	"net/http"
	"time"

	"github.com/pridkett/therealms/internal/founder"
)

type RecruitOffer struct {
	Source   string       `json:"source"`
	Revision int64        `json:"revision"`
	Hero     founder.Hero `json:"hero"`
}

type RecruitmentView struct {
	Location     string         `json:"location"`
	Hall         *PublicRuler   `json:"guildhall,omitempty"`
	Company      []founder.Hero `json:"company"`
	Revision     int64          `json:"company_revision"`
	Vacancies    int            `json:"vacancies"`
	CanRecruit   bool           `json:"can_recruit"`
	Ceiling      int            `json:"level_ceiling"`
	Rerolls      int            `json:"rerolls_remaining"`
	RerollDay    string         `json:"reroll_board_day"`
	NextRollover time.Time      `json:"next_rollover"`
	Offer        *RecruitOffer  `json:"offer,omitempty"`
}

type RecruitOrder struct {
	Scope
	CommandID     string        `json:"command_id"`
	Action        string        `json:"action"`
	Class         founder.Class `json:"class,omitempty"`
	HeroID        string        `json:"hero_id,omitempty"`
	Revision      int64         `json:"expected_company_revision"`
	OfferRevision int64         `json:"expected_offer_revision,omitempty"`
}

type RecruitReceipt struct {
	CommandID string          `json:"command_id"`
	View      RecruitmentView `json:"view"`
}

func (c *Client) Recruitment(ctx context.Context, scope Scope) (RecruitmentView, error) {
	var view RecruitmentView
	err := c.call(ctx, http.MethodPost, "/v1/recruitment", scope, &view)
	return view, err
}

func (c *Client) OrderRecruit(ctx context.Context, order RecruitOrder) (RecruitReceipt, error) {
	var receipt RecruitReceipt
	err := c.call(ctx, http.MethodPost, "/v1/recruitment/order", order, &receipt)
	return receipt, err
}
