package expedition

import (
	"fmt"
	"slices"
)

func (b *battle) endTurn(actor *Actor) {
	actor.AP = 0
	b.advance()
}

func (b *battle) delayTurn(actor *Actor) {
	b.state.DeferredTurns = append(slices.Clone(b.state.DeferredTurns), actor.ID)
	b.emit("turn_delayed", actor.ID, "", actor.At, actor.AP, actor.Name+" waits for the end of the round.", "")
	b.state.Active = ""
	b.advance()
}

func (b *battle) resumeDeferredTurn() bool {
	for len(b.state.DeferredTurns) > 0 {
		id := b.state.DeferredTurns[0]
		b.state.DeferredTurns = b.state.DeferredTurns[1:]
		actor := b.actor(id)
		if actor == nil || actor.Escaped || actor.Condition() != Conscious {
			continue
		}
		if _, player := actor.playerController(); player {
			b.state.Active = id
			b.emit("turn_resumed", id, "", actor.At, actor.AP, actor.Name+" can finish the turn.", "")
			return true
		}
	}
	return false
}

func (b *battle) advance() {
	if current := b.actor(b.state.Active); current != nil {
		b.endControlTurn(current)
	}
	b.state.Active = ""
	for b.state.Result == nil && b.err == nil {
		b.finishDuelIfDecided()
		b.finishSignatureIfDone()
		if b.state.Result != nil {
			return
		}
		if !b.partyStillFighting() {
			if b.hasEscapee() {
				b.carryCasualties()
				b.finish(b.departure())
			} else {
				b.finish(Defeated)
			}
			return
		}

		b.state.Turn++
		if b.state.Turn >= len(b.state.Initiative) {
			if b.resumeDeferredTurn() {
				return
			}
			b.state.Turn = 0
			b.state.Round++
			b.state.EarlyTurns = nil
		}
		id := b.state.Initiative[b.state.Turn]
		if slices.Contains(b.state.EarlyTurns, id) {
			continue
		}
		if actor := b.actor(id); actor != nil && b.takeTurn(actor) {
			return
		}
	}
}

func (b *battle) takeTurn(actor *Actor) (playerTurn bool) {
	defer func() {
		if !playerTurn {
			b.endControlTurn(actor)
		}
	}()
	b.spellOpportunity(actor.ID)
	b.advanceAreas(actor.ID)
	if b.signatureRise(actor) {
		return false
	}
	if actor.Escaped || actor.Concealed {
		return false
	}
	if actor.Condition() == Dying {
		actor.HP--
		b.emit("bleeding", actor.ID, "", actor.At, 1,
			fmt.Sprintf("%s is %s after losing blood.", actor.Name, actor.Condition()), "")
	}
	if actor.Condition() != Conscious {
		return false
	}
	actor.AP = max(0, actor.MaxAP-actor.SpellPenalty)
	actor.SpellPenalty = 0
	actor.GuardAP, actor.Defending = 0, false
	actor.Still, actor.Bound = actor.Bound, false
	b.expose(actor)
	if actor.Condition() != Conscious || !b.castingTurn(actor) {
		actor.AP = 0
		return false
	}
	if _, player := actor.playerController(); player {
		b.state.Active = actor.ID
		return true
	}
	if actor.Casting != nil {
		b.dismissSpell(actor)
	}
	if actor.Team == Crew && actor.Control == nil {
		b.guideEngineer(actor)
	} else {
		b.enemyTurn(actor)
	}
	actor.AP = 0
	return false
}

func (b *battle) partyStillFighting() bool {
	for _, a := range b.state.Actors {
		if a.Team == Party && a.Condition() == Conscious && !a.Escaped {
			return true
		}
	}
	return false
}

func (b *battle) hasEscapee() bool {
	for _, a := range b.state.Actors {
		if a.Team == Party && a.Escaped && a.Condition() == Conscious {
			return true
		}
	}
	return false
}

