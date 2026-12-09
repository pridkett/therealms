package world

import (
	"context"
	"net/http"
	"time"

	"github.com/pridkett/therealms/internal/formation"
	"github.com/pridkett/therealms/internal/travel"
)

type ArmyGroup struct {
	formation.Group
	Speed int `json:"road_hexes_per_day"`
}

type ArmyUnit struct {
	formation.Unit
	Rank       string  `json:"grade"`
	Strength   int     `json:"surviving_figures"`
	MaxHP      int     `json:"max_hp"`
	Multiplier float64 `json:"attack_multiplier"`
}

type ArmyView struct {
	Revision int64                  `json:"revision"`
	Home     travel.Hex             `json:"home"`
	Barracks bool                   `json:"has_barracks"`
	Pasture  bool                   `json:"has_pasture"`
	Units    []ArmyUnit             `json:"units"`
	Groups   []ArmyGroup            `json:"armies"`
	Catalog  []formation.Definition `json:"muster_options"`
	AsOf     time.Time              `json:"campaign_time"`
}

type ArmyCommand struct {
	Directive   string         `json:"directive"`
	Group       string         `json:"group_id,omitempty"`
	Wagon       string         `json:"wagon_id,omitempty"`
	Kind        formation.Kind `json:"kind,omitempty"`
	Name        string         `json:"name,omitempty"`
	Units       []string       `json:"units,omitempty"`
	Grain       int            `json:"grain,omitempty"`
	Destination *travel.Hex    `json:"destination,omitempty"`
	Route       []travel.Hex   `json:"route,omitempty"`
}

type ArmyOrder struct {
	Scope
	CommandID string      `json:"command_id"`
	Revision  int64       `json:"expected_revision"`
	Order     ArmyCommand `json:"order"`
}

type ArmyReceipt struct {
	CommandID string   `json:"command_id"`
	View      ArmyView `json:"view"`
}

func (c *Client) Army(ctx context.Context, scope Scope) (ArmyView, error) {
	var view ArmyView
	err := c.call(ctx, http.MethodPost, "/v1/army", scope, &view)
	return view, err
}

func (c *Client) OrderArmy(ctx context.Context, order ArmyOrder) (ArmyReceipt, error) {
	var result ArmyReceipt
	err := c.call(ctx, http.MethodPost, "/v1/army/order", order, &result)
	return result, err
}
