package worker

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/world"
)

const equipmentMigration = `
	CREATE TABLE recovered_equipment (
		world_id TEXT NOT NULL REFERENCES world(id),
		id TEXT NOT NULL,
		definition TEXT NOT NULL,
		appearance_seed INTEGER NOT NULL,
		owner TEXT NOT NULL,
		holder_ruler TEXT NOT NULL,
		holder_hero TEXT NOT NULL,
		investor_ruler TEXT NOT NULL DEFAULT '',
		investor_hero TEXT NOT NULL DEFAULT '',
		enchantment TEXT NOT NULL DEFAULT '',
		rank INTEGER NOT NULL DEFAULT 0 CHECK (rank BETWEEN 0 AND 2),
		status TEXT NOT NULL DEFAULT 'carried' CHECK (status IN ('carried','stored','salvaged')),
		revision INTEGER NOT NULL DEFAULT 1 CHECK (revision > 0),
		PRIMARY KEY (world_id, id),
		FOREIGN KEY (world_id, owner) REFERENCES rulers(world_id, ruler_id),
		FOREIGN KEY (world_id, holder_ruler) REFERENCES rulers(world_id, ruler_id)
	) STRICT;
	CREATE INDEX equipment_owner ON recovered_equipment(world_id, owner, status);
	CREATE INDEX equipment_investor ON recovered_equipment(world_id, investor_ruler, investor_hero, status);
	INSERT INTO recovered_equipment (world_id,id,definition,appearance_seed,owner,holder_ruler,holder_hero)
	SELECT p.world_id, printf('westgate:%d:%s',p.cycle,p.item),p.item,p.cycle,p.ruler_id,p.ruler_id,
		COALESCE((SELECT json_extract(h.value,'$.id')
			FROM founder_rosters f JOIN json_each(CAST(f.state AS TEXT),'$.heroes') h
			WHERE f.world_id=p.world_id AND f.ruler_id=p.ruler_id AND
				(json_extract(h.value,'$.id')=p.holder OR p.holder='party/'||p.ruler_id||'/'||json_extract(h.value,'$.id'))
			LIMIT 1),'')
	FROM westgate_property p
	WHERE p.recovered=1 AND p.item IN ('millwright-hook','lamplighters-bow','reed-sling');`

type equipmentRecord struct {
	world.EquipmentItem
	holderRuler   string
	investorRuler string
	status        string
}

func westgateEquipmentID(cycle int64, definition string) string {
	return fmt.Sprintf("westgate:%d:%s", cycle, definition)
}

// Pin the visible bearer to the same item identity the site can award.
func pinWestgateEquipment(state *expedition.State, cycle int64) {
	for i := range state.Actors {
		item := state.Actors[i].Carried
		if item != nil {
			item.Instance, item.Seed = westgateEquipmentID(cycle, item.ID), cycle
		}
	}
}

func recoverWestgateEquipment(ctx context.Context, tx *sql.Tx, scope world.Scope, cycle int64, item expedition.Item, state expedition.State) error {
	if _, exists := founder.RecoveredEquipment(item.ID); !exists {
		return nil
	}
	owner := westgatePropertyOwner(state, item.Holder, scope.RulerID)
	var holder string
	if actor, exists := state.Actor(item.Holder); exists && actor.Founder != nil {
		holder = actor.SavedHeroID()
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO recovered_equipment(world_id,id,definition,appearance_seed,owner,holder_ruler,holder_hero)
		VALUES (?,?,?,?,?,?,?) ON CONFLICT (world_id,id) DO NOTHING`,
		scope.WorldID, westgateEquipmentID(cycle, item.ID), item.ID, cycle, owner, owner, holder)
	return err
}

const equipmentFields = `id,revision,definition,appearance_seed,owner,holder_ruler,holder_hero,investor_ruler,investor_hero,enchantment,rank,status`

type equipmentScanner interface {
	Scan(...any) error
}

func readEquipment(row equipmentScanner) (equipmentRecord, error) {
	var item equipmentRecord
	err := row.Scan(&item.ID, &item.Revision, &item.Definition, &item.Seed, &item.Owner, &item.holderRuler, &item.Holder,
		&item.investorRuler, &item.Investor, &item.Enchantment, &item.Rank, &item.status)
	if err != nil {
		return item, err
	}
	var found bool
	if item.Spec, found = founder.RecoveredEquipment(item.Definition); !found {
		return item, fmt.Errorf("invalid recovered weapon definition %q", item.Definition)
	}
	return item, nil
}

func equipmentPoints(ctx context.Context, tx *sql.Tx, scope world.Scope, hero string) (int, error) {
	var points int
	err := tx.QueryRowContext(ctx, `SELECT
		(SELECT count(*) FROM command_receipts WHERE world_id=? AND ruler_id=?
			AND json_extract(CAST(request AS TEXT),'$.family')='guild_instruction'
			AND json_extract(CAST(request AS TEXT),'$.action')='train'
			AND json_extract(CAST(request AS TEXT),'$.hero_id')=?)
		- (SELECT coalesce(sum(CASE rank WHEN 1 THEN 1 WHEN 2 THEN 3 ELSE 0 END),0) FROM recovered_equipment
			WHERE world_id=? AND investor_ruler=? AND investor_hero=? AND status<>'salvaged')`,
		scope.WorldID, scope.RulerID, hero, scope.WorldID, scope.RulerID, hero).Scan(&points)
	return points, err
}

func saveEquipment(ctx context.Context, tx *sql.Tx, worldID string, item equipmentRecord) error {
	result, err := tx.ExecContext(ctx, `UPDATE recovered_equipment SET owner=?, holder_ruler=?, holder_hero=?,
		investor_ruler=?, investor_hero=?, enchantment=?, rank=?, status=?, revision=revision+1
		WHERE world_id=? AND id=? AND revision=?`, item.Owner, item.holderRuler, item.Holder, item.investorRuler,
		item.Investor, item.Enchantment, item.Rank, item.status, worldID, item.ID, item.Revision)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err == nil && rows != 1 {
		return errEquipmentRevision
	}
	return err
}