func (b *battle) guideEngineer(actor *Actor) {
	if actor.Crew != Escorting {
		return
	}
	exits, destination := loadingExits, "the loading doors"
	if b.state.Signature != nil {
		layout := b.state.Signature.layout()
		exits, destination = layout.Exits[:], ""
	} else if b.state.Orchard != nil {
		exits, destination = []Point{point(b.state.Orchard.Pack.Layout.Shelter)}, "the orchard shelter"
	}
	start := actor.At
	path, ok := bestExitPath(b.state, *actor, exits)
	var danger bool
	if ok {
		if threat := b.state.EncounterThreat(); threat != nil {
			for i, step := range path.Steps {
				if slices.Contains(threat.Cells, step) {
					danger = true
					path.Steps = path.Steps[:i]
					break
				}
			}
		}
		b.moveAlong(actor, path)
	}
	if actor.At == start && !slices.Contains(exits, start) {
		reason := "the path is blocked. Clear the route to safety."
		if actor.Still {
			reason = "a binding prevents movement."
		} else if danger && len(path.Steps) == 0 {
			reason = "the route crosses a warned danger zone."
		} else if ok {
			reason = "the next step costs more action points than are available."
		}
		b.emit("escort_blocked", actor.ID, "", start, 0, actor.Name+" stays put because "+reason, "")
	}
	if actor.Condition() == Conscious && slices.Contains(exits, actor.At) {
		actor.Crew, actor.Escaped = Safe, true
		text := actor.Name + " reaches safety at " + destination + "."
		if b.state.Signature != nil {
			text = b.state.Signature.layout().say("crew_safe", actor.Name)
		}
		b.emit("crew_safe", actor.ID, "", actor.At, 0, text, "notification")
	}
}

func bestExitPath(s State, actor Actor, exits []Point) (MovePreview, bool) {
	paths := findPaths(s, actor.At, roomCostLimit)
	var best MovePreview
	found := false
	for _, exit := range exits {
		route, ok := paths.to(exit)
		if ok && (!found || route.Cost < best.Cost) {
			best, found = route, true
		}
	}
	return best, found
}

func (b *battle) enemyTurn(actor *Actor) {
	if actor.Kind == "collector" && !b.state.ParleyClosed && b.state.Round == 1 {
		b.emit("parley_offered", actor.ID, "", actor.At, 0, "The toll collector waits to hear terms.", "")
		return
	}
	if b.state.Signature != nil && b.state.Signature.layout().has(actor.ID, Breath) && actor.Control == nil {
		b.dragonBreath(actor)
		return
	}
	if b.scriptedEscape(actor) {
		return
	}
	if actor.Kind == "orchard-keeper" && !b.state.ParleyClosed {
		return
	}
	w := equippedWeapon(*actor)
	target := b.enemyTarget(actor)
	if actor.Kind == "slinger" && actor.HP <= 2 && b.drakeDefeated() {
		if path, ok := bestExitPath(b.state, *actor, galleryExits); ok {
			b.moveAlong(actor, path)
			if actor.Condition() == Conscious && TileAt(b.state, actor.At).Kind == Stair {
				actor.Escaped = true
				b.emit("enemy_fled", actor.ID, "", actor.At, 0, actor.Name+" flees up the gallery stairs.", "")
			}
			return
		}
	}
	if actor.Kind == "drake" && b.state.Threat != nil {
		b.resolveShove(actor)
		b.state.DrakeCanShove = false
		target = b.enemyTarget(actor)
	}
	if target == nil {
		return
	}
	if actor.Kind == "slinger" && !actor.Still {
		if route, ok := shotPosition(b.state, *actor, *target, w); ok {
			b.moveAlong(actor, route)
		} else {
			b.chase(actor, *target)
		}
	} else if !canStrike(b.state, actor.At, *target, w) && !actor.Still {
		b.chase(actor, *target)
	}
	if actor.Condition() != Conscious {
		return
	}

	target = b.enemyTarget(actor)
	if target == nil {
		return
	}
	if actor.Kind == "drake" && b.state.DrakeCanShove && actor.AP >= 4 && canStrike(b.state, actor.At, *target, w) {
		actor.AP -= 4
		b.state.Threat = &Threat{Actor: actor.ID, At: target.At}
		b.emit("shove_windup", actor.ID, target.ID, target.At, 4,
			"The drake raises its shoulder plates. Its mooring chain pulls taut.", "chain-strain")
		return
	}
	for target != nil && actor.AP >= w.cost && !outOfAmmunition(*actor) && canStrike(b.state, actor.At, *target, w) {
		actor.AP -= w.cost
		b.weaponAttack(actor, target, w)
		target = b.enemyTarget(actor)
	}
	if actor.Kind == "drake" {
		b.state.DrakeCanShove = true
	}
}

