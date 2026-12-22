package worker

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"hash/fnv"
	"slices"
	"strconv"

	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

const frontierMigration = `
	CREATE TABLE frontier_seed (
		world_id TEXT PRIMARY KEY REFERENCES world(id),
		seed TEXT NOT NULL
	) STRICT;
	CREATE TABLE frontier_settlements (
		world_id TEXT NOT NULL,
		ruler_id TEXT NOT NULL,
		q INTEGER NOT NULL,
		r INTEGER NOT NULL,
		PRIMARY KEY(world_id,ruler_id),
		FOREIGN KEY(world_id,ruler_id) REFERENCES rulers(world_id,ruler_id)
	) STRICT;
	CREATE TABLE frontier_known (
		world_id TEXT NOT NULL,
		ruler_id TEXT NOT NULL,
		q INTEGER NOT NULL,
		r INTEGER NOT NULL,
		PRIMARY KEY(world_id,ruler_id,q,r),
		FOREIGN KEY(world_id,ruler_id) REFERENCES rulers(world_id,ruler_id)
	) STRICT;
	INSERT INTO frontier_settlements
	SELECT world_id,ruler_id,0,CASE json_extract(CAST(state AS TEXT),'$.town.id')
		WHEN 'stoneford-rise' THEN 4 ELSE 0 END
	FROM founder_rosters
	WHERE COALESCE(json_extract(CAST(state AS TEXT),'$.town.id'),'') <> '';
`

var errFoundingSurvey = errors.New("the founding survey has changed; choose from the available sites")

func defaultRegion(worldID string) frontier.Region {
	hash := fnv.New64a()
	_, _ = hash.Write([]byte(worldID))
	return frontier.Region{Seed: hash.Sum64()}
}

func (s *store) initializeRegion(ctx context.Context, chosen string) error {
	region := defaultRegion(s.worldID)
	if chosen != "" {
		seed, err := strconv.ParseUint(chosen, 0, 64)
		if err != nil {
			return fmt.Errorf("invalid world seed %q", chosen)
		}
		region.Seed = seed
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	want := strconv.FormatUint(region.Seed, 10)
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO frontier_seed(world_id, seed) VALUES(?,?) ON CONFLICT(world_id) DO NOTHING`,
		s.worldID, want); err != nil {
		return err
	}
	if chosen != "" {
		var found string
		if err := tx.QueryRowContext(ctx, "SELECT seed FROM frontier_seed WHERE world_id=?", s.worldID).Scan(&found); err != nil {
			return err
		}
		if want != found {
			return errors.New("the world already has a different saved region seed")
		}
	}
	return tx.Commit()
}

func loadRegion(ctx context.Context, tx *sql.Tx, worldID string) (frontier.Region, error) {
	var value string
	err := tx.QueryRowContext(ctx, "SELECT seed FROM frontier_seed WHERE world_id=?", worldID).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return defaultRegion(worldID), nil
	}
	if err != nil {
		return frontier.Region{}, err
	}
	seed, err := strconv.ParseUint(value, 10, 64)
	return frontier.Region{Seed: seed}, err
}

func settledAt(ctx context.Context, tx *sql.Tx, scope world.Scope) (travel.Hex, error) {
	origin, err := homeOrigin(ctx, tx, scope.WorldID, scope.RulerID)
	if err != nil {
		return travel.Hex{}, err
	}
	return settlementAtOrigin(ctx, tx, scope.WorldID, origin)
}

func settlementAtOrigin(ctx context.Context, tx *sql.Tx, worldID, origin string) (travel.Hex, error) {
	var home travel.Hex
	err := tx.QueryRowContext(ctx, "SELECT q,r FROM frontier_settlements WHERE world_id=? AND ruler_id=?",
		worldID, origin).Scan(&home.Q, &home.R)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return home, err
}

func foundingOffers(ctx context.Context, tx *sql.Tx, worldID string, region frontier.Region) ([]frontier.Offer, error) {
	occupied, err := occupiedSettlements(ctx, tx, worldID)
	if err != nil {
		return nil, err
	}
	return region.Offers(occupied), nil
}

func surveyedTown(ctx context.Context, tx *sql.Tx, scope world.Scope, townID string) (founder.TownOffer, error) {
	region, err := loadRegion(ctx, tx, scope.WorldID)
	if err != nil {
		return founder.TownOffer{}, err
	}
	offers, err := foundingOffers(ctx, tx, scope.WorldID, region)
	if err != nil {
		return founder.TownOffer{}, err
	}
	for _, offer := range offers {
		if offer.ID == townID {
			_, err := tx.ExecContext(ctx, "INSERT INTO frontier_settlements(world_id,ruler_id,q,r) VALUES(?,?,?,?)",
				scope.WorldID, scope.RulerID, offer.At.Q, offer.At.R)
			if err != nil {
				return founder.TownOffer{}, err
			}
			if err := recordExploration(ctx, tx, scope, offer.At); err != nil {
				return founder.TownOffer{}, err
			}
			return founder.TownOffer{
				ID: offer.ID, Name: offer.Name, Output: offer.Resource,
				Landmark: offer.Terrain, Clue: offer.Lead,
			}, nil
		}
	}
	return founder.TownOffer{}, errFoundingSurvey
}

func recordExploration(ctx context.Context, tx *sql.Tx, scope world.Scope, at travel.Hex) error {
	for _, h := range append(frontier.Neighborhood(at), at) {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO frontier_known(world_id,ruler_id,q,r) VALUES(?,?,?,?) ON CONFLICT DO NOTHING`,
			scope.WorldID, scope.RulerID, h.Q, h.R); err != nil {
			return err
		}
	}
	return nil
}

