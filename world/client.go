// Package world defines the local API shared by the worker and trusted board adapters.
package world

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"time"
)

// Scope identifies the session established for a verified BBS caller.
// BoardDay is the local calendar date pinned by the world when play begins.
type Scope struct {
	WorldID         string `json:"world_id"`
	OwnerID         string `json:"owner_id"`
	RulerID         string `json:"ruler_id"`
	BoardDay        string `json:"board_day,omitempty"`
	SessionID       string `json:"session_id,omitempty"`
	ControllerGrant string `json:"-"`
}

type Status struct {
	WorldID       string `json:"world_id"`
	SchemaVersion int    `json:"schema_version"`
}

type Snapshot struct {
	Scope
	Revision           int64 `json:"revision"`
	RemainingMovement  int   `json:"remaining_movement"`
	ExpeditionRevision int64 `json:"expedition_revision,omitempty"`
	ExpeditionSeconds  int64 `json:"expedition_seconds,omitempty"`
}

type SpendMovement struct {
	Scope
	CommandID        string `json:"command_id"`
	ExpectedRevision int64  `json:"expected_revision"`
	Amount           int    `json:"amount"`
}

type Outcome string

const (
	Spent                Outcome = "spent"
	RevisionConflict     Outcome = "revision_conflict"
	InsufficientMovement Outcome = "insufficient_movement"
	ExpeditionAdvanced   Outcome = "expedition_advanced"
)

type Receipt struct {
	CommandID   string   `json:"command_id"`
	Outcome     Outcome  `json:"outcome"`
	Snapshot    Snapshot `json:"snapshot"`
	EventCursor int64    `json:"event_cursor,omitempty"`
}

type RemoteError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *RemoteError) Error() string { return e.Message }

type Client struct {
	http   *http.Client
	prefix string
}

// NewClient connects to the installation's private Unix socket.
func NewClient(socketPath string) *Client {
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	return &Client{http: &http.Client{
		Timeout: 10 * time.Second,
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return dialer.DialContext(ctx, "unix", socketPath)
			},
		},
	}}
}

func (c *Client) Close() { c.http.CloseIdleConnections() }

func (c *Client) Status(ctx context.Context, worldID string) (Status, error) {
	var status Status
	query := url.Values{"world_id": {worldID}}.Encode()
	err := c.call(ctx, http.MethodGet, "/v1/status?"+query, nil, &status)
	return status, err
}

func (c *Client) Snapshot(ctx context.Context, scope Scope) (Snapshot, error) {
	var snapshot Snapshot
	err := c.call(ctx, http.MethodPost, "/v1/snapshot", scope, &snapshot)
	return snapshot, err
}

func (c *Client) SpendMovement(ctx context.Context, command SpendMovement) (Receipt, error) {
	var receipt Receipt
	err := c.call(ctx, http.MethodPost, "/v1/commands/spend-movement", command, &receipt)
	return receipt, err
}

func (c *Client) call(ctx context.Context, method, route string, body, reply any) error {
	req, err := c.request(ctx, method, route, body)
	if err != nil {
		return err
	}
	res, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	return decodeResponse(res, reply)
}

func (c *Client) request(ctx context.Context, method, route string, body any) (*http.Request, error) {
	var data bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&data).Encode(body); err != nil {
			return nil, err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://world"+c.prefix+route, &data)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return req, nil
}

func decodeResponse(res *http.Response, reply any) error {
	decoder := json.NewDecoder(res.Body)
	if res.StatusCode != http.StatusOK {
		var remote RemoteError
		if err := decoder.Decode(&remote); err != nil {
			return fmt.Errorf("world worker returned %s: %w", res.Status, err)
		}
		return &remote
	}
	return decoder.Decode(reply)
}
