// Package armybattle resolves tactical orders for heroes and formations.
package armybattle

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"

	"github.com/pridkett/therealms/internal/formation"
	"github.com/pridkett/therealms/internal/founder"
)

const Width, Height = 12, 9

var (
	ErrOrder  = errors.New("that battle order is unavailable to this commander")
	ErrTile   = errors.New("choose an adjacent open square on the battle map")
	ErrTarget = errors.New("the target is outside reach or behind an obstacle")
)

type Side string

const (
	Defender Side = "defender"
	Attacker Side = "attacker"
)

func (side Side) Other() Side {
	if side == Defender {
		return Attacker
	}
	return Defender
}

type Point struct {
	X int `json:"x"`
	Y int `json:"y"`
}

func (p Point) Valid() bool { return p.X >= 0 && p.X < Width && p.Y >= 0 && p.Y < Height }

type Tile struct {
	Symbol  string `json:"symbol"`
	Cover   int    `json:"cover"`
	Blocked bool   `json:"blocked"`
}

type Spell string

const (
	Fireball Spell = "fireball"
	Cure     Spell = "cure"
)

type Casting struct {
	Spell  Spell  `json:"spell"`
	At     Point  `json:"at"`
	Target string `json:"target,omitempty"`
}

type Hero struct {
	Weapon founder.Weapon `json:"weapon"`
	Aim    int            `json:"aim"`
	Bonus  int            `json:"damage_bonus"`
	Arrows int            `json:"ammunition,omitempty"`
	Fires  int            `json:"fireball_uses,omitempty"`
	Cures  int            `json:"cure_uses,omitempty"`
	Dex    int            `json:"dexterity_save"`
}

type Piece struct {
	ID      string         `json:"id"`
	Record  string         `json:"saved_id"`
	Owner   string         `json:"ruler_id"`
	Side    Side           `json:"side"`
	Name    string         `json:"name"`
	At      Point          `json:"at"`
	HP      int            `json:"hp"`
	MaxHP   int            `json:"max_hp"`
	AP      int            `json:"ap"`
	MaxAP   int            `json:"max_ap"`
	Defense int            `json:"defense"`
	Guard   int            `json:"guard_ap,omitempty"`
	Engaged bool           `json:"engaged"`
	Unit    formation.Kind `json:"formation_kind,omitempty"`
	Marks   int            `json:"formation_marks,omitempty"`
	Hero    *Hero          `json:"hero,omitempty"`
	Casting *Casting       `json:"casting,omitempty"`
}

func Formation(owner string, side Side, u formation.Unit) Piece {
	def, _ := formation.Rules(u.Kind)
	return Piece{ID: owner + "/unit/" + u.ID, Record: u.ID, Owner: owner, Side: side, Name: u.Name,
		HP: u.HP, MaxHP: def.MaxHP(), MaxAP: def.Movement, Defense: def.Defense, Unit: u.Kind, Marks: u.Marks}
}

func Adventurer(owner string, side Side, h founder.Hero) Piece {
	sheet := h.Sheet()
	hero := &Hero{Weapon: h.EquippedWeapon(), Aim: sheet.Aim, Bonus: sheet.DamageBonus, Dex: sheet.Saves[founder.Dexterity]}
	for _, ammo := range h.Gear.Pack {
		if ammo.ID == hero.Weapon.Ammunition {
			hero.Arrows += ammo.Quantity
		}
	}
	for _, prepared := range h.Prepared {
		switch prepared.Spell {
		case founder.Cure:
			hero.Cures += prepared.Remaining
		case founder.Spell(Fireball):
			hero.Fires += prepared.Remaining
		}
	}
	return Piece{ID: owner + "/hero/" + h.ID, Record: h.ID, Owner: owner, Side: side, Name: h.Name,
		HP: h.HP, MaxHP: h.MaxHP, MaxAP: sheet.ActionPoints, Defense: sheet.Defense, Hero: hero}
}

