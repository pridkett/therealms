package westgateui

import (
	"slices"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

const noMoveAP = "Not enough action points to move."

func (b *board) moveLacksAP(at expedition.Point) bool {
	if b.data.Exploring || b.waitingForAlly() {
		return false
	}
	actor, ok := b.dataActor(b.data.Active)
	tile := sceneTile(b.data, at)
	return ok && actor.At != at && (actor.AP == 0 || tile.Passable && actor.AP < tile.Cost)
}

func (b *board) actionTitle() string {
	switch {
	case b.data.Site == world.DuelSite:
		return "Duel actions"
	case b.data.Site == world.OrchardSite || signaturePalette(b.data.Site) != "":
		return b.data.Title + " actions"
	default:
		return "Westgate actions"
	}
}

func (b *board) openActions(choices []expedition.Command, title string) error {
	if len(choices) == 0 {
		b.status, b.focusDirty = "No actions are available.", true
		return nil
	}
	b.menu, b.menuKind = choices, "actions"
	b.dialog = battleDialog{title: title}
	b.focusDirty = true
	return nil
}

func (b *board) combatShortcut(key door.Key) error {
	if b.waitingForAlly() {
		b.status, b.focusDirty = "The other ruler is choosing an action.", true
		return nil
	}
	var title, unavailable string
	focused := false
	var kinds []expedition.Action
	switch key {
	case 'X':
		title, unavailable, focused = "Attack", "No attack is available. Check range and action points.", true
		kinds = []expedition.Action{expedition.Attack}
	case 'C':
		title, unavailable = "Cast a spell", "No prepared spell is available."
		kinds = []expedition.Action{expedition.StartSpell, expedition.CastControl}
		if b.releaseAt(b.focus) {
			_, err := b.commitFocus()
			return err
		}
		if slices.ContainsFunc(b.data.Actions, func(action expedition.Command) bool { return action.Kind == expedition.ReleaseSpell }) {
			b.status, b.focusDirty = "Aim the spell with the arrows. Press Enter to release.", true
			return nil
		}
	case 'G':
		kinds, unavailable = []expedition.Action{expedition.Guard}, "Guard requires a melee weapon and enough action points."
	case 'D':
		kinds, unavailable = []expedition.Action{expedition.Defend}, "Defend is unavailable."
	case 'W':
		kinds, unavailable = []expedition.Action{expedition.Delay}, "No remaining activation to wait for."
	}
	var choices []expedition.Command
	for _, action := range b.data.Actions {
		if !slices.Contains(kinds, action.Kind) {
			continue
		}
		if focused && action.At == b.focus {
			return b.order(action)
		}
		choices = append(choices, action)
	}
	switch len(choices) {
	case 0:
		b.status, b.focusDirty = unavailable, true
		return nil
	case 1:
		return b.order(choices[0])
	default:
		return b.openActions(choices, title)
	}
}
