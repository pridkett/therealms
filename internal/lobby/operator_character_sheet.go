package lobby

import (
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/world"
)

func (e *operatorCharacterEditor) menu(title string, items []screen.Item, info ...string) (door.Key, error) {
	items = append(items, backChoice("Back to character sheet"))
	chosen, err := chooseAdventure(e.visuals.terminal, e.visuals.terminal.GetKey, screen.Menu{
		Title: title, Subtitle: e.hero.Name, Info: info, Items: items, Theme: screen.Amber,
	})
	if err != nil || chosen < 0 {
		return 'B', err
	}
	return door.Key(items[chosen].Key), nil
}

func (e *operatorCharacterEditor) identity() error {
	for {
		hero := &e.hero
		key, err := e.menu("Identity and class", []screen.Item{
			choice('N', "Character name", hero.Name),
			choice('C', "Class", classLabel(hero.Class)),
			choice('A', "Ancestry", hero.Ancestry.Label()),
			choice('G', "Gender", hero.Gender.Label()),
			choice('H', "Background", titleWord(string(hero.Background))),
		})
		if err != nil || key == 'B' {
			return err
		}
		switch key {
		case 'N':
			values, changed, err := editOperatorForm(e.visuals.terminal, e.backdrop(), operatorForm{
				Title: "Rename character", Fields: []operatorField{{Label: "Character name", Value: hero.Name, Limit: world.MaxOperatorHeroName, CP437: true}},
				Validate: func(values []string) string {
					if count := utf8.RuneCountInString(values[0]); count == 0 || count > world.MaxOperatorHeroName {
						return fmt.Sprintf("Enter a name of 1 to %d characters.", world.MaxOperatorHeroName)
					}
					return ""
				},
			})
			if err != nil {
				return err
			}
			if changed {
				hero.Name = values[0]
			}
		case 'C':
			value, selected, err := e.visuals.pickClass(hero.Class)
			if err != nil {
				return err
			}
			if selected && hero.Class != value {
				hero.Class = value
				hero.Specialty = nil
				for _, class := range e.view.Catalog.Classes {
					if class.ID == value {
						hero.KnownSpells = slices.Clone(class.Known)
						hero.AtWillSpells = slices.Clone(class.AtWill)
						break
					}
				}
			}
		case 'A':
			value, selected, err := e.visuals.pickAncestry(hero.VisualIdentity())
			if err != nil {
				return err
			}
			if selected {
				hero.Ancestry = value
			}
		case 'G':
			value, selected, err := e.visuals.pickGender(hero.VisualIdentity())
			if err != nil {
				return err
			}
			if selected {
				hero.Gender = value
			}
		case 'H':
			if err := e.background(); err != nil {
				return err
			}
		}
	}
}

func (e *operatorCharacterEditor) background() error {
	catalog := e.view.Catalog.Backgrounds
	selected := slices.IndexFunc(catalog, func(option founder.BackgroundOption) bool { return option.ID == e.hero.Background })
	options := make([]founderOption, len(catalog))
	for i, item := range catalog {
		subject := founderBackgroundSubjects[item.ID]
		skills := founder.SkillChoices(e.hero.Class, item.ID)
		options[i] = founderOption{label: titleWord(string(item.ID)), description: subject.description,
			art: []founderOptionArt{{id: subject.art}}}
		for _, skill := range skills {
			options[i].facts = append(options[i].facts, founderOptionFact{"Training", titleWord(string(skill))})
		}
	}
	index, err := e.visuals.chooseFounderOption("Choose a background", options, selected)
	if index >= 0 {
		e.hero.Background = catalog[index].ID
	}
	return err
}

