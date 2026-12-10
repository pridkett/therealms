package worker

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/binary"
	"slices"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/world"
)

const frontierAmbushMigration = `
	CREATE TABLE frontier_ambushes (
		world_id TEXT NOT NULL,
		ruler_id TEXT NOT NULL,
		board_day TEXT NOT NULL,
		PRIMARY KEY (world_id, ruler_id),
		FOREIGN KEY (world_id, ruler_id) REFERENCES rulers(world_id, ruler_id)
	) STRICT;`

func (s *store) arrivalAmbush(ctx context.Context, tx *sql.Tx, scope world.Scope, tile frontier.Tile,
	view *world.TravelView) (*world.WestgateScene, error) {
	// The opening Westgate valley and established routes offer a safe approach
	// to the authored expeditions. Deep woods and hills can interrupt travel.
	q, r := tile.At.Q, tile.At.R
	if tile.Road || tile.Landmark != "" || view.Settlement != nil || (tile.Terrain != "woods" && tile.Terrain != "hills") ||
		max(q, -q, r, -r, q+r, -q-r) <= 5 {
		return nil, nil
	}
	var alreadyMet bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM frontier_ambushes WHERE world_id=? AND ruler_id=? AND board_day=?)`,
		scope.WorldID, scope.RulerID, scope.BoardDay).Scan(&alreadyMet)
	if err != nil || alreadyMet {
		return nil, err
	}
	followers, err := travelFollowers(ctx, tx, scope.WorldID, scope.RulerID)
	if err != nil || len(followers) > 0 {
		return nil, err
	}
	company, err := founder.Load(ctx, tx, founderRuler(scope))
	if err != nil {
		return nil, err
	}
	if !company.Confirmed || !slices.ContainsFunc(company.Heroes, func(hero founder.Hero) bool {
		return founder.Injury(hero.HP, hero.Stabilized, hero.Destroyed) == founder.Conscious
	}) {
		return nil, nil
	}
	current, err := loadSignature(ctx, tx, scope, expedition.AmbushSite)
	if err != nil {
		return nil, err
	}
	var seed [8]byte
	rand.Read(seed[:])
	current.state, err = expedition.NewSignature(expedition.AmbushSite, expedition.SignatureNorth,
		company.Heroes, 0, binary.LittleEndian.Uint64(seed[:]))
	if err != nil {
		return nil, err
	}
	current.state.ArtRevision, err = activeArtRevision(ctx, tx, scope.WorldID)
	if err != nil {
		return nil, err
	}
	current.revision++
	current.recent = []expedition.Event{{Kind: "roadside_ambush", Text: current.site.Arrival}}
	if err := current.save(ctx, tx, scope, current.recent); err != nil {
		return nil, err
	}
	if err := saveCompanyConsequences(ctx, tx, scope, expedition.State{}, current.state); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO frontier_ambushes(world_id,ruler_id,board_day) VALUES (?,?,?)
		ON CONFLICT(world_id,ruler_id) DO UPDATE SET board_day=excluded.board_day`, scope.WorldID, scope.RulerID, scope.BoardDay); err != nil {
		return nil, err
	}
	// This interior belongs to the step already saved in this transaction.
	if _, err := tx.ExecContext(ctx, `UPDATE travel_locations SET interior=? WHERE world_id=? AND ruler_id=?`,
		expedition.AmbushSite, scope.WorldID, scope.RulerID); err != nil {
		return nil, err
	}
	view.Location.Interior = expedition.AmbushSite
	view.Neighbors, view.ThresholdCost = nil, 0
	scene := current.projection(view.Remaining)
	return &scene, nil
}
