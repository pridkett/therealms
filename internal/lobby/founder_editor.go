package lobby

import (
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"slices"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/founder"
)

func (e *founderEditor) editDraft() (bool, error) {
	draft := *e.state.Pending
	sheet, err := draft.Preview()
	if err != nil {
		return false, err
	}
	items := []screen.Item{
		{Key: 'N', Label: "Name", Detail: terminalText(draft.Name)},
		{Key: 'C', Label: "Class", Detail: classLabel(draft.Class)},
		{Key: 'X', Label: "Ancestry", Detail: draft.Ancestry.Label()},
		{Key: 'Y', Label: "Gender", Detail: draft.Gender.Label()},
		{Key: 'G', Label: "Background and skill", Detail: titleWord(string(draft.Background)) + " / " + titleWord(string(draft.BackgroundSkill))},
		{Key: 'A', Label: "Ability scores", Detail: fmt.Sprintf("%d of %d points allocated.", draft.Scores.Total(), founder.ScoreBudget)},
		{Key: 'K', Label: "Starting kit"},
		{Key: 'M', Label: "Prepared spells", Disabled: !hasPreparation(draft.Class)},
		{Key: 'H', Label: "Appearance", Detail: titleWord(draft.Appearance.Face) + " / " + titleWord(draft.Appearance.Palette)},
		{Key: 'V', Label: "View portrait"},
		{Key: 'I', Label: "View battle icon"},
		{Key: 'S', Label: "Save hero"},
		{Key: 'D', Label: "Discard draft"},
		backChoice("Back to ruler menu (keep draft)"),
	}
	key, err := e.chooseDraft(draft, sheet, items)
	if err != nil || key == 0 || key == 'B' {
		return false, err
	}
	if e.state.Pending == nil {
		return true, nil
	}
	// The graphical sheet may have committed score edits before opening a
	// separate choice such as ancestry. Start that edit from the current draft.
	draft = *e.state.Pending
	changed := false
	switch key {
	case 'N':
		draft.Name, changed, err = e.editHeroName(draft)
	case 'C':
		var class founder.Class
		class, changed, err = e.pickClass(draft.Class)
		if changed && class != draft.Class {
			preset, err := founder.DefaultDraft(class)
			if err != nil {
				return false, err
			}
			draft.Class, draft.KitID, draft.Prepared = class, preset.KitID, preset.Prepared
			skills := founder.SkillChoices(class, draft.Background)
			if len(skills) == 0 {
				draft.Background, draft.BackgroundSkill = preset.Background, preset.BackgroundSkill
			} else if !slices.Contains(skills, draft.BackgroundSkill) {
				draft.BackgroundSkill = skills[0]
			}
		}
	case 'X':
		var ancestry founder.Ancestry
		ancestry, changed, err = e.pickAncestry(draft.VisualIdentity())
		if changed {
			draft.Ancestry = ancestry
		}
	case 'Y':
		var gender founder.Gender
		gender, changed, err = e.pickGender(draft.VisualIdentity())
		if changed {
			draft.Gender = gender
		}
	case 'G':
		draft.Background, draft.BackgroundSkill, changed, err = e.pickBackground(draft)
	case 'A':
		return true, e.editScores()
	case 'K':
		draft.KitID, changed, err = e.pickKit(draft.Class, draft.KitID)
	case 'M':
		draft.Prepared, changed, err = e.pickSpells(draft)
	case 'H':
		draft.Appearance, changed, err = e.pickAppearance(draft.VisualIdentity())
	case 'V':
		return true, e.portrait(draft.Name, draft.VisualIdentity(), false)
	case 'I':
		return true, e.portrait(draft.Name, draft.VisualIdentity(), true)
	case 'S':
		e.draftFocus = 0
		return true, e.order(founder.Command{Kind: founder.SaveHero})
	case 'D':
		e.draftFocus = 0
		return true, e.order(founder.Command{Kind: founder.CancelDraft})
	}
	if err != nil || !changed {
		return err == nil, err
	}
	return true, e.order(founder.Command{Kind: founder.UpdateDraft, Draft: &draft})
}

