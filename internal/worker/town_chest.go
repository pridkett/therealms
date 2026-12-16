package worker

import (
	"context"
	"database/sql"
	"errors"

	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/world"
)

const chestMigration = `
	CREATE TABLE town_chest_transfers (
		world_id TEXT NOT NULL,
		origin TEXT NOT NULL,
		q INTEGER NOT NULL,
		r INTEGER NOT NULL,
		item_id TEXT NOT NULL,
		stored_revision INTEGER NOT NULL CHECK(stored_revision>1),
		deposited_by TEXT NOT NULL,
		deposited_on TEXT NOT NULL,
		withdrawn_by TEXT,
		withdrawn_on TEXT,
		PRIMARY KEY(world_id,item_id,stored_revision),
		FOREIGN KEY(world_id,origin) REFERENCES rulers(world_id,ruler_id),
		FOREIGN KEY(world_id,item_id) REFERENCES recovered_equipment(world_id,id),
		FOREIGN KEY(world_id,deposited_by) REFERENCES rulers(world_id,ruler_id),
		FOREIGN KEY(world_id,withdrawn_by) REFERENCES rulers(world_id,ruler_id),
		CHECK((withdrawn_by IS NULL)=(withdrawn_on IS NULL))
	) STRICT;
	CREATE UNIQUE INDEX chest_item_location ON town_chest_transfers(world_id,item_id) WHERE withdrawn_by IS NULL;
	CREATE INDEX chest_town_activity ON town_chest_transfers(world_id,origin,q,r,withdrawn_by);
`

var (
	errChestAccess = errors.New("visit a town whose controller has granted your ruler chest access")
	errChestItem   = errors.New("the chest no longer holds that item; reopen the chest")
)

type chestState struct {
	view    world.TownChest
	company founder.State
}

func chestVenue(ctx context.Context, tx *sql.Tx, scope world.Scope) (world.TownChest, error) {
	out := world.TownChest{
		Members: []world.EquipmentMember{}, Deposit: []world.EquipmentItem{},
		Stored: []world.ChestEntry{}, Recent: []world.ChestEntry{},
	}
	location, err := loadLocation(ctx, tx, scope)
	if err != nil || location.Interior != "" {
		return out, err
	}
	out.Origin, err = localTownOrigin(ctx, tx, scope, location)
	if err != nil || out.Origin == "" {
		return out, err
	}
	out.At = location.Hex.At
	settlement, err := founder.Load(ctx, tx, founder.Key{WorldID: scope.WorldID, RulerID: out.Origin})
	if err != nil || !settlement.Confirmed || settlement.Town == nil {
		return out, err
	}
	out.Town = settlement.Town.Name
	// Occupation changes the controller and leaves the chest at its original hex.
	controllerID, err := settlementController(ctx, tx, scope.WorldID, out.Origin)
	if err != nil {
		return out, err
	}
	controller, err := contact(ctx, tx, scope.WorldID, controllerID)
	if err != nil {
		return out, err
	}
	out.Controller = &controller
	out.Allowed = scope.RulerID == controller.ID
	if !out.Allowed {
		a, b := min(scope.RulerID, controller.ID), max(scope.RulerID, controller.ID)
		err = tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM ruler_pacts
			WHERE world_id=? AND a=? AND b=? AND status='active' AND chest=1)`, scope.WorldID, a, b).Scan(&out.Allowed)
	}
	return out, err
}

func loadChest(ctx context.Context, tx *sql.Tx, scope world.Scope) (chestState, error) {
	view, err := chestVenue(ctx, tx, scope)
	out := chestState{view: view}
	if err != nil || !view.Allowed {
		return out, err
	}
	equipment, err := loadEquipmentCompany(ctx, tx, scope)
	if err != nil {
		return out, err
	}
	out.company = equipment.company
	if !out.company.Confirmed {
		out.view.Allowed = false
		return out, nil
	}
	out.view.Revision = equipment.view.Revision
	out.view.Members = equipment.view.Members
	for _, item := range equipment.view.Items {
		if item.Owner == scope.RulerID {
			out.view.Deposit = append(out.view.Deposit, item)
		}
	}
	out.view.Stored, err = chestEntries(ctx, tx, scope.WorldID, view, true)
	if err != nil {
		return out, err
	}
	out.view.Recent, err = chestEntries(ctx, tx, scope.WorldID, view, false)
	return out, err
}

func chestEntries(ctx context.Context, tx *sql.Tx, worldID string, view world.TownChest, stored bool) ([]world.ChestEntry, error) {
	limit := 20
	if stored {
		limit = -1
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT e.id,t.stored_revision,e.definition,e.appearance_seed,e.enchantment,e.rank,
			d.ruler_id,d.display_name,t.deposited_on,w.ruler_id,w.display_name,t.withdrawn_on
		FROM town_chest_transfers t JOIN recovered_equipment e ON e.world_id=t.world_id AND e.id=t.item_id
		JOIN rulers d ON d.world_id=t.world_id AND d.ruler_id=t.deposited_by
		LEFT JOIN rulers w ON w.world_id=t.world_id AND w.ruler_id=t.withdrawn_by
		WHERE t.world_id=? AND t.origin=? AND t.q=? AND t.r=? AND (t.withdrawn_by IS NULL)=?
		ORDER BY t.rowid DESC LIMIT ?`,
		worldID, view.Origin, view.At.Q, view.At.R, stored, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	entries := []world.ChestEntry{}
	for rows.Next() {
		var entry world.ChestEntry
		var withdrawer, name, day sql.NullString
		if err := rows.Scan(&entry.Item.ID, &entry.Item.Revision, &entry.Item.Definition, &entry.Item.Seed,
			&entry.Item.Enchantment, &entry.Item.Rank, &entry.Depositor.ID, &entry.Depositor.Name, &entry.DepositedOn,
			&withdrawer, &name, &day); err != nil {
			return nil, err
		}
		entry.Item.Spec, _ = founder.RecoveredEquipment(entry.Item.Definition)
		entry.Item.Owner = entry.Depositor.ID
		if withdrawer.Valid {
			entry.Withdrawer = &world.PublicRuler{ID: withdrawer.String, Name: name.String}
			entry.Item.Owner, entry.WithdrawnOn = withdrawer.String, day.String
		}
		entries = append(entries, entry)
	}
	return entries, rows.Err()
}

