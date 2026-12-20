package worker

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/internal/realmsmail"
	"github.com/pridkett/therealms/world"
)

type mcpHeader struct {
	Number  int64  `json:"number"`
	Subject string `json:"subject"`
	Unread  bool   `json:"unread"`
}
type mcpInbox struct {
	Notices    []mcpHeader `json:"notices"`
	Unread     int         `json:"unread"`
	NextBefore int64       `json:"next_before,omitempty"`
}
type mcpNotice struct {
	Number     int64               `json:"number"`
	Sender     string              `json:"sender"`
	Subject    string              `json:"subject"`
	Body       string              `json:"body"`
	ReceivedAt time.Time           `json:"received_at"`
	CopyState  world.MailCopyState `json:"copy_state"`
}

func (s *store) registerMailTools(server *doormcp.Server, mail *realmsmail.Store) {
	doormcp.AddTool(server, "get_mail_preferences", "Read the BBS copy preference shared by your rulers.", false,
		func(ctx context.Context, caller doormcp.Caller, in mcpSessionInput) (world.MailPreferences, error) {
			scope := mcpScope(caller, in.Session)
			reply, err := mailScope(ctx, s, scope, false, func(tx *sql.Tx, scope world.Scope) (world.MailPreferences, error) {
				return mail.PreferencesTx(ctx, tx, scope)
			})
			return reply, mailToolError(err)
		})
	doormcp.AddTool(server, "set_mail_preferences", "Choose whether new notices are copied to your Afterbaud mailbox.", true,
		func(ctx context.Context, caller doormcp.Caller, in struct {
			mcpSessionInput
			CopyToBBS bool `json:"copy_to_bbs"`
		}) (world.MailPreferences, error) {
			scope := mcpScope(caller, in.Session)
			reply, err := mailScope(ctx, s, scope, true, func(tx *sql.Tx, scope world.Scope) (world.MailPreferences, error) {
				return mail.SetCopiesTx(ctx, tx, scope, in.CopyToBBS)
			})
			return reply, mailToolError(err)
		})
	doormcp.AddTool(server, "read_inbox", "List up to five subjects and unread markers. Notice numbers are global and can skip. Use read_message to open a notice.", false,
		func(ctx context.Context, caller doormcp.Caller, in struct {
			mcpSessionInput
			Before int64 `json:"before,omitempty" jsonschema:"Cursor returned by the previous page"`
			Limit  int   `json:"limit,omitempty"`
		}) (mcpInbox, error) {
			scope := mcpScope(caller, in.Session)
			if in.Limit == 0 || in.Limit > realmsmail.InboxPageSize {
				in.Limit = realmsmail.InboxPageSize
			}
			reply, err := mailScope(ctx, s, scope, false, func(tx *sql.Tx, scope world.Scope) (world.MailPage, error) {
				return mail.ListTx(ctx, tx, world.MailListRequest{Scope: scope, Before: in.Before, Limit: in.Limit})
			})
			out := mcpInbox{Notices: []mcpHeader{}, Unread: reply.Unread, NextBefore: reply.NextBefore}
			for _, n := range reply.Notices {
				out.Notices = append(out.Notices, mcpHeader{Number: n.Number, Subject: n.Subject, Unread: n.Unread})
			}
			return out, mailToolError(err)
		})
	doormcp.AddTool(server, "read_message", "Open and mark one of your private notices as read.", true,
		func(ctx context.Context, caller doormcp.Caller, in struct {
			mcpSessionInput
			Number int64 `json:"number" jsonschema:"Message number from read_inbox"`
		}) (mcpNotice, error) {
			scope := mcpScope(caller, in.Session)
			reply, err := mailScope(ctx, s, scope, false, func(tx *sql.Tx, scope world.Scope) (world.MailNotice, error) {
				return mail.ReadTx(ctx, tx, world.MailReadRequest{Scope: scope, Number: in.Number})
			})
			if err != nil {
				return mcpNotice{}, mailToolError(err)
			}
			var body []string
			for _, line := range realmsmail.BodyLines(reply) {
				body = append(body, line.String())
			}
			return mcpNotice{Number: reply.Number, Sender: reply.Sender, Subject: reply.Subject, Body: strings.Join(body, "\n"), ReceivedAt: reply.ReceivedAt.UTC().Truncate(time.Minute), CopyState: reply.CopyState}, nil
		})
}

func mailToolError(err error) error {
	switch {
	case errors.Is(err, realmsmail.ErrInvalid), errors.Is(err, realmsmail.ErrNotFound):
		return doormcp.Refuse(err.Error())
	default:
		return mcpGameError(err)
	}
}