func (e *operatorCharacterEditor) health() error {
	for {
		h := &e.hero
		items := []screen.Item{
			choice('H', "Hit points", fmt.Sprintf("%d of %d HP", h.HP, h.MaxHP)),
			choice('L', "Level and experience", fmt.Sprintf("Level %d · %d/%d XP", h.Level, h.Experience.Numerator, max(1, h.Experience.Denominator))),
		}
		if h.Condition() != founder.Conscious {
			items = append(items, choice('R', "Revive character", "Restore the character with at least 1 HP."))
		}
		key, err := e.menu("Health and advancement", items, operatorCharacterCondition(*h))
		if err != nil || key == 'B' {
			return err
		}
		switch key {
		case 'H':
			values, saved, err := editOperatorForm(e.visuals.terminal, e.backdrop(), operatorForm{
				Title: "Edit hit points",
				Fields: []operatorField{
					operatorCharacterIntField("Current HP", int64(h.HP)),
					operatorCharacterIntField("Maximum HP", int64(h.MaxHP)),
				},
				Validate: func(values []string) string {
					hp, hpErr := strconv.Atoi(values[0])
					maximum, maximumErr := strconv.Atoi(values[1])
					if hpErr != nil || maximumErr != nil || hp < -world.MaxOperatorPlayerAmount || maximum < 1 || hp > maximum || maximum > world.MaxOperatorPlayerAmount {
						return "Enter a positive maximum and a current HP up to that maximum. Negative HP is allowed."
					}
					if h.Condition() == founder.Dead && hp > -10 || h.Condition() == founder.Gone && hp > 0 {
						return "Choose Revive character to restore a dead or gone character."
					}
					if operatorCharacterNeedsRevival(e.view.Hero) && !operatorCharacterNeedsRevival(*h) && hp < 1 {
						return "A revived character needs at least 1 HP."
					}
					return ""
				},
			})
			if err != nil {
				return err
			}
			if saved {
				h.HP, _ = strconv.Atoi(values[0])
				h.MaxHP, _ = strconv.Atoi(values[1])
			}
		case 'L':
			values, saved, err := e.characterNumbers("Edit level and experience",
				operatorCharacterNumber{"Level", int64(h.Level), 1, founder.MaximumLevel},
				operatorCharacterNumber{"Experience numerator", h.Experience.Numerator, 0, world.MaxOperatorPlayerAmount},
				operatorCharacterNumber{"Experience denominator", max(1, h.Experience.Denominator), 1, world.MaxOperatorPlayerAmount})
			if err != nil {
				return err
			}
			if saved {
				h.Level = int(values[0])
				h.Experience = founder.Experience{Numerator: values[1], Denominator: values[2]}
			}
		case 'R':
			h.Destroyed, h.Stabilized, h.HP = false, false, max(1, h.HP)
		}
	}
}

func (e *operatorCharacterEditor) abilities() error {
	for {
		s := &e.hero.Scores
		key, err := e.menu("Ability scores", []screen.Item{
			choice('P', "Physical abilities", fmt.Sprintf("Strength %d · Dexterity %d · Constitution %d", s.Strength, s.Dexterity, s.Constitution)),
			choice('M', "Mental abilities", fmt.Sprintf("Intelligence %d · Wisdom %d · Charisma %d", s.Intelligence, s.Wisdom, s.Charisma)),
		}, "Each score can be 3 to 18. These overrides are independent of the founding point budget.")
		if err != nil || key == 'B' {
			return err
		}
		title := "Edit physical abilities"
		scores := [3]*int{&s.Strength, &s.Dexterity, &s.Constitution}
		labels := [3]string{"Strength", "Dexterity", "Constitution"}
		if key == 'M' {
			title = "Edit mental abilities"
			scores = [3]*int{&s.Intelligence, &s.Wisdom, &s.Charisma}
			labels = [3]string{"Intelligence", "Wisdom", "Charisma"}
		}
		numbers := make([]operatorCharacterNumber, len(scores))
		for i, score := range scores {
			numbers[i] = operatorCharacterNumber{labels[i], int64(*score), founder.MinScore, founder.MaxScore}
		}
		values, saved, err := e.characterNumbers(title, numbers...)
		if err != nil {
			return err
		}
		if saved {
			for i, value := range values {
				*scores[i] = int(value)
			}
		}
	}
}

