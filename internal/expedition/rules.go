package expedition

import (
	"fmt"
	"slices"
	"strings"

	"github.com/pridkett/therealms/internal/founder"
)

type weapon struct {
	cost, reach, toHit, dice, bonus int
	name                            string
}

func arm(kind string) weapon {
	switch kind {
	case "fighter":
		return weapon{3, 1, 4, 8, 2, "sword"}
	case "thief":
		return weapon{3, 1, 4, 4, 2, "dagger"}
	case "cleric":
		return weapon{3, 1, 3, 6, 1, "mace"}
	case "wizard":
		return weapon{3, 6, 3, 6, 0, "spark"}
	case "drake":
		return weapon{3, 1, 3, 6, 0, "bite"}
	case "slinger":
		return weapon{4, 6, 2, 4, 0, "sling"}
	case "vat-troll":
		return weapon{4, 1, 2, 4, 1, "claw"}
	case "apparition":
		return weapon{4, 1, 3, 6, 0, "chill touch"}
	case "bellwater-watch":
		return weapon{4, 1, 3, 6, 0, "watch spear"}
	case "sunbreak-dragon":
		return weapon{4, 1, 4, 6, 2, "talon"}
	default:
		return weapon{3, 1, 2, 4, 0, "bite"}
	}
}

func opponents(a, b Actor) bool { return a.Opposes(b) }

// Opposes reports current tactical allegiance, including control spell effects.
func (a Actor) Opposes(b Actor) bool {
	return (a.allegiance() == Foes) != (b.allegiance() == Foes)
}

func canStrike(s State, from Point, target Actor, w weapon) bool {
	return strikeBlock(s, from, target, w) == ""
}

func strikeBlock(s State, from Point, target Actor, w weapon) string {
	if target.Condition() != Conscious || target.Concealed || target.Escaped {
		return "target is unavailable"
	}
	if distance(from, target.At) > w.reach {
		return "target is beyond weapon range"
	}
	if w.reach == 1 {
		if !touch(s, from, target.At) {
			return "a corner blocks melee reach"
		}
	} else if clear, _ := sightline(s, from, target.At); !clear {
		return "terrain blocks line of sight from the active figure"
	}
	return ""
}

func (b *battle) weaponAttack(source, target *Actor, w weapon) {
	if source.Founder != nil && source.Founder.Weapon.Ammunition != "" {
		source.Ammunition--
	}
	b.strike(source, target, w)
}

func (b *battle) strike(source, target *Actor, w weapon) {
	_, cover := sightline(b.state, source.At, target.At)
	defense := target.Defense
	if w.reach > 1 && cover {
		defense += 2
	}
	if target.Defending {
		defense += 2
		if target.Founder != nil {
			defense += target.Founder.DecoyDefense
		}
	}
	test := b.roll(20)
	if test == 1 || (test != 20 && test+w.toHit < defense) {
		b.emit("miss", source.ID, target.ID, target.At, 0,
			fmt.Sprintf("%s misses %s with %s.", source.Name, target.Name, w.name), "")
		return
	}
	damage := b.roll(w.dice) + w.bonus
	if test == 20 {
		damage += b.roll(w.dice)
	}
	damage = max(0, damage)
	b.damage(source.ID, target, damage, fmt.Sprintf("%s hits %s with %s for %d.", source.Name, target.Name, w.name, damage))
}

