package worker

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/binary"
	"errors"
	"slices"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/internal/travel"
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

const wildernessExposureMigration = `
	ALTER TABLE frontier_ambushes ADD COLUMN exposure INTEGER NOT NULL DEFAULT 0;
	ALTER TABLE frontier_ambushes ADD COLUMN encountered INTEGER NOT NULL DEFAULT 1;
`

const ambushExposureLimit = 4

func wildernessExposure(tile frontier.Tile) int {
	if !tile.Passable || tile.Road || tile.Landmark != "" || hexDistance(travel.Home, tile.At) <= 6 {
		return 0
	}
	switch tile.Terrain {
	case "woods", "hills", "wetland":
		if hexDistance(travel.Home, tile.At) > 10 {
			return ambushExposureLimit
		}
		return 2
	default:
		return 1
	}
}

func hexDistance(a, b travel.Hex) int {
	q, r := a.Q-b.Q, a.R-b.R
	return max(q, -q, r, -r, q+r, -q-r)
}

func (s *store) arrivalAmbush(ctx context.Context, tx *sql.Tx, scope world.Scope, tile frontier.Tile,
	view *world.TravelView) (*world.WestgateScene, error) {
	risk := wildernessExposure(tile)
	if risk == 0 {
		return nil, nil
	}
	settlements, err := occupiedSettlements(ctx, tx, scope.WorldID)
	if err != nil {
		return nil, err
	}
	for _, at := range settlements {
		if hexDistance(at, tile.At) <= 1 {
			return nil, nil
		}
	}
	var exposure int
	var encountered bool
	err = tx.QueryRowContext(ctx, `SELECT exposure, encountered FROM frontier_ambushes
		WHERE world_id=? AND ruler_id=? AND board_day=?`, scope.WorldID, scope.RulerID, scope.BoardDay).
		Scan(&exposure, &encountered)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if encountered {
		return nil, nil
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
	exposure += risk
	var seed [8]byte
	if _, err := rand.Read(seed[:]); err != nil {
		return nil, err
	}
	encountered = exposure >= ambushExposureLimit || int(seed[0]&3) < risk
	if _, err := tx.ExecContext(ctx, `INSERT INTO frontier_ambushes(world_id,ruler_id,board_day,exposure,encountered)
		VALUES (?,?,?,?,?) ON CONFLICT(world_id,ruler_id) DO UPDATE SET
		board_day=excluded.board_day, exposure=excluded.exposure, encountered=excluded.encountered`,
		scope.WorldID, scope.RulerID, scope.BoardDay, exposure, encountered); err != nil || !encountered {
		return nil, err
	}
	current, err := loadSignature(ctx, tx, scope, expedition.AmbushSite)
	if err != nil {
		return nil, err
	}
	current.state, err = expedition.NewSignatureFrom(current.pack, expedition.AmbushSite, expedition.SignatureNorth,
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
