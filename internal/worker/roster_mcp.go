package worker

import (
	"crypto/rand"
	"encoding/binary"
	"fmt"

	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/world"
)

// The editor can round-trip every visible field. The renderer's seed is
// neither an editor setting nor part of the player-facing character sheet.
type rosterAppearance struct {
	Face       string `json:"face"`
	Scar       bool   `json:"scar,omitempty"`
	FacialHair string `json:"facial_hair,omitempty"`
	HairColor  string `json:"hair_color,omitempty"`
	Palette    string `json:"palette"`
}

func visibleAppearance(a founder.Appearance) rosterAppearance {
	return rosterAppearance{a.Face, a.Scar, a.FacialHair, a.HairColor, a.Palette}
}

func (a rosterAppearance) appearance() founder.Appearance {
	return founder.Appearance{Face: a.Face, Scar: a.Scar, FacialHair: a.FacialHair, HairColor: a.HairColor, Palette: a.Palette}
}

type rosterDraft struct {
	HeroID          string                `json:"hero_id,omitempty"`
	Name            string                `json:"name"`
	Class           founder.Class         `json:"class"`
	Ancestry        founder.Ancestry      `json:"ancestry"`
	Gender          founder.Gender        `json:"gender,omitempty"`
	Background      founder.Background    `json:"background"`
	BackgroundSkill founder.Skill         `json:"background_skill"`
	Scores          founder.Scores        `json:"scores"`
	KitID           string                `json:"kit_id"`
	Appearance      rosterAppearance      `json:"appearance"`
	Prepared        []founder.Preparation `json:"prepared"`
}

type rosterCommand struct {
	Kind       founder.Action    `json:"kind" jsonschema:"choose_town, begin_hero, update_draft, roll_attributes, save_hero, cancel_draft, remove_hero, reorder, change_appearance, confirm"`
	TownID     string            `json:"town_id,omitempty"`
	HeroID     string            `json:"hero_id,omitempty"`
	Class      founder.Class     `json:"class,omitempty"`
	Draft      *rosterDraft      `json:"draft,omitempty" jsonschema:"Full pending draft for update_draft or save_hero. Omit on save_hero to save the current draft."`
	Order      []string          `json:"order,omitempty"`
	Appearance *rosterAppearance `json:"appearance,omitempty"`
}

func (in rosterCommand) command() founder.Command {
	c := founder.Command{Kind: in.Kind, TownID: in.TownID, HeroID: in.HeroID, Class: in.Class, Order: in.Order}
	if a := in.Appearance; a != nil {
		look := a.appearance()
		c.Appearance = &look
	}
	if d := in.Draft; d != nil {
		c.Draft = &founder.Draft{HeroID: d.HeroID, Name: d.Name, Class: d.Class, Ancestry: d.Ancestry, Gender: d.Gender,
			Background: d.Background, BackgroundSkill: d.BackgroundSkill, Scores: d.Scores, KitID: d.KitID, Appearance: d.Appearance.appearance(), Prepared: d.Prepared}
	}
	return c
}

func prepareRosterOrder(c *founder.Command, current founder.State) {
	switch c.Kind {
	case founder.RollAttributes:
		var seed [8]byte
		rand.Read(seed[:])
		c.Seed = binary.LittleEndian.Uint64(seed[:])
	case founder.UpdateDraft, founder.SaveHero:
		if c.Draft != nil && current.Pending != nil {
			c.Draft.Appearance.Seed = current.Pending.Appearance.Seed
		}
	case founder.ChangeAppearance:
		for _, h := range current.Heroes {
			if c.Appearance != nil && h.ID == c.HeroID {
				c.Appearance.Seed = h.Appearance.Seed
			}
		}
	}
}

type rosterName struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type rosterHero struct {
	rosterName
	Class       founder.Class         `json:"class"`
	Level       int                   `json:"level"`
	Ancestry    founder.Ancestry      `json:"ancestry"`
	Gender      founder.Gender        `json:"gender"`
	Appearance  rosterAppearance      `json:"appearance"`
	HP          int                   `json:"hp"`
	MaxHP       int                   `json:"max_hp"`
	Condition   founder.Condition     `json:"condition"`
	Experience  founder.Experience    `json:"experience"`
	Weapon      string                `json:"weapon"`
	Gear        string                `json:"gear"`
	Defense     int                   `json:"defense"`
	AP          int                   `json:"action_points"`
	Aim         int                   `json:"aim"`
	DamageSides int                   `json:"damage_sides"`
	DamageBonus int                   `json:"damage_bonus"`
	StrikeAP    int                   `json:"strike_ap"`
	Prepared    []founder.PreparedUse `json:"prepared"`
	Specialty   *founder.Specialty    `json:"specialty,omitempty"`
}

type founderMCPState struct {
	Revision     int64        `json:"revision"`
	Town         *rosterName  `json:"town,omitempty"`
	Purse        int          `json:"purse"`
	Heroes       []rosterHero `json:"heroes"`
	Pending      *rosterDraft `json:"pending,omitempty"`
	Confirmed    bool         `json:"confirmed"`
	ReadyToTrain []string     `json:"ready_to_train"`
}

