package world

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// RulerRef identifies a ruler owned by the BBS account verified by an adapter.
type RulerRef struct {
	WorldID         string            `json:"world_id"`
	OwnerID         string            `json:"owner_id"`
	RulerID         string            `json:"ruler_id,omitempty"`
	ControllerGrant string            `json:"-"`
	PresenceLease   bool              `json:"presence_lease,omitempty"`
	MailEntry       *MailEntryOptions `json:"mail_entry,omitempty"`
}

// SessionStart reports the scope and any saved play available on entry.
type SessionStart struct {
	Location         Location `json:"location"`
	PendingEncounter string   `json:"pending_encounter,omitempty"`
	Scope
	Resume *SessionResume `json:"resume,omitempty"`
}

// SessionResume reports the previous terminal's navigation checkpoint for this board day.
type SessionResume struct {
	View        string `json:"view,omitempty"`
	Interrupted bool   `json:"interrupted,omitempty"`
}

const (
	ViewRuler        = "ruler"
	ViewOverland     = "overland"
	ViewAmbushReport = "ambush_report"
)

type SessionExit struct {
	Scope
	Interrupted bool `json:"interrupted,omitempty"`
}

type SessionCheckpoint struct {
	Scope
	View string `json:"view"`
}

type Calendar struct {
	WorldID      string    `json:"world_id"`
	BoardZone    string    `json:"board_zone"`
	BoardReset   string    `json:"board_reset"`
	BoardDay     string    `json:"board_day"`
	LastRollover time.Time `json:"last_rollover"`
	NextRollover time.Time `json:"next_rollover"`
	CampaignTime time.Time `json:"campaign_time"`
	// NextWallRollover is the real-world time of the next configured reset.
	// NextRollover is the same boundary on the campaign clock.
	NextWallRollover time.Time `json:"next_wall_rollover,omitzero"`
}

// CampaignEffect is a future world transition produced by a trusted game rule.
type CampaignEffect struct {
	WorldID     string          `json:"world_id"`
	ID          string          `json:"id"`
	Kind        string          `json:"kind"`
	EffectiveAt time.Time       `json:"effective_at"`
	Arrival     *CaravanArrival `json:"arrival,omitempty"`
	Payload     json.RawMessage `json:"payload,omitempty"`
}

type CaravanArrival struct {
	SiteID       string    `json:"site_id"`
	RulerID      string    `json:"ruler_id"`
	DispatchedAt time.Time `json:"dispatched_at"`
}

type CampaignEvent struct {
	Cursor int64 `json:"cursor"`
	CampaignEffect
}

type AdvanceExpedition struct {
	Scope
	CommandID        string `json:"command_id"`
	ExpectedRevision int64  `json:"expected_revision"`
	Seconds          int64  `json:"seconds"`
}

// StartSession pins the current board day before returning the command scope.
func (c *Client) StartSession(ctx context.Context, ruler RulerRef) (Scope, error) {
	start, err := c.OpenSession(ctx, ruler)
	return start.Scope, err
}

func (c *Client) OpenSession(ctx context.Context, ruler RulerRef) (SessionStart, error) {
	var start SessionStart
	err := c.call(ctx, http.MethodPost, "/v1/sessions/start", ruler, &start)
	return start, err
}

// OpenTerminalSession ties presence to the worker connection. The caller
// closes it after leaving the world.
func (c *Client) OpenTerminalSession(ctx context.Context, ruler RulerRef) (SessionStart, io.Closer, error) {
	ctx, cancel := context.WithCancel(ctx)
	timer := time.AfterFunc(c.http.Timeout, cancel)
	defer timer.Stop()
	req, err := c.request(ctx, http.MethodPost, "/v1/sessions/start?terminal=1", ruler)
	if err != nil {
		cancel()
		return SessionStart{}, nil, err
	}
	client := http.Client{Transport: c.http.Transport}
	res, err := client.Do(req)
	if err != nil {
		cancel()
		return SessionStart{}, nil, err
	}
	connection := terminalPresence{ReadCloser: res.Body, cancel: cancel}
	var start SessionStart
	if err := decodeResponse(res, &start); err != nil {
		_ = connection.Close()
		return SessionStart{}, nil, err
	}
	return start, connection, nil
}

type terminalPresence struct {
	io.ReadCloser
	cancel context.CancelFunc
}

func (p terminalPresence) Close() error {
	p.cancel()
	return p.ReadCloser.Close()
}

func (c *Client) EndSession(ctx context.Context, scope Scope) error {
	return c.LeaveSession(ctx, SessionExit{Scope: scope})
}

func (c *Client) LeaveSession(ctx context.Context, exit SessionExit) error {
	var response struct{}
	return c.call(ctx, http.MethodPost, "/v1/sessions/end", exit, &response)
}

func (c *Client) SaveSessionView(ctx context.Context, checkpoint SessionCheckpoint) error {
	var response struct{}
	return c.call(ctx, http.MethodPost, "/v1/sessions/view", checkpoint, &response)
}

func (c *Client) Calendar(ctx context.Context, worldID string) (Calendar, error) {
	var calendar Calendar
	query := url.Values{"world_id": {worldID}}.Encode()
	err := c.call(ctx, http.MethodGet, "/v1/calendar?"+query, nil, &calendar)
	return calendar, err
}

func (c *Client) ScheduleCampaignEffect(ctx context.Context, effect CampaignEffect) error {
	var response struct{}
	return c.call(ctx, http.MethodPost, "/v1/campaign/schedule", effect, &response)
}

func (c *Client) CampaignEvents(ctx context.Context, worldID string, after int64) ([]CampaignEvent, error) {
	var events []CampaignEvent
	query := url.Values{"world_id": {worldID}, "after": {strconv.FormatInt(after, 10)}}.Encode()
	err := c.call(ctx, http.MethodGet, "/v1/campaign/events?"+query, nil, &events)
	return events, err
}

func (c *Client) AdvanceExpedition(ctx context.Context, command AdvanceExpedition) (Receipt, error) {
	var receipt Receipt
	err := c.call(ctx, http.MethodPost, "/v1/commands/advance-expedition", command, &receipt)
	return receipt, err
}
