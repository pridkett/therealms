package expedition

import "fmt"

func orchardFeature(action Action) string {
	switch action {
	case FreePin:
		return OrchardStair
	case TurnWinch:
		return OrchardSpillway
	case TestLever:
		return OrchardInspection
	case OpenLocker:
		return OrchardSalvage
	}
	return ""
}

func (b *battle) checkOrchardFeature(actor *Actor, command Command) (intent, bool, error) {
	id := orchardFeature(command.Kind)
	if id == "" {
		return intent{}, false, nil
	}
	if command.Target != "" && command.Target != id {
		return intent{}, true, illegal("choose the displayed orchard feature")
	}
	state := b.state
	switch command.Kind {
	case FreePin:
		if state.PinFreed {
			return intent{}, true, illegal("the maintenance stair is already clear")
		}
	case TurnWinch:
		if state.CrossingOpen {
			return intent{}, true, illegal("the spillway is already open")
		}
	case TestLever:
		if !state.ReliefCrew || !state.CrossingOpen || state.LeverTested {
			return intent{}, true, illegal("the relief crew does not need another lining inspection")
		}
	case OpenLocker:
		if state.LockerOpened {
			return intent{}, true, illegal("the salvage basket is already empty")
		}
	}
	at := point(state.Orchard.Pack.Manifest.Features[id].At)
	if !touch(state, actor.At, at) {
		return intent{}, true, illegal("move beside the orchard feature first")
	}
	if actor.AP < 3 {
		return intent{}, true, illegal("the active adventurer lacks action points")
	}
	message, err := b.checkInteractionScript(*actor, command.Kind)
	return intent{at: at, cost: 3, message: message}, true, err
}

func (b *battle) executeOrchardFeature(actor *Actor, action Action, message string) bool {
	var event string
	switch action {
	case FreePin:
		b.state.PinFreed, event = true, "orchard_stair_cleared"
	case TurnWinch:
		b.state.CrossingOpen, event = true, "orchard_spillway_opened"
	case TestLever:
		b.state.LeverTested, event = true, "orchard_lining_checked"
	case OpenLocker:
		b.state.LockerOpened, b.state.LockerHolder, event = true, actor.ID, "orchard_salvage_claimed"
	default:
		return false
	}
	feature := b.state.Orchard.Pack.Manifest.Features[orchardFeature(action)]
	if message == "" {
		message = feature.Text
	}
	b.emit(event, actor.ID, feature.Target, point(feature.At), 0, message, feature.Sound)
	return true
}

func (b *battle) orchardParley(speaker, keeper *Actor) {
	b.state.ParleyClosed = true
	if b.state.Orchard.Complication == "toll-watch" {
		influence := 0
		if speaker.Founder != nil {
			influence = speaker.Founder.Influence
		}
		roll := b.roll(20)
		if roll+influence+b.state.Orchard.KeeperInfluence < 13 {
			b.emit("parley_refused", speaker.ID, keeper.ID, keeper.At, 0,
				fmt.Sprintf("The keeper refuses passage. d20 (%d) + influence (%d) + keeper rapport (%d) fell short of 13. The keeper can attack on their next turn. The maintenance stair remains an option.", roll, influence, b.state.Orchard.KeeperInfluence), "")
			return
		}
	}
	b.state.Orchard.UpperOpen = true
	keeper.Escaped = true
	b.emit("orchard_crossing_opened", speaker.ID, OrchardBridge, point(b.state.Orchard.Pack.Layout.UpperGate), 0,
		"The keeper sees the high-water chalk and opens the footbridge.", "notification")
}
