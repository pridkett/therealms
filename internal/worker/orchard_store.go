package worker

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

const orchardMigration = `
	CREATE TABLE orchard_packs (
		world_id TEXT NOT NULL REFERENCES world(id),
		version TEXT NOT NULL,
		source BLOB NOT NULL,
		PRIMARY KEY (world_id, version)
	) STRICT;
	CREATE TABLE orchard_site (
		world_id TEXT PRIMARY KEY REFERENCES world(id),
		active_version TEXT NOT NULL DEFAULT '',
		harvest_ruler TEXT NOT NULL DEFAULT '',
		salvage_holder TEXT NOT NULL DEFAULT ''
	) STRICT;
	CREATE TABLE orchard_encounters (
		world_id TEXT NOT NULL,
		ruler_id TEXT NOT NULL,
		revision INTEGER NOT NULL CHECK (revision > 0),
		state BLOB NOT NULL,
		recent_events BLOB NOT NULL,
		PRIMARY KEY (world_id, ruler_id),
		FOREIGN KEY (world_id, ruler_id) REFERENCES rulers(world_id, ruler_id)
	) STRICT;
`

type orchardSiteState struct {
	activeVersion, harvestRuler, salvageHolder string
}

func readOrchardSite(ctx context.Context, tx *sql.Tx, worldID string) (orchardSiteState, error) {
	var site orchardSiteState
	err := tx.QueryRowContext(ctx, `SELECT active_version, harvest_ruler, salvage_holder FROM orchard_site WHERE world_id=?`, worldID).
		Scan(&site.activeVersion, &site.harvestRuler, &site.salvageHolder)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return site, err
}

func readOrchardPack(ctx context.Context, tx *sql.Tx, worldID, version string) (expedition.OrchardPack, error) {
	if version == "" {
		return expedition.BuiltinOrchard()
	}
	var source []byte
	err := tx.QueryRowContext(ctx, `SELECT source FROM orchard_packs WHERE world_id=? AND version=?`, worldID, version).Scan(&source)
	if err != nil {
		return expedition.OrchardPack{}, err
	}
	return expedition.LoadOrchardPack(source)
}

func (s *store) installOrchardPack(ctx context.Context, req world.OrchardPackInstall) (world.OrchardPackVersion, error) {
	if req.WorldID != s.worldID {
		return world.OrchardPackVersion{}, errWorld
	}
	pack, err := expedition.LoadOrchardPack(req.Source)
	if err != nil {
		return world.OrchardPackVersion{}, fmt.Errorf("%w: %v", expedition.ErrIllegal, err)
	}
	builtin, err := expedition.BuiltinOrchard()
	if err != nil {
		return world.OrchardPackVersion{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return world.OrchardPackVersion{}, err
	}
	defer tx.Rollback()
	version := pack.Manifest.Version
	canonical, err := json.Marshal(pack)
	if err != nil {
		return world.OrchardPackVersion{}, err
	}
	var existing []byte
	if version == builtin.Manifest.Version {
		existing, err = json.Marshal(builtin)
	} else {
		var original []byte
		err = tx.QueryRowContext(ctx, `SELECT source FROM orchard_packs WHERE world_id=? AND version=?`, s.worldID, version).Scan(&original)
		if err == nil {
			old, loadErr := expedition.LoadOrchardPack(original)
			if loadErr != nil {
				return world.OrchardPackVersion{}, loadErr
			}
			existing, err = json.Marshal(old)
		}
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return world.OrchardPackVersion{}, err
	}
	if existing != nil && !bytes.Equal(existing, canonical) {
		return world.OrchardPackVersion{}, fmt.Errorf("%w: orchard version %s already identifies different content", expedition.ErrIllegal, version)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO orchard_packs(world_id, version, source) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`,
		s.worldID, version, req.Source); err != nil {
		return world.OrchardPackVersion{}, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO orchard_site(world_id, active_version) VALUES (?, ?)
		ON CONFLICT(world_id) DO UPDATE SET active_version=excluded.active_version`, s.worldID, version)
	if err != nil {
		return world.OrchardPackVersion{}, err
	}
	return world.OrchardPackVersion{Namespace: pack.Manifest.Namespace, Version: version}, tx.Commit()
}

type savedOrchard struct {
	revision int64
	state    expedition.State
	recent   []expedition.Event
}

func loadOrchard(ctx context.Context, tx *sql.Tx, scope world.Scope) (savedOrchard, error) {
	var current savedOrchard
	var raw, recent []byte
	err := tx.QueryRowContext(ctx, `SELECT revision, state, recent_events FROM orchard_encounters WHERE world_id=? AND ruler_id=?`,
		scope.WorldID, scope.RulerID).Scan(&current.revision, &raw, &recent)
	if errors.Is(err, sql.ErrNoRows) {
		return current, nil
	}
	if err != nil {
		return savedOrchard{}, err
	}
	if err := json.Unmarshal(raw, &current.state); err != nil {
		return savedOrchard{}, err
	}
	if current.state.Orchard == nil {
		return savedOrchard{}, errors.New("saved Orchard encounter has no pinned bundle")
	}
	if len(current.state.Orchard.Pack.Manifest.Scripts) > 0 {
		// Compiled programs are transient. Rebuild them from the immutable
		// installed version while keeping the saved layout and encounter flags.
		pack, err := readOrchardPack(ctx, tx, scope.WorldID, current.state.PackVersion)
		if err != nil {
			return savedOrchard{}, err
		}
		current.state.Orchard.Pack.Manifest = pack.Manifest
	}
	if err := json.Unmarshal(recent, &current.recent); err != nil {
		return savedOrchard{}, err
	}
	if current.state.Result == nil {
		site, err := readOrchardSite(ctx, tx, scope.WorldID)
		if err != nil {
			return savedOrchard{}, err
		}
		current.state.LockerOpened = current.state.LockerOpened || site.salvageHolder != ""
	}
	return current, nil
}

func (o savedOrchard) save(ctx context.Context, tx *sql.Tx, scope world.Scope) error {
	raw, err := json.Marshal(o.state)
	if err != nil {
		return err
	}
	recent, err := json.Marshal(o.recent)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO orchard_encounters(world_id,ruler_id,revision,state,recent_events) VALUES (?,?,?,?,?)
		ON CONFLICT(world_id,ruler_id) DO UPDATE SET revision=excluded.revision,state=excluded.state,recent_events=excluded.recent_events`,
		scope.WorldID, scope.RulerID, o.revision, raw, recent)
	return err
}
