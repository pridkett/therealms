package founder

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	ScoreBudget = 72
	MinScore    = 3
	MaxScore    = 18
)

type Ability string

const (
	Strength     Ability = "strength"
	Dexterity    Ability = "dexterity"
	Constitution Ability = "constitution"
	Intelligence Ability = "intelligence"
	Wisdom       Ability = "wisdom"
	Charisma     Ability = "charisma"
)

type Scores struct {
	Strength     int `json:"strength"`
	Dexterity    int `json:"dexterity"`
	Constitution int `json:"constitution"`
	Intelligence int `json:"intelligence"`
	Wisdom       int `json:"wisdom"`
	Charisma     int `json:"charisma"`
}

func (s Scores) values() [6]int {
	return [6]int{s.Strength, s.Dexterity, s.Constitution, s.Intelligence, s.Wisdom, s.Charisma}
}

func (s Scores) Total() int {
	total := 0
	for _, value := range s.values() {
		total += value
	}
	return total
}

func (s Scores) forAbility(ability Ability) int {
	switch ability {
	case Strength:
		return s.Strength
	case Dexterity:
		return s.Dexterity
	case Constitution:
		return s.Constitution
	case Intelligence:
		return s.Intelligence
	case Wisdom:
		return s.Wisdom
	case Charisma:
		return s.Charisma
	}
	return 0
}

// AbilityModifier rounds down for odd scores below ten as well.
func AbilityModifier(score int) int {
	delta := score - 10
	if delta < 0 && delta%2 != 0 {
		delta--
	}
	return delta / 2
}

func (s Scores) modifiers() Scores {
	return Scores{AbilityModifier(s.Strength), AbilityModifier(s.Dexterity), AbilityModifier(s.Constitution),
		AbilityModifier(s.Intelligence), AbilityModifier(s.Wisdom), AbilityModifier(s.Charisma)}
}

type Preparation struct {
	Spell Spell `json:"spell"`
	Uses  int   `json:"uses"`
}

type PreparedUse struct {
	Spell     Spell `json:"spell"`
	Prepared  int   `json:"prepared"`
	Remaining int   `json:"remaining"`
}

type Draft struct {
	HeroID          string        `json:"hero_id,omitempty"`
	Name            string        `json:"name"`
	Class           Class         `json:"class"`
	Ancestry        Ancestry      `json:"ancestry"`
	Gender          Gender        `json:"gender,omitempty"`
	Background      Background    `json:"background"`
	BackgroundSkill Skill         `json:"background_skill"`
	Scores          Scores        `json:"scores"`
	KitID           string        `json:"kit_id"`
	Appearance      Appearance    `json:"appearance"`
	Prepared        []Preparation `json:"prepared"`
}

type Experience struct {
	Numerator   int64 `json:"numerator"`
	Denominator int64 `json:"denominator"`
}

type Hero struct {
	ID              string        `json:"id"`
	Name            string        `json:"name"`
	Class           Class         `json:"class"`
	Ancestry        Ancestry      `json:"ancestry"`
	Gender          Gender        `json:"gender,omitempty"`
	Background      Background    `json:"background"`
	BackgroundSkill Skill         `json:"background_skill"`
	Scores          Scores        `json:"scores"`
	Level           int           `json:"level"`
	Specialty       *Specialty    `json:"specialty,omitempty"`
	Experience      Experience    `json:"experience"`
	HP              int           `json:"hp"`
	Stabilized      bool          `json:"stabilized,omitempty"`
	Destroyed       bool          `json:"gone,omitempty"`
	MaxHP           int           `json:"max_hp"`
	Skills          []Skill       `json:"skills"`
	TrainedSaves    []Ability     `json:"trained_saves"`
	KnownSpells     []Spell       `json:"known_spells"`
	AtWillSpells    []Spell       `json:"at_will_spells"`
	Prepared        []PreparedUse `json:"prepared"`
	Gear            Kit           `json:"gear"`
	Readied         *ReadiedGear  `json:"readied,omitempty"`
	Appearance      Appearance    `json:"appearance"`
	Location        string        `json:"location"`
}

