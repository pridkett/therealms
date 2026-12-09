package world

import (
	"context"
	"net/http"
	"time"
)

type ReliefOrder struct {
	Scope
	CommandID string `json:"command_id"`
	Ruler     string `json:"relief_ruler_id,omitempty"`
}

type ReliefCommander struct {
	Ruler *PublicRuler `json:"ruler,omitempty"`
}

type ReconnectDeadline struct {
	RulerID string `json:"ruler_id"`
	Seconds int64  `json:"seconds_remaining"`
}

type BattleDeadlines struct {
	Reconnect       []ReconnectDeadline `json:"reconnect,omitempty"`
	DecisionBy      *time.Time          `json:"decision_by,omitempty"`
	DecisionSeconds int64               `json:"decision_seconds_remaining,omitempty"`
	Warn            bool                `json:"decision_warning,omitempty"`
	ActingFor       string              `json:"acting_for,omitempty"`
}

func (c *Client) BattleRelief(ctx context.Context, scope Scope) (ReliefCommander, error) {
	var out ReliefCommander
	err := c.call(ctx, http.MethodPost, "/v1/westgate/relief", scope, &out)
	return out, err
}

func (c *Client) SetBattleRelief(ctx context.Context, order ReliefOrder) (ReliefCommander, error) {
	var out ReliefCommander
	err := c.call(ctx, http.MethodPost, "/v1/westgate/set-relief", order, &out)
	return out, err
}