func (b *battle) damage(source string, target *Actor, damage int, message string) {
	wasConscious := target.Condition() == Conscious
	target.HP -= damage
	target.Stabilized = false
	b.emit("hit", source, target.ID, target.At, damage, message, "hit")
	b.interruptSpell(target)
	if target.Condition() == Conscious {
		return
	}
	target.GuardAP, target.AP = 0, 0
	if b.state.Threat != nil && b.state.Threat.Actor == target.ID {
		b.state.Threat = nil
	}
	switch target.Team {
	case Foes:
		if !wasConscious {
			return
		}
		b.signatureFall(target)
		if b.state.Orchard != nil && target.Kind == "orchard-keeper" && !b.state.Orchard.UpperOpen {
			b.state.Orchard.UpperOpen = true
			b.emit("orchard_crossing_opened", source, OrchardBridge, point(b.state.Orchard.Pack.Layout.UpperGate), 0,
				"The keeper's barrier comes down.", "")
		}
		if credited := b.creditedVictor(source); credited != "" {
			b.awardCarriedItem(target.Carried, credited)
			if s := b.state.Signature; s != nil {
				// A site's pack sets each foe's worth. One that rises is
				// worth it only once it stays down.
				if layout := s.layout(); !layout.has(target.ID, RisesOnce) || s.Revived {
					b.state.CombatXP += layout.foe(target.ID).XP
				}
				b.emit("enemy_defeated", source, target.ID, target.At, 0, target.Name+" is defeated.", "")
				return
			}
			switch target.Kind {
			case "drake":
				b.state.CombatXP += 120
			case "slinger":
				b.state.CombatXP += 30
				if target.ID == "reed-slinger" {
					b.state.SlingHolder = credited
				}
			default:
				b.state.CombatXP += 15
			}
		}
		b.emit("enemy_defeated", source, target.ID, target.At, 0, target.Name+" is defeated.", "")
	case Crew:
		target.Crew = Lost
		b.emit("crew_lost", source, target.ID, target.At, 0, target.Name+" falls beside the channel.", "")
	case Party:
		b.emit("adventurer_downed", source, target.ID, target.At, 0,
			fmt.Sprintf("%s is %s.", target.Name, target.Condition()), "")
	}
}

func (b *battle) moveAlong(actor *Actor, path MovePreview) {
	for _, to := range path.Steps {
		from := actor.At
		cost := stepCost(b.state, from, to)
		if cost == 0 || cost > actor.AP || actor.Still {
			return
		}
		actor.AP -= cost
		actor.At = to
		b.emit("move", actor.ID, "", to, cost, actor.Name+" moves.", "")
		b.stepOnInspectionTrap(actor, to)
		if actor.Condition() != Conscious {
			return
		}
		b.expose(actor)
		if actor.Condition() != Conscious {
			return
		}
		b.revealOrchardBoar(actor)
		b.react(actor, from)
		if actor.Condition() != Conscious {
			return
		}
	}
}

func (b *battle) react(mover *Actor, from Point) {
	for _, id := range b.state.Initiative {
		guard := b.actor(id)
		if guard == nil || guard.GuardAP == 0 || guard.Escaped || guard.Concealed ||
			guard.Condition() != Conscious || !opponents(*guard, *mover) {
			continue
		}
		w := equippedWeapon(*guard)
		previous := *mover
		previous.At = from
		if !canGuard(*guard, w) || guard.GuardAP < w.cost || canStrike(b.state, guard.At, previous, w) ||
			!canStrike(b.state, guard.At, *mover, w) {
			continue
		}
		guard.GuardAP -= w.cost
		b.emit("guard_strike", guard.ID, mover.ID, mover.At, w.cost, guard.Name+" intercepts "+mover.Name+".", "")
		b.strike(guard, mover, w)
		if mover.Condition() != Conscious {
			return
		}
	}
}

const bindRange = 6

type intent struct {
	target  *Actor
	at      Point
	cost    int
	spell   Spell
	preview SpellPreview
	message string
}

