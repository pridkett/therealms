package world

import (
	"context"
	"net/http"

	"github.com/pridkett/therealms/internal/founder"
)

type FounderState = founder.State
type FounderCommand = founder.Command

type FounderOrder struct {
	Scope
	CommandID string         `json:"command_id"`
	Revision  int64          `json:"revision"`
	Order     FounderCommand `json:"order"`
}

type FounderReceipt struct {
	CommandID string       `json:"command_id"`
	State     FounderState `json:"state"`
}

func (c *Client) Founder(ctx context.Context, scope Scope) (FounderState, error) {
	var state FounderState
	err := c.call(ctx, http.MethodPost, "/v1/founder/state", scope, &state)
	return state, err
}

func (c *Client) OrderFounder(ctx context.Context, order FounderOrder) (FounderReceipt, error) {
	var receipt FounderReceipt
	err := c.call(ctx, http.MethodPost, "/v1/founder/order", order, &receipt)
	return receipt, err
}
