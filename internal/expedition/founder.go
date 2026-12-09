package expedition

import (
	"slices"
	"strings"

	"github.com/pridkett/therealms/internal/content"
	"github.com/pridkett/therealms/internal/founder"
)

// FounderLoadout is the battle's snapshot of a real roster member. Gear and
// appearance stay pinned even when the company is inspected between turns.
type FounderLoadout struct {
	Ancestry         founder.Ancestry   `json:"ancestry"`
	Gender           founder.Gender     `json:"gender,omitempty"`
	Level            int                `json:"level,omitempty"`
	Appearance       founder.Appearance `json:"appearance"`
	KitID            string             `json:"kit_id"`
	ArmorID          string             `json:"armor_id,omitempty"`
	Shield           *bool              `json:"shield,omitempty"`
	Weapon           founder.Weapon     `json:"weapon"`
	WeaponInstance   string             `json:"weapon_instance,omitempty"`
	WeaponSeed       int64              `json:"weapon_seed,omitempty"`
	Influence        int                `json:"influence,omitempty"`
	Aim              int                `json:"aim"`
	DamageBonus      int                `json:"damage_bonus"`
	InitiativeDex    int                `json:"initiative_dexterity"`
	StrengthSave     int                `json:"strength_save"`
	DexteritySave    int                `json:"dexterity_save"`
	ConstitutionSave int                `json:"constitution_save"`
	WisdomSave       int                `json:"wisdom_save,omitempty"`
	DecoyDefense     int                `json:"decoy_defense,omitempty"`
	CurePenalty      int                `json:"cure_penalty,omitempty"`
	TrapSkill        int                `json:"trap_skill,omitempty"`
}

func NewWithCompany(approach Approach, heroes []founder.Hero, seed uint64, override ...content.Pack) (State, error) {
	actors, err := companyActors(heroes)
	if err != nil {
		return State{}, err
	}
	return newEncounter(approach, actors, seed, override...)
}

func ExploreWithCompany(approach Approach, heroes []founder.Hero, seed uint64, override ...content.Pack) (State, error) {
	actors, err := companyActors(heroes)
	if err != nil {
		return State{}, err
	}
	return newEncounterMode(approach, actors, seed, true, override...)
}

func companyActors(heroes []founder.Hero) ([]Actor, error) {
	if len(heroes) < 1 || len(heroes) > founder.MaxHeroes {
		return nil, illegal("field one to six adventurers")
	}
	actors := make([]Actor, 0, len(heroes))
	seen := make(map[string]bool, len(heroes))
	conscious := false
	for _, hero := range heroes {
		weapon := hero.EquippedWeapon()
		if hero.ID == "" || seen[hero.ID] || hero.MaxHP < 1 || hero.HP > hero.MaxHP ||
			weapon.AP < 1 || weapon.Range < 1 || weapon.DamageSides < 1 {
			return nil, illegal("the selected company contains an invalid adventurer")
		}
		seen[hero.ID] = true
		sheet := hero.Sheet()
		shield := hero.Gear.Shield
		actor := Actor{
			ID: hero.ID, Name: hero.Name, Kind: string(hero.Class), Team: Party,
			HP: hero.HP, MaxHP: hero.MaxHP, Defense: sheet.Defense, MaxAP: sheet.ActionPoints,
			Stabilized: hero.Stabilized, Destroyed: hero.Destroyed,
			Perception: 10 + sheet.Skills[founder.Perception],
			Founder: &FounderLoadout{
				Ancestry: hero.Ancestry, Gender: hero.Gender.Effective(), Level: hero.Level, Appearance: hero.Appearance, KitID: hero.Gear.ID,
				ArmorID: hero.Gear.Armor.ID, Shield: &shield,
				Weapon: weapon, Aim: sheet.Aim, DamageBonus: sheet.DamageBonus,
				Influence: sheet.Skills[founder.Influence], InitiativeDex: sheet.Modifiers.Dexterity, StrengthSave: sheet.Saves[founder.Strength],
				DexteritySave: sheet.Saves[founder.Dexterity], ConstitutionSave: sheet.Saves[founder.Constitution],
				WisdomSave: sheet.Saves[founder.Wisdom], DecoyDefense: hero.DecoyDefense(), CurePenalty: hero.CurePenalty(),
				TrapSkill: sheet.Skills[founder.Traps],
			},
		}
		if hero.Readied != nil {
			actor.Founder.WeaponInstance, actor.Founder.WeaponSeed = hero.Readied.Instance, hero.Readied.Seed
		}
		for _, spell := range hero.Prepared {
			switch spell.Spell {
			case founder.Cure:
				actor.Cures = spell.Remaining
			case founder.Binding:
				actor.Binds = spell.Remaining
			default:
				if _, ok := SpellInfo(Spell(spell.Spell)); ok {
					actor.Spells = append(actor.Spells, SpellUse{Spell(spell.Spell), spell.Remaining})
				}
			}
		}
		if ammunition := weapon.Ammunition; ammunition != "" {
			for _, item := range hero.Gear.Pack {
				if item.ID == ammunition {
					actor.Ammunition += item.Quantity
				}
			}
		}
		if actor.Condition() == Conscious {
			conscious = true
		}
		actors = append(actors, actor)
	}
	if !conscious {
		return nil, illegal("a conscious adventurer must lead the company")
	}
	return actors, nil
}

func equippedWeapon(actor Actor) weapon {
	if actor.Founder == nil {
		return arm(actor.Kind)
	}
	loadout := actor.Founder
	item := loadout.Weapon
	return weapon{item.AP, item.Range, loadout.Aim, item.DamageSides, loadout.DamageBonus, strings.ToLower(item.Name)}
}

func outOfAmmunition(actor Actor) bool {
	return actor.Founder != nil && actor.Founder.Weapon.Ammunition != "" && actor.Ammunition <= 0
}

func (actor Actor) initiativeDexterity() int {
	if actor.Founder != nil {
		return actor.Founder.InitiativeDex
	}
	return dexterity(actor.Kind)
}

func bindingSave(actor Actor) int {
	if actor.Founder != nil {
		return actor.Founder.StrengthSave
	}
	if actor.Kind == "drake" || actor.Kind == "fighter" {
		return 2
	}
	return 0
}

// WithCompanyPerception fills encounter sheets created before passive
// Perception was stored. It keeps the rest of each actor's battle state.
func WithCompanyPerception(s State, heroes []founder.Hero) State {
	s.Actors = slices.Clone(s.Actors)
	for i := range s.Actors {
		a := &s.Actors[i]
		if a.Founder == nil || a.Perception != 0 {
			continue
		}
		for _, hero := range heroes {
			if hero.ID == a.SavedHeroID() {
				a.Perception = 10 + hero.Sheet().Skills[founder.Perception]
				break
			}
		}
	}
	return s
}

func canGuard(actor Actor, w weapon) bool {
	return w.reach == 1 || actor.Founder != nil && actor.Founder.Weapon.ID == founder.MillwrightHook
}