func (b *battle) check(actor *Actor, command Command) (intent, error) {
	var selected intent
	if b.state.Duel && duelSiteOrder(command.Kind) {
		return selected, illegal("that action is unavailable in a duel")
	}
	if actor.Casting != nil {
		if !actor.Casting.Ready || (command.Spell != "" && command.Spell != actor.Casting.Spell) {
			return selected, illegal("the current spell is still being prepared")
		}
		switch command.Kind {
		case ReleaseSpell:
			preview, err := previewSpell(b.state, command.At)
			return intent{at: command.At, preview: preview}, err
		case DismissSpell:
			return selected, nil
		default:
			return selected, illegal("release or dismiss the prepared spell first")
		}
	}
	if actor.Team == Foes {
		switch command.Kind {
		case WedgeChain, FreePin, TurnWinch, OpenLocker, Escort, Leave, Retreat, MoveBookcase, RecoverLedger, LowerPortcullis:
			return selected, illegal("a dominated opponent can fight using ordinary tactical orders")
		}
	}
	if b.state.Orchard != nil {
		if selected, handled, err := b.checkOrchardFeature(actor, command); handled {
			return selected, err
		}
	}
	target := b.actor(command.Target)
	if b.state.Signature != nil {
		switch command.Kind {
		case MoveBookcase, RecoverLedger, LowerPortcullis:
			return b.signatureIntent(actor, command)
		case WedgeChain, FreePin, TurnWinch, TestLever, OpenLocker:
			return selected, illegal("this fixture is in another room")
		}
		if target != nil && target.Team != Party && !b.state.signatureSight(target.At) {
			return selected, illegal("this figure is unavailable from your position")
		}
	}
	switch command.Kind {
	case AskCrossing, AskCrew:
		o := b.state.Orchard
		if o == nil || !b.openParley(actor, target) || target.Concealed ||
			(command.Kind == AskCrossing && o.AskedCrossing) || (command.Kind == AskCrew && o.AskedCrew) {
			return selected, illegal("that question is unavailable")
		}
		selected = intent{target: target, at: target.At}
	case OfferSafePassage, Bluff, Intimidate:
		if b.state.Orchard != nil && command.Kind != OfferSafePassage {
			return selected, illegal("show the keeper the high-water mark to ask for passage")
		}
		if !b.openParley(actor, target) {
			return selected, illegal("there is no one within reach who will listen to that offer")
		}
		selected = intent{target: target, at: target.At}
	case Attack, FlamingShot:
		w := equippedWeapon(*actor)
		if command.Kind == FlamingShot && (actor.Kindled || actor.Founder == nil ||
			actor.Founder.Weapon.ID != founder.LamplightersBow) {
			return selected, illegal("the Lamplighter's bow can kindle one shot per encounter")
		}
		if outOfAmmunition(*actor) {
			return selected, illegal("the readied weapon has no ammunition")
		}
		if target == nil || !opponents(*actor, *target) {
			return selected, illegal("target is unavailable")
		}
		if reason := strikeBlock(b.state, actor.At, *target, w); reason != "" {
			return selected, illegal(reason)
		}
		selected = intent{target: target, at: target.At, cost: w.cost}
	case Guard:
		w := equippedWeapon(*actor)
		if !canGuard(*actor, w) {
			return selected, illegal("Guard requires a melee weapon")
		}
		selected.cost = w.cost
	case Delay:
		if actor.AP == 0 || b.state.Turn >= len(b.state.Initiative)-1 {
			return selected, illegal("there is no remaining activation to wait for")
		}
		return selected, nil
	case Defend, EndTurn:
		return selected, nil
	case StartSpell:
		rule, known := SpellInfo(command.Spell)
		use := spellUses(actor, command.Spell)
		if !known || rule.Duration > 0 || use == nil || use.Remaining <= 0 {
			return selected, illegal("choose an available prepared area spell")
		}
		selected = intent{cost: rule.AP, spell: command.Spell}
	case CastControl:
		rule, err := b.checkControl(actor, target, command.Spell)
		if err != nil {
			return selected, err
		}
		selected = intent{target: target, at: target.At, cost: rule.AP, spell: command.Spell}
	case WedgeChain:
		if b.state.ChainWedged || b.state.PinFreed || !b.state.actorsDrakeConcealed() {
			return selected, illegal("the submerged drake can no longer be held at the chain")
		}
		selected = intent{at: point(interaction(ChainID).At), cost: 3}
	case FreePin:
		if b.state.PinFreed {
			return selected, illegal("the locking pin is already free")
		}
		selected = intent{at: pinCell, cost: 3}
	case TurnWinch:
		if !b.state.PinFreed || b.state.CrossingOpen {
			return selected, illegal("free the locking pin before turning the winch")
		}
		selected = intent{at: winchCell, cost: 3}
	case TestLever:
		if !b.state.ReliefCrew || !b.state.CrossingOpen || b.state.LeverTested {
			return selected, illegal("the relief crew does not need another inspection")
		}
		selected = intent{at: winchCell, cost: 3}
	case Escort:
		if target == nil || target.Team != Crew || target.Crew != Waiting || target.Condition() != Conscious {
			return selected, illegal("choose a waiting engineer")
		}
		selected = intent{target: target, at: target.At, cost: 3}
	case OpenDoor:
		at, err := b.state.checkDoor(*actor, command.Target)
		if err != nil {
			return selected, err
		}
		selected = intent{at: at, cost: 1}
	case OpenLocker:
		if b.state.LockerOpened {
			return selected, illegal("the locker has already been claimed")
		}
		selected = intent{at: lockerCell, cost: 3}
	case Bandage:
		if target == nil || target.Team != Party || target.Condition() != Dying || target.Escaped {
			return selected, illegal("choose a dying adventurer")
		}
		selected = intent{target: target, at: target.At, cost: 3}
	case Cure:
		if actor.Cures == 0 || target == nil || opponents(*actor, *target) || target.Concealed || target.Escaped ||
			target.Condition() == Dead || target.Condition() == Gone || target.HP == target.MaxHP {
			return selected, illegal("choose a living wounded ally when a cure is prepared")
		}
		selected = intent{target: target, at: target.At, cost: 4}
	case Bind:
		if actor.Binds == 0 || target == nil || !opponents(*actor, *target) || !canStrike(b.state, actor.At, *target, weapon{reach: bindRange}) {
			return selected, illegal("choose a visible opponent within six squares when binding is prepared")
		}
		selected = intent{target: target, at: target.At, cost: 4}
	case Leave, Retreat:
		if command.Kind == Leave && !b.state.rescueComplete() {
			return selected, illegal("finish the crew and crossing objectives before leaving")
		}
		exit, found := reachableExit(b.state, *actor)
		if !found {
			if b.state.Signature != nil {
				return selected, illegal("move beside either western exit before leaving")
			}
			if b.state.Orchard != nil {
				return selected, illegal("move to the western orchard path before leaving")
			}
			return selected, illegal("move to the loading doors or gallery stairs to withdraw")
		}
		selected = intent{at: exit, cost: 1}
	default:
		return selected, illegal("unknown action")
	}
	switch command.Kind {
	case WedgeChain, FreePin, TurnWinch, TestLever, Escort, OpenLocker, Bandage, Cure:
		if !touch(b.state, actor.At, selected.at) {
			return selected, illegal("move beside the selected object or figure first")
		}
	}
	if actor.AP < selected.cost {
		return selected, illegal("the active adventurer lacks action points")
	}
	message, err := b.checkInteractionScript(*actor, command.Kind)
	selected.message = message
	return selected, err
}