func (s *store) frontierSurvey(ctx context.Context, scope world.Scope) (world.FrontierSurvey, error) {
	return s.surveyWithin(ctx, scope, nil)
}

func (s *store) surveyWithin(ctx context.Context, scope world.Scope, radius *int) (world.FrontierSurvey, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return world.FrontierSurvey{}, err
	}
	defer tx.Rollback()
	if err := s.resolveSession(ctx, tx, &scope, true); err != nil {
		return world.FrontierSurvey{}, err
	}
	region, err := loadRegion(ctx, tx, scope.WorldID)
	if err != nil {
		return world.FrontierSurvey{}, err
	}
	current, err := loadLocation(ctx, tx, scope)
	if err != nil {
		return world.FrontierSurvey{}, err
	}
	occupied, err := occupiedSettlements(ctx, tx, scope.WorldID)
	if err != nil {
		return world.FrontierSurvey{}, err
	}
	out := world.FrontierSurvey{Sites: region.Offers(occupied), Known: []frontier.Tile{}}
	known := make(map[travel.Hex]bool)
	for _, local := range append(frontier.Neighborhood(current.Hex.At), current.Hex.At) {
		known[local] = true
	}
	rows, err := tx.QueryContext(ctx, "SELECT q,r FROM frontier_known WHERE world_id=? AND ruler_id=?", scope.WorldID, scope.RulerID)
	if err != nil {
		return world.FrontierSurvey{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var at travel.Hex
		if err := rows.Scan(&at.Q, &at.R); err != nil {
			return world.FrontierSurvey{}, err
		}
		known[at] = true
	}
	if err := rows.Err(); err != nil {
		return world.FrontierSurvey{}, err
	}
	rows.Close()
	damage, err := civicTiles(ctx, tx, scope.WorldID)
	if err != nil {
		return world.FrontierSurvey{}, err
	}
	seat, err := homeOrigin(ctx, tx, scope.WorldID, scope.RulerID)
	if err != nil {
		return world.FrontierSurvey{}, err
	}
	settlements, home, err := settlementViews(ctx, tx, scope, known, region, occupied, seat)
	if err != nil {
		return world.FrontierSurvey{}, err
	}
	// Unfounded companies need the entire shortlist to pick a home.
	if home != nil {
		out.Sites = slices.DeleteFunc(out.Sites, func(site frontier.Offer) bool { return !known[site.At] || site.Name == home.Name })
	}
	for at := range known {
		if radius != nil && frontier.Distance(current.Hex.At, at) > *radius {
			continue
		}
		tile := region.At(at)
		landscape := region.Landscape(tile)
		tile.Landscape = &landscape
		if site, observed := settlements[at]; observed {
			tile.Landmark = site.Name
			if site.Resource != "" {
				tile.Resource = site.Resource
			}
			out.Settlements = append(out.Settlements, site)
		}
		if town, observed := damage[at]; observed {
			tile.Landmark, tile.Memo = town.name, town.memo
		}
		out.Known = append(out.Known, tile)
	}
	slices.SortFunc(out.Known, func(a, b frontier.Tile) int {
		if a.At.Q != b.At.Q {
			return a.At.Q - b.At.Q
		}
		return a.At.R - b.At.R
	})
	slices.SortFunc(out.Settlements, func(a, b world.Settlement) int {
		if a.At.Q != b.At.Q {
			return a.At.Q - b.At.Q
		}
		return a.At.R - b.At.R
	})
	return out, tx.Commit()
}
