package world

import (
	"context"
	"net/http"
	"time"

	"github.com/pridkett/therealms/internal/civic"
)

type TownCondition struct {
	civic.Occupation
	Households int `json:"resident_households"`
	Citizens   int `json:"citizen_households"`
}

type CivicView struct {
	Towns    []TownCondition  `json:"town_conditions"`
	Refugees []civic.Refugees `json:"displaced_communities"`
	At       time.Time        `json:"campaign_time"`
}

type CivicCommand struct {
	Action         string `json:"action"`
	Origin         string `json:"settlement_origin_id,omitempty"`
	Community      string `json:"community_id,omitempty"`
	Army           string `json:"army_id,omitempty"`
	IncludeCompany bool   `json:"include_company,omitempty"`
}

type CivicOrder struct {
	Scope
	CommandID string       `json:"command_id"`
	Order     CivicCommand `json:"order"`
}

type CivicReceipt struct {
	CommandID string    `json:"command_id"`
	View      CivicView `json:"view"`
}

func (c *Client) Civic(ctx context.Context, scope Scope) (CivicView, error) {
	var view CivicView
	err := c.call(ctx, http.MethodPost, "/v1/civic", scope, &view)
	return view, err
}

func (c *Client) OrderCivic(ctx context.Context, in CivicOrder) (CivicReceipt, error) {
	var out CivicReceipt
	err := c.call(ctx, http.MethodPost, "/v1/civic/order", in, &out)
	return out, err
}
