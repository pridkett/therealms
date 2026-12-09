package worker

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	"github.com/pridkett/therealms/internal/content"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

const contentMigration = `
	CREATE TABLE westgate_content_packs (
		world_id TEXT NOT NULL REFERENCES world(id), version TEXT NOT NULL,
		definition BLOB NOT NULL, PRIMARY KEY (world_id, version)
	) STRICT;
	CREATE TABLE westgate_content_active (
		world_id TEXT NOT NULL PRIMARY KEY, version TEXT NOT NULL,
		FOREIGN KEY (world_id, version) REFERENCES westgate_content_packs(world_id, version)
	) STRICT;
`

var (
	errContentInvalid = errors.New("invalid encounter pack")
	errContentVersion = errors.New("encounter pack version already has a different definition")
	validatedPacks    struct {
		sync.Mutex
		byContent map[[sha256.Size]byte]content.Pack
	}
)

// Cache a few validated definitions by their actual bytes. Two worlds can use
// different packs with the same local version without sharing their rules.
func storedWestgatePack(data []byte) (content.Pack, error) {
	key := sha256.Sum256(data)
	validatedPacks.Lock()
	defer validatedPacks.Unlock()
	if definition, found := validatedPacks.byContent[key]; found {
		return definition, nil
	}
	definition, err := expedition.ValidateContent(data)
	if err != nil {
		return content.Pack{}, err
	}
	if len(validatedPacks.byContent) >= 16 {
		for old := range validatedPacks.byContent {
			delete(validatedPacks.byContent, old)
			break
		}
	}
	if validatedPacks.byContent == nil {
		validatedPacks.byContent = make(map[[sha256.Size]byte]content.Pack)
	}
	validatedPacks.byContent[key] = definition
	return definition, nil
}

func activeWestgatePack(ctx context.Context, tx *sql.Tx, worldID string) ([]content.Pack, error) {
	var data []byte
	err := tx.QueryRowContext(ctx, `SELECT p.definition FROM westgate_content_active a
		JOIN westgate_content_packs p USING (world_id, version) WHERE a.world_id = ?`, worldID).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	pack, err := storedWestgatePack(data)
	if err != nil {
		return nil, err
	}
	return []content.Pack{pack}, nil
}

func bindWestgateContent(ctx context.Context, tx *sql.Tx, worldID string, state expedition.State) (expedition.State, error) {
	if expedition.IsBuiltinContent(state.PackNamespace, state.PackVersion) {
		return state, nil
	}
	var data []byte
	if err := tx.QueryRowContext(ctx, `SELECT definition FROM westgate_content_packs WHERE world_id = ? AND version = ?`,
		worldID, state.PackVersion).Scan(&data); err != nil {
		return state, fmt.Errorf("load saved encounter pack %s@%s: %w", state.PackNamespace, state.PackVersion, err)
	}
	pack, err := storedWestgatePack(data)
	if err != nil {
		return state, err
	}
	return state.WithContent(pack)
}

func contentInfo(pack content.Pack) world.ContentPackInfo {
	return world.ContentPackInfo{Namespace: pack.Namespace, Version: pack.Version, Rules: pack.Rules}
}

func (s *store) contentStatus(ctx context.Context) (world.ContentPackInfo, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return world.ContentPackInfo{}, err
	}
	defer tx.Rollback()
	active, err := activeWestgatePack(ctx, tx, s.worldID)
	if err != nil {
		return world.ContentPackInfo{}, err
	}
	if len(active) > 0 {
		return contentInfo(active[0]), tx.Commit()
	}
	return builtinContentInfo(), tx.Commit()
}

func builtinContentInfo() world.ContentPackInfo {
	return world.ContentPackInfo{Namespace: expedition.WestgateNamespace, Version: expedition.BuiltinWestgatePack,
		Rules: expedition.WestgateRulesVersion}
}

func (s *store) installContent(ctx context.Context, req world.InstallContentRequest) (world.ContentPackInfo, error) {
	if req.WorldID != s.worldID {
		return world.ContentPackInfo{}, errWorld
	}
	pack, err := expedition.ValidateContent(req.Pack)
	if err != nil {
		return world.ContentPackInfo{}, fmt.Errorf("%w: %v", errContentInvalid, err)
	}
	if expedition.IsBuiltinContent(pack.Namespace, pack.Version) {
		return world.ContentPackInfo{}, fmt.Errorf("%w: %s@%s is shipped by the game", errContentVersion, pack.Namespace, pack.Version)
	}
	data, err := json.Marshal(pack)
	if err != nil {
		return world.ContentPackInfo{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return world.ContentPackInfo{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO westgate_content_packs(world_id, version, definition) VALUES (?, ?, ?)
		ON CONFLICT DO NOTHING`, s.worldID, pack.Version, data); err != nil {
		return world.ContentPackInfo{}, err
	}
	var pinned []byte
	if err := tx.QueryRowContext(ctx, `SELECT definition FROM westgate_content_packs WHERE world_id = ? AND version = ?`,
		s.worldID, pack.Version).Scan(&pinned); err != nil {
		return world.ContentPackInfo{}, err
	}
	if !bytes.Equal(data, pinned) {
		return world.ContentPackInfo{}, fmt.Errorf("%w: %s@%s", errContentVersion, pack.Namespace, pack.Version)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO westgate_content_active(world_id, version) VALUES (?, ?)
		ON CONFLICT (world_id) DO UPDATE SET version = excluded.version`, s.worldID, pack.Version); err != nil {
		return world.ContentPackInfo{}, err
	}
	return contentInfo(pack), tx.Commit()
}

func (s *store) useBuiltinContent(ctx context.Context) (world.ContentPackInfo, error) {
	_, err := s.db.ExecContext(ctx, `DELETE FROM westgate_content_active WHERE world_id = ?`, s.worldID)
	return builtinContentInfo(), err
}
