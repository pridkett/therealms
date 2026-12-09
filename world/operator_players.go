package world

import (
	"context"
	"net/http"
	"net/url"
	"strconv"

	"github.com/pridkett/therealms/internal/founder"
)

const (
	// Leave room for ordinary gameplay additions even on 32-bit installations.
	MaxOperatorPlayerAmount = 1_000_000_000
	MaxOperatorHeroName     = 32
)

// OperatorPlayerQuery pages rulers in a single world in stable ruler-ID order.
type OperatorPlayerQuery struct {
	WorldID string
	After   string
	Search  string
	Limit   int
}

type OperatorPlayerPage struct {
	Players []OperatorPlayerSummary `json:"players"`
	Next    string                  `json:"next,omitempty"`
}

type OperatorPlayerSummary struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Occupied bool   `json:"occupied"`
}

type OperatorPlayer struct {
	OperatorPlayerSummary
	WorldID           string               `json:"world_id"`
	BoardDay          string               `json:"board_day"`
	RemainingMovement int                  `json:"remaining_movement"`
	MovementRevision  int64                `json:"movement_revision"`
	CompanyGold       int                  `json:"company_gold"`
	CompanyRevision   int64                `json:"company_revision"`
	Town              *OperatorPlayerTown  `json:"town,omitempty"`
	Heroes            []OperatorPlayerHero `json:"heroes"`
}

// OperatorPlayerTown describes the ruler's currently controlled primary seat.
type OperatorPlayerTown struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Gold     int    `json:"gold"`
	Revision int64  `json:"revision"`
}

type OperatorPlayerHero struct {
	ID        string                  `json:"id"`
	Name      string                  `json:"name"`
	Class     string                  `json:"class"`
	Level     int                     `json:"level"`
	HP        int                     `json:"hp"`
	MaxHP     int                     `json:"max_hp"`
	Destroyed bool                    `json:"destroyed,omitempty"`
	Condition founder.Condition       `json:"condition,omitempty"`
	Reserve   bool                    `json:"reserve,omitempty"`
	Visual    *founder.VisualIdentity `json:"visual,omitempty"`
}

// OperatorPlayerEdit applies the supplied changes together. Each changed
// balance or hero must match the corresponding revision read in the editor.
type OperatorPlayerEdit struct {
	WorldID           string            `json:"world_id"`
	RulerID           string            `json:"ruler_id"`
	BoardDay          string            `json:"board_day,omitempty"`
	MovementRevision  int64             `json:"movement_revision"`
	CompanyRevision   int64             `json:"company_revision"`
	TownID            string            `json:"town_id,omitempty"`
	TownRevision      int64             `json:"town_revision"`
	RemainingMovement *int              `json:"remaining_movement,omitempty"`
	CompanyGold       *int              `json:"company_gold,omitempty"`
	TownGold          *int              `json:"town_gold,omitempty"`
	Hero              *OperatorHeroEdit `json:"hero,omitempty"`
}

type OperatorHeroEdit struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// ListOperatorPlayers reads the selected world on its private worker socket.
func (c *Client) ListOperatorPlayers(ctx context.Context, query OperatorPlayerQuery) (OperatorPlayerPage, error) {
	var page OperatorPlayerPage
	params := url.Values{"world_id": {query.WorldID}, "after": {query.After}, "search": {query.Search}, "limit": {strconv.Itoa(query.Limit)}}
	err := c.call(ctx, http.MethodGet, "/v1/admin/players?"+params.Encode(), nil, &page)
	return page, err
}

func (c *Client) OperatorPlayer(ctx context.Context, worldID, rulerID string) (OperatorPlayer, error) {
	var player OperatorPlayer
	query := url.Values{"world_id": {worldID}, "ruler_id": {rulerID}}.Encode()
	err := c.call(ctx, http.MethodGet, "/v1/admin/player?"+query, nil, &player)
	return player, err
}

func (c *Client) EditOperatorPlayer(ctx context.Context, edit OperatorPlayerEdit) (OperatorPlayer, error) {
	var player OperatorPlayer
	err := c.call(ctx, http.MethodPost, "/v1/admin/player", edit, &player)
	return player, err
}
