package worker

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"

	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/world"
)

var (
	errEquipmentRevision = errors.New("the equipment changed; reopen the inventory")
	errEquipmentAccess   = errors.New("that recovered weapon is no longer in your company")
	errEquipmentWorkshop = errors.New("visit your town workshop or an allied guild to work on equipment")
	errEquipmentAfield   = errors.New("leave the expedition before changing company equipment")
	errEquipmentPoints   = errors.New("the investor cannot fund that enchantment rank")
)

type equipmentCompany struct {
	company founder.State
	view    world.EquipmentView
}

func loadEquipmentCompany(ctx context.Context, tx *sql.Tx, scope world.Scope) (equipmentCompany, error) {
	company, err := founder.Load(ctx, tx, founderRuler(scope))
	if err != nil {
		return equipmentCompany{}, err
	}
	out := equipmentCompany{company: company, view: world.EquipmentView{
		Revision: company.Revision, Members: []world.EquipmentMember{}, Items: []world.EquipmentItem{},
	}}
	location, err := loadLocation(ctx, tx, scope)
	if err != nil {
		return out, err
	}
	out.view.Afield = location.Interior != ""
	if company.Confirmed && company.Town != nil && !out.view.Afield {
		home, err := settledAt(ctx, tx, scope)
		if err != nil {
			return out, err
		}
		if location.Hex.At == home {
			out.view.Workshop = company.Town.Name
		} else {
			hall, err := guildHere(ctx, tx, scope, location)
			if err != nil {
				return out, err
			}
			out.view.Workshop = hall.town
		}
	}
	for _, hero := range company.Heroes {
		points, err := equipmentPoints(ctx, tx, scope, hero.ID)
		if err != nil {
			return out, err
		}
		out.view.Members = append(out.view.Members, world.EquipmentMember{Hero: hero, Points: points})
	}
	rows, err := tx.QueryContext(ctx, `SELECT `+equipmentFields+` FROM recovered_equipment
		WHERE world_id=? AND holder_ruler=? AND status='carried' ORDER BY definition,id`, scope.WorldID, scope.RulerID)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		item, err := readEquipment(rows)
		if err != nil {
			return out, err
		}
		index := equipmentHero(company, item.Holder)
		if index >= 0 {
			ready := company.Heroes[index].Readied
			item.Readied = ready != nil && ready.Instance == item.ID
		}
		if item.investorRuler != scope.RulerID {
			item.Investor = ""
		}
		out.view.Items = append(out.view.Items, item.EquipmentItem)
	}
	return out, rows.Err()
}

func (s *store) equipment(ctx context.Context, scope world.Scope) (world.EquipmentView, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return world.EquipmentView{}, err
	}
	defer tx.Rollback()
	if err := s.resolveSession(ctx, tx, &scope, true); err != nil {
		return world.EquipmentView{}, err
	}
	current, err := loadEquipmentCompany(ctx, tx, scope)
	if err != nil {
		return world.EquipmentView{}, err
	}
	return current.view, tx.Commit()
}

func (s *store) orderEquipment(ctx context.Context, req world.EquipmentOrder) (world.EquipmentReceipt, error) {
	payload := struct {
		world.EquipmentOrder
		Family string `json:"family"`
	}{req, "equipment"}
	return commitGameCommand(ctx, s, req.Scope, req.CommandID, payload, func(tx *sql.Tx, scope world.Scope) (world.EquipmentReceipt, error) {
		if err := ensureDuelRosterFree(ctx, tx, scope); err != nil {
			return world.EquipmentReceipt{}, err
		}
		current, err := loadEquipmentCompany(ctx, tx, scope)
		if err != nil {
			return world.EquipmentReceipt{}, err
		}
		if current.view.Afield {
			return world.EquipmentReceipt{}, errEquipmentAfield
		}
		if !current.company.Confirmed || current.view.Revision != req.Revision {
			return world.EquipmentReceipt{}, founder.ErrRevision
		}
		if req.ControllerGrant != "" && req.Action != "issued" {
			req.ItemID = listedItem(req.SessionID, "equipment", req.ItemID, current.view.Items)
			if req.ItemID == "" {
				return world.EquipmentReceipt{}, errEquipmentAccess
			}
		}
		if err := applyEquipmentOrder(ctx, tx, scope, &current, req); err != nil {
			return world.EquipmentReceipt{}, err
		}
		if _, err := founder.Save(ctx, tx, founderRuler(scope), current.company); err != nil {
			return world.EquipmentReceipt{}, err
		}
		next, err := loadEquipmentCompany(ctx, tx, scope)
		return world.EquipmentReceipt{CommandID: req.CommandID, View: next.view}, err
	})
}

