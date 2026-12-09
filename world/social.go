package world

import (
	"context"
	"net/http"
)

type PublicRuler struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type PublicProfile struct {
	Ruler        PublicRuler   `json:"ruler"`
	Deeds        []PublicDeed  `json:"deeds"`
	Endorsements []Endorsement `json:"endorsements"`
}

type PublicDeed struct {
	ID       string `json:"id"`
	BoardDay string `json:"board_day"`
	Text     string `json:"text"`
}

type Endorsement struct {
	Author   PublicRuler `json:"author"`
	BoardDay string      `json:"board_day"`
	Text     string      `json:"text"`
}

type PactStatus string

const (
	PactOffered  PactStatus = "offered"
	PactActive   PactStatus = "active"
	PactDeclined PactStatus = "declined"
	PactEnded    PactStatus = "ended"
)

type Pact struct {
	ID        string      `json:"id"`
	Revision  int64       `json:"revision"`
	Proposer  PublicRuler `json:"proposer"`
	Recipient PublicRuler `json:"recipient"`
	Chest     bool        `json:"shared_chest"`
	Status    PactStatus  `json:"status"`
}

type ContactsQuery struct {
	Scope
	Name string `json:"name,omitempty"`
}

type Contacts struct {
	Self   string        `json:"self_ruler_id"`
	Rulers []PublicRuler `json:"rulers"`
	Pacts  []Pact        `json:"pacts"`
}

type RulerQueryScope struct {
	Scope
	Target string `json:"target_ruler_id"`
}

type PactCommand struct {
	Scope
	CommandID string `json:"command_id"`
	Action    string `json:"action"`
	Target    string `json:"target_ruler_id,omitempty"`
	PactID    string `json:"pact_id,omitempty"`
	Revision  int64  `json:"expected_revision,omitempty"`
	Chest     bool   `json:"shared_chest,omitempty"`
	Text      string `json:"text,omitempty"`
}

type PactReceipt struct {
	CommandID   string       `json:"command_id"`
	Pact        *Pact        `json:"pact,omitempty"`
	Endorsement *Endorsement `json:"endorsement,omitempty"`
}

type FacilityAccess struct {
	Host    PublicRuler `json:"host"`
	Present bool        `json:"at_town"`
	Temple  bool        `json:"temple"`
	Guild   bool        `json:"guild"`
	Chest   bool        `json:"shared_chest"`
}

func (c *Client) Contacts(ctx context.Context, query ContactsQuery) (Contacts, error) {
	var out Contacts
	err := c.call(ctx, http.MethodPost, "/v1/social/contacts", query, &out)
	return out, err
}

func (c *Client) RulerProfile(ctx context.Context, query RulerQueryScope) (PublicProfile, error) {
	var out PublicProfile
	err := c.call(ctx, http.MethodPost, "/v1/social/profile", query, &out)
	return out, err
}

func (c *Client) OrderPact(ctx context.Context, command PactCommand) (PactReceipt, error) {
	var out PactReceipt
	err := c.call(ctx, http.MethodPost, "/v1/social/order", command, &out)
	return out, err
}

func (c *Client) AlliedAccess(ctx context.Context, query RulerQueryScope) (FacilityAccess, error) {
	var out FacilityAccess
	err := c.call(ctx, http.MethodPost, "/v1/social/facilities", query, &out)
	return out, err
}