func (a Piece) Figures() int {
	if a.Hero != nil {
		if a.HP > 0 {
			return 1
		}
		return 0
	}
	return (formation.Unit{Kind: a.Unit, HP: a.HP}).Figures()
}

type Action string

const (
	Move    Action = "move"
	Attack  Action = "attack"
	Guard   Action = "guard"
	Cast    Action = "cast"
	End     Action = "end_turn"
	Retreat Action = "retreat"
)

type Order struct {
	Action Action `json:"action"`
	Actor  string `json:"actor,omitempty"`
	Target string `json:"target,omitempty"`
	To     Point  `json:"to,omitempty"`
	Spell  Spell  `json:"spell,omitempty"`
}

type Event struct {
	Actor      string `json:"actor,omitempty"`
	Target     string `json:"target,omitempty"`
	Text       string `json:"text"`
	Damage     int    `json:"damage,omitempty"`
	Casualties int    `json:"casualties,omitempty"`
}

type State struct {
	Assault  *Assault            `json:"assault_objective,omitempty"`
	Terrain  string              `json:"terrain"`
	Board    [Height][Width]Tile `json:"tiles"`
	Pieces   []Piece             `json:"pieces"`
	Attacker string              `json:"attacker_id"`
	Defender string              `json:"defender_id"`
	Active   Side                `json:"active_side"`
	Winner   Side                `json:"winner,omitempty"`
	Round    int                 `json:"round"`
	Seed     uint64              `json:"-"`
	Rolls    uint64              `json:"rolls"`
	Events   []Event             `json:"events"`
}

func (s State) Controller() string {
	if s.Active == Defender {
		return s.Defender
	}
	return s.Attacker
}

func New(attacker, defender, terrain string, a, d []Piece, seed uint64) (State, error) {
	if attacker == defender || len(a) == 0 || len(d) == 0 || len(a) > 12 || len(d) > 12 {
		return State{}, ErrOrder
	}
	s := State{Attacker: attacker, Defender: defender, Terrain: terrain, Seed: seed, Active: Defender, Round: 1}
	for y := range Height {
		for x := range Width {
			s.Board[y][x] = fieldTile(terrain, Point{x, y})
		}
	}
	for _, side := range []struct {
		owner  string
		role   Side
		pieces []Piece
		from   int
		gap    int
	}{{attacker, Attacker, a, 0, 1}, {defender, Defender, d, Width - 1, -1}} {
		for i, piece := range side.pieces {
			if piece.Owner != side.owner || piece.Side != side.role || piece.HP <= 0 {
				return State{}, ErrOrder
			}
			piece.At = Point{side.from + (i/Height)*side.gap, i % Height}
			if side.role == Defender {
				piece.AP = piece.MaxAP
			}
			s.Pieces = append(s.Pieces, piece)
		}
	}
	return s, nil
}

func fieldTile(terrain string, p Point) Tile {
	if p.X < 3 || p.X > 8 {
		return Tile{Symbol: "."}
	}
	switch terrain {
	case "woods":
		if (p.X+p.Y*3)%7 == 0 {
			return Tile{Symbol: "Y", Cover: 2, Blocked: p.Y%2 == 0}
		}
	case "hills", "mountain":
		if p.X == 6 && p.Y%3 != 1 {
			return Tile{Symbol: "^", Cover: 2, Blocked: p.Y == 0 || p.Y == Height-1}
		}
	case "wetland", "water":
		if p.X == 5 && p.Y != 4 && p.Y != 7 {
			return Tile{Symbol: "~", Blocked: true}
		}
	}
	return Tile{Symbol: "."}
}

func (s State) Piece(id string) (Piece, bool) {
	i := slices.IndexFunc(s.Pieces, func(p Piece) bool { return p.ID == id })
	if i < 0 {
		return Piece{}, false
	}
	return s.Pieces[i], true
}