func (s State) savedCrew() int {
	count := 0
	for _, a := range s.Actors {
		if a.Crew == Safe {
			count++
		}
	}
	return count
}

func (s State) actorsDrakeConcealed() bool {
	drake, ok := s.Actor("mooring-drake")
	return ok && drake.Concealed
}

func reachableExit(s State, a Actor) (Point, bool) {
	routes := [][]Point{loadingExits, galleryExits}
	if s.Signature != nil {
		layout := s.Signature.layout()
		routes = [][]Point{layout.Exits[:]}
	} else if s.Orchard != nil {
		routes = [][]Point{{point(s.Orchard.Pack.Layout.Exit)}}
	}
	for _, exits := range routes {
		for _, exit := range exits {
			if exit == a.At || (touch(s, a.At, exit) && occupant(s, exit) == nil) {
				return exit, true
			}
		}
	}
	return Point{}, false
}

func Apply(s State, command Command) (State, []Event, error) {
	return ApplyFor(s, "", command)
}

func ApplyFor(s State, rulerID string, command Command) (State, []Event, error) {
	if !s.ControlsActive(rulerID) {
		return s, nil, illegal("only the ruler controlling the active figure can give that order")
	}
	if command.Kind == EndRound || command.Kind == LeaveParty {
		return partyOrder(s, rulerID, command)
	}
	return applyOrder(s, command)
}

