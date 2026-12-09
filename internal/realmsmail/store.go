package realmsmail

import (
	"context"
	"database/sql"
	"encoding/json"
	"log/slog"
	"os"
	"time"

	"github.com/pridkett/doorgames-common/doormail"
)

const serviceContextEnv = "RENEGADE_SERVICE_CONTEXT_JSON"

type transport interface {
	Binding(context.Context) (doormail.Binding, error)
	Send(context.Context, doormail.Notice) (doormail.Receipt, error)
}

type Store struct {
	db        *sql.DB
	worldID   string
	now       func() time.Time
	boardHint doormail.Binding
	transport transport
	wake      chan struct{}
}

// Open configures the worker's view of the board and its process-only mail
// grant. A missing service leaves the private in-game inbox available.
func Open(db *sql.DB, worldID string, now func() time.Time) (*Store, func()) {
	var hint doormail.Binding
	if raw := os.Getenv(serviceContextEnv); raw != "" {
		if err := json.Unmarshal([]byte(raw), &hint); err != nil {
			slog.Warn("invalid board mail service context", "world", worldID)
			hint = doormail.Binding{}
		}
	}
	socket, credential := os.Getenv("RENEGADE_MAIL_SOCKET"), os.Getenv("RENEGADE_MAIL_CREDENTIAL")
	if socket == "" && credential == "" {
		return newStore(db, worldID, now, hint, nil), func() {}
	}
	client, err := doormail.OpenUnix(socket, credential)
	if err != nil {
		slog.Warn("invalid board mail service configuration", "world", worldID)
		return newStore(db, worldID, now, hint, nil), func() {}
	}
	return newStore(db, worldID, now, hint, client), client.Close
}

func newStore(db *sql.DB, worldID string, now func() time.Time, hint doormail.Binding, transport transport) *Store {
	if now == nil {
		now = time.Now
	}
	return &Store{db: db, worldID: worldID, now: now, boardHint: hint, transport: transport, wake: make(chan struct{}, 1)}
}
