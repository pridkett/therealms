package expedition

import (
	"fmt"
	"maps"
	"slices"

	"github.com/pridkett/therealms/internal/founder"
)

type Spell string

const (
	Fireball       Spell = "fireball"
	StinkingCloud  Spell = "stinking_cloud"
	GatheringFlame Spell = "gathering_flame"
	CharmPerson    Spell = Spell(founder.CharmPerson)
	DominatePerson Spell = "dominate_person"
	Entangle       Spell = Spell(founder.Entangle)
)

const (
	StartSpell   Action = "start_spell"
	ReleaseSpell Action = "release_spell"
	DismissSpell Action = "dismiss_spell"
	CastControl  Action = "cast_control"
)

type SpellRule struct {
	Name     string
	AP       int
	Turns    int
	Range    int
	Radius   int
	DC       int
	Dice     int
	Sides    int
	Duration int
}

func SpellInfo(spell Spell) (SpellRule, bool) {
	switch spell {
	case Fireball:
		return SpellRule{Name: "Fireball", AP: 5, Turns: 1, Range: 8, Radius: 2, DC: 12, Dice: 3, Sides: 6}, true
	case StinkingCloud:
		return SpellRule{Name: "Stinking Cloud", AP: 5, Turns: 1, Range: 8, Radius: 2, DC: 12, Dice: 1, Sides: 4}, true
	case CharmPerson:
		return SpellRule{Name: "Charm Person", AP: 4, Range: 6, DC: 12, Duration: 3}, true
	case DominatePerson:
		return SpellRule{Name: "Dominate Person", AP: 5, Range: 6, DC: 14, Duration: 3}, true
	case GatheringFlame:
		return SpellRule{Name: "Gathering Flame", AP: 5, Turns: 3, Range: 8, Radius: 2, DC: 13, Dice: 4, Sides: 6}, true
	case Entangle:
		return SpellRule{Name: "Entangle", AP: 4, Turns: 1, Range: 6, Radius: 1, DC: 12}, true
	}
	return SpellRule{}, false
}

type SpellUse struct {
	Spell     Spell `json:"spell"`
	Remaining int   `json:"remaining"`
}

type Casting struct {
	Spell   Spell    `json:"spell"`
	Turn    int      `json:"turn"`
	Ready   bool     `json:"ready"`
	Waiting []string `json:"waiting,omitempty"`
}

type SpellPreview struct {
	Spell  Spell    `json:"spell"`
	Center Point    `json:"center"`
	Cells  []Point  `json:"cells"`
	Actors []string `json:"actors"`
}

type SpellArea struct {
	Spell         Spell          `json:"spell"`
	Caster        string         `json:"caster"`
	Center        Point          `json:"center"`
	Cells         []Point        `json:"cells"`
	TurnsLeft     int            `json:"turns_left"`
	ExposureRound map[string]int `json:"exposure_round,omitempty"`
}

func (s State) VisibleAreas() []SpellArea {
	areas := slices.Clone(s.Areas)
	for i := range areas {
		areas[i].Cells = slices.Clone(areas[i].Cells)
		areas[i].ExposureRound = nil
	}
	return areas
}

func (b *battle) cloneSpellState() {
	for i := range b.state.Actors {
		actor := &b.state.Actors[i]
		actor.Spells = slices.Clone(actor.Spells)
		if actor.Control != nil {
			effect := *actor.Control
			actor.Control = &effect
		}
		if actor.Casting != nil {
			cast := *actor.Casting
			cast.Waiting = slices.Clone(cast.Waiting)
			actor.Casting = &cast
		}
	}
	b.state.Areas = slices.Clone(b.state.Areas)
	for i := range b.state.Areas {
		b.state.Areas[i].ExposureRound = maps.Clone(b.state.Areas[i].ExposureRound)
	}
}

func spellUses(actor *Actor, spell Spell) *SpellUse {
	for i := range actor.Spells {
		if actor.Spells[i].Spell == spell {
			return &actor.Spells[i]
		}
	}
	return nil
}

func (b *battle) beginSpell(actor *Actor, spell Spell) {
	spellUses(actor, spell).Remaining--
	intent := &Casting{Spell: spell, Turn: 1, Waiting: b.otherActivations(actor.ID)}
	actor.Casting = intent
	rules, _ := SpellInfo(spell)
	b.emit("spell_started", actor.ID, "", actor.At, rules.Turns,
		fmt.Sprintf("%s begins %s (%d/%d).", actor.Name, rules.Name, intent.Turn, rules.Turns), "spell")
	b.endTurn(actor)
}

func (b *battle) otherActivations(caster string) []string {
	var waiting []string
	for _, id := range b.state.Initiative {
		actor := b.actor(id)
		if id != caster && actor != nil && !actor.Escaped && !actor.Concealed && actor.Condition() == Conscious {
			waiting = append(waiting, id)
		}
	}
	return waiting
}

