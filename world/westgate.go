package world

import (
	"context"
	"net/http"

	"github.com/pridkett/therealms/internal/expedition"
)

type WestgateStart struct {
	Scope
	Site           string              `json:"site,omitempty"`
	CommandID      string              `json:"command_id"`
	Approach       expedition.Approach `json:"approach"`
	PartySize      int                 `json:"party_size"`
	ConfirmedCost  *int                `json:"confirmed_entry_cost,omitempty"`
	TravelRevision *int64              `json:"expected_travel_revision,omitempty"`
	UseCompany     bool                `json:"use_company,omitempty"`
	Explore        bool                `json:"explore,omitempty"`
}

type WestgateOrder struct {
	Scope
	Site         string             `json:"site,omitempty"`
	CommandID    string             `json:"command_id"`
	SiteRevision *int64             `json:"site_revision,omitempty"`
	Revision     int64              `json:"revision"`
	Order        expedition.Command `json:"order"`
}

type WestgatePreview struct {
	Scope
	Site     string           `json:"site,omitempty"`
	Revision int64            `json:"revision"`
	At       expedition.Point `json:"at"`
}

// WestgateScene is the visible projection of the saved encounter. The random
// stream, hidden creatures and pending internal effects stay with the worker.
type WestgateScene struct {
	PortcullisHint  string `json:"portcullis_hint,omitempty"`
	Exploring       bool   `json:"exploring,omitempty"`
	Searching       bool   `json:"searching,omitempty"`
	ExplorationTime int    `json:"exploration_time,omitempty"`
	ReliefCrew      bool   `json:"relief_crew,omitempty"`
	LeverTested     bool   `json:"lever_tested,omitempty"`
	SiteRevision    int64  `json:"site_revision"`
	Site            string `json:"site,omitempty"`
	Title           string `json:"title,omitempty"`
	Objective       string `json:"objective,omitempty"`
	// Goals are what the site asks of the party, with what is done.
	Goals []expedition.Goal `json:"goals,omitempty"`
	// Look and Outdoors tell the screen how to draw a signature room.
	Look             string                   `json:"look,omitempty"`
	Outdoors         bool                     `json:"outdoors,omitempty"`
	ArtRevision      string                   `json:"art_revision,omitempty"`
	PackNamespace    string                   `json:"pack_namespace,omitempty"`
	PackVersion      string                   `json:"pack_version,omitempty"`
	Initiative       []string                 `json:"initiative,omitempty"`
	Participants     []expedition.Participant `json:"participants,omitempty"`
	ActiveController string                   `json:"active_controller,omitempty"`
	BattleDeadlines  *BattleDeadlines         `json:"battle_deadlines,omitempty"`
	Revision         int64                    `json:"revision"`
	Remaining        int                      `json:"remaining_movement"`
	Active           string                   `json:"active"`
	Round            int                      `json:"round"`
	Approach         expedition.Approach      `json:"approach,omitempty"`
	Actors           []expedition.Actor       `json:"actors"`
	Tiles            [][]expedition.Tile      `json:"tiles"`
	BlockedShots     []expedition.BlockedShot `json:"blocked_shots,omitempty"`
	Actions          []expedition.Command     `json:"actions"`
	Threat           *expedition.Threat       `json:"threat,omitempty"`
	Areas            []expedition.SpellArea   `json:"spell_areas,omitempty"`
	PinFreed         bool                     `json:"pin_freed"`
	CrossingOpen     bool                     `json:"crossing_open"`
	LockerOpened     bool                     `json:"locker_opened"`
	Recent           []expedition.Event       `json:"recent"`
	Result           *expedition.Result       `json:"result,omitempty"`
}

type WestgateReceipt struct {
	GoalsUnchanged  bool               `json:"goals_unchanged,omitempty"`
	ThreatUnchanged bool               `json:"threat_unchanged,omitempty"`
	EntryCost       int                `json:"entry_cost_charged,omitempty"`
	Changed         []string           `json:"changed_figures,omitempty"`
	Hidden          []string           `json:"no_longer_visible,omitempty"`
	CommandID       string             `json:"command_id"`
	Scene           WestgateScene      `json:"scene"`
	Events          []expedition.Event `json:"events,omitempty"`
}

func (c *Client) Westgate(ctx context.Context, scope Scope) (WestgateScene, error) {
	var scene WestgateScene
	err := c.call(ctx, http.MethodPost, "/v1/westgate/scene", scope, &scene)
	return scene, err
}

func (c *Client) StartWestgate(ctx context.Context, req WestgateStart) (WestgateReceipt, error) {
	var receipt WestgateReceipt
	err := c.call(ctx, http.MethodPost, "/v1/westgate/start", req, &receipt)
	return receipt, err
}

func (c *Client) OrderWestgate(ctx context.Context, req WestgateOrder) (WestgateReceipt, error) {
	var receipt WestgateReceipt
	err := c.call(ctx, http.MethodPost, "/v1/westgate/order", req, &receipt)
	return receipt, err
}

func (c *Client) PreviewWestgate(ctx context.Context, req WestgatePreview) (expedition.MovePreview, error) {
	var path expedition.MovePreview
	err := c.call(ctx, http.MethodPost, "/v1/westgate/preview", req, &path)
	return path, err
}

func (c *Client) PreviewWestgateSpell(ctx context.Context, req WestgatePreview) (expedition.SpellPreview, error) {
	var preview expedition.SpellPreview
	err := c.call(ctx, http.MethodPost, "/v1/westgate/preview-spell", req, &preview)
	return preview, err
}
