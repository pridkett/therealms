package worker

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/pridkett/doorgames-common/doormail"
	"github.com/pridkett/therealms/internal/realmsmail"
	"github.com/pridkett/therealms/world"
)

// mailRoutes belongs to the worker's private local socket. Afterbaud's player
// MCP gateway forwards to /mcp and cannot call the local administration routes.
func (s *store) mailRoutes(mux *http.ServeMux, mail *realmsmail.Store) {
	mux.HandleFunc("POST /v1/messages/entry", func(w http.ResponseWriter, r *http.Request) {
		var account world.MailAccount
		if err := decode(w, r, &account); err != nil {
			writeResponse(w, nil, err)
			return
		}
		if account.OwnerID != world.BBSOwnerID(account.BoardID, account.PlayerID) {
			writeResponse(w, nil, errOwner)
			return
		}
		reply, err := mail.Entry(r.Context(), account)
		writeMailResponse(w, reply, err)
	})
	addMailRoute(mux, "POST /v1/messages/preferences", func(ctx context.Context, scope world.Scope) (world.MailPreferences, error) {
		return mailScope(ctx, s, scope, false, func(tx *sql.Tx, scope world.Scope) (world.MailPreferences, error) {
			return mail.PreferencesTx(ctx, tx, scope)
		})
	})
	addMailRoute(mux, "POST /v1/messages/set-copies", func(ctx context.Context, req world.MailCopyRequest) (world.MailPreferences, error) {
		return mailScope(ctx, s, req.Scope, true, func(tx *sql.Tx, scope world.Scope) (world.MailPreferences, error) {
			return mail.SetCopiesTx(ctx, tx, scope, req.Enabled)
		})
	})
	addMailRoute(mux, "POST /v1/messages/list", func(ctx context.Context, req world.MailListRequest) (world.MailPage, error) {
		return mailScope(ctx, s, req.Scope, false, func(tx *sql.Tx, scope world.Scope) (world.MailPage, error) {
			req.Scope = scope
			return mail.ListTx(ctx, tx, req)
		})
	})
	addMailRoute(mux, "POST /v1/messages/read", func(ctx context.Context, req world.MailReadRequest) (world.MailNotice, error) {
		return mailScope(ctx, s, req.Scope, false, func(tx *sql.Tx, scope world.Scope) (world.MailNotice, error) {
			req.Scope = scope
			return mail.ReadTx(ctx, tx, req)
		})
	})
	mux.HandleFunc("GET /v1/admin/mail", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("world_id") != s.worldID {
			writeResponse(w, nil, errWorld)
			return
		}
		reply, err := mail.Diagnostics(r.Context())
		writeMailResponse(w, reply, err)
	})
	addMailRoute(mux, "POST /v1/admin/mail/check", func(ctx context.Context, req world.MailAdminRequest) (world.MailDiagnostics, error) {
		if req.WorldID != s.worldID {
			return world.MailDiagnostics{}, errWorld
		}
		return mail.Check(ctx)
	})
	addMailRoute(mux, "POST /v1/admin/mail/retry", func(ctx context.Context, req world.MailAdminRequest) (world.MailDiagnostics, error) {
		if req.WorldID != s.worldID {
			return world.MailDiagnostics{}, errWorld
		}
		return mail.Retry(ctx)
	})
	addMailRoute(mux, "POST /v1/admin/mail/test", func(ctx context.Context, req world.MailTestRequest) (doormail.Receipt, error) {
		if req.WorldID != s.worldID {
			return doormail.Receipt{}, errWorld
		}
		return mail.SendTest(ctx, req)
	})
}

func addMailRoute[Input, Output any](mux *http.ServeMux, pattern string, handler func(context.Context, Input) (Output, error)) {
	mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		var req Input
		if err := decode(w, r, &req); err != nil {
			writeResponse(w, nil, err)
			return
		}
		reply, err := handler(r.Context(), req)
		writeMailResponse(w, reply, err)
	})
}

func mailScope[T any](ctx context.Context, s *store, scope world.Scope, active bool, f func(*sql.Tx, world.Scope) (T, error)) (T, error) {
	var zero T
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return zero, err
	}
	defer tx.Rollback()
	if err := s.resolveSession(ctx, tx, &scope, active); err != nil {
		return zero, err
	}
	value, err := f(tx, scope)
	if err != nil {
		return zero, err
	}
	return value, tx.Commit()
}

func writeMailResponse(w http.ResponseWriter, reply any, err error) {
	switch {
	case errors.Is(err, realmsmail.ErrInvalid), errors.Is(err, doormail.ErrInvalid):
		writeResponse(w, nil, errInput)
	case errors.Is(err, realmsmail.ErrWrongBoard):
		writeResponse(w, nil, errOwner)
	case errors.Is(err, realmsmail.ErrConflict), errors.Is(err, doormail.ErrConflict):
		writeResponse(w, nil, errCommandID)
	case errors.Is(err, realmsmail.ErrNotFound), errors.Is(err, doormail.ErrRecipient):
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(world.RemoteError{Code: "mail_not_found", Message: "Mail or recipient unavailable."})
	case errors.Is(err, doormail.ErrUnavailable), errors.Is(err, doormail.ErrUnauthenticated), errors.Is(err, doormail.ErrSenderUnavailable):
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(world.RemoteError{Code: "mail_unavailable", Message: err.Error()})
	default:
		writeResponse(w, reply, err)
	}
}
