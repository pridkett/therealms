package expedition

import (
	"fmt"
	"maps"
)

const (
	SearchMode Action = "search_mode"
	DisarmTrap Action = "disarm_trap"
)

type TrapCondition string

const (
	TrapArmed    TrapCondition = "armed"
	TrapDisarmed TrapCondition = "disarmed"
	TrapSprung   TrapCondition = "sprung"
)

type TrapPhysical struct {
	Difficulty int           `json:"difficulty"`
	Condition  TrapCondition `json:"condition"`
}

func NewInspectionTrap() TrapPhysical {
	return TrapPhysical{Difficulty: 14, Condition: TrapArmed}
}

type TrapState struct {
	Physical TrapPhysical     `json:"physical"`
	Found    bool             `json:"found"`
	Checked  map[string]uint8 `json:"checked,omitempty"`
}

// SkillCheck retains the chosen roll and the actual difficulty at the time of
// a particular discovery or disarm attempt.
type SkillCheck struct {
	Roll       int `json:"roll"`
	Bonus      int `json:"bonus"`
	Difficulty int `json:"difficulty"`
}

func (b *battle) editInspectionTrap() *TrapState {
	room := *b.state.Inspection
	t := *room.Trap
	t.Checked = maps.Clone(t.Checked)
	room.Trap = &t
	b.state.Inspection = &room
	return &t
}

func (b *battle) checkForInspectionTrap() {
	room := b.state.Inspection
	if room == nil || room.Trap == nil || room.Trap.Found || !room.Open ||
		room.Trap.Physical.Condition != TrapArmed {
		return
	}
	t := b.editInspectionTrap()
	if t.Checked == nil {
		t.Checked = make(map[string]uint8)
	}
	method := uint8(1)
	if b.state.Exploration.Searching {
		method = 2
	}
	for _, observer := range b.state.Actors {
		if observer.Team != Party || observer.Condition() != Conscious || observer.Escaped ||
			distance(observer.At, inspectionRack) > explorationSightRange || t.Checked[observer.ID]&method != 0 {
			continue
		}
		clear, _ := traceSight(b.state, observer.At, inspectionRack, true)
		if !clear {
			continue
		}
		t.Checked[observer.ID] |= method
		roll := b.roll(20)
		if method == 2 {
			roll = max(roll, b.roll(20))
		}
		bonus := 0
		if perception := observer.passivePerception(); perception > 0 {
			bonus = perception - 10
		}
		const perceptionDC = 14
		if roll+bonus < perceptionDC {
			continue
		}
		t.Found = true
		b.emit("trap_discovered", observer.ID, InspectionRackID, inspectionRack, 0,
			observer.Name+" notices a dart aperture beside the locker latch.", "locking-pin")
		b.events[len(b.events)-1].Check = &SkillCheck{Roll: roll, Bonus: bonus, Difficulty: perceptionDC}
		return
	}
}

func (s State) canDisarmInspection(lead, actor Actor, target string) bool {
	return s.Inspection != nil && s.Inspection.Open && s.Inspection.Trap != nil &&
		s.Inspection.Trap.Found && s.Inspection.Trap.Physical.Condition == TrapArmed &&
		target == InspectionRackID && actor.Team == Party && actor.Condition() == Conscious &&
		!actor.Escaped && touch(s, lead.At, inspectionRack)
}

// DisarmBonus is the adventurer’s Dexterity plus trained trap proficiency.
func (a Actor) DisarmBonus() int {
	if a.Founder != nil {
		return a.Founder.TrapSkill
	}
	if a.Kind == "thief" {
		return 5
	}
	return dexterity(a.Kind)
}

func (b *battle) disarmInspectionTrap(actor *Actor) {
	trap := b.editInspectionTrap()
	check := SkillCheck{Roll: b.roll(20), Bonus: actor.DisarmBonus(), Difficulty: trap.Physical.Difficulty}
	total := check.Roll + check.Bonus
	switch {
	case total >= check.Difficulty:
		trap.Physical.Condition = TrapDisarmed
		b.emit("trap_disarmed", actor.ID, InspectionRackID, inspectionRack, 0,
			actor.Name+" relieves the locker spring and catches the darts.", "locking-pin")
	case check.Roll == 1:
		b.springInspectionTrap(trap, actor, true)
	case total == check.Difficulty-1:
		trap.Physical.Difficulty++
		b.emit("trap_narrow_miss", actor.ID, InspectionRackID, inspectionRack, trap.Physical.Difficulty,
			fmt.Sprintf("%s backs away unharmed. The spring bends and the latch now needs difficulty %d.", actor.Name, trap.Physical.Difficulty), "locking-pin")
	default:
		b.springInspectionTrap(trap, actor, false)
	}
	b.events[len(b.events)-1].Check = &check
}

func (b *battle) springInspectionTrap(trap *TrapState, actor *Actor, critical bool) {
	trap.Found, trap.Physical.Condition = true, TrapSprung
	kind, harm, words := "trap_triggered", b.roll(4), "A dart volley hits "
	if critical {
		kind, harm, words = "trap_critical", harm+b.roll(4)+4, "The cramped latch breaks. All the darts hit "
	}
	b.damage("", actor, harm, words+actor.Name+".")
	b.emit(kind, actor.ID, InspectionRackID, inspectionRack, harm,
		fmt.Sprintf("%s%s for %d damage. The trap is spent.", words, actor.Name, harm), "")
}

func (b *battle) stepOnInspectionTrap(actor *Actor, at Point) {
	room := b.state.Inspection
	if at == inspectionRack && room != nil && room.Trap != nil && room.Trap.Physical.Condition == TrapArmed {
		b.springInspectionTrap(b.editInspectionTrap(), actor, false)
	}
}

func (b *battle) replaceFallenScout() {
	active := b.actor(b.state.Active)
	if active != nil && active.Condition() == Conscious {
		return
	}
	for _, member := range b.state.Actors {
		if member.Team == Party && !member.Escaped && member.Condition() == Conscious {
			b.state.Active = member.ID
			return
		}
	}
	b.finish(Defeated)
}
