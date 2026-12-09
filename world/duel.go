package world

import (
	"context"
	"net/http"

	"github.com/pridkett/therealms/internal/expedition"
)

const DuelSite = "duel-yard"

type DuelTerms struct {
	Consequential bool `json:"consequential"`
	Wager         int  `json:"wager"`
}

type DuelStatus string

const (
	DuelOffered  DuelStatus = "offered"
	DuelDeclined DuelStatus = "declined"
	DuelLapsed   DuelStatus = "lapsed"
	DuelLive     DuelStatus = "live"
	DuelFinished DuelStatus = "finished"
)

type DuelProfile struct {
	Ruler  PublicRuler `json:"ruler"`
	Heroes []string    `json:"heroes"`
}

type Duel struct {
	ID       string         `json:"id"`
	Revision int64          `json:"revision"`
	Status   DuelStatus     `json:"status"`
	Terms    DuelTerms      `json:"terms"`
	Parties  [2]DuelProfile `json:"parties"`
	Location string         `json:"location"`
	Scene    *WestgateScene `json:"scene,omitempty"`
	Recap    *DuelRecap     `json:"recap,omitempty"`
}

type DuelRecap struct {
	Winner     string     `json:"winner,omitempty"`
	Reason     string     `json:"reason"`
	PurseDelta int        `json:"purse_delta"`
	Restored   bool       `json:"restored"`
	Company    []DuelHero `json:"company"`
}

type DuelHero struct {
	Name      string `json:"name"`
	Before    int    `json:"before_hp"`
	AtBell    int    `json:"end_of_bout_hp"`
	After     int    `json:"after_hp"`
	MaxHP     int    `json:"max_hp"`
	Condition string `json:"condition"`
}

type DuelList struct {
	Candidates []PublicRuler `json:"candidates"`
	Duels      []Duel        `json:"duels"`
}

type DuelQuery struct {
	Scope
	ID string `json:"duel_id"`
}

type DuelCommand struct {
	DuelQuery
	CommandID string              `json:"command_id"`
	Revision  int64               `json:"expected_revision,omitempty"`
	Action    string              `json:"action"`
	Target    string              `json:"opponent_ruler_id,omitempty"`
	Terms     DuelTerms           `json:"terms"`
	Order     *expedition.Command `json:"order,omitempty"`
}

type DuelReceipt struct {
	CommandID string             `json:"command_id"`
	Duel      Duel               `json:"duel"`
	Events    []expedition.Event `json:"events,omitempty"`
}

type DuelPreview struct {
	DuelQuery
	Revision int64            `json:"expected_revision"`
	At       expedition.Point `json:"at"`
}

func (c *Client) Duels(ctx context.Context, scope Scope) (DuelList, error) {
	var view DuelList
	err := c.call(ctx, http.MethodPost, "/v1/duels/list", scope, &view)
	return view, err
}

func (c *Client) Duel(ctx context.Context, req DuelQuery) (Duel, error) {
	var view Duel
	err := c.call(ctx, http.MethodPost, "/v1/duels/show", req, &view)
	return view, err
}

func (c *Client) OrderDuel(ctx context.Context, req DuelCommand) (DuelReceipt, error) {
	var reply DuelReceipt
	err := c.call(ctx, http.MethodPost, "/v1/duels/order", req, &reply)
	return reply, err
}

func (c *Client) PreviewDuel(ctx context.Context, req DuelPreview) (expedition.MovePreview, error) {
	var reply expedition.MovePreview
	err := c.call(ctx, http.MethodPost, "/v1/duels/preview", req, &reply)
	return reply, err
}

func (c *Client) PreviewDuelSpell(ctx context.Context, req DuelPreview) (expedition.SpellPreview, error) {
	var reply expedition.SpellPreview
	err := c.call(ctx, http.MethodPost, "/v1/duels/preview-spell", req, &reply)
	return reply, err
}
