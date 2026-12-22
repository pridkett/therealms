package world

import (
	"context"
	"net/http"

	"github.com/pridkett/therealms/internal/travel"
)

// MovementRules sets a realm's maximum overland step price and daily budget.
type MovementRules struct {
	UnitsPerHex int    `json:"units_per_hex"`
	DailyHexes  int    `json:"daily_hexes"`
	EffectiveOn string `json:"effective_on,omitempty"`
}

func DefaultMovementRules() MovementRules { return MovementRules{UnitsPerHex: 12, DailyHexes: 8} }

func (r MovementRules) ValidPolicy() bool {
	return r.EffectiveOn == "" && r.UnitsPerHex >= 1 && r.UnitsPerHex <= 1000 && r.DailyHexes >= 1 && r.DailyHexes <= 1000
}

func (r MovementRules) Allowance() int { return r.UnitsPerHex * r.DailyHexes }

type TravelSettings struct {
	WorldID string `json:"world_id"`
	MovementRules
}

type Location struct {
	EntryCost int             `json:"entry_cost_charged,omitempty"`
	Hex       travel.Landmark `json:"hex"`
	Interior  string          `json:"interior,omitempty"`
	Revision  int64           `json:"revision"`
}

type ExpeditionSite struct {
	ID          string     `json:"id"`
	At          travel.Hex `json:"at"`
	EntryCost   int        `json:"entry_cost,omitempty"`
	Unreachable bool       `json:"unreachable,omitempty"`
	Approaches  []string   `json:"approaches"`
}

type TravelView struct {
	Sites         []ExpeditionSite  `json:"expedition_sites,omitempty"`
	Location      Location          `json:"location"`
	Neighbors     []travel.Landmark `json:"neighbors"`
	Remaining     int               `json:"remaining_movement"`
	PublicTemple  string            `json:"public_temple,omitempty"`
	ThresholdCost int               `json:"westgate_entry_cost,omitempty"`
	Rules         MovementRules     `json:"movement_rules"`
	Settlement    *Settlement       `json:"settlement,omitempty"`
	Home          *Settlement       `json:"home_seat,omitempty"`
}

type TravelMove struct {
	SafeSoloCost int `json:"safe_solo_cost,omitempty"`
	Scope
	CommandID string       `json:"command_id"`
	Revision  int64        `json:"expected_revision"`
	To        travel.Hex   `json:"to"`
	Then      []travel.Hex `json:"then,omitempty"`
}

type TravelStep struct {
	Discovered  []travel.Landmark `json:"discovered,omitempty"`
	At          travel.Hex        `json:"at"`
	Terrain     string            `json:"terrain"`
	Road        bool              `json:"road"`
	Cost        int               `json:"cost"`
	Place       string            `json:"place,omitempty"`
	Description string            `json:"description,omitempty"`
}

type TravelReceipt struct {
	Steps     []TravelStep   `json:"steps,omitempty"`
	CommandID string         `json:"command_id"`
	Cost      int            `json:"cost"`
	View      TravelView     `json:"view"`
	Ambush    *WestgateScene `json:"ambush,omitempty"`
	// FirstVisit is set when the party has never stood on this hex before.
	FirstVisit bool `json:"first_visit,omitempty"`
}

func (c *Client) Travel(ctx context.Context, scope Scope) (TravelView, error) {
	var view TravelView
	err := c.call(ctx, http.MethodPost, "/v1/travel/map", scope, &view)
	return view, err
}

func (c *Client) MoveOverland(ctx context.Context, req TravelMove) (TravelReceipt, error) {
	var receipt TravelReceipt
	err := c.call(ctx, http.MethodPost, "/v1/travel/move", req, &receipt)
	return receipt, err
}

func (c *Client) SetMovementRules(ctx context.Context, req TravelSettings) (MovementRules, error) {
	var rules MovementRules
	err := c.call(ctx, http.MethodPost, "/v1/admin/movement", req, &rules)
	return rules, err
}
