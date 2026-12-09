package world

import (
	"context"
	"net/http"
	"time"

	"github.com/pridkett/therealms/internal/court"
)

type CourtView struct {
	court.State
	Holdings []court.Site `json:"controlled_settlements"`
	Offers   []court.Site `json:"resettlement_offers"`
	AsOf     time.Time    `json:"campaign_time"`
	Days     int          `json:"recovery_board_days"`
}
type CourtCommand struct {
	Action string `json:"action"`
	Hero   string `json:"hero_id,omitempty"`
	Site   string `json:"site_id,omitempty"`
}
type CourtOrder struct {
	Scope
	CommandID string       `json:"command_id"`
	Order     CourtCommand `json:"order"`
}
type CourtReceipt struct {
	CommandID string    `json:"command_id"`
	View      CourtView `json:"view"`
}
type CourtSettings struct {
	WorldID string `json:"world_id"`
	Days    int    `json:"days"`
}

func (c *Client) Court(ctx context.Context, scope Scope) (CourtView, error) {
	var out CourtView
	err := c.call(ctx, http.MethodPost, "/v1/court", scope, &out)
	return out, err
}
func (c *Client) OrderCourt(ctx context.Context, in CourtOrder) (CourtReceipt, error) {
	var out CourtReceipt
	err := c.call(ctx, http.MethodPost, "/v1/court/order", in, &out)
	return out, err
}
func (c *Client) SetCourtDelay(ctx context.Context, in CourtSettings) (CourtSettings, error) {
	var out CourtSettings
	err := c.call(ctx, http.MethodPost, "/v1/admin/court", in, &out)
	return out, err
}
