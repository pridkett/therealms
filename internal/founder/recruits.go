package founder

import (
	"math/rand/v2"
	"slices"
)

const MaximumLevel = 20

// MinimumExperience is the total accrued XP required for an attained level.
// Level two starts at 300 XP and each subsequent step costs 300 XP more.
func MinimumExperience(level int) int64 {
	level = max(level, 1)
	return int64((level - 1) * level * 150)
}

func RecruitLevels(heroes []Hero) (median, ceiling int, ready bool) {
	var levels []int
	for _, hero := range heroes {
		switch hero.Condition() {
		case Dead, Gone:
			continue
		case Conscious:
			ready = true
		}
		levels = append(levels, max(1, hero.Level))
	}
	if len(levels) == 0 {
		return 0, 0, false
	}
	slices.Sort(levels)
	return (levels[(len(levels)-1)/2] + levels[len(levels)/2]) / 2, min(MaximumLevel, levels[len(levels)-1]), ready
}

func NewRecruit(class Class, id, name, location string, level int) (Hero, error) {
	if level < 1 || level > MaximumLevel || id == "" || name == "" {
		return Hero{}, ErrInvalid
	}
	draft, err := DefaultDraft(class)
	if err != nil {
		return Hero{}, err
	}
	draft.HeroID, draft.Name = id, name
	hero := draft.hero(location)
	return recruitAtLevel(hero, level), nil
}

func RerollRecruit(candidate Hero, seed uint64) (Hero, error) {
	class, ok := classFor(candidate.Class)
	if !ok {
		return Hero{}, ErrInvalid
	}
	scores, err := rollScores(candidate.Class, seed, false)
	if err != nil {
		return Hero{}, err
	}
	backgrounds := []Background{Artisan, Scout, Acolyte, Soldier}
	backgrounds = slices.DeleteFunc(backgrounds, func(bg Background) bool {
		return bg == candidate.Background || len(backgroundSkills(bg, class)) == 0
	})
	rng := rand.New(rand.NewPCG(seed, 0xa54ff53a5f1d36f1))
	background := backgrounds[rng.IntN(len(backgrounds))]
	options := backgroundSkills(background, class)
	draft := candidate.draft()
	draft.Scores, draft.Background, draft.BackgroundSkill = scores, background, options[rng.IntN(len(options))]
	changed := recruitAtLevel(draft.hero(candidate.Location), candidate.Level)
	changed.Gear, changed.Experience = candidate.Gear, candidate.Experience
	return changed, nil
}

func recruitAtLevel(hero Hero, level int) Hero {
	class, _ := classFor(hero.Class)
	gain := max(1, class.HitDie/2+1+AbilityModifier(hero.Scores.Constitution))
	hero.Level = level
	hero.Experience = Experience{Numerator: MinimumExperience(level), Denominator: 1}
	hero.MaxHP += (level - 1) * gain
	hero.HP = hero.MaxHP
	return hero
}
