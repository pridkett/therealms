package worker

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

const signaturePackMigration = `
	CREATE TABLE signature_packs (
		world_id TEXT NOT NULL REFERENCES world(id),
		version TEXT NOT NULL,
		source BLOB NOT NULL,
		PRIMARY KEY (world_id, version)
	) STRICT;
	CREATE TABLE signature_pack_active (
		world_id TEXT PRIMARY KEY REFERENCES world(id),
		version TEXT NOT NULL
	) STRICT;
`

// activeSignaturePack is the pack new signature encounters start from.
// Encounters already underway keep the site they were started with.
func activeSignaturePack(ctx context.Context, tx *sql.Tx, worldID string) (expedition.SignaturePack, error) {
	var source []byte
	err := tx.QueryRowContext(ctx, `SELECT p.source FROM signature_pack_active a
		JOIN signature_packs p ON p.world_id=a.world_id AND p.version=a.version WHERE a.world_id=?`, worldID).Scan(&source)
	if errors.Is(err, sql.ErrNoRows) {
		return expedition.BuiltinSignatures()
	}
	if err != nil {
		return expedition.SignaturePack{}, err
	}
	return expedition.LoadSignaturePack(source)
}

func (s *store) installSignaturePack(ctx context.Context, req world.SignaturePackInstall) (world.SignaturePackVersion, error) {
	if req.WorldID != s.worldID {
		return world.SignaturePackVersion{}, errWorld
	}
	pack, err := expedition.LoadSignaturePack(req.Source)
	if err != nil {
		return world.SignaturePackVersion{}, fmt.Errorf("%w: %v", expedition.ErrIllegal, err)
	}
	canonical, err := json.Marshal(pack)
	if err != nil {
		return world.SignaturePackVersion{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return world.SignaturePackVersion{}, err
	}
	defer tx.Rollback()
	region, err := loadRegion(ctx, tx, s.worldID)
	if err != nil {
		return world.SignaturePackVersion{}, err
	}
	for _, site := range pack.RescueSites() {
		at := travel.Hex{Q: site.Hex[0], R: site.Hex[1]}
		if !region.At(at).Passable {
			return world.SignaturePackVersion{}, fmt.Errorf("%w: %s sits on impassable ground at %v in this world",
				expedition.ErrIllegal, site.ID, site.Hex)
		}
	}
	var existing []byte
	if builtin, err := expedition.BuiltinSignatures(); err != nil {
		return world.SignaturePackVersion{}, err
	} else if builtin.Version == pack.Version {
		existing, _ = json.Marshal(builtin)
	}
	var original []byte
	err = tx.QueryRowContext(ctx, `SELECT source FROM signature_packs WHERE world_id=? AND version=?`, s.worldID, pack.Version).Scan(&original)
	if err == nil {
		old, loadErr := expedition.LoadSignaturePack(original)
		if loadErr != nil {
			return world.SignaturePackVersion{}, loadErr
		}
		existing, _ = json.Marshal(old)
	} else if !errors.Is(err, sql.ErrNoRows) {
		return world.SignaturePackVersion{}, err
	}
	// A version names one set of words for good, so a saved report can
	// always say where its text came from.
	if existing != nil && !bytes.Equal(existing, canonical) {
		return world.SignaturePackVersion{}, fmt.Errorf("%w: signature pack version %s already identifies different content; raise the version",
			expedition.ErrIllegal, pack.Version)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO signature_packs(world_id, version, source) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`,
		s.worldID, pack.Version, req.Source); err != nil {
		return world.SignaturePackVersion{}, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO signature_pack_active(world_id, version) VALUES (?, ?)
		ON CONFLICT(world_id) DO UPDATE SET version=excluded.version`, s.worldID, pack.Version); err != nil {
		return world.SignaturePackVersion{}, err
	}
	return world.SignaturePackVersion{Version: pack.Version}, tx.Commit()
}

func (s *store) signatureSites(ctx context.Context, req world.Scope) ([]expedition.SignatureSite, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := s.resolveSession(ctx, tx, &req, true); err != nil {
		return nil, err
	}
	pack, err := activeSignaturePack(ctx, tx, req.WorldID)
	if err != nil {
		return nil, err
	}
	return pack.RescueSites(), tx.Commit()
}