func (b *battle) spellOpportunity(id string) {
	for i := range b.state.Actors {
		if casting := b.state.Actors[i].Casting; casting != nil {
			if at := slices.Index(casting.Waiting, id); at >= 0 {
				casting.Waiting = slices.Delete(casting.Waiting, at, at+1)
			}
		}
	}
}

func (b *battle) castingTurn(actor *Actor) bool {
	casting := actor.Casting
	if casting == nil {
		return true
	}
	rules, found := SpellInfo(casting.Spell)
	if !found {
		actor.Casting = nil
		return true
	}
	if len(casting.Waiting) == 0 {
		if casting.Turn < rules.Turns {
			casting.Turn++
		}
		if casting.Turn == rules.Turns {
			casting.Ready = true
			b.emit("spell_ready", actor.ID, "", actor.At, 0, rules.Name+" is ready. Choose where to release it.", "")
			return true
		}
		casting.Waiting = b.otherActivations(actor.ID)
	}
	b.emit("spell_maintained", actor.ID, "", actor.At, casting.Turn,
		fmt.Sprintf("%s maintains %s (%d/%d).", actor.Name, rules.Name, casting.Turn, rules.Turns), "")
	return false
}

func (b *battle) interruptSpell(actor *Actor) {
	if actor.Casting == nil {
		return
	}
	rules, _ := SpellInfo(actor.Casting.Spell)
	actor.Casting = nil
	b.emit("spell_interrupted", actor.ID, "", actor.At, 0, actor.Name+" loses concentration on "+rules.Name+".", "")
}

func PreviewSpell(s State, center Point) (SpellPreview, error) {
	if len(s.Participants) == 0 && s.Signature == nil {
		return previewSpell(s, center)
	}
	return PreviewSpellFor(s, "", center)
}

func PreviewSpellFor(s State, rulerID string, center Point) (SpellPreview, error) {
	if !s.ControlsActive(rulerID) {
		return SpellPreview{}, illegal("only the ruler controlling the active figure can preview a spell")
	}
	preview, err := previewSpell(s, center)
	if err != nil {
		return preview, err
	}
	if s.Signature != nil {
		preview.Cells = slices.DeleteFunc(preview.Cells, func(at Point) bool { return !s.signatureSight(at) })
	}
	visible := s.VisibleActorsFor(rulerID)
	preview.Actors = slices.DeleteFunc(preview.Actors, func(id string) bool {
		return !slices.ContainsFunc(visible, func(a Actor) bool {
			return a.ID == id
		})
	})
	return preview, nil
}

func previewSpell(s State, center Point) (SpellPreview, error) {
	caster, found := s.Actor(s.Active)
	if s.Result != nil || !found || caster.Condition() != Conscious || caster.Casting == nil || !caster.Casting.Ready {
		return SpellPreview{}, illegal("there is no spell ready to release")
	}
	rules, found := SpellInfo(caster.Casting.Spell)
	if !found || !canAim(s, caster, center, rules) {
		return SpellPreview{}, illegal("choose a visible square within the spell's range")
	}
	result := SpellPreview{Spell: caster.Casting.Spell, Center: center, Actors: make([]string, 0)}
	for y := max(1, center.Y-rules.Radius); y <= min(Height, center.Y+rules.Radius); y++ {
		for x := max(1, center.X-rules.Radius); x <= min(Width, center.X+rules.Radius); x++ {
			at := Point{x, y}
			if clear, _ := sightline(s, center, at); clear && !TileAt(s, at).Opaque {
				result.Cells = append(result.Cells, at)
			}
		}
	}
	for _, actor := range s.Actors {
		if spellOccupant(actor) && (result.Spell != Entangle || actor.Condition() == Conscious) && slices.Contains(result.Cells, actor.At) {
			result.Actors = append(result.Actors, actor.ID)
		}
	}
	return result, nil
}

func canAim(s State, caster Actor, center Point, rules SpellRule) bool {
	if center.X < 1 || center.X > Width || center.Y < 1 || center.Y > Height ||
		distance(caster.At, center) > rules.Range || TileAt(s, center).Opaque {
		return false
	}
	clear, _ := sightline(s, caster.At, center)
	return clear
}

func spellOccupant(actor Actor) bool {
	condition := actor.Condition()
	return !actor.Concealed && !actor.Escaped && condition != Dead && condition != Gone
}