type founderMCPReceipt struct {
	CommandID string          `json:"command_id"`
	State     founderMCPState `json:"state"`
}

func rosterState(s founder.State) founderMCPState {
	out := founderMCPState{Revision: s.Revision, Purse: s.Purse, Confirmed: s.Confirmed, Heroes: []rosterHero{}, ReadyToTrain: []string{}}
	if t := s.Town; t != nil {
		out.Town = &rosterName{t.ID, t.Name}
	}
	if d := s.Pending; d != nil {
		out.Pending = &rosterDraft{HeroID: d.HeroID, Name: d.Name, Class: d.Class, Ancestry: d.Ancestry, Gender: d.Gender,
			Background: d.Background, BackgroundSkill: d.BackgroundSkill, Scores: d.Scores, KitID: d.KitID, Appearance: visibleAppearance(d.Appearance), Prepared: d.Prepared}
	}
	names := founder.DisplayNames{}
	for _, h := range s.Heroes {
		// Match inspectHero and sheetLines, including the equipped weapon.
		sheet := h.Sheet()
		out.Heroes = append(out.Heroes, rosterHero{
			rosterName: rosterName{h.ID, names.Next(h.Name)}, Class: h.Class, Level: h.Level, Ancestry: h.Ancestry, Gender: h.Gender.Effective(),
			Appearance: visibleAppearance(h.Appearance), HP: h.HP, MaxHP: h.MaxHP, Condition: h.Condition(), Experience: h.Experience,
			Weapon: h.EquippedWeapon().Name, Gear: h.Gear.Name, Defense: sheet.Defense, AP: sheet.ActionPoints, Aim: sheet.Aim,
			DamageSides: sheet.DamageSides, DamageBonus: sheet.DamageBonus, StrikeAP: sheet.StrikeAP, Prepared: h.Prepared, Specialty: h.Specialty,
		})
		if h.ReadyToTrain() {
			out.ReadyToTrain = append(out.ReadyToTrain, h.ID)
		}
	}
	return out
}

// List the selections the character editor actually offers, including each
// class's available background skills. Combat calculations stay in the game.
type rosterCatalog struct {
	Classes    []rosterClass    `json:"classes"`
	Ancestries []rosterName     `json:"ancestries"`
	Genders    []founder.Gender `json:"genders"`
	Faces      []string         `json:"faces"`
	FacialHair []string         `json:"facial_hair"`
	HairColors []string         `json:"hair_colors"`
	Palettes   []string         `json:"palettes"`
}

type rosterClass struct {
	ID               founder.Class              `json:"id"`
	Summary          string                     `json:"summary"`
	HitDie           int                        `json:"hit_die"`
	Known            []founder.Spell            `json:"known"`
	AtWill           []founder.Spell            `json:"at_will"`
	PreparationSlots int                        `json:"preparation_slots"`
	Backgrounds      []founder.BackgroundOption `json:"backgrounds"`
	Kits             []rosterKit                `json:"kits"`
}

type rosterKit struct {
	rosterName
	Weapon      string   `json:"weapon"`
	Armor       string   `json:"armor"`
	Shield      bool     `json:"shield"`
	DamageSides int      `json:"damage_sides"`
	Range       int      `json:"range"`
	AP          int      `json:"ap"`
	Pack        []string `json:"pack"`
}

func visibleCatalog(v world.FounderCatalog) rosterCatalog {
	out := rosterCatalog{Genders: founder.Genders(), Faces: founder.FaceShapes(), FacialHair: founder.FacialHairStyles(), HairColors: founder.HairColors(), Palettes: founder.Palettes()}
	for _, a := range v.Ancestries {
		out.Ancestries = append(out.Ancestries, rosterName{string(a.ID), a.ID.Label()})
	}
	for _, c := range v.Classes {
		class := rosterClass{ID: c.ID, Summary: c.Summary, HitDie: c.HitDie, Known: c.Known, AtWill: c.AtWill, PreparationSlots: c.PreparationSlots}
		for _, b := range founder.Backgrounds() {
			b.Skills = founder.SkillChoices(c.ID, b.ID)
			if len(b.Skills) > 0 {
				class.Backgrounds = append(class.Backgrounds, b)
			}
		}
		for _, k := range c.Kits {
			kit := rosterKit{rosterName: rosterName{k.ID, k.Name}, Weapon: k.Weapon.Name, Armor: k.Armor.Name, Shield: k.Shield,
				DamageSides: k.Weapon.DamageSides, Range: k.Weapon.Range, AP: k.Weapon.AP}
			for _, item := range k.Pack {
				name := item.Name
				if item.Quantity > 1 {
					name += fmt.Sprintf(" ×%d", item.Quantity)
				}
				kit.Pack = append(kit.Pack, name)
			}
			class.Kits = append(class.Kits, kit)
		}
		out.Classes = append(out.Classes, class)
	}
	return out
}
