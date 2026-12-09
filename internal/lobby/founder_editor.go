package lobby

import (
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"slices"
	"strings"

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
		{Key: 'G', Label: "Background and skill", Detail: titleWord(string(draft.Background)) + " / " + titleWord(string(draft.BackgroundSkill))},
		{Key: 'A', Label: "Ability scores", Detail: fmt.Sprintf("%d of %d points allocated.", draft.Scores.Total(), founder.ScoreBudget)},
		{Key: 'K', Label: "Starting kit"},
		{Key: 'M', Label: "Prepared spells", Disabled: !hasPreparation(draft.Class)},
		{Key: 'H', Label: "Appearance", Detail: titleWord(draft.Appearance.Face) + " / " + titleWord(draft.Appearance.Palette)},
		{Key: 'V', Label: "View portrait"},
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
		draft.Name, changed, err = editHeroName(e.terminal, draft.Name)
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
		draft.Ancestry, changed, err = e.pickAncestry(draft.Ancestry)
	case 'G':
		draft.Background, draft.BackgroundSkill, changed, err = e.pickBackground(draft)
	case 'A':
		return true, e.editScores()
	case 'K':
		draft.KitID, changed, err = e.pickKit(draft.Class, draft.KitID)
	case 'M':
		draft.Prepared, changed, err = e.pickSpells(draft)
	case 'H':
		draft.Appearance, changed, err = e.pickAppearance(draft.Appearance)
	case 'V':
		return true, e.portrait(draft.Name, draft.Class, draft.Ancestry, draft.KitID, draft.Appearance)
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

func (e *founderEditor) pickAncestry(prior founder.Ancestry) (founder.Ancestry, bool, error) {
	options := founder.Ancestries()
	items := make([]screen.Item, 0, len(options)+1)
	for i, option := range options {
		items = append(items, choice(byte('1'+i), option.ID.Label(), strings.Join(option.RuleTraits, ", ")))
	}
	items = append(items, backChoice("Back"))
	index, err := e.choose("Ancestry", "", nil, items, slices.IndexFunc(options, func(o founder.AncestryOption) bool { return o.ID == prior }))
	if err != nil || index < 0 || items[index].Key == 'B' {
		return prior, false, err
	}
	return options[index].ID, options[index].ID != prior, nil
}

func (e *founderEditor) pickBackground(draft founder.Draft) (founder.Background, founder.Skill, bool, error) {
	options := founder.Backgrounds()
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
	var spell founder.Spell
	var info []string
	for _, known := range class.Known {
		if slices.Contains(class.AtWill, known) {
			info = append(info, titleWord(string(known))+" is always available.")
		} else {
			spell = known
		}
	}
	if spell == "" {
		return draft.Prepared, false, nil
	}
	var items []screen.Item
	for count := 0; count <= class.PreparationSlots; count++ {
		items = append(items, choice(byte('0'+count), fmt.Sprintf("%d prepared uses", count), ""))
	}
	items = append(items, backChoice("Back"))
	active := 0
	for _, use := range draft.Prepared {
		if use.Spell == spell {
			active = use.Uses
		}
	}
	index, err := e.choose("Prepare "+titleWord(string(spell)), "", info, items, active)
	if err != nil || index < 0 || items[index].Key == 'B' || index == active {
		return draft.Prepared, false, err
	}
	if index == 0 {
		return nil, true, nil
	}
	return []founder.Preparation{{Spell: spell, Uses: index}}, true, nil
}

func (e *founderEditor) pickAppearance(original founder.Appearance) (founder.Appearance, bool, error) {
	appearance := original
	for {
		items := []screen.Item{
			choice('F', "Face", titleWord(appearance.Face)),
			choice('P', "Palette", titleWord(appearance.Palette)),
			backChoice("Done"),
		}
		index, err := e.choose("Appearance", "", nil, items, 0)
		if err != nil || index < 0 || items[index].Key == 'B' {
			return appearance, appearance != original, err
		}
		choices, active, label := founder.Faces(), appearance.Face, "Face"
		if items[index].Key == 'P' {
			choices, active, label = founder.Palettes(), appearance.Palette, "Palette"
		}
		options := make([]screen.Item, 0, len(choices)+1)
		for i, item := range choices {
			options = append(options, choice(byte('1'+i), titleWord(item), ""))
		}
		options = append(options, backChoice("Back"))
		chosen, err := e.choose(label, "", nil, options, slices.Index(choices, active))
		if err != nil {
			return original, false, err
		}
		if chosen < 0 || options[chosen].Key == 'B' {
			continue
		}
		if index == 0 {
			appearance.Face = choices[chosen]
		} else {
			appearance.Palette = choices[chosen]
		}
	}
}

func editHeroName(terminal *door.Session, starting string) (string, bool, error) {
	name := []byte(terminalText(starting))
	accepted := false
	err := screen.WithKitty(terminal, func(*screen.KittyScreen) error {
		for {
			profile := terminal.TerminalProfile()
			terminal.Print("\x1b[2J\x1b[H" + clip("Hero name: "+string(name), profile.Cols-1) +
				"\r\n\r\n[ Save ]  [ Cancel ]\r\nCtrl-U clears the name.")
			key, err := terminal.GetKey()
			if err != nil {
				return err
			}
			switch key {
			case door.KeyEsc:
				return nil
			case door.KeyEnter:
				accepted = true
				return nil
			case door.KeyBackspace:
				if len(name) > 0 {
					name = name[:len(name)-1]
				}
			case 21:
				name = name[:0]
			default:
				if key.IsByte() && key >= 32 && key < 127 && len(name) < 32 {
					name = append(name, byte(key))
				}
				x, y, wheel, clicked := key.Mouse()
				if clicked && wheel == 0 && y == 3 && terminal.TerminalProfile() == profile {
					switch {
					case x >= 1 && x <= 8:
						accepted = true
						return nil
					case x >= 11 && x <= 20:
						return nil
					}
				}
			}
		}
	})
	// Founder names typed here are ASCII. Preserve a saved non-ASCII name
	// when reopening and accepting the same field.
	if string(name) == terminalText(starting) {
		return starting, false, err
	}
	return strings.TrimSpace(string(name)), accepted, err
}