type Sheet struct {
	Modifiers    Scores          `json:"modifiers"`
	Proficiency  int             `json:"proficiency"`
	HitPoints    int             `json:"hit_points"`
	HP           int             `json:"hp"`
	Defense      int             `json:"defense"`
	ActionPoints int             `json:"action_points"`
	Aim          int             `json:"aim"`
	DamageSides  int             `json:"damage_sides"`
	DamageBonus  int             `json:"damage_bonus"`
	StrikeAP     int             `json:"strike_ap"`
	AttackRange  int             `json:"attack_range"`
	Saves        map[Ability]int `json:"saves"`
	Skills       map[Skill]int   `json:"skills"`
}

var skillAbilities = map[Skill]Ability{
	Athletics: Strength,
	Locks:     Dexterity, Stealth: Dexterity, Traps: Dexterity,
	Arcana: Intelligence, Investigation: Intelligence, Religion: Intelligence,
	Medicine: Wisdom, Perception: Wisdom, Survival: Wisdom,
	Influence: Charisma,
}

var abilities = [...]Ability{Strength, Dexterity, Constitution, Intelligence, Wisdom, Charisma}

func (h Hero) Sheet() Sheet {
	mods := h.Scores.modifiers()
	proficiency := ProficiencyAtLevel(h.Level)
	defenseDex := mods.Dexterity
	if h.Gear.Armor.DexLimit > 0 {
		defenseDex = min(h.Gear.Armor.DexLimit, defenseDex)
	}
	defense := h.Gear.Armor.Defense + defenseDex
	if h.EquippedShield() {
		defense += 2
	} else if h.Class == Monk && h.Gear.Armor.ID == robes.ID {
		defense += max(0, mods.Wisdom)
	}
	weapon := h.EquippedWeapon()
	ability := mods.forAbility(weapon.Ability)
	aim := ability + proficiency
	damageBonus := 0
	if weapon.DamageAbility {
		damageBonus = ability
	}
	if h.Readied != nil {
		aim += h.Readied.Aim
		damageBonus += h.Readied.Damage
	}
	saves := make(map[Ability]int, len(abilities))
	for _, save := range abilities {
		saves[save] = mods.forAbility(save)
		if slices.Contains(h.TrainedSaves, save) {
			saves[save] += proficiency
		}
	}
	skills := make(map[Skill]int, len(skillAbilities))
	for skill, ability := range skillAbilities {
		skills[skill] = mods.forAbility(ability)
		if slices.Contains(h.Skills, skill) {
			skills[skill] += h.skillTraining(skill, proficiency)
		}
	}
	if specialty := h.Specialty; specialty != nil {
		if specialty.Discipline == Assassin && weapon.Range == 1 {
			damageBonus += specialty.Rank
		}
		if specialty.Discipline == DarkCleric {
			saves[Wisdom] += specialty.Rank
		}
	}
	return Sheet{
		Modifiers: mods, Proficiency: proficiency, HitPoints: h.MaxHP, HP: h.HP, Defense: defense,
		ActionPoints: 8, Aim: aim, DamageSides: weapon.DamageSides, DamageBonus: damageBonus,
		StrikeAP: weapon.AP, AttackRange: weapon.Range, Saves: saves, Skills: skills,
	}
}

// Preview shows the consequences of current scores even while points are still
// being allocated. Saving a hero requires the full budget.
func (d Draft) Preview() (Sheet, error) {
	if err := d.validate(false); err != nil {
		return Sheet{}, err
	}
	return d.hero("").Sheet(), nil
}

