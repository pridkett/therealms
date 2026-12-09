package world

import (
	"context"
	"net/http"
	"net/url"
	"time"
)

// OperatorStatus reports committed state through the private worker socket.
// Session IDs, controller grants and board credentials are excluded.
type OperatorStatus struct {
	Status
	Calendar          Calendar            `json:"calendar"`
	MovementRules     MovementRules       `json:"movement_rules"`
	NextMovementRules *MovementRules      `json:"next_movement_rules,omitempty"`
	DailyMovement     int                 `json:"daily_movement_units"`
	DefaultRulerLimit *int64              `json:"default_ruler_limit"`
	RulerOverrides    int64               `json:"ruler_overrides"`
	PendingCampaign   int64               `json:"pending_campaign_effects"`
	OverdueCampaign   int64               `json:"overdue_campaign_effects"`
	NextCampaign      *time.Time          `json:"next_campaign_effect,omitempty"`
	Controllers       []ControllerInfo    `json:"active_controllers"`
	ContentPacks      []ContentPackStatus `json:"content_packs"`
	Mail              MailDiagnostics     `json:"mail"`
}

type ContentPackStatus struct {
	Namespace string `json:"namespace,omitempty"`
	Version   string `json:"version,omitempty"`
	Rules     string `json:"rules,omitempty"`
	Error     string `json:"error,omitempty"`
}

type ControllerInfo struct {
	RulerID   string    `json:"ruler_id"`
	RulerName string    `json:"ruler_name"`
	BoardDay  string    `json:"board_day"`
	StartedAt time.Time `json:"started_at"`
}

func (c *Client) OperatorStatus(ctx context.Context, worldID string) (OperatorStatus, error) {
	var status OperatorStatus
	query := url.Values{"world_id": {worldID}}.Encode()
	err := c.call(ctx, http.MethodGet, "/v1/admin/status?"+query, nil, &status)
	return status, err
}
