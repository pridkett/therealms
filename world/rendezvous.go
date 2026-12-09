package world

import (
	"context"
	"net/http"
	"time"

	"github.com/pridkett/therealms/internal/travel"
)

type Invitation struct {
	ID        string      `json:"id"`
	Leader    PublicRuler `json:"leader"`
	Guest     PublicRuler `json:"guest"`
	Meeting   travel.Hex  `json:"meeting"`
	Objective string      `json:"objective"`
	Terms     string      `json:"terms"`
	Expiry    time.Time   `json:"expires_at"`
	Status    string      `json:"status"`
	Revision  int64       `json:"revision"`
}

type PartySignal struct {
	Author PublicRuler `json:"author"`
	Kind   string      `json:"kind"`
	Text   string      `json:"text,omitempty"`
	At     travel.Hex  `json:"at"`
}

type RendezvousState struct {
	Self        string        `json:"self_ruler_id"`
	Invitations []Invitation  `json:"invitations"`
	Leader      string        `json:"following,omitempty"`
	LeaderName  string        `json:"leader_name,omitempty"`
	Followers   []PublicRuler `json:"followers"`
	Locked      bool          `json:"roster_locked"`
	Signals     []PartySignal `json:"signals"`
}

type RendezvousCommand struct {
	Scope
	CommandID  string `json:"command_id"`
	Action     string `json:"action"`
	Invitation string `json:"invitation_id,omitempty"`
	Revision   int64  `json:"expected_revision,omitempty"`
	Target     string `json:"target_ruler_id,omitempty"`
	Objective  string `json:"objective,omitempty"`
	Terms      string `json:"terms,omitempty"`
	Minutes    int    `json:"expiry_minutes,omitempty"`
	Text       string `json:"text,omitempty"`
}

type RendezvousReceipt struct {
	CommandID string          `json:"command_id"`
	State     RendezvousState `json:"state"`
}

func (c *Client) Rendezvous(ctx context.Context, scope Scope) (RendezvousState, error) {
	var out RendezvousState
	err := c.call(ctx, http.MethodPost, "/v1/rendezvous/state", scope, &out)
	return out, err
}

func (c *Client) OrderRendezvous(ctx context.Context, command RendezvousCommand) (RendezvousReceipt, error) {
	var out RendezvousReceipt
	err := c.call(ctx, http.MethodPost, "/v1/rendezvous/order", command, &out)
	return out, err
}
