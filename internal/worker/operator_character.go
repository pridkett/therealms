package worker

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/pridkett/therealms/internal/court"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/world"
)

var (
	errCharacterMissing   = errors.New("that character is unavailable in the selected ruler's company or reserves")
	errCharacterChanged   = errors.New("the character record changed. Reload it before saving")
	errCharacterActive    = errors.New("a player is controlling this ruler. Review and confirm the live edit before saving")
	errCharacterEncounter = errors.New("an unfinished encounter owns this character's health, spells and equipment. Finish the encounter before changing those fields")
	errCharacterDraft     = errors.New("the player has a pending draft for this character. Finish or cancel the draft before editing the character")
	errCharacterInvalid   = errors.New("invalid character edit")
)

func (s *store) operatorCharacterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/admin/character", func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		view, err := s.operatorCharacter(r.Context(), world.OperatorCharacterRef{
			WorldID: query.Get("world_id"), RulerID: query.Get("ruler_id"), HeroID: query.Get("hero_id"),
		})
		writeOperatorCharacterResponse(w, view, err)
	})
	mux.HandleFunc("POST /v1/admin/character", func(w http.ResponseWriter, r *http.Request) {
		var edit world.OperatorCharacterEdit
		if err := decode(w, r, &edit); err != nil {
			writeResponse(w, nil, err)
			return
		}
		view, err := s.editOperatorCharacter(r.Context(), edit)
		writeOperatorCharacterResponse(w, view, err)
	})
}