func (s *State) actor(id string) *Piece {
	i := slices.IndexFunc(s.Pieces, func(p Piece) bool { return p.ID == id })
	if i < 0 {
		return nil
	}
	return &s.Pieces[i]
}

func (s *State) roll(faces int) int {
	s.Rolls++
	generator := rand.New(rand.NewPCG(s.Seed, s.Rolls))
	return generator.IntN(faces) + 1
}

func (s State) applyCopy() State {
	s.Pieces, s.Events = slices.Clone(s.Pieces), slices.Clone(s.Events)
	if s.Assault != nil {
		scene := *s.Assault
		s.Assault = &scene
	}
	for i := range s.Pieces {
		if s.Pieces[i].Hero != nil {
			h := *s.Pieces[i].Hero
			s.Pieces[i].Hero = &h
		}
	}
	return s
}

func Apply(s State, commander string, order Order) (State, error) {
	if s.Winner != "" || s.Controller() != commander {
		return s, ErrOrder
	}
	next := s.applyCopy()
	switch order.Action {
	case End:
		next.endSide()
	case Retreat:
		if next.Assault != nil && next.Active == Defender {
			next.Assault.Withdrawn = true
			next.endSide()
			return next, nil
		}
		next.Winner = next.Active.Other()
		next.emit(Event{Text: fmt.Sprintf("The %s withdraws.", next.Active)})
	default:
		unit := next.actor(order.Actor)
		if unit == nil || unit.Owner != commander || unit.HP <= 0 || unit.Casting != nil ||
			(next.Assault != nil && next.Assault.Withdrawn && unit.Side == Defender) {
			return s, ErrOrder
		}
		switch order.Action {
		case OpenGate:
			if err := next.openGate(unit); err != nil {
				return s, err
			}
		case Move:
			if err := next.move(unit, order.To); err != nil {
				return s, err
			}
		case Attack:
			target := next.actor(order.Target)
			if err := next.attack(unit, target, false); err != nil {
				return s, err
			}
		case Guard:
			if unit.AP < unit.attackCost() || unit.Guard > 0 {
				return s, ErrOrder
			}
			unit.Guard, unit.AP = unit.AP, 0
		case Cast:
			if err := next.prepare(unit, order); err != nil {
				return s, err
			}
		default:
			return s, ErrOrder
		}
	}
	next.checkVictory()
	return next, nil
}

func (s *State) emit(event Event) {
	s.Events = append(s.Events, event)
	s.Events = s.Events[max(0, len(s.Events)-48):]
}

func (s *State) checkVictory() {
	if s.Winner != "" {
		return
	}
	for _, side := range []Side{Attacker, Defender} {
		if s.Assault != nil && side == Defender {
			continue
		}
		if !slices.ContainsFunc(s.Pieces, func(p Piece) bool { return p.Side == side && p.HP > 0 }) {
			s.Winner = side.Other()
			s.emit(Event{Text: fmt.Sprintf("The %s holds the field.", s.Winner)})
			return
		}
	}
}

func (s *State) endSide() {
	s.checkAssaultEnd()
	if s.Winner != "" {
		return
	}
	for i := range s.Pieces {
		unit := &s.Pieces[i]
		if unit.Side == Defender && unit.HP > 0 && unit.At.X >= 5 && unit.At.X <= 7 && unit.At.Y == 4 {
			unit.Engaged = true
		}
	}
	s.Active = s.Active.Other()
	if s.Active == Defender {
		s.Round++
	}
	for i := range s.Pieces {
		unit := &s.Pieces[i]
		if unit.Side != s.Active || unit.HP <= 0 {
			continue
		}
		unit.AP, unit.Guard = unit.MaxAP, 0
		if unit.Casting != nil {
			s.release(unit)
		}
	}
}

func (p Piece) attackCost() int {
	if p.Hero != nil {
		return max(1, p.Hero.Weapon.AP)
	}
	return 2
}

