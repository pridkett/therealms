package world

import (
	"context"
	"net/http"
	"time"

	"github.com/pridkett/therealms/internal/town"
)

type TownView struct {
	CampaignTime time.Time      `json:"campaign_time"`
	State        town.State     `json:"state"`
	Estimates    town.Goods     `json:"estimated_daily_production"`
	Purse        int            `json:"party_purse"`
	Projects     []town.Project `json:"projects"`
}

type TownOrder struct {
	Scope
	CommandID string     `json:"command_id"`
	Revision  int64      `json:"expected_revision"`
	Directive string     `json:"directive"`
	Project   string     `json:"project,omitempty"`
	Reserves  town.Goods `json:"reserves,omitempty"`
}

type TownReceipt struct {
	CommandID string   `json:"command_id"`
	View      TownView `json:"view"`
}

func (c *Client) Town(ctx context.Context, scope Scope) (TownView, error) {
	var out TownView
	err := c.call(ctx, http.MethodPost, "/v1/town", scope, &out)
	return out, err
}

func (c *Client) OrderTown(ctx context.Context, order TownOrder) (TownReceipt, error) {
	var out TownReceipt
	err := c.call(ctx, http.MethodPost, "/v1/town/order", order, &out)
	return out, err
}