func releaseActions(s State, actor Actor) []Command {
	rules, ok := SpellInfo(actor.Casting.Spell)
	var result []Command
	if ok {
		for y := 1; y <= Height; y++ {
			for x := 1; x <= Width; x++ {
				point := Point{x, y}
				if canAim(s, actor, point, rules) {
					result = append(result, Command{Kind: ReleaseSpell, Range: rules.Range, Cost: new(0), Actor: actor.ID, Spell: actor.Casting.Spell, At: point})
				}
			}
		}
	}
	return append(result, Command{Kind: DismissSpell, Cost: new(0), Actor: actor.ID, Spell: actor.Casting.Spell})
}

func (b *battle) releaseSpell(caster *Actor, preview SpellPreview) {
	caster.Casting = nil
	rules, _ := SpellInfo(preview.Spell)
	b.emit("spell_released", caster.ID, "", preview.Center, 0, caster.Name+" releases "+rules.Name+".", "spell")
	if preview.Spell == Entangle {
		for _, id := range preview.Actors {
			target := b.actor(id)
			save := b.roll(20) + bindingSave(*target)
			if save >= rules.DC {
				b.emit("entangle_resisted", caster.ID, target.ID, target.At, save, target.Name+" pulls free of the roots.", "")
				continue
			}
			target.Bound = true
			b.emit("entangled", caster.ID, target.ID, target.At, save, target.Name+" cannot move during the next activation.", "")
		}
		return
	}
	if preview.Spell == StinkingCloud {
		b.state.Areas = append(b.state.Areas, SpellArea{
			Spell: preview.Spell, Caster: caster.ID, Center: preview.Center, Cells: preview.Cells,
			TurnsLeft: 2, ExposureRound: make(map[string]int),
		})
		for _, id := range preview.Actors {
			b.exposeToArea(b.actor(id), &b.state.Areas[len(b.state.Areas)-1])
		}
		return
	}
	damage := 0
	for range rules.Dice {
		damage += b.roll(rules.Sides)
	}
	for _, id := range preview.Actors {
		target := b.actor(id)
		amount := damage
		if b.roll(20)+spellSave(*target, preview.Spell) >= rules.DC {
			amount /= 2
		}
		b.damage(caster.ID, target, amount, fmt.Sprintf("%s takes %d damage from %s.", target.Name, amount, rules.Name))
	}
}

func (b *battle) dismissSpell(actor *Actor) {
	rules, _ := SpellInfo(actor.Casting.Spell)
	actor.Casting = nil
	b.emit("spell_dismissed", actor.ID, "", actor.At, 0, actor.Name+" lets "+rules.Name+" dissipate.", "")
}

func (b *battle) advanceAreas(caster string) {
	for i := range b.state.Areas {
		area := &b.state.Areas[i]
		if area.Caster != caster {
			continue
		}
		area.TurnsLeft--
		if area.TurnsLeft == 0 {
			rules, _ := SpellInfo(area.Spell)
			b.emit("spell_area_expired", caster, "", area.Center, 0, rules.Name+" clears.", "")
		}
	}
	b.state.Areas = slices.DeleteFunc(b.state.Areas, func(area SpellArea) bool { return area.TurnsLeft <= 0 })
}

func (b *battle) expose(actor *Actor) {
	for i := range b.state.Areas {
		b.exposeToArea(actor, &b.state.Areas[i])
		if actor.Condition() != Conscious {
			return
		}
	}
}

func (b *battle) exposeToArea(actor *Actor, area *SpellArea) {
	if !spellOccupant(*actor) || !slices.Contains(area.Cells, actor.At) {
		return
	}
	if round, known := area.ExposureRound[actor.ID]; known && round == b.state.Round {
		return
	}
	if area.ExposureRound == nil {
		area.ExposureRound = make(map[string]int)
	}
	area.ExposureRound[actor.ID] = b.state.Round
	rules, _ := SpellInfo(area.Spell)
	if b.roll(20)+spellSave(*actor, area.Spell) >= rules.DC {
		b.emit("spell_area_resisted", area.Caster, actor.ID, actor.At, 0, actor.Name+" resists the cloud.", "")
		return
	}
	actor.SpellPenalty = max(actor.SpellPenalty, 2)
	damage := b.roll(rules.Sides)
	b.emit("spell_area_exposure", area.Caster, actor.ID, actor.At, 2,
		actor.Name+" chokes in the cloud and loses 2 AP on their next activation.", "")
	b.damage(area.Caster, actor, damage, fmt.Sprintf("%s takes %d damage from the cloud.", actor.Name, damage))
}

func spellSave(actor Actor, spell Spell) int {
	if actor.Founder != nil {
		if spell == StinkingCloud {
			return actor.Founder.ConstitutionSave
		}
		return actor.Founder.DexteritySave
	}
	if spell == StinkingCloud {
		switch actor.Kind {
		case "fighter", "drake":
			return 2
		default:
			return 0
		}
	}
	return actor.initiativeDexterity()
}