func applyOrder(s State, command Command) (State, []Event, error) {
	if s.Signature == nil {
		if _, err := s.contentPack(); err != nil {
			return s, nil, err
		}
	}
	if s.Result != nil {
		return s, nil, illegal("the expedition has concluded")
	}
	if s.Exploration != nil {
		return applyExploration(s, command)
	}
	b := battle{state: s}
	b.state.Actors = slices.Clone(s.Actors)
	distinguishNames(b.state.Actors)
	b.state.BorneRewards = slices.Clone(s.BorneRewards)
	if s.Signature != nil {
		room := *s.Signature
		room.Seen = slices.Clone(room.Seen)
		b.state.Signature = &room
	}
	if s.Orchard != nil {
		orchard := *s.Orchard
		b.state.Orchard = &orchard
	}
	b.cloneSpellState()
	actor := b.actor(s.Active)
	if actor == nil || actor.Condition() != Conscious || actor.Escaped ||
		(command.Actor != "" && command.Actor != actor.ID) {
		return s, nil, illegal("only the active adventurer can act")
	}
	if command.Kind == Move {
		path, err := previewMove(s, command.At)
		if err != nil {
			return s, nil, err
		}
		b.moveAlong(actor, path)
		b.observeInspectionRack()
		b.finishDuelIfDecided()
		b.finishSignatureIfDone()
		if b.state.Result == nil && actor.Condition() != Conscious {
			b.advance()
		}
		return b.applied(s)
	}
	selected, err := b.check(actor, command)
	if err != nil {
		return s, nil, err
	}
	b.execute(actor, command.Kind, selected)
	b.finishDuelIfDecided()
	b.finishSignatureIfDone()
	return b.applied(s)
}

func (b *battle) execute(actor *Actor, action Action, selected intent) {
	if action != Guard {
		actor.AP -= selected.cost
	}
	if b.state.Orchard != nil && b.executeOrchardFeature(actor, action, selected.message) {
		return
	}
	switch action {
	case AskCrossing, AskCrew:
		b.askKeeper(actor, selected.target, action)
	case OfferSafePassage, Bluff, Intimidate:
		b.settleParley(actor, selected.target, action)
	case Attack, FlamingShot:
		if selected.target.Kind == "collector" || selected.target.Kind == "orchard-keeper" {
			b.state.ParleyClosed = true
		}
		w := equippedWeapon(*actor)
		if action == FlamingShot {
			actor.Kindled = true
			w.bonus += 3
			w.name = "a kindled arrow"
			b.emit("flaming_shot", actor.ID, selected.target.ID, selected.at, 0, actor.Name+" kindles an arrow.", "")
		}
		b.weaponAttack(actor, selected.target, w)
	case Guard:
		actor.GuardAP = actor.AP
		b.emit("guard", actor.ID, "", actor.At, actor.AP, actor.Name+" guards the nearby squares.", "")
		b.endTurn(actor)
	case Defend:
		actor.Defending = true
		b.endTurn(actor)
	case EndTurn:
		b.endTurn(actor)
	case Delay:
		b.delayTurn(actor)
	case StartSpell:
		b.beginSpell(actor, selected.spell)
	case CastControl:
		b.castControl(actor, selected.target, selected.spell)
	case ReleaseSpell:
		b.releaseSpell(actor, selected.preview)
		if actor.Condition() != Conscious {
			b.advance()
		}
	case DismissSpell:
		b.dismissSpell(actor)
	case WedgeChain:
		b.state.ChainWedged = true
		b.interactEvent("chain_wedged", actor.ID, ChainID, selected.message)
	case FreePin:
		b.state.PinFreed = true
		b.interactEvent("pin_freed", actor.ID, PinID, selected.message)
	case TurnWinch:
		b.state.CrossingOpen = true
		b.interactEvent("crossing_opened", actor.ID, WinchID, selected.message)
		if !b.state.ChainWedged {
			b.surface()
		}
	case TestLever:
		b.state.LeverTested = true
		message := selected.message
		if message == "" {
			message = "The inspection lever confirms the gate holds."
		}
		b.emit("lever_tested", actor.ID, WinchID, selected.at, 0, message, "locking-pin")
	case MoveBookcase, RecoverLedger, LowerPortcullis:
		b.operateSignature(actor, action, selected.at)
	case Escort:
		selected.target.Crew = Escorting
		if b.state.Signature != nil {
			b.emit("escort_started", actor.ID, selected.target.ID, selected.at, 0,
				selected.target.Name+" heads toward the nearest western exit.", "")
			return
		}
		if b.state.Orchard != nil {
			b.emit("escort_started", actor.ID, selected.target.ID, selected.at, 0,
				selected.target.Name+" follows the path toward the western shelter.", "")
			return
		}
		b.emit("escort_started", actor.ID, selected.target.ID, selected.at, 0,
			selected.target.Name+" follows the route to the loading doors.", "")
	case OpenDoor:
		b.openInspectionDoor(actor.ID)
		b.observeInspectionRack()
	case OpenLocker:
		b.state.LockerOpened, b.state.LockerHolder = true, actor.ID
		b.interactEvent("locker_claimed", actor.ID, LockerID, selected.message)
	case Bandage:
		selected.target.Stabilized = true
		b.emit("stabilized", actor.ID, selected.target.ID, selected.at, 0, selected.target.Name+" is stable.", "")
	case Cure:
		actor.Cures--
		target := selected.target
		previous := target.HP
		penalty := 0
		if actor.Founder != nil {
			penalty = actor.Founder.CurePenalty
		}
		target.HP = min(target.MaxHP, target.HP+founder.CureRecovery(b.roll(8), penalty))
		b.emit("cure", actor.ID, target.ID, target.At, target.HP-previous, target.Name+" recovers health.", "spell")
	case Bind:
		actor.Binds--
		target := selected.target
		if b.roll(20)+bindingSave(*target) < 12 {
			target.Bound = true
			b.emit("binding", actor.ID, target.ID, target.At, 0, target.Name+" cannot move during the next activation.", "spell")
		} else {
			b.emit("binding_resisted", actor.ID, target.ID, target.At, 0, target.Name+" resists the binding.", "spell")
		}
	case Leave, Retreat:
		b.escape(actor, selected.at)
	}
}