func (b *battle) enemyTarget(actor *Actor) *Actor {
	var best *Actor
	bestDistance := Width + Height
	bestCanStrike := false
	w := equippedWeapon(*actor)
	for i := range b.state.Actors {
		candidate := &b.state.Actors[i]
		if !opponents(*actor, *candidate) || candidate.Condition() != Conscious || candidate.Escaped ||
			(candidate.Team == Crew && candidate.Crew != Escorting) {
			continue
		}
		visible, _ := sightline(b.state, actor.At, candidate.At)
		if !visible || candidate.Concealed {
			continue
		}
		d := distance(actor.At, candidate.At)
		legal := canStrike(b.state, actor.At, *candidate, w)
		if best == nil || (legal && !bestCanStrike) || (legal == bestCanStrike && d < bestDistance) {
			best, bestDistance, bestCanStrike = candidate, d, legal
		}
	}
	return best
}

func (b *battle) chase(actor *Actor, target Actor) {
	paths := findPaths(b.state, actor.At, roomCostLimit)
	best := MovePreview{}
	found := false
	for _, direction := range steps {
		at := add(target.At, direction)
		if !touch(b.state, at, target.At) {
			continue
		}
		path, ok := paths.to(at)
		if ok && (!found || path.Cost < best.Cost) {
			best, found = path, true
		}
	}
	if found {
		b.moveAlong(actor, best)
	}
}

func shotPosition(s State, actor, target Actor, w weapon) (MovePreview, bool) {
	if actor.AP < w.cost {
		return MovePreview{}, false
	}
	paths := findPaths(s, actor.At, actor.AP-w.cost)
	best := MovePreview{}
	found, sheltered := false, false
	for y := 1; y <= Height; y++ {
		for x := 1; x <= Width; x++ {
			at := Point{x, y}
			path, ok := paths.to(at)
			if !ok || !canStrike(s, at, target, w) {
				continue
			}
			_, cover := sightline(s, target.At, at)
			if !found || (cover && !sheltered) || (cover == sheltered && path.Cost < best.Cost) {
				best, found, sheltered = path, true, cover
			}
		}
	}
	return best, found
}

func (b *battle) resolveShove(actor *Actor) {
	threat := b.state.Threat
	b.state.Threat = nil
	if threat.Actor != actor.ID || !touch(b.state, actor.At, threat.At) {
		return
	}
	mover := occupant(b.state, threat.At)
	if mover == nil || mover.Condition() != Conscious || !opponents(*actor, *mover) {
		b.emit("shove_missed", actor.ID, "", threat.At, 0, "The drake shoves at an empty square.", "")
		return
	}
	to := add(mover.At, Point{sign(mover.At.X - actor.At.X), sign(mover.At.Y - actor.At.Y)})
	if stepCost(b.state, mover.At, to) == 0 {
		b.emit("shove_blocked", actor.ID, mover.ID, mover.At, 0,
			"The terrain stops the drake's shove.", "")
		return
	}
	from := mover.At
	mover.At = to
	b.emit("shoved", actor.ID, mover.ID, to, 0, mover.Name+" is shoved one square.", "")
	b.expose(mover)
	if mover.Condition() == Conscious {
		b.react(mover, from)
	}
}

func (b *battle) drakeDefeated() bool {
	drake := b.actor("mooring-drake")
	return drake != nil && drake.Condition() == Dead
}