func (e *operatorCharacterEditor) appearance() error {
	for {
		key, err := e.menu("Appearance and artwork", []screen.Item{
			choice('A', "Customize appearance", appearanceSummary(e.hero.Appearance)),
			choice('P', "View portrait", "See the current face, clothing, and ancestry."),
			choice('I', "View battle icon", "See the character at tactical scale."),
			choice('R', "Reroll artwork", "Choose a new face, hair color, and clothing palette."),
			choice('S', "Set appearance seed", strconv.FormatUint(e.hero.Appearance.Seed, 10)),
		})
		if err != nil || key == 'B' {
			return err
		}
		switch key {
		case 'A':
			appearance, saved, err := e.visuals.pickAppearance(e.hero.VisualIdentity())
			if err != nil {
				return err
			}
			if saved {
				e.hero.Appearance = appearance
			}
		case 'P', 'I':
			if err := e.visuals.portrait(e.hero.Name, e.hero.VisualIdentity(), key == 'I'); err != nil {
				return err
			}
		case 'R':
			var seed [8]byte
			if _, err := rand.Read(seed[:]); err != nil {
				return err
			}
			next := binary.LittleEndian.Uint64(seed[:])
			original := e.hero.Appearance.Normalized()
			rerolled := original.WithSeed(next)
			if original.Face == rerolled.Face && original.EffectiveHairColor() == rerolled.EffectiveHairColor() && original.Palette == rerolled.Palette {
				rerolled = original.WithSeed(next + 1)
			}
			e.hero.Appearance = rerolled
			if err := e.visuals.portrait(e.hero.Name, e.hero.VisualIdentity(), false); err != nil {
				return err
			}
		case 'S':
			if err := e.appearanceSeed(); err != nil {
				return err
			}
		}
	}
}

func (e *operatorCharacterEditor) appearanceSeed() error {
	values, saved, err := editOperatorForm(e.visuals.terminal, e.backdrop(), operatorForm{
		Title:  "Set appearance seed",
		Help:   []string{"A seed sets the face, hair color, and clothing palette."},
		Fields: []operatorField{{Label: "Appearance seed", Value: strconv.FormatUint(e.hero.Appearance.Seed, 10), Limit: 20}},
		Validate: func(values []string) string {
			if _, err := strconv.ParseUint(values[0], 10, 64); err != nil {
				return "Enter a whole number from 0 to 18446744073709551615."
			}
			return ""
		},
	})
	if saved {
		seed, _ := strconv.ParseUint(values[0], 10, 64)
		e.hero.Appearance = e.hero.Appearance.WithSeed(seed)
	}
	return err
}

func (e *operatorCharacterEditor) companyGold() error {
	values, saved, err := e.characterNumbers("Edit company gold",
		operatorCharacterNumber{"Company gold", int64(e.gold), 0, world.MaxOperatorPlayerAmount})
	if saved {
		e.gold = int(values[0])
	}
	return err
}

type operatorCharacterNumber struct {
	label    string
	value    int64
	min, max int64
}

func operatorCharacterIntField(label string, value int64) operatorField {
	text := strconv.FormatInt(value, 10)
	return operatorField{Label: label, Value: text, Limit: max(len(text), 11)}
}

func (e *operatorCharacterEditor) characterNumbers(title string, numbers ...operatorCharacterNumber) ([]int64, bool, error) {
	fields := make([]operatorField, len(numbers))
	for i, number := range numbers {
		fields[i] = operatorCharacterIntField(number.label, number.value)
	}
	result := make([]int64, len(numbers))
	values, saved, err := editOperatorForm(e.visuals.terminal, e.backdrop(), operatorForm{
		Title:  title,
		Fields: fields,
		Validate: func(values []string) string {
			for i, text := range values {
				number := numbers[i]
				value, err := strconv.ParseInt(strings.TrimSpace(text), 10, 64)
				if err != nil || value < number.min || value > number.max {
					return fmt.Sprintf("Enter %s from %d to %d.", strings.ToLower(number.label), number.min, number.max)
				}
			}
			return ""
		},
	})
	if err != nil || !saved {
		return nil, saved, err
	}
	for i, text := range values {
		result[i], _ = strconv.ParseInt(text, 10, 64)
	}
	return result, saved, nil
}
