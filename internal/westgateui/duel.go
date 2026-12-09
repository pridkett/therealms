package westgateui

import (
	"context"
	"fmt"
	"slices"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/doorsound"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

func PlayDuel(ctx context.Context, session *door.Session, client *world.Client, scope world.Scope, duel world.Duel, sound *doorsound.Player) error {
	if duel.Recap != nil {
		return ShowDuelRecap(session, scope.RulerID, duel)
	}
	if duel.Scene == nil {
		return nil
	}
	return playEncounter(ctx, session, client, scope, *duel.Scene, sound, duel, nil)
}

func ShowDuelRecap(session *door.Session, ruler string, duel world.Duel) error {
	r := duel.Recap
	if r == nil {
		return nil
	}
	outcome := "Draw"
	switch {
	case r.Winner == ruler:
		outcome = "Victory"
	case r.Winner != "":
		outcome = "Defeat"
	}
	switch r.Reason {
	case "yielded":
		outcome += " · Concession"
	case "both_disconnected", "disconnected":
		outcome += " · Reconnect grace expired"
	case "decision_timeout":
		outcome += " · Decision deadline expired"
	}
	lines := []string{outcome}
	if r.Restored {
		lines = append(lines, "Practice restored starting health, spells and supplies.")
	} else {
		lines = append(lines, fmt.Sprintf("Wounds and spent resources remain. Company purse change %+d gold.", r.PurseDelta))
	}
	for _, h := range r.Company {
		health := fmt.Sprintf("HP %d → %d/%d", h.Before, h.After, h.MaxHP)
		if r.Restored && h.AtBell != h.After {
			health = fmt.Sprintf("HP %d at bell · %d/%d after recovery", h.AtBell, h.After, h.MaxHP)
		}
		lines = append(lines, fmt.Sprintf("%s   %s   %s", terminalText(h.Name), health, h.Condition))
	}
	_, err := screen.Choose(menuPort{session}, session.GetKey, screen.Menu{
		Title: "Duel recap", Info: lines, Items: []screen.Item{{Key: 'B', Label: "Back to duels"}},
		Default: 0, Theme: screen.Amber,
	})
	return err
}

func (b *board) refreshDuelScene() (world.WestgateScene, error) {
	duel, err := b.client.Duel(b.ctx, world.DuelQuery{Scope: b.scope, ID: b.duel.ID})
	if err != nil {
		return world.WestgateScene{}, err
	}
	b.duel = duel
	return *duel.Scene, nil
}

func (b *board) sendDuelOrder(req world.WestgateOrder) (world.WestgateReceipt, error) {
	receipt, err := b.client.OrderDuel(b.ctx, world.DuelCommand{
		DuelQuery: world.DuelQuery{Scope: b.scope, ID: b.duel.ID},
		CommandID: req.CommandID, Revision: req.Revision, Action: "act", Order: &req.Order,
	})
	if err != nil {
		return world.WestgateReceipt{}, err
	}
	b.duel = receipt.Duel
	return world.WestgateReceipt{CommandID: req.CommandID, Scene: *receipt.Duel.Scene, Events: receipt.Events}, nil
}

func (b *board) duelPreview(at expedition.Point) world.DuelPreview {
	return world.DuelPreview{DuelQuery: world.DuelQuery{Scope: b.scope, ID: b.duel.ID}, Revision: b.data.Revision, At: at}
}

func newDuelEvents(previous, next []expedition.Event) []expedition.Event {
	for n := min(len(previous), len(next)); n > 0; n-- {
		if slices.Equal(previous[len(previous)-n:], next[:n]) {
			return next[n:]
		}
	}
	return next
}

func (b *board) friendlyInSpell(target expedition.Actor) bool {
	if b.duel.ID == "" {
		return target.Team != expedition.Foes
	}
	for _, actor := range b.data.Actors {
		if actor.ID == b.data.Active {
			return !actor.Opposes(target)
		}
	}
	return false
}
