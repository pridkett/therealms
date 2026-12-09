package expedition

import (
	"fmt"
	"slices"

	"github.com/pridkett/therealms/internal/camp"
	"github.com/pridkett/therealms/internal/founder"
)

// CampSite offers shelter only after the loading room is cleared. A party
// holding a spell or within reach of an enemy must deal with that danger first.
func CampSite(s State) (camp.Site, string) {
	if s.Result != nil || s.Active == "" {
		return "", "There is no active party in this room."
	}
	if s.Threat != nil || len(s.Areas) > 0 {
		return "", "Resolve the immediate danger before making camp."
	}

	cleared, loading := true, true
	for _, a := range s.Actors {
		if a.Concealed || a.Escaped || a.Condition() != Conscious {
			continue
		}
		if a.Team == Foes {
			cleared = false
			if slices.ContainsFunc(s.Actors, func(hero Actor) bool {
				return hero.Team == Party && !hero.Escaped && hero.Condition() == Conscious &&
					distance(a.At, hero.At) <= 2 && canStrike(s, a.At, hero, arm(a.Kind))
			}) {
				return "", "An enemy is too close. Move out of reach before making camp."
			}
		}
		if a.Control != nil {
			return "", "Resolve active control magic before making camp."
		}
		if a.Team == Party {
			if a.Casting != nil {
				return "", "Release or dismiss held magic before making camp."
			}
			loading = loading && a.At.X <= 4 && a.At.Y >= 7 && a.At.Y <= 9
		}
	}
	if loading && cleared {
		return camp.Shelter, "The cleared loading room has a door the company can bolt."
	}
	return camp.Passage, "The company can hear movement in the open pump-house passage."
}

func SampleCampMember(a Actor) camp.Member {
	m := camp.Member{ID: a.ID, Name: a.Name, HP: a.HP, MaxHP: a.MaxHP}
	switch a.Kind {
	case "cleric":
		m.Prepared = append(m.Prepared, founder.PreparedUse{Spell: founder.Cure, Prepared: 2, Remaining: a.Cures})
	case "wizard":
		m.Prepared = append(m.Prepared, founder.PreparedUse{Spell: founder.Binding, Prepared: 1, Remaining: a.Binds})
		for _, use := range a.Spells {
			limit := 1
			if use.Spell == GatheringFlame {
				limit = 2
			}
			m.Prepared = append(m.Prepared, founder.PreparedUse{Spell: founder.Spell(use.Spell), Prepared: limit, Remaining: use.Remaining})
		}
	}
	return m
}

// ApplyCamp copies the already resolved healing and preparation into the
// encounter. Initiative and the positions of combatants stay as they were.
func ApplyCamp(s State, party []camp.Member) State {
	s.Actors = slices.Clone(s.Actors)
	for i := range s.Actors {
		a := &s.Actors[i]
		j := slices.IndexFunc(party, func(m camp.Member) bool { return m.ID == a.ID })
		if a.Team != Party || j < 0 {
			continue
		}
		m := party[j]
		a.HP, a.Cures, a.Binds, a.Spells = m.HP, 0, 0, nil
		for _, use := range m.Prepared {
			switch use.Spell {
			case founder.Cure:
				a.Cures = use.Remaining
			case founder.Binding:
				a.Binds = use.Remaining
			default:
				if _, supported := SpellInfo(Spell(use.Spell)); supported {
					a.Spells = append(a.Spells, SpellUse{Spell: Spell(use.Spell), Remaining: use.Remaining})
				}
			}
		}
	}
	return s
}

// CampAmbush brings the patrol onto the actual battle map. Its opening
// activation precedes the adventurer whose turn was suspended by camp
// when the party fails to spot it.
func CampAmbush(s State, revision int64, text string) (State, []Event, error) {
	before := s
	if s.Exploration != nil {
		b := battle{state: s}
		b.state.Exploration, b.state.Round = nil, 1
		b.rollInitiative()
		b.state.Turn = slices.Index(b.state.Initiative, s.Active)
		b.state.Actors = slices.Clone(s.Actors)
		if lead := b.actor(s.Active); lead != nil {
			lead.AP = lead.MaxAP
		}
		s = b.state
	}
	active, ok := s.Actor(s.Active)
	if !ok || s.Turn < 0 || s.Turn >= len(s.Initiative) {
		return s, nil, illegal("there is no adventurer to ambush")
	}
	spot, ok := patrolEntry(s, active)
	if !ok {
		for _, member := range s.Actors {
			if member.ID == active.ID || member.Team != Party || member.Escaped || member.Condition() != Conscious {
				continue
			}
			spot, ok = patrolEntry(s, member)
			if ok {
				break
			}
		}
	}
	if !ok {
		return s, nil, illegal("a patrol cannot reach this campsite")
	}
	pack, err := s.contentPack()
	if err != nil {
		return s, nil, err
	}
	id := fmt.Sprintf("camp-patrol-%d", revision)
	if _, present := s.Actor(id); present {
		return s, nil, illegal("that patrol is already in the encounter")
	}
	patrol := wildActor(pack, "reed-slinger", id, "Reed patrol", "slinger", Foes, spot)
	b := battle{state: s}
	b.state.Actors = append(slices.Clone(s.Actors), patrol)
	b.cloneSpellState()
	b.joinInitiative(patrol)
	b.emit("camp_ambush", id, active.ID, spot, 0, text, "notification")
	if lookout, noticed := patrolLookout(b.state, patrol); noticed {
		b.emit("ambush_detected", lookout.ID, id, spot, 0,
			lookout.Name+" warns the company in time. The patrol rolls into normal initiative.", "")
		return b.state, b.events, nil
	}

	b.emit("ambush_surprise", id, active.ID, spot, 0, "The reed patrol acts before the company can respond.", "")
	b.state.EarlyTurns = append(slices.Clone(b.state.EarlyTurns), id)
	b.takeTurn(b.actor(id))
	if leader := b.actor(active.ID); leader.Condition() != Conscious {
		b.advance()
	}
	return b.applied(before)
}

func patrolEntry(s State, a Actor) (Point, bool) {
	paths := findPaths(s, a.At, roomCostLimit)
	for d := 3; d >= 1; d-- {
		for y := max(1, a.At.Y-d); y <= min(Height, a.At.Y+d); y++ {
			for x := max(1, a.At.X-d); x <= min(Width, a.At.X+d); x++ {
				p := Point{x, y}
				if distance(a.At, p) != d || TileAt(s, p).Exit {
					continue
				}
				if _, ok := paths.to(p); ok {
					return p, true
				}
			}
		}
	}
	return Point{}, false
}
