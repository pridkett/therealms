package world

import (
	"context"
	"net/http"

	"github.com/pridkett/therealms/internal/founder"
)

type EquipmentItem struct {
	ID          string                `json:"id"`
	Revision    int64                 `json:"revision"`
	Definition  string                `json:"definition"`
	Seed        int64                 `json:"appearance_seed"`
	Owner       string                `json:"owner"`
	Holder      string                `json:"holder,omitempty"`
	Investor    string                `json:"investor,omitempty"`
	Enchantment string                `json:"enchantment,omitempty"`
	Rank        int                   `json:"rank,omitempty"`
	Readied     bool                  `json:"readied,omitempty"`
	Spec        founder.EquipmentSpec `json:"spec"`
}

type EquipmentMember struct {
	Hero   founder.Hero `json:"hero"`
	Points int          `json:"available_points"`
}

type EquipmentView struct {
	Revision int64             `json:"company_revision"`
	Workshop string            `json:"workshop,omitempty"`
	Afield   bool              `json:"afield,omitempty"`
	Members  []EquipmentMember `json:"members"`
	Items    []EquipmentItem   `json:"items"`
}

type EquipmentOrder struct {
	Scope
	CommandID    string `json:"command_id"`
	Action       string `json:"action"`
	Revision     int64  `json:"expected_company_revision"`
	ItemID       string `json:"item_id,omitempty"`
	ItemRevision int64  `json:"expected_item_revision,omitempty"`
	HeroID       string `json:"hero_id,omitempty"`
	Choice       string `json:"choice,omitempty"`
}

type EquipmentReceipt struct {
	CommandID string        `json:"command_id"`
	View      EquipmentView `json:"equipment"`
}

func (c *Client) Equipment(ctx context.Context, scope Scope) (EquipmentView, error) {
	var view EquipmentView
	err := c.call(ctx, http.MethodPost, "/v1/equipment", scope, &view)
	return view, err
}

func (c *Client) OrderEquipment(ctx context.Context, order EquipmentOrder) (EquipmentReceipt, error) {
	var receipt EquipmentReceipt
	err := c.call(ctx, http.MethodPost, "/v1/equipment/order", order, &receipt)
	return receipt, err
}
