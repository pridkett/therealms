package expedition

import (
	"fmt"
	"slices"
)

func (b *battle) escape(actor *Actor, exit Point) {
	actor.Escaped, actor.AP, actor.GuardAP = true, 0, 0
	place := "pump house"
	if b.state.Signature != nil {
		layout, _ := signatureLayoutFor(b.state.Signature.Site)
		place = layout.Name
	} else if b.state.Orchard != nil {
		place = "orchard"
	}
	b.emit("adventurer_escaped", actor.ID, "", exit, 0, actor.Name+" leaves the "+place+".", "")
	b.carryCasualties()
	b.advance()
}

func (b *battle) carryCasualties() {
	withdrew := make(map[string]bool)
	for _, a := range b.state.Actors {
		if a.Team == Party && a.Escaped && a.Condition() == Conscious {
			withdrew[a.RulerID] = true
		}
	}
	for i := range b.state.Actors {
		a := &b.state.Actors[i]
		if a.Team == Party && withdrew[a.RulerID] && !a.Escaped && a.Condition() != Conscious && a.Condition() != Gone {
			a.Escaped = true
			b.emit("casualty_carried", a.ID, "", a.At, 0, a.Name+" is carried out.", "")
		}
	}
}

func (b *battle) departure() Outcome {
	if b.state.rescueComplete() {
		return Departed
	}
	return Withdrew
}

func activeAmbusher(actor Actor) bool {
	return actor.Team == Foes && actor.Condition() == Conscious && !actor.Escaped
}

// finishSignatureIfDone ends a signature encounter as soon as its outcome is
// settled, so the company does not have to walk itself out afterwards. A
// rescue ends when everyone is safe (and the ledger is in hand), or when no
// foe is left standing. A fallen vat troll that is still due to rise counts as
// standing.
func (b *battle) finishSignatureIfDone() {
	s := b.state.Signature
	if b.state.Result != nil || s == nil || !b.partyStillFighting() {
		return
	}
	foesDown := !slices.ContainsFunc(b.state.Actors, activeAmbusher) && s.RevivalRound == 0
	if s.Site == AmbushSite {
		if foesDown {
			b.withdrawParty()
			b.finish(Departed)
		}
		return
	}
	if foesDown {
		for i := range b.state.Actors {
			crew := &b.state.Actors[i]
			if crew.Team == Crew && crew.Crew != Safe && crew.Condition() == Conscious && !crew.Escaped {
				crew.Crew, crew.Escaped = Safe, true
				b.emit("crew_safe", crew.ID, "", crew.At, 0, crew.Name+" is safe now that the room is clear.", "notification")
			}
		}
	}
	stranded := slices.ContainsFunc(b.state.Actors, func(a Actor) bool {
		return a.Team == Crew && a.Crew != Safe && a.Condition() == Conscious
	})
	switch {
	case b.state.rescueComplete():
		b.withdrawParty()
		b.finish(Departed)
	case foesDown && !stranded && s.Site != LibrarySite:
		// Nobody is left to fight or to save.
		b.withdrawParty()
		b.finish(Withdrew)
	}
}

// withdrawParty walks every conscious adventurer out and carries the fallen.
func (b *battle) withdrawParty() {
	for i := range b.state.Actors {
		actor := &b.state.Actors[i]
		if actor.Team == Party && actor.Condition() == Conscious {
			actor.Escaped = true
		}
	}
	b.carryCasualties()
}

