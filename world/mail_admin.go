package world

import (
	"context"
	"net/http"
	"net/url"
	"time"

	"github.com/pridkett/doorgames-common/doormail"
)

type MailDiagnostics struct {
	Binding       doormail.Binding `json:"binding"`
	CheckedAt     *time.Time       `json:"checked_at,omitempty"`
	OldestPending *time.Time       `json:"oldest_pending,omitempty"`
	LastAck       *time.Time       `json:"last_ack,omitempty"`
	Pending       int              `json:"pending"`
	Failed        int              `json:"failed"`
	Message       string           `json:"message"`
}

type MailAdminRequest struct {
	WorldID string `json:"world_id"`
}

type MailTestRequest struct {
	MailAdminRequest
	RecipientID int64  `json:"recipient_id"`
	RequestID   string `json:"request_id"`
}

func (c *Client) MailDiagnostics(ctx context.Context, worldID string) (MailDiagnostics, error) {
	var reply MailDiagnostics
	query := url.Values{"world_id": {worldID}}.Encode()
	err := c.call(ctx, http.MethodGet, "/v1/admin/mail?"+query, nil, &reply)
	return reply, err
}

func (c *Client) CheckMail(ctx context.Context, worldID string) (MailDiagnostics, error) {
	var reply MailDiagnostics
	err := c.call(ctx, http.MethodPost, "/v1/admin/mail/check", MailAdminRequest{WorldID: worldID}, &reply)
	return reply, err
}

func (c *Client) RetryMail(ctx context.Context, worldID string) (MailDiagnostics, error) {
	var reply MailDiagnostics
	err := c.call(ctx, http.MethodPost, "/v1/admin/mail/retry", MailAdminRequest{WorldID: worldID}, &reply)
	return reply, err
}

func (c *Client) SendTestMail(ctx context.Context, req MailTestRequest) (doormail.Receipt, error) {
	var reply doormail.Receipt
	err := c.call(ctx, http.MethodPost, "/v1/admin/mail/test", req, &reply)
	return reply, err
}
