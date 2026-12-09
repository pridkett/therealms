package founder

import (
	"slices"
	"strings"
)

type Class string

const (
	Fighter Class = "fighter"
	Thief   Class = "thief"
	Cleric  Class = "cleric"
	Wizard  Class = "wizard"
	Ranger  Class = "ranger"
	Bard    Class = "bard"
	Monk    Class = "monk"
	Druid   Class = "druid"
)

type Ancestry string

const (
	Human    Ancestry = "human"
	Dwarf    Ancestry = "dwarf"
	Elf      Ancestry = "elf"
	Halfling Ancestry = "halfling"
	Tiefling Ancestry = "tiefling"
	Gnome    Ancestry = "gnome"
	HalfElf  Ancestry = "half-elf"
	HalfOrc  Ancestry = "half-orc"
)

func (a Ancestry) Label() string {
	switch a {
	case HalfElf:
		return "Half-Elf"
	case HalfOrc:
		return "Half-Orc"
	case "":
		return ""
	default:
		id := string(a)
		return strings.ToUpper(id[:1]) + id[1:]
	}
}

type Background string

const (
	Artisan Background = "artisan"
	Scout   Background = "scout"
	Acolyte Background = "acolyte"
	Soldier Background = "soldier"
)

type Skill string

const (
	Athletics     Skill = "athletics"
	Arcana        Skill = "arcana"
	Investigation Skill = "investigation"
	Influence     Skill = "influence"
	Locks         Skill = "locks"
	Medicine      Skill = "medicine"
	Perception    Skill = "perception"
	Religion      Skill = "religion"
	Stealth       Skill = "stealth"
	Survival      Skill = "survival"
	Traps         Skill = "traps"
)

type Spell string

const (
	Cure        Spell = "cure"
	Spark       Spell = "spark"
	Binding     Spell = "binding"
	CharmPerson Spell = "charm_person"
	Thorn       Spell = "thorn"
	Entangle    Spell = "entangle"
)

type ClassOption struct {
	ID               Class     `json:"id"`
	Summary          string    `json:"summary"`
	HitDie           int       `json:"hit_die"`
	Skills           []Skill   `json:"skills"`
	Saves            []Ability `json:"saves"`
	Known            []Spell   `json:"known"`
	AtWill           []Spell   `json:"at_will"`
	PreparationSlots int       `json:"preparation_slots"`
}

var classOptions = []ClassOption{
	{ID: Fighter, Summary: "Hold the front rank with mail and shield. Choose a sword or hand axe.",
		HitDie: 10, Skills: []Skill{Athletics}, Saves: []Ability{Strength, Constitution}},
	{ID: Thief, Summary: "Scout ahead, search for traps and open locks. Fight with a dagger or shortbow.",
		HitDie: 8, Skills: []Skill{Locks, Stealth, Traps}, Saves: []Ability{Dexterity, Intelligence}},
	{ID: Cleric, HitDie: 8, Skills: []Skill{Medicine, Religion}, Saves: []Ability{Wisdom, Charisma},
		Summary: "Keep the company standing with Cure. Carry a mace and shield to support the front rank.",
		Known:   []Spell{Cure}, PreparationSlots: 2},
	{ID: Wizard, HitDie: 6, Skills: []Skill{Arcana, Investigation}, Saves: []Ability{Intelligence, Wisdom},
		Summary: "Cast Spark at will. Prepare Binding to stop enemies before they reach the company.",
		Known:   []Spell{Spark, Binding}, AtWill: []Spell{Spark}, PreparationSlots: 1},
	{ID: Ranger, Summary: "Scout the wilds and cover the company with a shortbow. Dexterity sharpens your aim and defense.",
		HitDie: 10, Skills: []Skill{Perception, Survival}, Saves: []Ability{Strength, Dexterity}},
	{ID: Bard, HitDie: 8, Skills: []Skill{Influence, Investigation}, Saves: []Ability{Dexterity, Charisma},
		Summary: "Use trained Influence in parley. Prepare Charm Person for a humanoid opponent or Cure to aid an ally.",
		Known:   []Spell{CharmPerson, Cure}, PreparationSlots: 1},
	{ID: Monk, Summary: "Use 2 AP unarmed strikes or a staff. Wisdom raises defense in robes when you carry no shield.",
		HitDie: 8, Skills: []Skill{Athletics, Perception}, Saves: []Ability{Dexterity, Wisdom}},
	{ID: Druid, HitDie: 8, Skills: []Skill{Medicine, Survival}, Saves: []Ability{Intelligence, Wisdom},
		Summary: "Cast Thorn at will. Prepare Cure and Entangle. The roots can bind allies as well as enemies.",
		Known:   []Spell{Thorn, Cure, Entangle}, AtWill: []Spell{Thorn}, PreparationSlots: 2},
}

