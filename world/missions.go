package world

import (
	"context"
	"net/http"

	"github.com/pridkett/therealms/internal/missions"
	"github.com/pridkett/therealms/internal/travel"
)

const (
	MissionAvailable    = "available"
	MissionPursued      = "pursued"
	MissionInProgress   = "in_progress"
	MissionLead         = "exploration_lead"
	MissionTacticalLead = "tactical_lead"
	MissionDiscovered   = "discovered"
	MissionCompleted    = "completed"
)

type MissionBoard struct {
	Offers []MissionEntry  `json:"offers"`
	Recent []MissionRecord `json:"recent"`
}

type MissionEntry struct {
	missions.Offer
	Status   string `json:"status"`
	Distance int    `json:"distance"`
}

type MissionRecord struct {
	Title  string     `json:"title"`
	At     travel.Hex `json:"at"`
	Status string     `json:"status"`
	Cycle  int64      `json:"site_cycle,omitempty"`
}

type MissionPursuit struct {
	Scope
	CommandID string `json:"command_id"`
	OfferID   string `json:"offer_id"`
}

func (c *Client) MissionBoard(ctx context.Context, scope Scope) (MissionBoard, error) {
	var board MissionBoard
	err := c.call(ctx, http.MethodPost, "/v1/missions/board", scope, &board)
	return board, err
}

func (c *Client) PursueMission(ctx context.Context, req MissionPursuit) (MissionEntry, error) {
	var entry MissionEntry
	err := c.call(ctx, http.MethodPost, "/v1/missions/pursue", req, &entry)
	return entry, err
}
