package world

import (
	"context"
	"net/http"

	"github.com/pridkett/therealms/internal/travel"
)

type ChestEntry struct {
	Item        EquipmentItem `json:"item"`
	Depositor   PublicRuler   `json:"depositor"`
	DepositedOn string        `json:"deposited_on"`
	Withdrawer  *PublicRuler  `json:"withdrawer,omitempty"`
	WithdrawnOn string        `json:"withdrawn_on,omitempty"`
}

type TownChest struct {
	Origin     string            `json:"origin,omitempty"`
	Town       string            `json:"town,omitempty"`
	At         travel.Hex        `json:"at"`
	Controller *PublicRuler      `json:"controller,omitempty"`
	Allowed    bool              `json:"allowed"`
	Revision   int64             `json:"company_revision"`
	Members    []EquipmentMember `json:"members"`
	Deposit    []EquipmentItem   `json:"deposit_candidates"`
	Stored     []ChestEntry      `json:"stored"`
	Recent     []ChestEntry      `json:"recent_withdrawals"`
}

type ChestOrder struct {
	Scope
	CommandID    string     `json:"command_id"`
	Action       string     `json:"action"`
	Origin       string     `json:"town_origin"`
	At           travel.Hex `json:"at"`
	ItemID       string     `json:"item_id"`
	ItemRevision int64      `json:"expected_item_revision"`
	Revision     int64      `json:"expected_company_revision"`
	HeroID       string     `json:"hero_id,omitempty"`
}

type ChestReceipt struct {
	CommandID string     `json:"command_id"`
	Transfer  ChestEntry `json:"transfer"`
	Chest     TownChest  `json:"chest"`
}

func (c *Client) TownChest(ctx context.Context, scope Scope) (TownChest, error) {
	var view TownChest
	err := c.call(ctx, http.MethodPost, "/v1/town/chest", scope, &view)
	return view, err
}

func (c *Client) OrderChest(ctx context.Context, in ChestOrder) (ChestReceipt, error) {
	var receipt ChestReceipt
	err := c.call(ctx, http.MethodPost, "/v1/town/chest/order", in, &receipt)
	return receipt, err
}