func (e *founderEditor) adjustDraftAbility(draft founder.Draft, key door.Key) error {
	i, delta := key-scoreMinus, -1
	if key >= scorePlus {
		i, delta = key-scorePlus, 1
	}
	e.draftFocus = '1' + i
	value := scoreFields(&draft.Scores)[i]
	if !canAdjustScore(*value, delta, draft.Scores.Total()) {
		e.message = "Check the score bounds and available points."
		return nil
	}
	*value += delta
	return e.order(founder.Command{Kind: founder.UpdateDraft, Draft: &draft})
}

func (e *founderEditor) rollDraftAbility() error {
	var seed [8]byte
	if _, err := rand.Read(seed[:]); err != nil {
		return err
	}
	if err := e.order(founder.Command{Kind: founder.RollAttributes, Seed: binary.LittleEndian.Uint64(seed[:])}); err != nil {
		return err
	}
	if e.message == "" {
		e.message = "Rolled a suggested build. Adjust any score before saving."
	}
	return nil
}

func (e *founderEditor) editScores() error {
	for e.state.Pending != nil {
		draft := *e.state.Pending
		values := scoreFields(&draft.Scores)
		var items []screen.Item
		for i, key := range abilityNames {
			value := *values[i]
			items = append(items, choice(byte('1'+i), fmt.Sprintf("%s %d (%+d)", key, value, founder.AbilityModifier(value)), ""))
		}
		items = append(items, choice('R', "Roll a suggested build", "Allocates 72 points. No guild rerolls are used."), backChoice("Back to hero"))
		preview, err := draft.Preview()
		if err != nil {
			return err
		}
		index, err := e.choose("Ability scores", fmt.Sprintf("%d/%d points allocated", draft.Scores.Total(), founder.ScoreBudget),
			sheetLines(preview), items, 0)
		if err != nil || index < 0 || items[index].Key == 'B' {
			return err
		}
		if items[index].Key == 'R' {
			if err := e.rollDraftAbility(); err != nil {
				return err
			}
			continue
		}
		var choices []screen.Item
		for score := founder.MinScore; score <= founder.MaxScore; score++ {
			choices = append(choices, choice(byte('A'+score-founder.MinScore),
				fmt.Sprintf("%d (%+d)", score, founder.AbilityModifier(score)), ""))
		}
		choices = append(choices, screen.Item{Key: 'X', Label: "Back"})
		selected, err := e.choose(abilityNames[index], "Choose a score", nil, choices, *values[index]-founder.MinScore)
		if err != nil {
			return err
		}
		if selected < 0 || choices[selected].Key == 'X' {
			continue
		}
		wanted := founder.MinScore + selected
		if !canAdjustScore(*values[index], wanted-*values[index], draft.Scores.Total()) {
			e.message = "Free ability points before raising this score."
			continue
		}
		*values[index] = wanted
		if err := e.order(founder.Command{Kind: founder.UpdateDraft, Draft: &draft}); err != nil {
			return err
		}
	}
	return nil
}

func (e *founderEditor) pickBackground(draft founder.Draft) (founder.Background, founder.Skill, bool, error) {
	options := slices.DeleteFunc(founder.Backgrounds(), func(option founder.BackgroundOption) bool {
		return len(founder.SkillChoices(draft.Class, option.ID)) == 0
	})
	items := make([]screen.Item, 0, len(options)+1)
	for i, option := range options {
		items = append(items, screen.Item{Key: byte('1' + i), Label: titleWord(string(option.ID)),
			Disabled: len(founder.SkillChoices(draft.Class, option.ID)) == 0})
	}
	items = append(items, backChoice("Back"))
	index, err := e.choose("Background", "", nil, items, slices.IndexFunc(options, func(o founder.BackgroundOption) bool { return o.ID == draft.Background }))
	if err != nil || index < 0 || items[index].Key == 'B' {
		return draft.Background, draft.BackgroundSkill, false, err
	}
	background := options[index].ID
	skills := founder.SkillChoices(draft.Class, background)
	items = items[:0]
	for i, skill := range skills {
		items = append(items, choice(byte('1'+i), titleWord(string(skill)), ""))
	}
	items = append(items, backChoice("Back"))
	index, err = e.choose("Background skill", "Gain one trained skill", nil, items, slices.Index(skills, draft.BackgroundSkill))
	if err != nil || index < 0 || items[index].Key == 'B' {
		return draft.Background, draft.BackgroundSkill, false, err
	}
	return background, skills[index], background != draft.Background || skills[index] != draft.BackgroundSkill, nil
}

