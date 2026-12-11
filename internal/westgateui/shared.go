package westgateui

import (
	"fmt"
	"reflect"
	"time"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

const sharedPollInterval = 400 * time.Millisecond

func (b *board) waitingForAlly() bool {
	return len(b.data.Participants) > 0 && b.data.ActiveController != b.scope.RulerID
}

func (b *board) refreshShared() error {
	if len(b.data.Participants) == 0 || time.Now().Before(b.nextSharedPoll) {
		return nil
	}
	b.nextSharedPoll = time.Now().Add(sharedPollInterval)
	scene, err := b.refreshScene()
	if err != nil {
		return err
	}
	// A site change can affect terrain without taking an initiative turn.
	if scene.Revision == b.data.Revision && scene.SiteRevision == b.data.SiteRevision &&
		scene.ActiveController == b.data.ActiveController {
		if !reflect.DeepEqual(scene.BattleDeadlines, b.data.BattleDeadlines) {
			b.data.BattleDeadlines = scene.BattleDeadlines
			b.statusDirty = true
		}
		return nil
	}
	var observed []expedition.Event
	if scene.Revision > b.data.Revision && b.duel.ID != "" {
		observed = newDuelEvents(b.data.Recent, scene.Recent)
	} else if scene.Revision > b.data.Revision {
		journal, err := b.client.WestgateEvents(b.ctx, world.WestgateEventRequest{
			Scope: b.scope, Cursor: b.data.Revision, Limit: 100,
		})
		if err != nil {
			return err
		}
		for _, batch := range journal.Batches {
			if batch.Revision > scene.Revision {
				break
			}
			for _, item := range batch.Events {
				observed = append(observed, item.Event)
			}
		}
	}
	b.installScene(scene, observed)
	return nil
}

func (b *board) installScene(scene world.WestgateScene, events []expedition.Event) {
	if b.menuKind == "actions" && scene.Revision != b.data.Revision {
		b.closeActions()
	}
	oldActive, before := b.data.Active, b.data.Actors
	b.data, b.cues = scene, events
	b.moves = nil
	if !b.reduced {
		b.moves = newMovePlayback(before, scene, events, b.spriteMode)
	}
	b.path, b.spell, b.status = expedition.MovePreview{}, expedition.SpellPreview{}, ""
	if oldActive != scene.Active && !b.waitingForAlly() {
		b.focus = sceneFocus(scene)
	}
	b.startAnimation(events)
	b.repaint, b.focusDirty = true, true
}

func (b *board) deadlineMessage() string {
	deadlines := b.data.BattleDeadlines
	if deadlines == nil {
		return ""
	}
	if deadlines.Warn && !b.waitingForAlly() {
		return fmt.Sprintf("Choose an action in %d seconds.", deadlines.DecisionSeconds)
	}
	for _, reconnect := range deadlines.Reconnect {
		if b.duel.ID != "" && reconnect.Seconds > 0 {
			return fmt.Sprintf("Opponent can reconnect for %d seconds.", reconnect.Seconds)
		}
		if reconnect.RulerID == b.data.ActiveController && reconnect.Seconds > 0 {
			return fmt.Sprintf("Waiting %d seconds for your ally to reconnect.", reconnect.Seconds)
		}
	}
	return ""
}