func DefaultDraft(class Class) (Draft, error) {
	option, ok := classFor(class)
	if !ok {
		return Draft{}, fmt.Errorf("%w: choose a starting class", ErrInvalid)
	}
	draft := Draft{Class: class, Ancestry: Human, Gender: DefaultGender, Appearance: Appearance{Face: "broad", Palette: "river"},
		KitID: Kits(class)[0].ID}
	switch class {
	case Fighter:
		draft.Name, draft.Background = "Ida", Soldier
		draft.Scores = Scores{16, 12, 14, 8, 12, 10}
	case Thief:
		draft.Name, draft.Background = "Ilen", Scout
		draft.Scores = Scores{8, 16, 12, 12, 14, 10}
	case Cleric:
		draft.Name, draft.Background = "Mara", Acolyte
		draft.Scores = Scores{12, 10, 14, 10, 16, 10}
		draft.Prepared = []Preparation{{Cure, 2}}
	case Wizard:
		draft.Name, draft.Background = "Tovin", Artisan
		draft.Scores = Scores{8, 14, 12, 16, 12, 10}
		draft.Prepared = []Preparation{{Binding, 1}}
	case Ranger:
		draft.Name, draft.Background = "Alden", Soldier
		draft.Scores = Scores{12, 16, 14, 8, 12, 10}
	case Bard:
		draft.Name, draft.Background = "Carys", Artisan
		draft.Scores = Scores{8, 14, 12, 10, 12, 16}
		draft.Prepared = []Preparation{{CharmPerson, 1}}
		draft.Appearance.Palette = "slate"
	case Monk:
		draft.Name, draft.Background = "Suri", Acolyte
		draft.Scores = Scores{10, 16, 14, 8, 14, 10}
		draft.Appearance.Palette = "ember"
	case Druid:
		draft.Name, draft.Background = "Rowan", Scout
		draft.Scores = Scores{8, 14, 14, 10, 16, 10}
		draft.Prepared = []Preparation{{Cure, 1}, {Entangle, 1}}
		draft.Appearance.Palette = "forest"
	}
	draft.BackgroundSkill = backgroundSkills(draft.Background, option)[0]
	return draft, nil
}

func Presets() []Draft {
	var presets []Draft
	for _, class := range []Class{Fighter, Thief, Cleric, Wizard} {
		draft, _ := DefaultDraft(class)
		presets = append(presets, draft)
	}
	return presets
}

// RollScores makes an editable suggestion. Six 4d6-drop-low rolls are
// adjusted to the founder's fixed budget before they are assigned by class.
func RollScores(class Class, seed uint64) (Scores, error) {
	return rollScores(class, seed, true)
}

func rollScores(class Class, seed uint64, normalize bool) (Scores, error) {
	var priority [6]int
	switch class {
	case Fighter:
		priority = [6]int{0, 2, 1, 4, 5, 3}
	case Thief:
		priority = [6]int{1, 4, 2, 3, 5, 0}
	case Cleric:
		priority = [6]int{4, 2, 0, 5, 1, 3}
	case Wizard:
		priority = [6]int{3, 1, 2, 4, 5, 0}
	case Ranger:
		priority = [6]int{1, 2, 4, 0, 5, 3}
	case Bard:
		priority = [6]int{5, 1, 2, 4, 3, 0}
	case Monk:
		priority = [6]int{1, 4, 2, 0, 5, 3}
	case Druid:
		priority = [6]int{4, 2, 1, 3, 5, 0}
	default:
		return Scores{}, fmt.Errorf("%w: choose a starting class", ErrInvalid)
	}
	random := rand.New(rand.NewPCG(seed, 0x6a09e667f3bcc909))
	rolled := [6]int{}
	total := 0
	for index := range rolled {
		sum, lowest := 0, 6
		for range 4 {
			die := random.IntN(6) + 1
			sum += die
			lowest = min(die, lowest)
		}
		rolled[index] = sum - lowest
		total += rolled[index]
	}
	for normalize && total != ScoreBudget {
		change := 1
		if total > ScoreBudget {
			change = -1
		}
		for _, index := range random.Perm(len(rolled)) {
			adjusted := rolled[index] + change
			if adjusted >= MinScore && adjusted <= MaxScore {
				rolled[index] = adjusted
				total += change
				break
			}
		}
	}
	slices.Sort(rolled[:])
	var assigned [6]int
	for rank, attribute := range priority {
		assigned[attribute] = rolled[len(rolled)-1-rank]
	}
	return Scores{assigned[0], assigned[1], assigned[2], assigned[3], assigned[4], assigned[5]}, nil
}

