package world

import (
	"context"
	"net/http"

	"github.com/pridkett/therealms/internal/temple"
)

type TempleView struct {
	Host     PublicRuler     `json:"host"`
	Town     string          `json:"town"`
	Purse    int             `json:"purse"`
	Revision int64           `json:"revision"`
	Patients []temple.Option `json:"patients"`
}

type TempleOrder struct {
	Scope
	Target    string         `json:"host_ruler_id,omitempty"`
	CommandID string         `json:"command_id"`
	Revision  int64          `json:"expected_revision"`
	Patient   string         `json:"patient"`
	Service   temple.Service `json:"service"`
}

type TempleReceipt struct {
	CommandID string     `json:"command_id"`
	Cost      int        `json:"cost"`
	View      TempleView `json:"view"`
}

func (c *Client) Temple(ctx context.Context, query RulerQueryScope) (TempleView, error) {
	var out TempleView
	err := c.call(ctx, http.MethodPost, "/v1/temple/list", query, &out)
	return out, err
}

func (c *Client) OrderTemple(ctx context.Context, order TempleOrder) (TempleReceipt, error) {
	var out TempleReceipt
	err := c.call(ctx, http.MethodPost, "/v1/temple/treat", order, &out)
	return out, err
}