func (b *battle) finish(outcome Outcome) {
	result := &Result{
		Outcome: outcome, CrossingOpen: b.state.CrossingOpen, CrewSaved: b.state.savedCrew(),
		DrakeDefeated: b.drakeDefeated(), Awards: make([]Award, 0), Items: make([]Item, 0),
	}
	var eligible []string
	for _, a := range b.state.Actors {
		if a.Crew == Lost {
			result.CrewLost++
		}
		if a.Team == Crew && a.Crew == Safe {
			result.Rescued = append(result.Rescued, a.Name)
		} else if a.Team == Crew && a.Condition() != Conscious {
			result.Lost = append(result.Lost, a.Name)
		}
		if a.Team == Party && a.Condition() == Conscious && a.Escaped {
			eligible = append(eligible, a.ID)
		}
	}
	if b.state.Signature == nil && b.state.Orchard == nil {
		result.FreightReady = b.state.westgateRescueComplete()
	} else if b.state.Orchard != nil {
		result.HarvestReady = b.state.rescueComplete() && outcome == Departed && !b.state.ReliefCrew
	}
	result.FoesSlain = !slices.ContainsFunc(b.state.Actors, activeAmbusher) &&
		(b.state.Signature == nil || b.state.Signature.RevivalRound == 0)
	if outcome == Defeated {
		result.Reprieved = b.reprieve()
	} else {
		for index, id := range eligible {
			result.Awards = append(result.Awards, Award{Actor: id, CombatXP: share(b.state.CombatXP, len(eligible), index),
				CombatShare: exactShare(b.state.CombatXP, len(eligible))})
		}
		if b.state.Signature == nil && result.CrewSaved == 2 && (outcome == Departed || b.state.Orchard == nil && !b.state.ReliefCrew) {
			GrantWestgateMissionXP(result.Awards)
		}
		result.Items = append(result.Items, b.state.BorneRewards...)
		if b.state.LockerHolder != "" {
			if b.state.Orchard != nil {
				result.Items = append(result.Items, Item{ID: "brass-pruning-hook", Name: "Brass pruning hook", Holder: b.state.LockerHolder})
			} else {
				result.Items = append(result.Items, Item{ID: "millwright-hook", Name: "Millwright's hook", Holder: b.state.LockerHolder})
			}
		}
		if b.state.SlingHolder != "" && (outcome == Departed || result.DrakeDefeated) {
			result.Items = append(result.Items, Item{ID: "reed-sling", Name: "Reed sling", Holder: b.state.SlingHolder})
		}
	}
	b.state.Active = ""
	b.state.Result = result
	if b.state.Signature != nil && b.state.Signature.Site == AmbushSite {
		message := "The company breaks away from the attackers."
		if outcome == Departed {
			message = "The attackers are down. The trail is clear."
		} else if outcome == Defeated {
			message = "The attackers overrun the company."
		}
		b.emit("expedition_finished", "", "", Point{}, 0, message, "notification")
		return
	}
	if b.state.Signature != nil {
		b.emit("expedition_finished", "", "", Point{}, result.CrewSaved,
			fmt.Sprintf("People brought to safety: %d.", result.CrewSaved), "notification")
		return
	}
	if b.state.Orchard != nil {
		b.emit("expedition_finished", "", "", Point{}, result.CrewSaved,
			fmt.Sprintf("Pruners safe: %d of 2. Spillway open: %t.", result.CrewSaved, result.CrossingOpen), "notification")
		return
	}
	b.emit("expedition_finished", "", "", Point{}, result.CrewSaved,
		fmt.Sprintf("Engineers safe: %d of 2. Crossing open: %t.", result.CrewSaved, result.CrossingOpen), "notification")
}

func share(pool, count, index int) int {
	amount := pool / count
	if index < pool%count {
		amount++
	}
	return amount
}

func (b *battle) reprieve() string {
	var casualties, dead []*Actor
	for i := range b.state.Actors {
		a := &b.state.Actors[i]
		if a.Team != Party || a.Condition() == Gone {
			continue
		}
		a.Escaped = true
		switch a.Condition() {
		case Unconscious, Dying:
			a.Stabilized = true
			casualties = append(casualties, a)
		case Dead:
			dead = append(dead, a)
		}
	}
	if len(casualties) == 0 {
		casualties = dead
	}
	if len(casualties) == 0 {
		return ""
	}
	survivor := casualties[b.roll(len(casualties))-1]
	survivor.HP, survivor.Stabilized = 1, false
	b.emit("temple_reprieve", survivor.ID, "", survivor.At, 1, survivor.Name+" wakes at the town temple.", "")
	return survivor.ID
}