func Classes() []ClassOption {
	classes := make([]ClassOption, len(classOptions))
	for i, candidate := range classOptions {
		candidate.Skills = slices.Clone(candidate.Skills)
		candidate.Saves = slices.Clone(candidate.Saves)
		candidate.Known = slices.Clone(candidate.Known)
		candidate.AtWill = slices.Clone(candidate.AtWill)
		classes[i] = candidate
	}
	return classes
}

func classFor(id Class) (ClassOption, bool) {
	for _, class := range classOptions {
		if class.ID == id {
			return class, true
		}
	}
	return ClassOption{}, false
}

type AncestryOption struct {
	ID         Ancestry `json:"id"`
	Silhouette string   `json:"silhouette"`
	RuleTraits []string `json:"rule_traits"`
}

func Ancestries() []AncestryOption {
	// The first creator uses ancestry for appearance. None of these
	// silhouettes alters the starting ability or hit point budget.
	return []AncestryOption{
		{Human, "human", []string{}}, {Dwarf, "dwarf", []string{}},
		{Elf, "elf", []string{}}, {Halfling, "halfling", []string{}},
		{Tiefling, "tiefling", []string{}}, {Gnome, "gnome", []string{}},
		{HalfElf, "half-elf", []string{}}, {HalfOrc, "half-orc", []string{}},
	}
}

type BackgroundOption struct {
	ID     Background `json:"id"`
	Skills []Skill    `json:"skills"`
}

func Backgrounds() []BackgroundOption {
	return []BackgroundOption{
		{Artisan, []Skill{Investigation, Locks}},
		{Scout, []Skill{Perception, Survival, Stealth}},
		{Acolyte, []Skill{Religion, Medicine, Investigation}},
		{Soldier, []Skill{Athletics, Perception}},
	}
}

func backgroundSkills(id Background, class ClassOption) []Skill {
	for _, background := range Backgrounds() {
		if background.ID != id {
			continue
		}
		var available []Skill
		for _, skill := range background.Skills {
			if !slices.Contains(class.Skills, skill) {
				available = append(available, skill)
			}
		}
		return available
	}
	return nil
}

func SkillChoices(class Class, background Background) []Skill {
	option, ok := classFor(class)
	if !ok {
		return nil
	}
	return backgroundSkills(background, option)
}

type Appearance struct {
	Face    string `json:"face"`
	Palette string `json:"palette"`
	Seed    uint64 `json:"seed"`
}

func Faces() []string    { return []string{"broad", "narrow", "round", "scarred"} }
func Palettes() []string { return []string{"river", "ember", "forest", "slate"} }

type Item struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Quantity int    `json:"quantity"`
}

type Weapon struct {
	ID            string  `json:"id"`
	Name          string  `json:"name"`
	Ability       Ability `json:"ability"`
	DamageSides   int     `json:"damage_sides"`
	DamageAbility bool    `json:"damage_ability"`
	AP            int     `json:"ap"`
	Range         int     `json:"range"`
	Ammunition    string  `json:"ammunition,omitempty"`
}

type Armor struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Defense  int    `json:"defense"`
	DexLimit int    `json:"dex_limit,omitempty"`
}

