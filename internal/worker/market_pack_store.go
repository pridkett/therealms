package worker

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/marketpack"
	"github.com/pridkett/therealms/world"
)

const marketPackMigration = `
	CREATE TABLE market_packs (
		world_id TEXT NOT NULL REFERENCES world(id),
		version TEXT NOT NULL,
		source BLOB NOT NULL,
		PRIMARY KEY (world_id, version)
	) STRICT;
	CREATE TABLE market_pack_active (
		world_id TEXT PRIMARY KEY REFERENCES world(id),
		version TEXT NOT NULL
	) STRICT;
`

// activeMarketPack is the pack whose words the Routes screens and trade
// letters use. A world without an installed pack uses the shipped one.
func activeMarketPack(ctx context.Context, tx *sql.Tx, worldID string) (marketpack.Pack, error) {
	var source []byte
	err := tx.QueryRowContext(ctx, `SELECT p.source FROM market_pack_active a
		JOIN market_packs p ON p.world_id=a.world_id AND p.version=a.version WHERE a.world_id=?`, worldID).Scan(&source)
	if errors.Is(err, sql.ErrNoRows) {
		return marketpack.Builtin()
	}
	if err != nil {
		return marketpack.Pack{}, err
	}
	return marketpack.Load(source)
}

func (s *store) installMarketPack(ctx context.Context, req world.MarketPackInstall) (world.MarketPackVersion, error) {
	if req.WorldID != s.worldID {
		return world.MarketPackVersion{}, errWorld
	}
	pack, err := marketpack.Load(req.Source)
	if err != nil {
		return world.MarketPackVersion{}, fmt.Errorf("%w: %v", expedition.ErrIllegal, err)
	}
	canonical, err := json.Marshal(pack)
	if err != nil {
		return world.MarketPackVersion{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return world.MarketPackVersion{}, err
	}
	defer tx.Rollback()
	var existing []byte
	if builtin, err := marketpack.Builtin(); err != nil {
		return world.MarketPackVersion{}, err
	} else if builtin.Version == pack.Version {
		existing, _ = json.Marshal(builtin)
	}
	var original []byte
	err = tx.QueryRowContext(ctx, `SELECT source FROM market_packs WHERE world_id=? AND version=?`, s.worldID, pack.Version).Scan(&original)
	if err == nil {
		old, loadErr := marketpack.Load(original)
		if loadErr != nil {
			return world.MarketPackVersion{}, loadErr
		}
		existing, _ = json.Marshal(old)
	} else if !errors.Is(err, sql.ErrNoRows) {
		return world.MarketPackVersion{}, err
	}
	// A version names one set of words for good, like the signature packs.
	if existing != nil && !bytes.Equal(existing, canonical) {
		return world.MarketPackVersion{}, fmt.Errorf("%w: market pack version %s already identifies different content; raise the version",
			expedition.ErrIllegal, pack.Version)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO market_packs(world_id, version, source) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`,
		s.worldID, pack.Version, req.Source); err != nil {
		return world.MarketPackVersion{}, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO market_pack_active(world_id, version) VALUES (?, ?)
		ON CONFLICT(world_id) DO UPDATE SET version=excluded.version`, s.worldID, pack.Version); err != nil {
		return world.MarketPackVersion{}, err
	}
	return world.MarketPackVersion{Version: pack.Version}, tx.Commit()
}

func (s *store) marketPackRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/admin/market-pack", func(w http.ResponseWriter, r *http.Request) {
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 128<<10))
		d.DisallowUnknownFields()
		var req world.MarketPackInstall
		var trailing any
		if d.Decode(&req) != nil || !errors.Is(d.Decode(&trailing), io.EOF) {
			writeResponse(w, nil, errInput)
			return
		}
		installed, err := s.installMarketPack(r.Context(), req)
		writeResponse(w, installed, err)
	})
}