func writeOperatorCharacterResponse(w http.ResponseWriter, view world.OperatorCharacter, err error) {
	status := http.StatusConflict
	var code string
	switch {
	case errors.Is(err, errCharacterMissing):
		status, code = http.StatusNotFound, "character_unavailable"
	case errors.Is(err, errCharacterChanged), errors.Is(err, founder.ErrRevision):
		code, err = "character_changed", errCharacterChanged
	case errors.Is(err, errCharacterActive):
		code = "character_active"
	case errors.Is(err, errCharacterEncounter):
		code = "character_in_encounter"
	case errors.Is(err, errCharacterDraft):
		code = "character_in_draft"
	case errors.Is(err, errCharacterInvalid):
		status, code = http.StatusBadRequest, "invalid_character_edit"
	default:
		writeResponse(w, view, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(world.RemoteError{Code: code, Message: err.Error()})
}

type operatorCharacterState struct {
	view    world.OperatorCharacter
	key     founder.Key
	company founder.State
	court   court.State
	index   int
}

func (s *store) loadOperatorCharacter(ctx context.Context, tx *sql.Tx, ref world.OperatorCharacterRef) (operatorCharacterState, error) {
	state := operatorCharacterState{
		view: world.OperatorCharacter{OperatorCharacterRef: ref}, key: founder.Key{WorldID: ref.WorldID, RulerID: ref.RulerID},
	}
	if isCourtSeat(ref.RulerID) {
		return state, errCharacterMissing
	}
	calendar, offset, err := s.loadCalendarState(ctx, tx)
	if err != nil {
		return state, err
	}
	now := s.clock.logicalTime(s.now(), offset)
	if now.Before(calendar.CampaignTime) {
		now = calendar.CampaignTime
	}
	cutoff := now.Add(-battlePresenceTimeout).UnixNano()
	err = tx.QueryRowContext(ctx, `SELECT COALESCE(NULLIF(r.display_name,''),'Founding ruler'),
		EXISTS(SELECT 1 FROM sessions s WHERE s.world_id=r.world_id AND s.ruler_id=r.ruler_id AND s.ended_ns IS NULL
			AND (s.presence_required=0 OR s.presence_ns>?))
		FROM rulers r WHERE r.world_id=? AND r.ruler_id=?`, cutoff, ref.WorldID, ref.RulerID).
		Scan(&state.view.RulerName, &state.view.Active)
	if errors.Is(err, sql.ErrNoRows) {
		return state, errCharacterMissing
	}
	if err != nil {
		return state, err
	}
	state.company, err = founder.Load(ctx, tx, state.key)
	if err != nil {
		return state, err
	}
	state.index = slices.IndexFunc(state.company.Heroes, func(h founder.Hero) bool { return h.ID == ref.HeroID })
	if state.index >= 0 {
		state.view.Hero = state.company.Heroes[state.index]
		state.view.EncounterLocked, err = operatorCharacterInEncounter(ctx, tx, ref)
		if err != nil {
			return state, err
		}
	} else {
		state.court, err = loadCourt(ctx, tx, state.key)
		if err != nil {
			return state, err
		}
		state.index = slices.IndexFunc(state.court.Reserve, func(reserve court.Reserve) bool { return reserve.Hero.ID == ref.HeroID })
		if state.index < 0 {
			return state, errCharacterMissing
		}
		state.view.Hero, state.view.Reserve = state.court.Reserve[state.index].Hero, true
	}
	state.view.Revision, state.view.CompanyGold = state.company.Revision, state.company.Purse
	state.view.Catalog = s.operatorCharacterCatalog(state.view.Hero)
	return state, nil
}

func operatorCharacterInEncounter(ctx context.Context, tx *sql.Tx, ref world.OperatorCharacterRef) (bool, error) {
	scope := world.Scope{WorldID: ref.WorldID, RulerID: ref.RulerID}
	if err := ensureDuelRosterFree(ctx, tx, scope); err != nil {
		if errors.Is(err, errDuelRoster) {
			return true, nil
		}
		return false, err
	}
	leader, err := sharedWestgateLeader(ctx, tx, scope)
	if err != nil {
		return false, err
	}
	var locked bool
	err = tx.QueryRowContext(ctx, `WITH scenes(state) AS (
		SELECT state FROM westgate_encounters WHERE world_id=?1 AND ruler_id=?2
		UNION ALL SELECT state FROM orchard_encounters WHERE world_id=?1 AND ruler_id=?3
		UNION ALL SELECT state FROM signature_encounters WHERE world_id=?1 AND ruler_id=?3
	)
	SELECT EXISTS(SELECT 1 FROM scenes, json_each(CAST(state AS TEXT),'$.actors') AS actor
		WHERE json_extract(CAST(state AS TEXT),'$.result') IS NULL
		AND json_type(actor.value,'$.founder')='object'
		AND COALESCE(json_extract(actor.value,'$.hero_id'),json_extract(actor.value,'$.id'))=?4
		AND COALESCE(json_extract(actor.value,'$.ruler_id'),?2)=?3)
	OR EXISTS(SELECT 1 FROM army_battles b, json_each(CAST(b.document AS TEXT),'$.scene.pieces') AS p
		WHERE b.world_id=?1 AND (b.attacker=?3 OR b.defender=?3) AND json_extract(CAST(b.document AS TEXT),'$.scene.winner') IS NULL
		AND json_extract(p.value,'$.ruler_id')=?3 AND json_extract(p.value,'$.saved_id')=?4 AND json_type(p.value,'$.hero')='object')`,
		ref.WorldID, leader, ref.RulerID, ref.HeroID).Scan(&locked)
	return locked, err
}

func (s *store) operatorCharacterCatalog(hero founder.Hero) world.OperatorCharacterCatalog {
	foundry := s.founderCatalog()
	catalog := world.OperatorCharacterCatalog{
		Classes: foundry.Classes, Ancestries: foundry.Ancestries, Backgrounds: founder.Backgrounds(),
		Spells: []founder.Spell{founder.Cure, founder.Binding, founder.CharmPerson, founder.Entangle,
			founder.Spell(expedition.Fireball), founder.Spell(expedition.StinkingCloud), founder.Spell(expedition.DominatePerson), founder.Spell(expedition.GatheringFlame)},
	}
	for _, class := range foundry.Classes {
		for _, kit := range class.Kits {
			if !slices.ContainsFunc(catalog.Weapons, func(w founder.Weapon) bool { return w.ID == kit.Weapon.ID }) {
				catalog.Weapons = append(catalog.Weapons, kit.Weapon)
			}
			if !slices.ContainsFunc(catalog.Armor, func(a founder.Armor) bool { return a.ID == kit.Armor.ID }) {
				catalog.Armor = append(catalog.Armor, kit.Armor)
			}
			for _, item := range kit.Pack {
				catalog.Inventory = addOperatorInventoryOption(catalog.Inventory, item)
			}
		}
	}
	for _, item := range hero.Gear.Pack {
		catalog.Inventory = addOperatorInventoryOption(catalog.Inventory, item)
	}
	return catalog
}

func addOperatorInventoryOption(items []founder.Item, item founder.Item) []founder.Item {
	if slices.ContainsFunc(items, func(found founder.Item) bool { return found.ID == item.ID }) {
		return items
	}
	return append(items, item)
}

func (s *store) validateOperatorCharacterRef(ref world.OperatorCharacterRef) error {
	if ref.WorldID != s.worldID {
		return errWorld
	}
	if !validID.MatchString(ref.RulerID) || !validID.MatchString(ref.HeroID) {
		return errInput
	}
	return nil
}

func (s *store) operatorCharacter(ctx context.Context, ref world.OperatorCharacterRef) (world.OperatorCharacter, error) {
	if err := s.validateOperatorCharacterRef(ref); err != nil {
		return world.OperatorCharacter{}, err
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return world.OperatorCharacter{}, err
	}
	defer tx.Rollback()
	state, err := s.loadOperatorCharacter(ctx, tx, ref)
	if err != nil {
		return world.OperatorCharacter{}, err
	}
	return state.view, tx.Commit()
}

func (s *store) editOperatorCharacter(ctx context.Context, edit world.OperatorCharacterEdit) (world.OperatorCharacter, error) {
	if err := s.validateOperatorCharacterRef(edit.OperatorCharacterRef); err != nil {
		return world.OperatorCharacter{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return world.OperatorCharacter{}, err
	}
	defer tx.Rollback()
	state, err := s.loadOperatorCharacter(ctx, tx, edit.OperatorCharacterRef)
	if err != nil {
		return world.OperatorCharacter{}, err
	}
	view := state.view
	if view.Revision != edit.Revision {
		return world.OperatorCharacter{}, errCharacterChanged
	}
	if view.Active && !edit.AcknowledgeActive {
		return world.OperatorCharacter{}, errCharacterActive
	}
	patch := edit.OperatorCharacterChanges
	if view.EncounterLocked && operatorCharacterTouchesEncounter(patch) {
		return world.OperatorCharacter{}, errCharacterEncounter
	}
	if (patch != world.OperatorCharacterChanges{CompanyGold: patch.CompanyGold}) &&
		state.company.Pending != nil && state.company.Pending.HeroID == edit.HeroID {
		return world.OperatorCharacter{}, errCharacterDraft
	}
	hero, err := applyOperatorCharacter(view.Hero, view.Catalog, patch)
	if err != nil {
		return world.OperatorCharacter{}, err
	}
	if patch.CompanyGold != nil {
		if *patch.CompanyGold < 0 || *patch.CompanyGold > world.MaxOperatorPlayerAmount {
			return world.OperatorCharacter{}, invalidCharacter("enter company gold from 0 to %d", world.MaxOperatorPlayerAmount)
		}
		state.company.Purse = *patch.CompanyGold
	}
	modifiedHero := !reflect.DeepEqual(hero, view.Hero)
	if modifiedHero && view.Reserve {
		state.court.Reserve[state.index].Hero = hero
		if err := saveCourt(ctx, tx, state.key, state.court); err != nil {
			return world.OperatorCharacter{}, err
		}
	} else if modifiedHero {
		state.company.Heroes[state.index] = hero
	}
	if modifiedHero || view.CompanyGold != state.company.Purse {
		saved, err := founder.Save(ctx, tx, state.key, state.company)
		if err != nil {
			return world.OperatorCharacter{}, err
		}
		view.Revision, view.CompanyGold, view.Hero = saved.Revision, saved.Purse, hero
		view.Catalog = s.operatorCharacterCatalog(hero)
	}
	return view, tx.Commit()
}

func operatorCharacterTouchesEncounter(p world.OperatorCharacterChanges) bool {
	return p.HP != nil || p.MaxHP != nil || p.Revive || p.Prepared != nil || p.KitID != nil ||
		p.WeaponID != nil || p.ArmorID != nil || p.Shield != nil || p.Pack != nil
}

func invalidCharacter(format string, args ...any) error {
	return fmt.Errorf("%w: %s", errCharacterInvalid, fmt.Sprintf(format, args...))
}

func applyOperatorCharacter(hero founder.Hero, catalog world.OperatorCharacterCatalog, edit world.OperatorCharacterChanges) (founder.Hero, error) {
	if edit.Name != nil {
		name := strings.TrimSpace(*edit.Name)
		if name == "" || !utf8.ValidString(*edit.Name) || utf8.RuneCountInString(name) > world.MaxOperatorHeroName ||
			strings.IndexFunc(*edit.Name, func(r rune) bool { return !unicode.IsGraphic(r) }) >= 0 {
			return hero, invalidCharacter("enter a printable name of 1 to %d characters", world.MaxOperatorHeroName)
		}
		hero.Name = name
	}
	if edit.Level != nil {
		if *edit.Level < 1 || *edit.Level > founder.MaximumLevel {
			return hero, invalidCharacter("enter a level from 1 to %d", founder.MaximumLevel)
		}
		hero.Level = *edit.Level
	}
	if edit.Experience != nil {
		xp := *edit.Experience
		if xp.Numerator < 0 || xp.Numerator > world.MaxOperatorPlayerAmount || xp.Denominator < 1 || xp.Denominator > world.MaxOperatorPlayerAmount {
			return hero, invalidCharacter("enter nonnegative experience and a positive denominator")
		}
		hero.Experience = xp.Add(founder.Experience{Denominator: 1})
	}
	if edit.Scores != nil {
		s := *edit.Scores
		for _, score := range []int{s.Strength, s.Dexterity, s.Constitution, s.Intelligence, s.Wisdom, s.Charisma} {
			if score < founder.MinScore || score > founder.MaxScore {
				return hero, invalidCharacter("each ability score must be from %d to %d", founder.MinScore, founder.MaxScore)
			}
		}
		hero.Scores = s
	}
	if err := applyOperatorIdentity(&hero, catalog, edit); err != nil {
		return hero, err
	}
	if err := applyOperatorHealth(&hero, edit); err != nil {
		return hero, err
	}
	if err := applyOperatorLoadout(&hero, catalog, edit); err != nil {
		return hero, err
	}
	return hero, nil
}

func applyOperatorIdentity(hero *founder.Hero, catalog world.OperatorCharacterCatalog, edit world.OperatorCharacterChanges) error {
	if edit.Ancestry != nil {
		if !includesAncestry(catalog.Ancestries, *edit.Ancestry) {
			return invalidCharacter("choose an ancestry available in this realm")
		}
		hero.Ancestry = *edit.Ancestry
	}
	if edit.Gender != nil {
		if *edit.Gender != founder.Male && *edit.Gender != founder.Female {
			return invalidCharacter("choose a supported gender")
		}
		hero.Gender = *edit.Gender
	}
	if edit.Appearance != nil {
		a := edit.Appearance.Normalized()
		if !slices.Contains(founder.FaceShapes(), a.Face) || !slices.Contains(founder.Palettes(), a.Palette) ||
			!slices.Contains(founder.HairColors(), a.EffectiveHairColor()) || !slices.Contains(founder.FacialHairStyles(), a.EffectiveFacialHair()) {
			return invalidCharacter("choose a supported face, palette, hair color and facial hair style")
		}
		a.Seed = hero.Appearance.Seed
		hero.Appearance = a
	}
	if edit.AppearanceSeed != nil {
		if edit.Appearance == nil {
			hero.Appearance = hero.Appearance.WithSeed(*edit.AppearanceSeed)
		} else {
			hero.Appearance.Seed = *edit.AppearanceSeed
		}
	}
	if edit.Class == nil && edit.Background == nil {
		return nil
	}
	priorClass, priorBackground := hero.Class, hero.Background
	if edit.Class != nil {
		hero.Class = *edit.Class
	}
	if edit.Background != nil {
		hero.Background = *edit.Background
	}
	class := slices.IndexFunc(catalog.Classes, func(c world.FounderClass) bool { return c.ID == hero.Class })
	if class < 0 || !slices.ContainsFunc(catalog.Backgrounds, func(b founder.BackgroundOption) bool { return b.ID == hero.Background }) {
		return invalidCharacter("choose a supported class and background")
	}
	if hero.Class == priorClass && hero.Background == priorBackground {
		return nil
	}
	choice := catalog.Classes[class]
	skills := founder.SkillChoices(hero.Class, hero.Background)
	if !slices.Contains(skills, hero.BackgroundSkill) && len(skills) != 0 {
		hero.BackgroundSkill = skills[0]
	}
	hero.Skills = append(slices.Clone(choice.Skills), hero.BackgroundSkill)
	if hero.Class != priorClass {
		hero.TrainedSaves, hero.KnownSpells, hero.AtWillSpells = slices.Clone(choice.Saves), slices.Clone(choice.Known), slices.Clone(choice.AtWill)
		hero.Specialty = nil
	}
	return nil
}

func applyOperatorHealth(hero *founder.Hero, edit world.OperatorCharacterChanges) error {
	wasDead := hero.Condition() == founder.Dead || hero.Condition() == founder.Gone
	if edit.MaxHP != nil {
		if *edit.MaxHP < 1 || *edit.MaxHP > world.MaxOperatorPlayerAmount {
			return invalidCharacter("enter maximum HP from 1 to %d", world.MaxOperatorPlayerAmount)
		}
		hero.MaxHP = *edit.MaxHP
		hero.HP = min(hero.HP, hero.MaxHP)
	}
	if edit.HP != nil {
		if *edit.HP > hero.MaxHP || *edit.HP < -world.MaxOperatorPlayerAmount {
			return invalidCharacter("current HP must fit within the character's maximum HP")
		}
		hero.HP = *edit.HP
	}
	if edit.Revive {
		if !wasDead || (edit.HP != nil && hero.HP <= 0) {
			return invalidCharacter("revival requires a dead or gone character and positive HP")
		}
		if edit.HP == nil {
			hero.HP = 1
		}
		hero.Destroyed, hero.Stabilized = false, false
	} else if wasDead && hero.HP > -10 && !hero.Destroyed && edit.HP != nil {
		return invalidCharacter("use Revive to restore a dead character")
	} else if hero.Destroyed && edit.HP != nil && hero.HP > 0 {
		return invalidCharacter("use Revive to restore a gone character")
	}
	if edit.HP != nil && (hero.HP > 0 || hero.HP <= -10) {
		hero.Stabilized = false
	}
	return nil
}

func applyOperatorLoadout(hero *founder.Hero, catalog world.OperatorCharacterCatalog, edit world.OperatorCharacterChanges) error {
	if edit.KitID != nil {
		var selected *founder.Kit
		for _, class := range catalog.Classes {
			if i := slices.IndexFunc(class.Kits, func(kit founder.Kit) bool { return kit.ID == *edit.KitID }); i >= 0 {
				selected = &class.Kits[i]
				break
			}
		}
		if selected == nil {
			return invalidCharacter("choose a supported equipment kit")
		}
		pack := hero.Gear.Pack
		hero.Gear, hero.Readied = *selected, nil
		hero.Gear.Pack = pack
	}
	if edit.WeaponID != nil {
		i := slices.IndexFunc(catalog.Weapons, func(w founder.Weapon) bool { return w.ID == *edit.WeaponID })
		if i < 0 {
			return invalidCharacter("choose a supported weapon")
		}
		hero.Gear.Weapon, hero.Readied = catalog.Weapons[i], nil
	}
	if edit.ArmorID != nil {
		i := slices.IndexFunc(catalog.Armor, func(a founder.Armor) bool { return a.ID == *edit.ArmorID })
		if i < 0 {
			return invalidCharacter("choose supported armor")
		}
		hero.Gear.Armor = catalog.Armor[i]
	}
	if edit.Shield != nil {
		hero.Gear.Shield = *edit.Shield
	}
	if edit.Prepared != nil {
		seen := make(map[founder.Spell]bool, len(*edit.Prepared))
		var prepared []founder.PreparedUse
		for _, use := range *edit.Prepared {
			if seen[use.Spell] || !slices.Contains(catalog.Spells, use.Spell) || use.Prepared < 0 ||
				use.Prepared > world.MaxOperatorPlayerAmount || use.Remaining < 0 || use.Remaining > use.Prepared {
				return invalidCharacter("choose unique supported spells and valid prepared and remaining counts")
			}
			seen[use.Spell] = true
			if use.Prepared > 0 {
				prepared = append(prepared, use)
			}
		}
		hero.Prepared = prepared
	}
	if edit.Pack != nil {
		seen := make(map[string]bool, len(*edit.Pack))
		var pack []founder.Item
		for _, item := range *edit.Pack {
			i := slices.IndexFunc(catalog.Inventory, func(candidate founder.Item) bool { return candidate.ID == item.ID })
			if seen[item.ID] || i < 0 || item.Quantity < 0 || item.Quantity > world.MaxOperatorPlayerAmount {
				return invalidCharacter("choose unique supported items and valid quantities")
			}
			seen[item.ID] = true
			if item.Quantity > 0 {
				item.Name = catalog.Inventory[i].Name
				pack = append(pack, item)
			}
		}
		for _, old := range hero.Gear.Pack {
			if _, recovered := founder.RecoveredEquipment(old.ID); recovered &&
				!slices.ContainsFunc(pack, func(item founder.Item) bool { return item.ID == old.ID && item.Quantity == old.Quantity }) {
				return invalidCharacter("manage recovered equipment in the company equipment ledger")
			}
		}
		hero.Gear.Pack = pack
	}
	return nil
}
