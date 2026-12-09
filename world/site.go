package world

import (
	"context"
	"net/http"
	"time"

	"github.com/pridkett/therealms/internal/expedition"
)

type SiteProperty struct {
	ID        string `json:"id"`
	Item      string `json:"item_definition"`
	Holder    string `json:"holder"`
	Cycle     int64  `json:"cycle"`
	Recovered bool   `json:"recovered"`
}

type WestgateMissionClaim struct {
	Cycle        int64              `json:"site_cycle"`
	BoardDay     string             `json:"board_day"`
	LeadRulerID  string             `json:"lead_ruler_id"`
	FirstFreight bool               `json:"first_freight"`
	Awards       []expedition.Award `json:"awards"`
}

type WestgateSiteStatus struct {
	ID           string                 `json:"id"`
	Cycle        int64                  `json:"cycle"`
	Revision     int64                  `json:"revision"`
	LastAction   *time.Time             `json:"last_action,omitempty"`
	ResetAfter   *time.Time             `json:"reset_after,omitempty"`
	PinFreed     bool                   `json:"pin_freed"`
	CrossingOpen bool                   `json:"crossing_open"`
	LockerOpened bool                   `json:"locker_opened"`
	FreightReady bool                   `json:"freight_ready"`
	Property     []SiteProperty         `json:"property"`
	Claims       []WestgateMissionClaim `json:"mission_claims"`
}

func (c *Client) WestgateSiteStatus(ctx context.Context, scope Scope) (WestgateSiteStatus, error) {
	var status WestgateSiteStatus
	err := c.call(ctx, http.MethodPost, "/v1/westgate/site", scope, &status)
	return status, err
}

type DungeonSettings struct {
	WorldID  string `json:"world_id"`
	IdleDays int    `json:"idle_days"`
}

func (c *Client) SetDungeonIdle(ctx context.Context, config DungeonSettings) (DungeonSettings, error) {
	var changed DungeonSettings
	err := c.call(ctx, http.MethodPost, "/v1/admin/dungeon", config, &changed)
	return changed, err
}