func (d Draft) validate(complete bool) error {
	name := strings.TrimSpace(d.Name)
	if (complete && name == "") || !utf8.ValidString(d.Name) || utf8.RuneCountInString(name) > 32 {
		return fmt.Errorf("%w: enter an adventurer name up to 32 characters", ErrInvalid)
	}
	for _, char := range d.Name {
		if !unicode.IsGraphic(char) {
			return fmt.Errorf("%w: enter a printable adventurer name", ErrInvalid)
		}
	}
	class, ok := classFor(d.Class)
	if !ok {
		return fmt.Errorf("%w: choose a starting class", ErrInvalid)
	}
	if !slices.ContainsFunc(Ancestries(), func(option AncestryOption) bool { return option.ID == d.Ancestry }) {
		return fmt.Errorf("%w: choose a supported ancestry", ErrInvalid)
	}
	if gender := d.Gender.Effective(); gender != Female && gender != Male {
		return fmt.Errorf("%w: choose a supported gender", ErrInvalid)
	}
	if !slices.Contains(backgroundSkills(d.Background, class), d.BackgroundSkill) {
		return fmt.Errorf("%w: choose a distinct trained skill from this background", ErrInvalid)
	}
	if !validAppearance(d.Appearance) {
		return fmt.Errorf("%w: choose an available face and palette", ErrInvalid)
	}
	for _, score := range d.Scores.values() {
		if score < MinScore || score > MaxScore {
			return fmt.Errorf("%w: each ability score must be between %d and %d", ErrInvalid, MinScore, MaxScore)
		}
	}
	if complete && d.Scores.Total() != ScoreBudget {
		return fmt.Errorf("%w: allocate exactly %d ability points", ErrInvalid, ScoreBudget)
	}
	if !slices.ContainsFunc(Kits(d.Class), func(kit Kit) bool { return kit.ID == d.KitID }) {
		return fmt.Errorf("%w: choose a starting kit for this class", ErrInvalid)
	}
	uses := 0
	chosen := make(map[Spell]bool, len(d.Prepared))
	for _, prepared := range d.Prepared {
		if !slices.Contains(class.Known, prepared.Spell) || slices.Contains(class.AtWill, prepared.Spell) ||
			prepared.Uses <= 0 || prepared.Uses > class.PreparationSlots || chosen[prepared.Spell] {
			return fmt.Errorf("%w: choose positive, unique uses of a preparable spell", ErrInvalid)
		}
		uses += prepared.Uses
		chosen[prepared.Spell] = true
	}
	if uses > class.PreparationSlots {
		return fmt.Errorf("%w: preparation exceeds the starting spell slots", ErrInvalid)
	}
	return nil
}

func validAppearance(appearance Appearance) bool {
	return slices.Contains(Faces(), appearance.Face) && slices.Contains(Palettes(), appearance.Palette)
}

func (d Draft) hero(town string) Hero {
	class, _ := classFor(d.Class)
	gear := Kits(d.Class)
	kit := gear[slices.IndexFunc(gear, func(kit Kit) bool { return kit.ID == d.KitID })]
	hp := max(1, class.HitDie+AbilityModifier(d.Scores.Constitution))
	var prepared []PreparedUse
	for _, spell := range d.Prepared {
		prepared = append(prepared, PreparedUse{spell.Spell, spell.Uses, spell.Uses})
	}
	return Hero{
		ID: d.HeroID, Name: strings.TrimSpace(d.Name), Class: d.Class, Ancestry: d.Ancestry, Gender: d.Gender.Effective(),
		Background: d.Background, BackgroundSkill: d.BackgroundSkill, Scores: d.Scores,
		Level: 1, Experience: Experience{Denominator: 1}, HP: hp, MaxHP: hp,
		Skills: append(slices.Clone(class.Skills), d.BackgroundSkill), TrainedSaves: slices.Clone(class.Saves),
		KnownSpells: slices.Clone(class.Known), AtWillSpells: slices.Clone(class.AtWill), Prepared: prepared,
		Gear: kit, Appearance: d.Appearance, Location: town,
	}
}

func (h Hero) draft() Draft {
	var preparation []Preparation
	for _, spell := range h.Prepared {
		preparation = append(preparation, Preparation{spell.Spell, spell.Prepared})
	}
	return Draft{
		HeroID: h.ID, Name: h.Name, Class: h.Class, Ancestry: h.Ancestry, Gender: h.Gender.Effective(), Background: h.Background,
		BackgroundSkill: h.BackgroundSkill, Scores: h.Scores, KitID: h.Gear.ID, Appearance: h.Appearance,
		Prepared: preparation,
	}
}
