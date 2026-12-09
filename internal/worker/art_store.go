package worker

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/pridkett/therealms/internal/artpack"
	"github.com/pridkett/therealms/world"
)

const artMigration = `
	CREATE TABLE art_revisions (
		world_id TEXT NOT NULL REFERENCES world(id),
		revision TEXT NOT NULL,
		namespace TEXT NOT NULL,
		version TEXT NOT NULL,
		asset_count INTEGER NOT NULL CHECK (asset_count > 0),
		skin BLOB NOT NULL,
		PRIMARY KEY (world_id, revision),
		UNIQUE (world_id, namespace, version)
	) STRICT;
	CREATE TABLE active_art (
		world_id TEXT PRIMARY KEY REFERENCES world(id),
		revision TEXT NOT NULL,
		FOREIGN KEY (world_id, revision) REFERENCES art_revisions(world_id, revision)
	) STRICT;
`

var (
	errArtVersion = errors.New("the art namespace and version are already installed with different contents")
	errArtMissing = errors.New("art revision is unavailable")
)

var builtinArt = world.ArtSkinInfo{Revision: world.BuiltinArtRevision, Namespace: "westgate", Version: "0.0.0"}

func activeArtRevision(ctx context.Context, tx *sql.Tx, worldID string) (string, error) {
	var revision string
	err := tx.QueryRowContext(ctx, `SELECT revision FROM active_art WHERE world_id = ?`, worldID).Scan(&revision)
	if errors.Is(err, sql.ErrNoRows) {
		return builtinArt.Revision, nil
	}
	return revision, err
}

func (s *store) artStatus(ctx context.Context) (world.ArtSkinInfo, error) {
	var info world.ArtSkinInfo
	err := s.db.QueryRowContext(ctx, `
		SELECT a.revision, r.namespace, r.version, r.asset_count FROM active_art a
		JOIN art_revisions r ON a.world_id = r.world_id AND a.revision = r.revision
		WHERE a.world_id = ?`, s.worldID).Scan(&info.Revision, &info.Namespace, &info.Version, &info.AssetCount)
	if errors.Is(err, sql.ErrNoRows) {
		return builtinArt, nil
	}
	return info, err
}

func (s *store) installArt(ctx context.Context, candidate world.ArtSkin) (world.ArtSkinInfo, error) {
	skin, revision, err := artpack.Validate(candidate)
	if err != nil {
		return world.ArtSkinInfo{}, err
	}
	encoded, err := json.Marshal(skin)
	if err != nil {
		return world.ArtSkinInfo{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return world.ArtSkinInfo{}, err
	}
	defer tx.Rollback()
	var existing string
	err = tx.QueryRowContext(ctx, `SELECT revision FROM art_revisions WHERE world_id = ? AND namespace = ? AND version = ?`,
		s.worldID, skin.Namespace, skin.Version).Scan(&existing)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		_, err = tx.ExecContext(ctx, `INSERT INTO art_revisions (world_id, revision, namespace, version, asset_count, skin)
			VALUES (?, ?, ?, ?, ?, ?)`, s.worldID, revision, skin.Namespace, skin.Version, len(skin.Assets), encoded)
	case err == nil && existing != revision:
		return world.ArtSkinInfo{}, errArtVersion
	}
	if err != nil {
		return world.ArtSkinInfo{}, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO active_art (world_id, revision) VALUES (?, ?)
		ON CONFLICT (world_id) DO UPDATE SET revision = excluded.revision`, s.worldID, revision); err != nil {
		return world.ArtSkinInfo{}, err
	}
	if err := tx.Commit(); err != nil {
		return world.ArtSkinInfo{}, err
	}
	return world.ArtSkinInfo{Revision: revision, Namespace: skin.Namespace, Version: skin.Version, AssetCount: len(skin.Assets)}, nil
}

func (s *store) useBuiltinArt(ctx context.Context) (world.ArtSkinInfo, error) {
	_, err := s.db.ExecContext(ctx, `DELETE FROM active_art WHERE world_id = ?`, s.worldID)
	return builtinArt, err
}

func (s *store) artSnapshot(ctx context.Context, revision string) (world.ArtSkinSnapshot, error) {
	if revision == world.BuiltinArtRevision {
		return world.ArtSkinSnapshot{ArtSkinInfo: builtinArt}, nil
	}
	var snapshot world.ArtSkinSnapshot
	var encoded []byte
	snapshot.Revision = revision
	err := s.db.QueryRowContext(ctx, `SELECT namespace, version, asset_count, skin FROM art_revisions
		WHERE world_id = ? AND revision = ?`, s.worldID, revision).
		Scan(&snapshot.Namespace, &snapshot.Version, &snapshot.AssetCount, &encoded)
	if errors.Is(err, sql.ErrNoRows) {
		return world.ArtSkinSnapshot{}, errArtMissing
	}
	if err != nil {
		return world.ArtSkinSnapshot{}, err
	}
	var skin world.ArtSkin
	if err := json.Unmarshal(encoded, &skin); err != nil {
		return world.ArtSkinSnapshot{}, err
	}
	snapshot.Assets = skin.Assets
	return snapshot, nil
}
