package world

import (
	"context"
	"net/http"
	"time"

	"github.com/pridkett/therealms/internal/siege"
	"github.com/pridkett/therealms/internal/town"
	"github.com/pridkett/therealms/internal/travel"
)

type SiegeProjection struct {
	siege.State
	EarliestAssault time.Time     `json:"earliest_assault,omitempty"`
	Elapsed         time.Duration `json:"elapsed_supplied_time"`
	Grain           int           `json:"army_grain,omitempty"`
	Formations      int           `json:"formation_count,omitempty"`
}
type SiegeTarget struct {
	Origin string      `json:"settlement_origin_id,omitempty"`
	Name   string      `json:"name"`
	Ruler  PublicRuler `json:"ruler"`
	At     travel.Hex  `json:"at"`
	Army   string      `json:"adjacent_army"`
}
type OccupiedTown struct {
	Origin      string     `json:"settlement_origin_id,omitempty"`
	Name        string     `json:"name"`
	At          travel.Hex `json:"at"`
	Controller  string     `json:"controller_id"`
	FormerOwner string     `json:"former_owner_id"`
	ConqueredAt time.Time  `json:"conquered_at"`
	Battle      string     `json:"battle_id"`
	Stores      town.Goods `json:"stores"`
}
type SiegeView struct {
	DefaultDays int               `json:"default_duration_days"`
	Sieges      []SiegeProjection `json:"sieges"`
	Targets     []SiegeTarget     `json:"targets"`
	Conquests   []OccupiedTown    `json:"conquests"`
}
type SiegeCommand struct {
	Origin    string `json:"settlement_origin_id,omitempty"`
	Directive string `json:"directive"`
	ID        string `json:"siege_id,omitempty"`
	Army      string `json:"army_id,omitempty"`
	Target    string `json:"defender_id,omitempty"`
	Heroes    bool   `json:"include_company,omitempty"`
}
type SiegeOrder struct {
	Scope
	CommandID string       `json:"command_id"`
	Order     SiegeCommand `json:"order"`
}
type SiegeReceipt struct {
	CommandID string          `json:"command_id"`
	Siege     SiegeProjection `json:"siege"`
}
type SiegeSettings struct {
	WorldID string `json:"world_id"`
	Days    int    `json:"days"`
}

func (c *Client) Sieges(ctx context.Context, scope Scope) (SiegeView, error) {
	var out SiegeView
	err := c.call(ctx, http.MethodPost, "/v1/sieges", scope, &out)
	return out, err
}
func (c *Client) OrderSiege(ctx context.Context, in SiegeOrder) (SiegeReceipt, error) {
	var out SiegeReceipt
	err := c.call(ctx, http.MethodPost, "/v1/sieges/order", in, &out)
	return out, err
}
func (c *Client) SetSiegeDuration(ctx context.Context, in SiegeSettings) (SiegeSettings, error) {
	var out SiegeSettings
	err := c.call(ctx, http.MethodPost, "/v1/admin/siege", in, &out)
	return out, err
}
