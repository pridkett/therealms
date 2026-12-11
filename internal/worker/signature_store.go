package worker

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

const signatureMigration = `
	CREATE TABLE signature_encounters (
		world_id TEXT NOT NULL,
		ruler_id TEXT NOT NULL,
		site TEXT NOT NULL,
		revision INTEGER NOT NULL CHECK (revision > 0),
		state BLOB NOT NULL,
		recent BLOB NOT NULL,
		PRIMARY KEY (world_id, ruler_id, site),
		FOREIGN KEY (world_id, ruler_id) REFERENCES rulers(world_id, ruler_id)
	) STRICT;
	CREATE TABLE signature_observations (
		world_id TEXT NOT NULL,
		ruler_id TEXT NOT NULL,
		site TEXT NOT NULL,
		revision INTEGER NOT NULL CHECK (revision > 0),
		events BLOB NOT NULL,
		PRIMARY KEY (world_id, ruler_id, site, revision),
		FOREIGN KEY (world_id, ruler_id, site) REFERENCES signature_encounters(world_id, ruler_id, site)
	) STRICT;
`

type savedSignature struct {
	site     expedition.SignatureSite
	pack     expedition.SignaturePack // the active pack, for a new start
	revision int64
	state    expedition.State
	recent   []expedition.Event
}

func loadSignature(ctx context.Context, tx *sql.Tx, scope world.Scope, site string) (savedSignature, error) {
	pack, err := activeSignaturePack(ctx, tx, scope.WorldID)
	if err != nil {
		return savedSignature{}, err
	}
	// A site a newer pack dropped can still be resumed or reported on.
	definition, listed := pack.Site(site)
	if !listed && !expedition.ValidSignatureID(site) {
		return savedSignature{}, errInput
	}
	current := savedSignature{site: definition, pack: pack}
	var state, recent []byte
	err = tx.QueryRowContext(ctx, `SELECT revision, state, recent FROM signature_encounters WHERE world_id=? AND ruler_id=? AND site=?`,
		scope.WorldID, scope.RulerID, site).Scan(&current.revision, &state, &recent)
	if errors.Is(err, sql.ErrNoRows) {
		if !listed {
			return savedSignature{}, errInput
		}
		return current, nil
	}
	if err != nil {
		return savedSignature{}, err
	}
	if err := json.Unmarshal(state, &current.state); err != nil {
		return savedSignature{}, err
	}
	if current.state.Signature == nil || current.state.Signature.Site != site || current.state.PackNamespace != expedition.SignatureNamespace {
		return savedSignature{}, fmt.Errorf("saved encounter %s@%s is unavailable", site, current.state.PackVersion)
	}
	if !listed {
		current.site = current.state.SignatureSite()
	}
	if err := json.Unmarshal(recent, &current.recent); err != nil {
		return savedSignature{}, err
	}
	return current, nil
}

func (current savedSignature) save(ctx context.Context, tx *sql.Tx, scope world.Scope, events []expedition.Event) error {
	raw, err := json.Marshal(current.state)
	if err != nil {
		return err
	}
	recent, err := json.Marshal(current.recent)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO signature_encounters(world_id,ruler_id,site,revision,state,recent) VALUES (?,?,?,?,?,?)
		ON CONFLICT(world_id,ruler_id,site) DO UPDATE SET revision=excluded.revision,state=excluded.state,recent=excluded.recent`,
		scope.WorldID, scope.RulerID, current.site.ID, current.revision, raw, recent)
	if err != nil || len(events) == 0 {
		return err
	}
	payload, err := json.Marshal(events)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO signature_observations(world_id,ruler_id,site,revision,events) VALUES (?,?,?,?,?)`,
		scope.WorldID, scope.RulerID, current.site.ID, current.revision, payload)
	return err
}

func (current savedSignature) projection(remaining int) world.WestgateScene {
	if current.revision == 0 {
		return world.WestgateScene{Site: current.site.ID, Title: current.site.Name, Objective: current.site.Objective, Remaining: remaining}
	}
	out := projectEncounter(current.state, current.revision, remaining, current.recent)
	out.Title, out.Objective = current.state.SignatureName(), current.state.SignatureObjective()
	out.Look, out.Outdoors = current.state.SignatureLook()
	return out
}
