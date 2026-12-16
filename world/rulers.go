package world

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"strconv"
	"time"
)

// BBSOwnerID preserves the identifier used by the original movement pilot.
// The board and stable account number identify the owner independently of names.
func BBSOwnerID(boardID string, playerID int64) string {
	key := boardID + ":" + strconv.FormatInt(playerID, 10)
	return fmt.Sprintf("bbs:%x", sha256.Sum256([]byte(key)))
}

type OwnerRef struct {
	WorldID string `json:"world_id"`
	OwnerID string `json:"owner_id"`
}

type Ruler struct {
	ID       string        `json:"id"`
	Name     string        `json:"name"`
	Occupied bool          `json:"occupied"`
	Preview  *RulerPreview `json:"preview,omitempty"`
}

// RulerPreview summarizes a saved field company for its account's picker.
type RulerPreview struct {
	Settlement *RulerSettlement `json:"settlement,omitempty"`
	HeroLevels []int            `json:"hero_levels"`
	Exiled     bool             `json:"exiled,omitempty"`
}

type RulerSettlement struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Output string `json:"output"`
}

type RulerQuery struct {
	OwnerRef
	After          string `json:"after,omitempty"`
	Limit          int    `json:"limit,omitempty"`
	IncludePreview bool   `json:"include_preview,omitempty"`
}

type RulerPage struct {
	Rulers                []Ruler        `json:"rulers"`
	Next                  string         `json:"next,omitempty"`
	Activity              *RealmActivity `json:"activity,omitempty"`
	CreationBlockedReason string         `json:"creation_blocked_reason,omitempty" jsonschema:"If present, why this account cannot add a new ruler in this world"`
}

// RealmActivity summarizes only the requesting account's play in this world.
type RealmActivity struct {
	Controller    string    `json:"controller,omitempty"`
	LastConnected time.Time `json:"last_connected,omitzero"`
	PlayedToday   bool      `json:"played_today,omitempty"`
	Overland      bool      `json:"overland,omitempty"`
	Interior      string    `json:"interior,omitempty"`
	Interrupted   bool      `json:"interrupted,omitempty"`
}

const (
	TerminalController = "terminal"
	MCPController      = "mcp"
)

type CreateRuler struct {
	OwnerRef
	RequestID string `json:"request_id"`
	Name      string `json:"name"`
}

type RulerLimit struct {
	OwnerRef
	// A nil limit means unlimited. The owner is omitted for the world default.
	Limit *int64 `json:"limit"`
	// Inherit clears an account override so it follows the world default.
	Inherit bool `json:"inherit,omitempty"`
}

func (c *Client) ListRulers(ctx context.Context, query RulerQuery) (RulerPage, error) {
	var page RulerPage
	err := c.call(ctx, http.MethodPost, "/v1/rulers/list", query, &page)
	return page, err
}

func (c *Client) CreateRuler(ctx context.Context, request CreateRuler) (Ruler, error) {
	var ruler Ruler
	err := c.call(ctx, http.MethodPost, "/v1/rulers/create", request, &ruler)
	return ruler, err
}

// SetRulerLimit is for the operator on the worker's private Unix socket.
func (c *Client) SetRulerLimit(ctx context.Context, limit RulerLimit) error {
	var result struct{}
	return c.call(ctx, http.MethodPost, "/v1/admin/ruler-limit", limit, &result)
}
