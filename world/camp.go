package world

import (
	"context"
	"net/http"

	"github.com/pridkett/therealms/internal/camp"
	"github.com/pridkett/therealms/internal/founder"
)

type CampView struct {
	Revision   int64                            `json:"revision"`
	Shared     bool                             `json:"shared,omitempty"`
	Attendance camp.Attendance                  `json:"attendance,omitempty"`
	LocalPhase camp.Phase                       `json:"local_phase,omitempty"`
	Site       camp.Site                        `json:"site,omitempty"`
	Phase      camp.Phase                       `json:"phase"`
	Reason     string                           `json:"reason"`
	Risk       int                              `json:"ambush_one_in,omitempty"`
	Elapsed    int64                            `json:"elapsed_seconds"`
	Party      []camp.Member                    `json:"party"`
	Plans      map[string][]founder.Preparation `json:"plans,omitempty"`
	Last       camp.Event                       `json:"last"`
	Next       string                           `json:"next,omitempty"`
}

type CampOrder struct {
	Scope
	CommandID string       `json:"command_id"`
	Revision  int64        `json:"expected_revision"`
	Order     camp.Command `json:"order"`
}

type CampReceipt struct {
	CommandID string   `json:"command_id"`
	View      CampView `json:"view"`
}

func (c *Client) Camp(ctx context.Context, scope Scope) (CampView, error) {
	var view CampView
	err := c.call(ctx, http.MethodPost, "/v1/camp/view", scope, &view)
	return view, err
}

func (c *Client) OrderCamp(ctx context.Context, order CampOrder) (CampReceipt, error) {
	var receipt CampReceipt
	err := c.call(ctx, http.MethodPost, "/v1/camp/order", order, &receipt)
	return receipt, err
}
