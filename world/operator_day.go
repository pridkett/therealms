package world

import (
	"context"
	"net/http"
)

// OperatorDayRequest names the displayed day and identifies one confirmed action.
// Retries must reuse the same request ID.
type OperatorDayRequest struct {
	WorldID   string `json:"world_id"`
	BoardDay  string `json:"board_day"`
	RequestID string `json:"request_id"`
}

func (c *Client) ResetDay(ctx context.Context, req OperatorDayRequest) (Calendar, error) {
	var calendar Calendar
	err := c.call(ctx, http.MethodPost, "/v1/admin/day/reset", req, &calendar)
	return calendar, err
}

func (c *Client) AdvanceDay(ctx context.Context, req OperatorDayRequest) (Calendar, error) {
	var calendar Calendar
	err := c.call(ctx, http.MethodPost, "/v1/admin/day/advance", req, &calendar)
	return calendar, err
}
