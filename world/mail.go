package world

import (
	"context"
	"net/http"
	"time"
)

// MailAccount is the Afterbaud owner identity established by a trusted adapter.
type MailAccount struct {
	WorldID  string `json:"world_id"`
	OwnerID  string `json:"owner_id"`
	BoardID  string `json:"board_id"`
	PlayerID int64  `json:"player_id"`
}

// MailEntryOptions carry board identity and an optional first-entry choice.
type MailEntryOptions struct {
	BoardID   string `json:"board_id"`
	PlayerID  int64  `json:"player_id"`
	CopyToBBS *bool  `json:"copy_to_bbs,omitempty"`
}

type MailPreferences struct {
	InGameOnly         bool `json:"in_game_only,omitempty"`
	FirstEntryRequired bool `json:"first_entry_required"`
	CopyToBBS          bool `json:"copy_to_bbs"`
}

type MailCopyState string

const (
	InGameOnly    MailCopyState = "in_game_only"
	CopyPending   MailCopyState = "bbs_copy_pending"
	CopyDelivered MailCopyState = "bbs_copy_delivered"
)

type MailNotice struct {
	Number     int64         `json:"number"`
	Sender     string        `json:"sender"`
	Subject    string        `json:"subject"`
	Body       string        `json:"body,omitempty"`
	Format     string        `json:"format"`
	ReceivedAt time.Time     `json:"received_at"`
	Unread     bool          `json:"unread"`
	FirstRead  bool          `json:"first_read,omitempty"` // This read command marked the notice read.
	CopyState  MailCopyState `json:"copy_state"`
}

type MailPage struct {
	Notices    []MailNotice `json:"notices"`
	Unread     int          `json:"unread"`
	NextBefore int64        `json:"next_before,omitempty"`
}

type MailListRequest struct {
	Scope
	Before int64 `json:"before,omitempty"`
	Limit  int   `json:"limit,omitempty"`
}

type MailReadRequest struct {
	Scope
	Number int64 `json:"number"`
}

type MailCopyRequest struct {
	Scope
	Enabled bool `json:"enabled"`
}

func (c *Client) MailEntry(ctx context.Context, account MailAccount) (MailPreferences, error) {
	var reply MailPreferences
	err := c.call(ctx, http.MethodPost, "/v1/messages/entry", account, &reply)
	return reply, err
}

func (c *Client) MailPreferences(ctx context.Context, scope Scope) (MailPreferences, error) {
	var reply MailPreferences
	err := c.call(ctx, http.MethodPost, "/v1/messages/preferences", scope, &reply)
	return reply, err
}

func (c *Client) SetMailCopies(ctx context.Context, scope Scope, enabled bool) (MailPreferences, error) {
	var reply MailPreferences
	err := c.call(ctx, http.MethodPost, "/v1/messages/set-copies", MailCopyRequest{Scope: scope, Enabled: enabled}, &reply)
	return reply, err
}

func (c *Client) ListMail(ctx context.Context, scope Scope, before int64, limit int) (MailPage, error) {
	var reply MailPage
	err := c.call(ctx, http.MethodPost, "/v1/messages/list", MailListRequest{Scope: scope, Before: before, Limit: limit}, &reply)
	return reply, err
}

func (c *Client) ReadMail(ctx context.Context, scope Scope, number int64) (MailNotice, error) {
	var reply MailNotice
	err := c.call(ctx, http.MethodPost, "/v1/messages/read", MailReadRequest{Scope: scope, Number: number}, &reply)
	return reply, err
}