func (b *battle) surface() {
	drake := b.actor("mooring-drake")
	if drake == nil || !drake.Concealed {
		return
	}
	// A hero can be standing over the submerged drake's usual square.
	if occupant(b.state, drake.At) != nil {
		origin := drake.At
		nearest := Width + Height
		for y := 1; y <= Height; y++ {
			for x := 1; x <= Width; x++ {
				candidate := Point{x, y}
				d := distance(origin, candidate)
				if d < nearest && TileAt(b.state, candidate).Passable && occupant(b.state, candidate) == nil {
					drake.At, nearest = candidate, d
				}
			}
		}
	}
	drake.Concealed = false
	pack, _ := b.state.contentPack()
	b.emit("drake_surfaces", drake.ID, "", drake.At, 0, pack.Creatures["mooring-drake"].Introduction, "chain-strain")
}

// BlockedShot explains a missing ranged attack without advertising an
// illegal command or disclosing enemies outside the company's sight.
type BlockedShot struct {
	Target string `json:"target"`
	Reason string `json:"reason"`
}

func (s State) BlockedShots() []BlockedShot {
	if s.Result != nil || s.Exploration != nil || !s.ControlsActive("") {
		return nil
	}
	actor, _ := s.Actor(s.Active)
	if equippedWeapon(actor).reach <= 1 {
		return nil
	}
	b := battle{state: s}
	var shots []BlockedShot
	for _, target := range s.VisibleActors() {
		if !opponents(actor, target) || target.Condition() != Conscious || target.Escaped {
			continue
		}
		if _, err := b.check(&actor, Command{Kind: Attack, Actor: actor.ID, Target: target.ID}); err != nil {
			shots = append(shots, BlockedShot{Target: target.ID, Reason: strings.TrimPrefix(err.Error(), ErrIllegal.Error()+": ")})
		}
	}
	return shots
}

// Actions lists the same legal decisions accepted by Apply at this state.
func Actions(s State) []Command { return ActionsFor(s, "") }

func ActionsFor(s State, rulerID string) []Command {
	if !s.ControlsActive(rulerID) {
		return nil
	}
	return actions(s)
}

