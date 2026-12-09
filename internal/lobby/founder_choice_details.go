package lobby

import (
	"fmt"
	"strings"

	"github.com/pridkett/therealms/internal/founder"
)

func founderKitOptions(draft founder.Draft, kits []founder.Kit) ([]founderOption, error) {
	options := make([]founderOption, 0, len(kits))
	for _, kit := range kits {
		draft.KitID = kit.ID
		sheet, err := draft.Preview()
		if err != nil {
			return nil, err
		}
		options = append(options, founderKitOption(kit, sheet))
	}
	return options, nil
}

func founderKitOption(kit founder.Kit, sheet founder.Sheet) founderOption {
	weaponArt := kit.Weapon.ID
	switch kit.Weapon.ID {
	case string(founder.Spark):
		weaponArt = "focus"
	case string(founder.Thorn):
		weaponArt = "oak-focus"
	}
	weaponName := kit.Weapon.Name
	if weaponArt == "unarmed" {
		weaponName = "Hand wraps"
	}
	for _, item := range kit.Pack {
		if item.ID == weaponArt {
			weaponName = item.Name
			break
		}
	}
	figure := []founderOptionArt{{weaponArt, weaponName}, {kit.Armor.ID, kit.Armor.Name}}
	if kit.Weapon.ID == "quarterstaff" {
		figure = append(figure, founderOptionArt{"unarmed", "Hand wraps"})
	}
	armor := kit.Armor.Name
	if kit.Shield {
		armor += " + shield"
		figure = append(figure, founderOptionArt{"shield", "Shield"})
	}
	var supplies []string
	for _, item := range kit.Pack {
		name := item.Name
		if item.Quantity > 1 {
			name += fmt.Sprintf(" ×%d", item.Quantity)
		}
		if item.ID != weaponArt {
			figure = append(figure, founderOptionArt{item.ID, name})
		}
		supplies = append(supplies, name)
	}
	var attack string
	if sheet.DamageBonus == 0 {
		attack = fmt.Sprintf("%+d to hit · 1d%d damage", sheet.Aim, sheet.DamageSides)
	} else {
		attack = fmt.Sprintf("%+d to hit · 1d%d%+d damage", sheet.Aim, sheet.DamageSides, sheet.DamageBonus)
	}
	reach := fmt.Sprintf("%d squares", sheet.AttackRange)
	if sheet.AttackRange == 1 {
		reach = "1 square"
	}
	facts := []founderOptionFact{
		{"Attack", attack},
		{"Range", fmt.Sprintf("%s · %d AP per strike", reach, sheet.StrikeAP)},
		{"Defense", fmt.Sprintf("%d · %s", sheet.Defense, armor)},
	}
	if len(supplies) != 0 {
		facts = append(facts, founderOptionFact{"Pack", strings.Join(supplies, " · ")})
	}
	description := ""
	if kit.Weapon.ID == string(founder.Spark) || kit.Weapon.ID == string(founder.Thorn) {
		description = kit.Weapon.Name + " is available at will."
	}
	return founderOption{label: kit.Name, description: description, art: figure, facts: facts}
}

type founderOptionSubject struct{ art, description string }

var founderBackgroundSubjects = map[founder.Background]founderOptionSubject{
	founder.Artisan: {"workshop", "A workshop apprenticeship in evidence and tools."},
	founder.Scout:   {"arrow", "Practice following trails, keeping watch, and moving quietly."},
	founder.Acolyte: {"prayer-book", "Temple service teaches rites, care for the injured, and study of old records."},
	founder.Soldier: {"shield", "Guard drill builds strength and teaches you to watch for danger."},
}

var founderSkillSubjects = map[founder.Skill]founderOptionSubject{
	founder.Investigation: {"workshop", "Examine evidence and mechanisms using Intelligence."},
	founder.Locks:         {"lock-tools", "Use Dexterity to work with locks and their tools."},
	founder.Perception:    {"arrow", "Notice danger and concealed clues. Wisdom and training also raise passive Perception."},
	founder.Survival:      {"shortbow", "Apply Wisdom to tracking and finding your way in the wilds."},
	founder.Stealth:       {"leather", "Apply Dexterity to moving quietly and keeping out of sight."},
	founder.Religion:      {"prayer-book", "Use Intelligence to recall rites and interpret sacred symbols."},
	founder.Medicine:      {"medicine", "Use Wisdom to assess injuries and recognize illness."},
	founder.Athletics:     {"shield", "Use Strength for climbing, lifting, and other physical effort."},
}

func founderBackgroundOptions(draft founder.Draft) ([]founder.Background, []founderOption, error) {
	var available []founder.Background
	var options []founderOption
	for _, bg := range founder.Backgrounds() {
		skills := founder.SkillChoices(draft.Class, bg.ID)
		if len(skills) == 0 {
			continue
		}
		subject := founderBackgroundSubjects[bg.ID]
		option := founderOption{
			label: titleWord(string(bg.ID)), description: subject.description,
			art: []founderOptionArt{{id: subject.art}},
		}
		for _, skill := range skills {
			sheet, err := previewFounderSkill(draft, bg.ID, skill)
			if err != nil {
				return nil, nil, err
			}
			option.facts = append(option.facts, founderOptionFact{titleWord(string(skill)),
				fmt.Sprintf("%+d training · %+d total", sheet.Proficiency, sheet.Skills[skill])})
		}
		available = append(available, bg.ID)
		options = append(options, option)
	}
	return available, options, nil
}

func founderSkillOptions(draft founder.Draft, bg founder.Background) ([]founder.Skill, []founderOption, error) {
	skills := founder.SkillChoices(draft.Class, bg)
	options := make([]founderOption, 0, len(skills))
	for _, skill := range skills {
		sheet, err := previewFounderSkill(draft, bg, skill)
		if err != nil {
			return nil, nil, err
		}
		trained := sheet.Skills[skill]
		subject := founderSkillSubjects[skill]
		option := founderOption{
			label: titleWord(string(skill)), description: subject.description,
			art: []founderOptionArt{{id: subject.art}},
			facts: []founderOptionFact{
				{"Ability modifier", fmt.Sprintf("%+d", trained-sheet.Proficiency)},
				{"Training", fmt.Sprintf("%+d", sheet.Proficiency)},
				{"Total bonus", fmt.Sprintf("%+d", trained)},
			},
		}
		if skill == founder.Perception {
			option.facts = append(option.facts, founderOptionFact{"Passive Perception", fmt.Sprint(10 + trained)})
		}
		options = append(options, option)
	}
	return skills, options, nil
}

func previewFounderSkill(draft founder.Draft, bg founder.Background, skill founder.Skill) (founder.Sheet, error) {
	draft.Background, draft.BackgroundSkill = bg, skill
	return draft.Preview()
}
