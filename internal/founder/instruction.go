package founder

import (
	"errors"
	"slices"
)

type Discipline string

const (
	Illusionist Discipline = "illusionist"
	Assassin    Discipline = "assassin"
	DarkCleric  Discipline = "dark-cleric"

	InductionLevel = 11
	MaxSchoolRank  = 3
)

type Specialty struct {
	Discipline Discipline `json:"discipline"`
	Rank       int        `json:"rank"`
	InductedAt int        `json:"inducted_at"`
}

type School struct {
	Discipline Discipline `json:"discipline"`
	Class      Class      `json:"class"`
	Name       string     `json:"name"`
	Benefit    string     `json:"benefit"`
	TradeOff   string     `json:"trade_off"`
}

var schools = [...]School{
	{Illusionist, Wizard, "Illusion school", "Decoy cover adds one defense per school rank while defending.",
		"General Arcana proficiency stays at the level held at induction. Current spells stay learned."},
	{Assassin, Thief, "Assassin school", "Melee strikes gain one damage per school rank.",
		"Lock proficiency stays at the level held at induction."},
	{DarkCleric, Cleric, "Dark cleric school", "Wisdom saves gain one point per school rank.",
		"Cure restores one fewer HP per rank in battle and camp, with a minimum of one."},
}

var (
	ErrTraining  = errors.New("the adventurer is not eligible to train to the next level")
	ErrInduction = errors.New("this adventurer cannot join that master school")
)

func Schools() []School { return slices.Clone(schools[:]) }

func SchoolFor(d Discipline) (School, bool) {
	for _, school := range schools {
		if d == school.Discipline {
			return school, true
		}
	}
	return School{}, false
}

func (h Hero) ReadyToTrain() bool {
	return h.Level >= 1 && h.Level < MaximumLevel &&
		h.Experience.Numerator/max(1, h.Experience.Denominator) >= MinimumExperience(h.Level+1)
}

func ProficiencyAtLevel(level int) int { return (max(1, level)-1)/4 + 2 }

func (h Hero) TrainingGain() int {
	class, ok := classFor(h.Class)
	if !ok {
		return 0
	}
	return max(1, class.HitDie/2+1+AbilityModifier(h.Scores.Constitution))
}

func (h Hero) Tuition() int {
	fee := 10 * (h.Level + 1)
	if h.Specialty != nil {
		fee *= 2
	}
	return fee
}

func (h Hero) CanInduct(d Discipline) bool {
	school, exists := SchoolFor(d)
	return exists && h.Class == school.Class && h.Level >= InductionLevel && h.Condition() == Conscious && h.Specialty == nil
}

func (h Hero) Induct(d Discipline) (Hero, error) {
	if !h.CanInduct(d) {
		return h, ErrInduction
	}
	h.Specialty = &Specialty{Discipline: d, Rank: 1, InductedAt: h.Level}
	return h, nil
}

func (h Hero) Train() (Hero, error) {
	gain := h.TrainingGain()
	if !h.ReadyToTrain() || h.Condition() != Conscious || gain == 0 {
		return h, ErrTraining
	}
	h.Level++
	h.MaxHP += gain
	h.HP += gain
	if h.Specialty != nil {
		rank := *h.Specialty
		rank.Rank = min(MaxSchoolRank, rank.Rank+1)
		h.Specialty = &rank
	}
	return h, nil
}

func (h Hero) skillTraining(skill Skill, proficiency int) int {
	if s := h.Specialty; s != nil {
		if s.Discipline == Illusionist && skill == Arcana || s.Discipline == Assassin && skill == Locks {
			return min(proficiency, ProficiencyAtLevel(s.InductedAt))
		}
	}
	return proficiency
}

func (h Hero) DecoyDefense() int {
	if s := h.Specialty; s != nil && s.Discipline == Illusionist {
		return s.Rank
	}
	return 0
}

func (h Hero) CurePenalty() int {
	if s := h.Specialty; s != nil && s.Discipline == DarkCleric {
		return s.Rank
	}
	return 0
}

func CureRecovery(die, penalty int) int { return max(1, die+2-penalty) }