func actions(s State) []Command {
	if s.Exploration != nil {
		return explorationActions(s)
	}
	b := battle{state: s}
	actor := b.actor(s.Active)
	if s.Result != nil || actor == nil || actor.Escaped || actor.Condition() != Conscious {
		return nil
	}
	if actor.Casting != nil {
		return releaseActions(s, *actor)
	}
	var result []Command
	addAction := func(kind Action, target string) {
		command := Command{Kind: kind, Actor: actor.ID, Target: target}
		if selected, err := b.check(actor, command); err == nil {
			command.At, command.Cost = selected.at, new(selected.cost)
			switch kind {
			case OfferSafePassage, Bluff, Intimidate:
				command.Range = 4
				if s.Orchard != nil && s.Orchard.Complication == "toll-watch" {
					command.Effect = fmt.Sprintf("Requires d20 + influence + keeper rapport of at least 13. Rapport %d is fixed on entry by standing with the keeper. Refusal closes parley.", s.Orchard.KeeperInfluence)
				}
			case LowerPortcullis:
				gate := s.Signature.layout().Fixture.Toggle
				command.Effect = fmt.Sprintf("The lever permanently blocks (%d,%d) for both sides.", gate.X, gate.Y)
			case Attack, FlamingShot:
				command.Range = equippedWeapon(*actor).reach
			case Bind:
				command.Range = bindRange
			case Cure:
				command.Range = 1
			}
			result = append(result, command)
		}
	}

	if actor.AP > 0 && !actor.Still {
		reachable := findPaths(s, actor.At, actor.AP)
		for y := 1; y <= Height; y++ {
			for x := 1; x <= Width; x++ {
				at := Point{x, y}
				if cost := reachable.costs[at]; cost > 0 {
					if s.Signature != nil {
						path, _ := reachable.to(at)
						if !s.knownSignatureRoute(path) {
							continue
						}
					}
					result = append(result, Command{Kind: Move, Actor: actor.ID, At: at, Cost: new(cost)})
				}
			}
		}
	}
	for _, other := range s.Actors {
		for _, kind := range []Action{Attack, FlamingShot, Escort, Cure, Bind, Bandage, OfferSafePassage, Bluff, Intimidate} {
			addAction(kind, other.ID)
		}
	}
	if s.Signature != nil {
		layout := s.Signature.layout()
		if layout.Fixture != nil {
			addAction(layout.Fixture.Feature, layout.Fixture.Object)
		}
		if layout.Ledger != nil {
			addAction(RecoverLedger, "tide-ledger")
		}
	} else if s.Orchard != nil {
		addAction(AskCrossing, "orchard-keeper")
		addAction(AskCrew, "orchard-keeper")
		for _, kind := range []Action{FreePin, TurnWinch, TestLever, OpenLocker} {
			addAction(kind, orchardFeature(kind))
		}
	} else {
		addAction(WedgeChain, ChainID)
		addAction(FreePin, PinID)
		addAction(TurnWinch, WinchID)
		addAction(TestLever, WinchID)
		addAction(OpenLocker, LockerID)
		addAction(OpenDoor, InspectionDoorID)
	}
	addAction(Guard, "")
	addAction(Defend, "")
	addAction(Delay, "")
	addAction(EndTurn, "")
	// Both use the same exit and cost one AP. Offer the objective-aware
	// name, but keep accepting retreat for saved orders and fallback AI.
	if s.rescueComplete() {
		addAction(Leave, "")
		if !s.Duel && actor.Team == Party {
			if _, ok := nextDeparture(s, *actor); ok {
				result = append(result, Command{Kind: LeaveParty, Actor: actor.ID, Effect: "Walk the party to an exit over as many turns as needed."})
			}
		}
	} else {
		addAction(Retreat, "")
	}
	for _, use := range actor.Spells {
		rule, _ := SpellInfo(use.Spell)
		if rule.Duration > 0 {
			for _, other := range s.Actors {
				command := Command{Kind: CastControl, Range: rule.Range, Actor: actor.ID, Target: other.ID, Spell: use.Spell}
				if selected, err := b.check(actor, command); err == nil {
					command.At, command.Cost = selected.at, new(selected.cost)
					result = append(result, command)
				}
			}
			continue
		}
		command := Command{Kind: StartSpell, Range: rule.Range, Actor: actor.ID, Spell: use.Spell}
		if selected, err := b.check(actor, command); err == nil {
			command.Cost = new(selected.cost)
			result = append(result, command)
		}
	}
	return result
}
