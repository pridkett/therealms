package realmsmail

import (
	"database/sql"
	"encoding/json"
	"log/slog"
	"os"
	"time"

	"github.com/pridkett/doorgames-common/doormail"
)

const serviceContextEnv = "AFTERBAUD_SERVICE_CONTEXT_JSON"

type Store struct {
	db        *sql.DB
	worldID   string
	now       func() time.Time
	boardHint doormail.Binding
	localOnly bool
	transport doormail.Transport
	wake      chan struct{}
}

// Open configures the worker's view of the board and its process-only mail
// grant. A missing service leaves the private in-game inbox available.
func Open(db *sql.DB, worldID string, now func() time.Time) (*Store, func()) {
	var hint doormail.Binding
	raw, ok := os.LookupEnv(serviceContextEnv)
	if !ok {
		raw = os.Getenv("RENEGADE_SERVICE_CONTEXT_JSON")
	}
	if raw != "" {
		if err := json.Unmarshal([]byte(raw), &hint); err != nil {
			slog.Warn("invalid board mail service context", "world", worldID)
			hint = doormail.Binding{}
		}
	}
	client, err := doormail.OpenEnvironment()
	if err != nil {
		slog.Warn("invalid board mail service configuration", "world", worldID)
		return newStore(db, worldID, now, hint, nil), func() {}
	}
	if client == nil {
		return newStore(db, worldID, now, hint, nil), func() {}
	}
	return newStore(db, worldID, now, hint, client), client.Close
}

// OpenLocal keeps in-game mail available without borrowing the host world's
// installation-specific BBS sender.
func OpenLocal(db *sql.DB, worldID string, now func() time.Time) *Store {
	s := newStore(db, worldID, now, doormail.Binding{State: doormail.Disabled}, nil)
	s.localOnly = true
	return s
}

func newStore(db *sql.DB, worldID string, now func() time.Time, hint doormail.Binding, transport doormail.Transport) *Store {
	if now == nil {
		now = time.Now
	}
	return &Store{db: db, worldID: worldID, now: now, boardHint: hint, transport: transport, wake: make(chan struct{}, 1)}
}