func (p Piece) reach() int {
	if p.Hero != nil {
		return max(1, p.Hero.Weapon.Range)
	}
	d, _ := formation.Rules(p.Unit)
	return d.Range
}

func (s *State) move(p *Piece, at Point) error {
	if p.AP < 1 || !at.Valid() || distance(p.At, at) != 1 || s.Board[at.Y][at.X].Blocked ||
		slices.ContainsFunc(s.Pieces, func(q Piece) bool {
			return q.HP > 0 && q.At == at && (s.Assault == nil || !s.Assault.Withdrawn || q.Side != Defender)
		}) {
		return ErrTile
	}
	p.At, p.AP = at, p.AP-1
	for i := range s.Pieces {
		enemy := &s.Pieces[i]
		if p.HP > 0 && enemy.HP > 0 && enemy.Side != p.Side && enemy.Guard >= enemy.attackCost() &&
			(s.Assault == nil || !s.Assault.Withdrawn || enemy.Side != Defender) {
			_ = s.attack(enemy, p, true)
		}
	}
	return nil
}

func distance(a, b Point) int { return max(a.X-b.X, b.X-a.X) + max(a.Y-b.Y, b.Y-a.Y) }

func (s State) visible(from, to Point) bool {
	dx, dy := to.X-from.X, to.Y-from.Y
	n := max(max(dx, -dx), max(dy, -dy))
	if n <= 1 {
		return true
	}
	for i := 1; i < n; i++ {
		x := (from.X*n + dx*i + n/2) / n
		y := (from.Y*n + dy*i + n/2) / n
		if s.Board[y][x].Blocked {
			return false
		}
	}
	return true
}

func (s *State) attack(a, t *Piece, guarded bool) error {
	if t == nil || t.HP <= 0 || (s.Assault != nil && s.Assault.Withdrawn && t.Side == Defender) || a.Side == t.Side || distance(a.At, t.At) > a.reach() || !s.visible(a.At, t.At) {
		return ErrTarget
	}
	cost := a.attackCost()
	if !guarded && a.AP < cost {
		return ErrOrder
	}
	if a.Hero != nil && a.Hero.Weapon.Ammunition != "" {
		if a.Hero.Arrows == 0 {
			return ErrOrder
		}
		a.Hero.Arrows--
	}
	if guarded {
		a.Guard -= cost
	} else {
		a.AP -= cost
	}
	a.Engaged, t.Engaged = true, true
	cover := s.Board[t.At.Y][t.At.X].Cover
	var damage int
	if a.Hero != nil {
		roll := s.roll(20)
		if roll == 20 || roll > 1 && roll+a.Hero.Aim >= t.Defense+cover {
			damage = s.roll(max(1, a.Hero.Weapon.DamageSides)) + a.Hero.Bonus
			if roll == 20 {
				damage += s.roll(max(1, a.Hero.Weapon.DamageSides))
			}
		}
	} else {
		hits := 0
		for range a.Figures() {
			if s.roll(6) >= 4 {
				hits++
			}
		}
		damage = (formation.Unit{Marks: a.Marks}).EffectiveHits(hits) * max(0, 2-cover/2)
	}
	if damage <= 0 {
		s.emit(Event{Actor: a.ID, Target: t.ID, Text: a.Name + " misses " + t.Name + "."})
		return nil
	}
	s.damage(a, t, damage)
	return nil
}

func (s *State) damage(a, t *Piece, amount int) {
	before := t.Figures()
	t.HP = max(-10, t.HP-amount)
	if t.Hero == nil {
		t.HP = max(0, t.HP)
	}
	// Damage interrupts queued casting. The charge was paid on preparation.
	t.Casting = nil
	felled := before - t.Figures()
	s.emit(Event{Actor: a.ID, Target: t.ID, Damage: amount, Casualties: felled,
		Text: fmt.Sprintf("%s hits %s for %d (%d fallen).", a.Name, t.Name, amount, felled)})
}