type Kit struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Class  Class  `json:"class"`
	Weapon Weapon `json:"weapon"`
	Armor  Armor  `json:"armor"`
	Shield bool   `json:"shield"`
	Pack   []Item `json:"pack"`
}

var (
	chainShirt = Armor{"chain-shirt", "Chain shirt", 13, 2}
	leather    = Armor{"leather", "Leather coat", 11, 0}
	robes      = Armor{"robes", "Field robes", 10, 0}
	shortbow   = Weapon{"shortbow", "Shortbow", Dexterity, 6, true, 4, 6, "arrow"}
)

var kits = []Kit{
	{ID: "sword-and-shield", Name: "Sword and shield", Class: Fighter,
		Weapon: Weapon{"sword", "Sword", Strength, 8, true, 3, 1, ""}, Armor: chainShirt, Shield: true},
	{ID: "axe-and-shield", Name: "Axe and shield", Class: Fighter,
		Weapon: Weapon{"axe", "Hand axe", Strength, 6, true, 3, 1, ""}, Armor: chainShirt, Shield: true},
	{ID: "dagger-and-tools", Name: "Dagger and lock tools", Class: Thief,
		Weapon: Weapon{"dagger", "Dagger", Dexterity, 4, true, 3, 1, ""}, Armor: leather,
		Pack: []Item{{"lock-tools", "Lock tools", 1}}},
	{ID: "bow-and-tools", Name: "Shortbow and lock tools", Class: Thief,
		Weapon: shortbow, Armor: leather, Pack: []Item{{"lock-tools", "Lock tools", 1}, {"arrow", "Arrows", 20}}},
	{ID: "mace-and-shield", Name: "Mace and shield", Class: Cleric,
		Weapon: Weapon{"mace", "Mace", Strength, 6, true, 3, 1, ""}, Armor: chainShirt, Shield: true},
	{ID: "spark-and-focus", Name: "Spark and focus", Class: Wizard,
		Weapon: Weapon{"spark", "Spark", Intelligence, 6, false, 3, 6, ""}, Armor: robes,
		Pack: []Item{{"focus", "Focus", 1}}},
	{ID: "bow-and-quiver", Name: "Bow and quiver", Class: Ranger,
		Weapon: shortbow, Armor: leather,
		Pack: []Item{{"arrow", "Arrows", 20}}},
	{ID: "rapier-and-lute", Name: "Rapier and lute", Class: Bard,
		Weapon: Weapon{"rapier", "Rapier", Dexterity, 6, true, 3, 1, ""}, Armor: leather,
		Pack: []Item{{"lute", "Lute", 1}}},
	{ID: "wrapped-hands", Name: "Wrapped hands", Class: Monk,
		Weapon: Weapon{"unarmed", "Unarmed strike", Dexterity, 4, false, 2, 1, ""}, Armor: robes},
	{ID: "staff-and-wraps", Name: "Staff and wraps", Class: Monk,
		Weapon: Weapon{"quarterstaff", "Quarterstaff", Dexterity, 6, true, 3, 1, ""}, Armor: robes},
	{ID: "thorn-and-staff", Name: "Thorn and oak staff", Class: Druid,
		Weapon: Weapon{"thorn", "Thorn", Wisdom, 4, false, 3, 4, ""}, Armor: robes,
		Pack: []Item{{"oak-focus", "Oak staff", 1}}},
}

func Kits(class Class) []Kit {
	var result []Kit
	for _, kit := range kits {
		if kit.Class == class {
			kit.Pack = slices.Clone(kit.Pack)
			result = append(result, kit)
		}
	}
	return result
}

type TownOffer struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Output   string `json:"output"`
	Landmark string `json:"landmark"`
	Clue     string `json:"clue"`
}

func TownOffers() []TownOffer {
	return []TownOffer{
		{"westgate-ford", "Westgate", "stone", "The river ford", "Wagon ruts lead toward the old pump house."},
		{"stoneford-rise", "Stoneford Rise", "grain", "The orchard ridge", "A pruner's trail follows the dyke below the ridge."},
	}
}
