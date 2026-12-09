package expedition

import "fmt"

type ControlEffect struct {
	Spell     Spell  `json:"spell"`
	Caster    string `json:"caster"`
	RulerID   string `json:"ruler_id,omitempty"`
	Side      Team   `json:"side"`
	TurnsLeft int    `json:"turns_left"`
}

func (a Actor) allegiance() Team {
	if a.Control != nil {
		return a.Control.Side
	}
	if a.DuelSide != "" {
		return a.DuelSide
	}
	return a.Team
}

func (a Actor) playerController() (string, bool) {
	if a.Control != nil {
		return a.Control.RulerID, a.Control.Spell == DominatePerson
	}
	return a.RulerID, a.Team == Party
}

func (b *battle) checkControl(caster, target *Actor, spell Spell) (SpellRule, error) {
	rule, known := SpellInfo(spell)
	use := spellUses(caster, spell)
	if !known || rule.Duration == 0 || use == nil || use.Remaining <= 0 {
		return rule, illegal("choose an available prepared control spell")
	}
	if target == nil || target.ID == caster.ID || target.Control != nil || !opponents(*caster, *target) ||
		!target.humanoid() || !canStrike(b.state, caster.At, *target, weapon{reach: rule.Range}) {
		return rule, illegal("choose an uncontrolled visible opponent within reach of the spell")
	}
	return rule, nil
}

func (a Actor) humanoid() bool {
	return a.Team == Party || a.Team == Crew || a.Kind == "slinger"
}

func (b *battle) castControl(caster, target *Actor, spell Spell) {
	rule, _ := SpellInfo(spell)
	spellUses(caster, spell).Remaining--
	save := b.roll(20)
	if target.Founder != nil {
		save += target.Founder.WisdomSave
	}
	if save >= rule.DC {
		b.emit("control_resisted", caster.ID, target.ID, target.At, save,
			fmt.Sprintf("%s resists %s.", target.Name, rule.Name), "spell")
		return
	}
	controller, _ := caster.playerController()
	target.Control = &ControlEffect{Spell: spell, Caster: caster.ID, RulerID: controller,
		Side: caster.allegiance(), TurnsLeft: rule.Duration}
	target.GuardAP, target.Defending = 0, false
	b.emit("control_applied", caster.ID, target.ID, target.At, rule.Duration,
		fmt.Sprintf("%s falls under %s for %d activations.", target.Name, rule.Name, rule.Duration), "spell")
}

func (b *battle) endControlTurn(actor *Actor) {
	if actor.Control == nil {
		return
	}
	actor.Control.TurnsLeft--
	if actor.Control.TurnsLeft > 0 {
		return
	}
	spell, _ := SpellInfo(actor.Control.Spell)
	caster := actor.Control.Caster
	actor.Control = nil
	actor.GuardAP, actor.Defending = 0, false
	b.emit("control_expired", caster, actor.ID, actor.At, 0,
		fmt.Sprintf("%s is free of %s.", actor.Name, spell.Name), "")
}

func (b *battle) creditedVictor(source string) string {
	killer := b.actor(source)
	if killer == nil {
		return ""
	}
	if killer.Control != nil {
		if killer.Control.Spell == DominatePerson && killer.allegiance() == Party {
			return killer.Control.Caster
		}
		return ""
	}
	if killer.Team == Party {
		return killer.ID
	}
	return ""
}
