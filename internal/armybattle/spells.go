package armybattle

import (
	"fmt"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/formation"
)

func (s *State) prepare(caster *Piece, order Order) error {
	if caster.Hero == nil {
		return ErrOrder
	}
	switch order.Spell {
	case Fireball:
		rule, _ := expedition.SpellInfo(expedition.Fireball)
		if caster.Hero.Fires < 1 || caster.AP < rule.AP {
			return ErrOrder
		}
		if !order.To.Valid() || distance(caster.At, order.To) > rule.Range || !s.visible(caster.At, order.To) {
			return ErrTarget
		}
		caster.Hero.Fires--
		caster.AP -= rule.AP
		caster.Casting = &Casting{Spell: Fireball, At: order.To}
		s.emit(Event{Actor: caster.ID, Text: caster.Name + " prepares Fireball."})
	case Cure:
		const cost = 3
		if caster.Hero.Cures == 0 || caster.AP < cost {
			return ErrOrder
		}
		target := s.actor(order.Target)
		if target == nil || target.Side != caster.Side || distance(caster.At, target.At) > 1 {
			return ErrTarget
		}
		maxHealing := target.MaxHP - target.HP
		if target.Hero == nil {
			rule, _ := formation.Rules(target.Unit)
			maxHealing = (rule.FigureHP - target.HP%rule.FigureHP) % rule.FigureHP
		}
		if target.HP <= -10 || maxHealing <= 0 {
			return ErrTarget
		}
		caster.Hero.Cures--
		caster.AP -= cost
		healing := min(maxHealing, s.roll(6)+2)
		target.HP += healing
		s.emit(Event{Actor: caster.ID, Target: target.ID, Text: fmt.Sprintf("%s restores %d HP to %s.", caster.Name, healing, target.Name)})
	default:
		return ErrOrder
	}
	return nil
}

func (s *State) release(caster *Piece) {
	spell := *caster.Casting
	caster.Casting = nil
	if spell.Spell != Fireball || !s.visible(caster.At, spell.At) {
		return
	}
	rule, _ := expedition.SpellInfo(expedition.Fireball)
	rolled := 0
	for range rule.Dice {
		rolled += s.roll(rule.Sides)
	}
	s.emit(Event{Actor: caster.ID, Text: caster.Name + " releases Fireball."})
	for i := range s.Pieces {
		victim := &s.Pieces[i]
		dx, dy := spell.At.X-victim.At.X, spell.At.Y-victim.At.Y
		if dx*dx+dy*dy > rule.Radius*rule.Radius || victim.HP <= 0 || !s.visible(spell.At, victim.At) {
			continue
		}
		damage := 0
		figureHP, save := victim.HP, 0
		if victim.Hero != nil {
			save = victim.Hero.Dex
		} else {
			unit, _ := formation.Rules(victim.Unit)
			figureHP = unit.FigureHP
		}
		for n, remaining := victim.Figures(), victim.HP; n > 0; n-- {
			hit := rolled
			if s.roll(20)+save >= rule.DC {
				hit /= 2
			}
			hp := remaining - (n-1)*figureHP
			remaining -= hp
			damage += min(hp, hit)
		}
		if damage > 0 {
			caster.Engaged, victim.Engaged = true, true
			s.damage(caster, victim, damage)
		}
	}
}