func applyEquipmentOrder(ctx context.Context, tx *sql.Tx, scope world.Scope, current *equipmentCompany, req world.EquipmentOrder) error {
	company := current.company
	index := equipmentHero(company, req.HeroID)
	if req.Action == "issued" {
		if index < 0 || company.Heroes[index].Readied == nil {
			return errEquipmentAccess
		}
		company.Heroes[index].Readied = nil
		return nil
	}
	item, err := readEquipment(tx.QueryRowContext(ctx, `SELECT `+equipmentFields+` FROM recovered_equipment
		WHERE world_id=? AND id=? AND holder_ruler=? AND status='carried'`, scope.WorldID, req.ItemID, scope.RulerID))
	if errors.Is(err, sql.ErrNoRows) {
		return errEquipmentAccess
	}
	if err != nil {
		return err
	}
	if item.Revision != req.ItemRevision {
		return errEquipmentRevision
	}
	holder := equipmentHero(company, item.Holder)
	switch req.Action {
	case "ready":
		if index < 0 || company.Heroes[index].Condition() != founder.Conscious || (holder >= 0 && index != holder) {
			return errEquipmentAccess
		}
		if holder < 0 {
			item.Holder = req.HeroID
			addEquipmentPack(&company.Heroes[index], item)
		}
		setReadied(&company.Heroes[index], item, scope.RulerID)
	case "lend":
		if index < 0 || holder == index || company.Heroes[index].Condition() != founder.Conscious {
			return errEquipmentAccess
		}
		if holder >= 0 && company.Heroes[holder].Condition() != founder.Conscious {
			return errEquipmentAccess
		}
		removeEquipmentPack(company, item)
		item.Holder = req.HeroID
		addEquipmentPack(&company.Heroes[index], item)
	case "enchant", "salvage":
		if current.view.Workshop == "" {
			return errEquipmentWorkshop
		}
		if item.Owner != scope.RulerID {
			return errEquipmentAccess
		}
		if req.Action == "salvage" {
			removeEquipmentPack(company, item)
			item.status = "salvaged"
			item.Holder = ""
			break
		}
		if index < 0 || holder != index || company.Heroes[index].Condition() != founder.Conscious {
			return errEquipmentAccess
		}
		if err := investEquipment(current.view.Members[index], scope.RulerID, &item, req.Choice); err != nil {
			return err
		}
		if ready := company.Heroes[index].Readied; ready != nil && ready.Instance == item.ID {
			setReadied(&company.Heroes[index], item, scope.RulerID)
		}
	default:
		return errInput
	}
	return saveEquipment(ctx, tx, scope.WorldID, item)
}

func investEquipment(member world.EquipmentMember, ruler string, item *equipmentRecord, choice string) error {
	if !slices.ContainsFunc(item.Spec.Choices, func(c founder.Enchantment) bool { return c.ID == choice }) {
		return errInput
	}
	cost := item.Rank + 1
	if item.Rank >= 2 || member.Points < cost {
		return errEquipmentPoints
	}
	if item.Rank != 0 && (item.investorRuler != ruler || item.Investor != member.Hero.ID || item.Enchantment != choice) {
		return fmt.Errorf("%w: continue with the original investor and choice", errEquipmentPoints)
	}
	item.investorRuler, item.Investor, item.Enchantment = ruler, member.Hero.ID, choice
	item.Rank++
	return nil
}

func equipmentHero(company founder.State, id string) int {
	return slices.IndexFunc(company.Heroes, func(hero founder.Hero) bool { return hero.ID == id })
}

func setReadied(hero *founder.Hero, item equipmentRecord, ruler string) {
	gear := &founder.ReadiedGear{Instance: item.ID, Seed: item.Seed, Weapon: item.Spec.Weapon}
	if item.investorRuler == ruler && item.Investor == hero.ID {
		switch item.Enchantment {
		case "true-line":
			gear.Aim = item.Rank
		case "heavy-strike":
			gear.Damage = item.Rank
		}
	}
	hero.Readied = gear
}

func addEquipmentPack(hero *founder.Hero, item equipmentRecord) {
	addFounderSupply(hero, founder.Item{ID: item.Definition, Name: item.Spec.Weapon.Name, Quantity: 1})
}

func removeEquipmentPack(company founder.State, item equipmentRecord) {
	index := equipmentHero(company, item.Holder)
	if index < 0 {
		return
	}
	hero := &company.Heroes[index]
	if ready := hero.Readied; ready != nil && ready.Instance == item.ID {
		hero.Readied = nil
	}
	for i, stack := range hero.Gear.Pack {
		if stack.ID != item.Definition {
			continue
		}
		if stack.Quantity == 1 {
			hero.Gear.Pack = slices.Delete(hero.Gear.Pack, i, i+1)
		} else {
			hero.Gear.Pack[i].Quantity--
		}
		return
	}
}