func (s *store) townChest(ctx context.Context, scope world.Scope) (world.TownChest, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return world.TownChest{}, err
	}
	defer tx.Rollback()
	if err := s.resolveSession(ctx, tx, &scope, true); err != nil {
		return world.TownChest{}, err
	}
	chest, err := loadChest(ctx, tx, scope)
	if err != nil {
		return world.TownChest{}, err
	}
	return chest.view, tx.Commit()
}

func (s *store) orderChest(ctx context.Context, req world.ChestOrder) (world.ChestReceipt, error) {
	payload := struct {
		world.ChestOrder
		Family string `json:"family"`
	}{req, "town_chest"}
	return commitGameCommand(ctx, s, req.Scope, req.CommandID, payload, func(tx *sql.Tx, scope world.Scope) (world.ChestReceipt, error) {
		if err := ensureDuelRosterFree(ctx, tx, scope); err != nil {
			return world.ChestReceipt{}, err
		}
		chest, err := loadChest(ctx, tx, scope)
		if err != nil {
			return world.ChestReceipt{}, err
		}
		if !chest.view.Allowed || chest.view.Origin != req.Origin || chest.view.At != req.At || !chest.company.Confirmed {
			return world.ChestReceipt{}, errChestAccess
		}
		if chest.company.Revision != req.Revision {
			return world.ChestReceipt{}, founder.ErrRevision
		}
		if req.ControllerGrant != "" {
			id := ""
			switch req.Action {
			case "deposit":
				id = listedItem(req.SessionID, "deposit", req.ItemID, chest.view.Deposit)
			case "withdraw":
				for _, entry := range chest.view.Stored {
					if itemRef(req.SessionID, "withdraw", entry.Item) == req.ItemID {
						id = entry.Item.ID
						break
					}
				}
			}
			if id == "" {
				return world.ChestReceipt{}, errChestItem
			}
			req.ItemID = id
		}
		var transfer world.ChestEntry
		switch req.Action {
		case "deposit":
			transfer, err = depositEquipment(ctx, tx, scope, chest, req)
		case "withdraw":
			transfer, err = withdrawEquipment(ctx, tx, scope, chest, req)
		default:
			err = errInput
		}
		if err != nil {
			return world.ChestReceipt{}, err
		}
		if _, err := founder.Save(ctx, tx, founderRuler(scope), chest.company); err != nil {
			return world.ChestReceipt{}, err
		}
		next, err := loadChest(ctx, tx, scope)
		return world.ChestReceipt{CommandID: req.CommandID, Transfer: transfer, Chest: next.view}, err
	})
}