func (e *founderEditor) pickKit(class founder.Class, prior string) (string, bool, error) {
	options := founder.Kits(class)
	items := make([]screen.Item, 0, len(options)+1)
	for i, kit := range options {
		items = append(items, choice(byte('1'+i), kit.Name,
			fmt.Sprintf("%s, 1d%d, %d AP. %s.", kit.Weapon.Name, kit.Weapon.DamageSides, kit.Weapon.AP, kit.Armor.Name)))
	}
	items = append(items, backChoice("Back"))
	index, err := e.choose("Starting kit", classLabel(class), nil, items, slices.IndexFunc(options, func(kit founder.Kit) bool { return kit.ID == prior }))
	if err != nil || index < 0 || items[index].Key == 'B' {
		return prior, false, err
	}
	return options[index].ID, options[index].ID != prior, nil
}

func (e *founderEditor) pickSpells(draft founder.Draft) ([]founder.Preparation, bool, error) {
	var class founder.ClassOption
	for _, option := range founder.Classes() {
		if option.ID == draft.Class {
			class = option
			break
		}
	}
	var spells []founder.Spell
	var info []string
	for _, known := range class.Known {
		if slices.Contains(class.AtWill, known) {
			info = append(info, spellLabel(known)+" is always available.")
		} else {
			spells = append(spells, known)
		}
	}
	if len(spells) == 0 {
		return draft.Prepared, false, nil
	}
	prepared := slices.Clone(draft.Prepared)
	used := func(spell founder.Spell) int {
		for _, preparation := range prepared {
			if preparation.Spell == spell {
				return preparation.Uses
			}
		}
		return 0
	}
	selected, changed := 0, false
	for {
		total := 0
		for _, preparation := range prepared {
			total += preparation.Uses
		}
		if len(spells) > 1 {
			var choices []screen.Item
			for i, spell := range spells {
				choices = append(choices, choice(byte('1'+i), spellLabel(spell), fmt.Sprintf("%d prepared", used(spell))))
			}
			choices = append(choices, backChoice("Done"))
			var err error
			selected, err = e.choose("Prepared spells", fmt.Sprintf("%d of %d uses allocated", total, class.PreparationSlots), info, choices, selected)
			if err != nil || selected < 0 || selected == len(spells) {
				return prepared, changed, err
			}
		}
		spell := spells[selected]
		active := used(spell)
		limit := class.PreparationSlots - total + active
		count, err := e.pickSpellUses(spell, info, active, limit)
		if err != nil {
			return draft.Prepared, false, err
		}
		if count >= 0 && count != active {
			at := slices.IndexFunc(prepared, func(use founder.Preparation) bool { return use.Spell == spell })
			switch {
			case count == 0:
				prepared = slices.Delete(prepared, at, at+1)
			case at < 0:
				prepared = append(prepared, founder.Preparation{Spell: spell, Uses: count})
			default:
				prepared[at].Uses = count
			}
			changed = true
		}
		if len(spells) == 1 {
			return prepared, changed, nil
		}
	}
}

func (e *founderEditor) pickSpellUses(spell founder.Spell, info []string, active, limit int) (int, error) {
	var items []screen.Item
	for count := 0; count <= limit; count++ {
		items = append(items, choice(byte('0'+count), fmt.Sprintf("%d prepared uses", count), ""))
	}
	items = append(items, backChoice("Back"))
	index, err := e.choose("Prepare "+spellLabel(spell), "", info, items, active)
	if err != nil || index < 0 || items[index].Key == 'B' {
		return -1, err
	}
	return index, nil
}
