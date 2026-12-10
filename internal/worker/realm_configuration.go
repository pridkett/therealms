package worker

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"github.com/pridkett/therealms/world"
)

const realmConfigurationMigration = `
	CREATE TABLE realm_configuration (
		world_id TEXT PRIMARY KEY REFERENCES world(id),
		name TEXT NOT NULL,
		cover TEXT NOT NULL,
		player_limit INTEGER CHECK(player_limit IS NULL OR player_limit >= 0)
	) STRICT;
	CREATE TABLE managed_realms (
		id TEXT PRIMARY KEY,
		directory TEXT NOT NULL UNIQUE,
		name TEXT NOT NULL,
		creation BLOB NOT NULL
	) STRICT;
`

var errRealmFull = errors.New("this world has reached its player limit")

func (s *store) realmProfile(ctx context.Context) (world.RealmProfile, error) {
	profile := world.RealmProfile{ID: s.worldID, Cover: world.DefaultWorldCover}
	err := s.db.QueryRowContext(ctx, "SELECT name, cover FROM realm_configuration WHERE world_id = ?", s.worldID).
		Scan(&profile.Name, &profile.Cover)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return profile, err
}

func (s *store) realmConfiguration(ctx context.Context) (world.RealmConfiguration, error) {
	config := world.RealmConfiguration{
		RealmProfile: world.RealmProfile{ID: s.worldID, Cover: world.DefaultWorldCover},
		ArtPacks:     []world.ArtSkinInfo{builtinArt},
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return config, err
	}
	defer tx.Rollback()
	err = tx.QueryRowContext(ctx, "SELECT name, cover, player_limit FROM realm_configuration WHERE world_id = ?", s.worldID).
		Scan(&config.Name, &config.Cover, &config.PlayerLimit)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return config, err
	}
	if err := tx.QueryRowContext(ctx, "SELECT count(DISTINCT owner_id) FROM rulers WHERE world_id = ? AND ruler_id NOT GLOB 'seat:*'", s.worldID).
		Scan(&config.PlayerCount); err != nil {
		return config, err
	}
	config.ArtRevision, err = activeArtRevision(ctx, tx, s.worldID)
	if err != nil {
		return config, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT revision, namespace, version, asset_count FROM art_revisions
		WHERE world_id = ? ORDER BY namespace, version`, s.worldID)
	if err != nil {
		return config, err
	}
	defer rows.Close()
	for rows.Next() {
		var pack world.ArtSkinInfo
		if err := rows.Scan(&pack.Revision, &pack.Namespace, &pack.Version, &pack.AssetCount); err != nil {
			return config, err
		}
		config.ArtPacks = append(config.ArtPacks, pack)
	}
	if err := rows.Err(); err != nil {
		return config, err
	}
	return config, tx.Commit()
}

func (s *store) updateRealm(ctx context.Context, edit world.UpdateRealm) error {
	if edit.ID != s.worldID {
		return errWorld
	}
	if edit.Settings != nil {
		edit.Settings.Name = strings.TrimSpace(edit.Settings.Name)
		limit := edit.Settings.PlayerLimit
		if !world.ValidRealmName(edit.Settings.Name) || limit != nil && *limit < 0 {
			return errInput
		}
	}
	switch edit.Cover {
	case "", world.DefaultWorldCover, world.RiverWorldCover, world.UplandWorldCover:
	default:
		return errInput
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if edit.Settings != nil || edit.Cover != "" {
		if _, err := tx.ExecContext(ctx, `INSERT INTO realm_configuration (world_id, name, cover)
			VALUES (?, '', ?) ON CONFLICT (world_id) DO NOTHING`, s.worldID, world.DefaultWorldCover); err != nil {
			return err
		}
	}
	if edit.Settings != nil {
		if _, err := tx.ExecContext(ctx, "UPDATE realm_configuration SET name = ?, player_limit = ? WHERE world_id = ?",
			edit.Settings.Name, edit.Settings.PlayerLimit, s.worldID); err != nil {
			return err
		}
	}
	if edit.Cover != "" {
		if _, err := tx.ExecContext(ctx, "UPDATE realm_configuration SET cover = ? WHERE world_id = ?", edit.Cover, s.worldID); err != nil {
			return err
		}
	}
	if edit.ArtRevision == world.BuiltinArtRevision {
		_, err = tx.ExecContext(ctx, "DELETE FROM active_art WHERE world_id = ?", s.worldID)
	} else if edit.ArtRevision != "" {
		result, execErr := tx.ExecContext(ctx, `INSERT INTO active_art (world_id, revision)
			SELECT world_id, revision FROM art_revisions WHERE world_id = ? AND revision = ?
			ON CONFLICT (world_id) DO UPDATE SET revision = excluded.revision`, s.worldID, edit.ArtRevision)
		if execErr != nil {
			return execErr
		}
		if affected, countErr := result.RowsAffected(); countErr != nil {
			return countErr
		} else if affected == 0 {
			return errArtMissing
		}
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}

func checkRealmCapacity(ctx context.Context, tx *sql.Tx, owner world.OwnerRef) error {
	var limit sql.NullInt64
	err := tx.QueryRowContext(ctx, "SELECT player_limit FROM realm_configuration WHERE world_id = ?", owner.WorldID).
		Scan(&limit)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !limit.Valid) {
		return nil
	}
	if err != nil {
		return err
	}
	var count int64
	var existing bool
	err = tx.QueryRowContext(ctx, `SELECT count(DISTINCT owner_id), coalesce(max(owner_id = ?), 0)
		FROM rulers WHERE world_id = ? AND ruler_id NOT GLOB 'seat:*'`, owner.OwnerID, owner.WorldID).Scan(&count, &existing)
	if err != nil {
		return err
	}
	if !existing && count >= limit.Int64 {
		return errRealmFull
	}
	return nil
}

func (s *store) realmConfigurationRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/admin/realm", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("world_id") != s.worldID {
			writeResponse(w, nil, errWorld)
			return
		}
		config, err := s.realmConfiguration(r.Context())
		writeResponse(w, config, err)
	})
	mux.HandleFunc("PATCH /v1/admin/realm", func(w http.ResponseWriter, r *http.Request) {
		var edit world.UpdateRealm
		if err := decode(w, r, &edit); err != nil {
			writeResponse(w, nil, err)
			return
		}
		writeArtResponse(w, struct{}{}, s.updateRealm(r.Context(), edit))
	})
}
