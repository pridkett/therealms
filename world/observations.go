package world

import (
	"context"
	"net/http"

	"github.com/pridkett/therealms/internal/expedition"
)

const WestgateSite = "westgate-pump-house"

type ObservedMap struct {
	Site     string              `json:"site"`
	Revision int64               `json:"revision"`
	Origin   expedition.Point    `json:"origin"`
	Tiles    [][]expedition.Tile `json:"tiles"`
}

type ObservedFeature struct {
	Hint     string               `json:"hint,omitempty"`
	ID       string               `json:"id"`
	Site     string               `json:"site"`
	Revision int64                `json:"revision"`
	At       expedition.Point     `json:"at"`
	Tile     expedition.Tile      `json:"tile"`
	Actions  []expedition.Command `json:"actions"`
}

type ObservedEvent struct {
	ID string `json:"id"`
	expedition.Event
}

type EventBatch struct {
	Revision int64           `json:"revision"`
	Events   []ObservedEvent `json:"events"`
}

type ObservedEvents struct {
	Site     string       `json:"site"`
	Revision int64        `json:"snapshot_revision"`
	Next     int64        `json:"next_cursor"`
	More     bool         `json:"more"`
	Batches  []EventBatch `json:"batches"`
}

type WestgateEventRequest struct {
	Scope
	Cursor int64 `json:"after_cursor"`
	Limit  int   `json:"limit,omitempty"`
}

func (c *Client) WestgateEvents(ctx context.Context, req WestgateEventRequest) (ObservedEvents, error) {
	var events ObservedEvents
	err := c.call(ctx, http.MethodPost, "/v1/westgate/events", req, &events)
	return events, err
}

func (c *Client) OrchardEvents(ctx context.Context, req WestgateEventRequest) (ObservedEvents, error) {
	var events ObservedEvents
	err := c.call(ctx, http.MethodPost, "/v1/orchard/events", req, &events)
	return events, err
}