func depositEquipment(ctx context.Context, tx *sql.Tx, scope world.Scope, chest chestState, req world.ChestOrder) (world.ChestEntry, error) {
	item, err := readEquipment(tx.QueryRowContext(ctx, `SELECT `+equipmentFields+` FROM recovered_equipment
		WHERE world_id=? AND owner=? AND holder_ruler=? AND id=? AND status='carried'`,
		scope.WorldID, scope.RulerID, scope.RulerID, req.ItemID))
	if errors.Is(err, sql.ErrNoRows) {
		return world.ChestEntry{}, errEquipmentAccess
	}
	if err != nil {
		return world.ChestEntry{}, err
	}
	if item.Revision != req.ItemRevision {
		return world.ChestEntry{}, errEquipmentRevision
	}
	removeEquipmentPack(chest.company, item)
	item.status, item.Holder = "stored", ""
	if err := saveEquipment(ctx, tx, scope.WorldID, item); err != nil {
		return world.ChestEntry{}, err
	}
	item.Revision++
	depositor, err := contact(ctx, tx, scope.WorldID, scope.RulerID)
	if err != nil {
		return world.ChestEntry{}, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO town_chest_transfers
		(world_id,origin,q,r,item_id,stored_revision,deposited_by,deposited_on) VALUES(?,?,?,?,?,?,?,?)`,
		scope.WorldID, req.Origin, req.At.Q, req.At.R, item.ID, item.Revision, scope.RulerID, scope.BoardDay)
	return world.ChestEntry{Item: item.EquipmentItem, Depositor: depositor, DepositedOn: scope.BoardDay}, err
}

func withdrawEquipment(ctx context.Context, tx *sql.Tx, scope world.Scope, chest chestState, req world.ChestOrder) (world.ChestEntry, error) {
	index := equipmentHero(chest.company, req.HeroID)
	if index < 0 || chest.company.Heroes[index].Condition() != founder.Conscious {
		return world.ChestEntry{}, errEquipmentAccess
	}
	item, err := readEquipment(tx.QueryRowContext(ctx, `SELECT `+equipmentFields+` FROM recovered_equipment
		WHERE world_id=? AND id=? AND revision=? AND status='stored'`, scope.WorldID, req.ItemID, req.ItemRevision))
	if errors.Is(err, sql.ErrNoRows) {
		return world.ChestEntry{}, errChestItem
	}
	if err != nil {
		return world.ChestEntry{}, err
	}
	transfer := world.ChestEntry{Item: item.EquipmentItem}
	err = tx.QueryRowContext(ctx, `UPDATE town_chest_transfers SET withdrawn_by=?,withdrawn_on=?
		WHERE world_id=? AND origin=? AND q=? AND r=? AND item_id=? AND stored_revision=? AND withdrawn_by IS NULL
		RETURNING deposited_by,deposited_on`, scope.RulerID, scope.BoardDay, scope.WorldID, req.Origin,
		req.At.Q, req.At.R, req.ItemID, req.ItemRevision).Scan(&transfer.Depositor.ID, &transfer.DepositedOn)
	if errors.Is(err, sql.ErrNoRows) {
		return world.ChestEntry{}, errChestItem
	}
	if err != nil {
		return world.ChestEntry{}, err
	}
	transfer.Depositor, err = contact(ctx, tx, scope.WorldID, transfer.Depositor.ID)
	if err != nil {
		return world.ChestEntry{}, err
	}
	withdrawer, err := contact(ctx, tx, scope.WorldID, scope.RulerID)
	if err != nil {
		return world.ChestEntry{}, err
	}
	item.status, item.Owner, item.holderRuler, item.Holder = "carried", scope.RulerID, scope.RulerID, req.HeroID
	if err := saveEquipment(ctx, tx, scope.WorldID, item); err != nil {
		return world.ChestEntry{}, err
	}
	addEquipmentPack(&chest.company.Heroes[index], item)
	item.Revision++
	if item.investorRuler != scope.RulerID {
		item.Investor = ""
	}
	transfer.Item, transfer.Withdrawer, transfer.WithdrawnOn = item.EquipmentItem, &withdrawer, scope.BoardDay
	return transfer, nil
}
