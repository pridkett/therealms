package worker

import (
	"context"
	"database/sql"
	"errors"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/internal/realmsmail"
	"github.com/pridkett/therealms/world"
)

func (s *store) registerMailTools(server *doormcp.Server, mail *realmsmail.Store) {
	doormcp.AddTool(server, "get_mail_preferences", "Read the BBS copy preference shared by your rulers.", false,
		func(ctx context.Context, caller doormcp.Caller, in mcpSessionInput) (world.MailPreferences, error) {
			scope := mcpScope(caller, in.Session)
			reply, err := mailScope(ctx, s, scope, false, func(tx *sql.Tx, scope world.Scope) (world.MailPreferences, error) {
				return mail.PreferencesTx(ctx, tx, scope)
			})
			return reply, mailToolError(err)
		})
	doormcp.AddTool(server, "set_mail_preferences", "Choose whether new notices are copied to your Renegade mailbox.", true,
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
	doormcp.AddTool(server, "read_inbox", "List private notices and the account welcome for your ruler.", false,
		func(ctx context.Context, caller doormcp.Caller, in struct {
			mcpSessionInput
			Before int64 `json:"before,omitempty" jsonschema:"Cursor returned by the previous page"`
			Limit  int   `json:"limit,omitempty"`
		}) (world.MailPage, error) {
			scope := mcpScope(caller, in.Session)
			reply, err := mailScope(ctx, s, scope, false, func(tx *sql.Tx, scope world.Scope) (world.MailPage, error) {
				return mail.ListTx(ctx, tx, world.MailListRequest{Scope: scope, Before: in.Before, Limit: in.Limit})
			})
			return reply, mailToolError(err)
		})
	doormcp.AddTool(server, "read_message", "Open and mark one of your private notices as read.", false,
		func(ctx context.Context, caller doormcp.Caller, in struct {
			mcpSessionInput
			Number int64 `json:"number" jsonschema:"Message number from read_inbox"`
		}) (world.MailNotice, error) {
			scope := mcpScope(caller, in.Session)
			reply, err := mailScope(ctx, s, scope, false, func(tx *sql.Tx, scope world.Scope) (world.MailNotice, error) {
				return mail.ReadTx(ctx, tx, world.MailReadRequest{Scope: scope, Number: in.Number})
			})
			return reply, mailToolError(err)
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
