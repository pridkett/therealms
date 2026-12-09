package expedition

const (
	OfferSafePassage Action = "offer_safe_passage"
	Bluff            Action = "bluff"
	Intimidate       Action = "intimidate"
)

func (b *battle) openParley(actor, target *Actor) bool {
	if b.state.Orchard != nil {
		if b.state.ParleyClosed || actor.Team != Party || target == nil || target.Kind != "orchard-keeper" ||
			target.Condition() != Conscious || target.Escaped || distance(actor.At, target.At) > 4 {
			return false
		}
		seen, _ := sightline(b.state, actor.At, target.At)
		return seen
	}
	if b.state.ParleyClosed || b.state.Round != 1 || b.state.Approach != ApproachToll || actor.Team != Party ||
		target == nil || target.Kind != "collector" || target.Condition() != Conscious || target.Escaped ||
		distance(actor.At, target.At) > 4 {
		return false
	}
	seen, _ := sightline(b.state, actor.At, target.At)
	return seen
}

func (b *battle) settleParley(speaker, target *Actor, action Action) {
	if b.state.Orchard != nil {
		b.orchardParley(speaker, target)
		return
	}
	b.state.ParleyClosed = true
	pass := action == OfferSafePassage
	if !pass {
		test := b.roll(20)
		if action == Bluff {
			test = min(test, b.roll(20))
		}
		if speaker.Founder != nil {
			test += speaker.Founder.Influence
		}
		pass = test >= 15
	}
	if !pass {
		b.emit("parley_refused", speaker.ID, target.ID, target.At, 0,
			"The toll collector refuses and signals to bar the passage.", "")
		b.endTurn(speaker)
		return
	}
	b.emit("parley_agreed", speaker.ID, target.ID, target.At, 15,
		"The toll collector accepts safe passage in exchange for the engineers.", "notification")
	target.Escaped = true
	for i := range b.state.Actors {
		actor := &b.state.Actors[i]
		switch actor.Team {
		case Crew:
			if actor.Condition() == Conscious {
				actor.Crew, actor.Escaped = Safe, true
			}
		}
	}
	b.state.PinFreed, b.state.CrossingOpen = true, true
	// This encounter has a 30 XP combat pool. Safe passage earns half.
	b.state.CombatXP = 15
	if b.state.ReliefCrew {
		// The agreement gets the crews out. Inspection is still the party's work.
		b.endTurn(speaker)
		return
	}
	for i := range b.state.Actors {
		actor := &b.state.Actors[i]
		if actor.Team == Party {
			actor.Escaped = actor.Condition() != Gone
		}
	}
	b.finish(b.departure())
}

func tollEncounter(state State, packActor Actor, engineers ...Actor) (State, error) {
	state.Actors = append(state.Actors, packActor)
	state.Actors = append(state.Actors, engineers...)
	b := battle{state: state}
	b.rollInitiative()
	b.advance()
	if b.err != nil {
		return State{}, b.err
	}
	return b.state, nil
}
