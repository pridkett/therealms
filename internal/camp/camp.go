// Package camp resolves recovery one saved action at a time.
package camp

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/pridkett/therealms/internal/founder"
)

const StretchSeconds = 8 * 60 * 60

type Site string

const (
	Inn     Site = "inn"
	Shelter Site = "shelter"
	Passage Site = "passage"
)

func (s Site) Risk() int {
	switch s {
	case Passage:
		return 2
	case Shelter:
		return 8
	default:
		return 0
	}
}

type Phase string

const (
	Ready     Phase = "ready"
	Resting   Phase = "resting"
	Paused    Phase = "paused"
	Ambushed  Phase = "ambushed"
	Recovered Phase = "recovered"
	Treatment Phase = "treatment_needed"
	Closed    Phase = "closed"
)

type Action string

const (
	Begin   Action = "begin"
	Step    Action = "step"
	Pause   Action = "pause"
	Resume  Action = "resume"
	Break   Action = "break"
	Prepare Action = "prepare"
)

type Command struct {
	Action   Action                `json:"action"`
	Hero     string                `json:"hero,omitempty"`
	Prepared []founder.Preparation `json:"prepared,omitempty"`
}

type Member struct {
	ID          string                `json:"id"`
	Name        string                `json:"name"`
	HP          int                   `json:"hp"`
	MaxHP       int                   `json:"max_hp"`
	Known       []founder.Spell       `json:"known,omitempty"`
	Slots       int                   `json:"slots,omitempty"`
	CurePenalty int                   `json:"cure_penalty,omitempty"`
	Prepared    []founder.PreparedUse `json:"prepared,omitempty"`
}

type Event struct {
	Kind    string `json:"kind"`
	Healer  string `json:"healer,omitempty"`
	Target  string `json:"target,omitempty"`
	Amount  int    `json:"amount,omitempty"`
	Seconds int64  `json:"seconds,omitempty"`
	Text    string `json:"text"`
}

type State struct {
	Phase   Phase                            `json:"phase"`
	Elapsed int64                            `json:"elapsed"`
	Plans   map[string][]founder.Preparation `json:"plans,omitempty"`
	Last    Event                            `json:"last"`
	Seed    uint64                           `json:"seed"`
}

var ErrAction = errors.New("camp action unavailable")

func reject(message string) error { return fmt.Errorf("%w: %s", ErrAction, message) }

func Apply(s State, party []Member, site Site, cmd Command) (State, []Member, error) {
	switch cmd.Action {
	case Begin:
		if s.Phase != Ready || !slices.ContainsFunc(party, conscious) {
			return s, party, reject("a conscious adventurer needs an available campsite")
		}
		s.Phase = Resting
		s.Last = Event{Kind: "started", Text: "The company makes camp."}
	case Pause:
		if s.Phase != Resting {
			return s, party, reject("the company is not resting")
		}
		s.Phase = Paused
		s.Last = Event{Kind: "paused", Text: "Recovery pauses here."}
	case Resume:
		if s.Phase != Paused {
			return s, party, reject("the camp is not paused")
		}
		s.Phase = Resting
	case Break:
		if s.Phase == Ready || s.Phase == Closed {
			return s, party, reject("there is no camp to break")
		}
		s.Phase = Closed
		s.Last = Event{Kind: "closed", Text: "The company breaks camp."}
		s.Plans = nil
	case Prepare:
		if s.Phase != Ready && s.Phase != Resting && s.Phase != Paused {
			return s, party, reject("choose prepared spells at an available camp")
		}
		if err := setPreparation(&s, party, cmd.Hero, cmd.Prepared); err != nil {
			return s, party, err
		}
		if s.Phase == Ready {
			s.Phase = Paused
		}
	case Step:
		if s.Phase != Resting {
			return s, party, reject("make or resume camp before taking a recovery step")
		}
		return step(s, party, site)
	default:
		return s, party, reject("choose a camp action")
	}
	return s, party, nil
}

func setPreparation(s *State, party []Member, id string, plan []founder.Preparation) error {
	i := slices.IndexFunc(party, func(m Member) bool { return m.ID == id })
	if i < 0 || !conscious(party[i]) {
		return reject("choose a conscious spellcaster in camp")
	}
	caster := party[i]
	if caster.Slots < 1 {
		return reject("that adventurer has no preparation slots")
	}
	var count int
	seen := make(map[founder.Spell]bool)
	for _, entry := range plan {
		if entry.Uses < 1 || entry.Uses > caster.Slots || seen[entry.Spell] || !slices.Contains(caster.Known, entry.Spell) {
			return reject("choose distinct known spells and positive uses within the caster's slots")
		}
		count += entry.Uses
		seen[entry.Spell] = true
	}
	if count > caster.Slots {
		return reject("preparation exceeds the caster's spell slots")
	}
	plans := make(map[string][]founder.Preparation, len(s.Plans)+1)
	for id, plan := range s.Plans {
		plans[id] = plan
	}
	plans[id] = slices.Clone(plan)
	s.Plans = plans
	s.Last = Event{Kind: "preparation", Text: "The new preparation will take effect after a completed stretch."}
	return nil
}

func step(s State, party []Member, site Site) (State, []Member, error) {
	healer, use, patient := cureTrade(party)
	if healer >= 0 {
		next := cloneParty(party)
		next[healer].Prepared[use].Remaining--
		target := &next[patient]
		healed := min(target.MaxHP-target.HP, founder.CureRecovery(roll(&s.Seed, 8), next[healer].CurePenalty))
		target.HP += healed
		s.Last = Event{Kind: "cure", Healer: next[healer].ID, Target: target.ID, Amount: healed,
			Text: fmt.Sprintf("%s restores %d HP to %s.", next[healer].Name, healed, target.Name)}
		return s, next, nil
	}

	if !needsStretch(party, s.Plans) {
		finish(&s, party)
		return s, party, nil
	}
	if risk := site.Risk(); risk > 0 && roll(&s.Seed, risk) == 1 {
		s.Elapsed += StretchSeconds / 2
		s.Phase = Ambushed
		s.Last = Event{Kind: "ambush", Seconds: StretchSeconds / 2, Text: "A patrol interrupts the stretch after four hours."}
		return s, party, nil
	}

	s.Elapsed += StretchSeconds
	s.Last = Event{Kind: "rest", Seconds: StretchSeconds, Text: "Eight hours pass. Living adventurers recover up to 1 HP and conscious casters prepare their spells."}
	party = cloneParty(party)
	for i := range party {
		m := &party[i]
		if m.HP <= -10 {
			continue
		}
		m.HP = min(m.MaxHP, m.HP+1)
		if conscious(*m) {
			if plan, changed := s.Plans[m.ID]; changed {
				m.Prepared = make([]founder.PreparedUse, 0, len(plan))
				for _, use := range plan {
					m.Prepared = append(m.Prepared, founder.PreparedUse{Spell: use.Spell, Prepared: use.Uses})
				}
			}
			for j := range m.Prepared {
				m.Prepared[j].Remaining = m.Prepared[j].Prepared
			}
		}
	}
	s.Plans = nil
	if !needsStretch(party, nil) {
		finish(&s, party)
	}
	return s, party, nil
}

func finish(s *State, party []Member) {
	var names []string
	for _, m := range party {
		if m.HP <= -10 {
			names = append(names, m.Name)
		}
	}
	s.Phase = Recovered
	if len(names) > 0 {
		s.Phase = Treatment
		s.Last.Text = fmt.Sprintf("Beyond this camp's treatment: %s. A temple with raising rites is needed.", strings.Join(names, ", "))
	} else if s.Last.Kind == "rest" {
		s.Last.Text = "Eight hours pass. The company is healed and its prepared spells are ready."
	} else {
		s.Last = Event{Kind: "recovered", Text: "No time passes. The company is already healed and its prepared spells are ready."}
	}
}

func cureTrade(party []Member) (healer, use, patient int) {
	patient = -1
	for i, m := range party {
		if m.HP <= -10 || m.HP >= m.MaxHP {
			continue
		}
		// Save the weakest living adventurer first. Marching order breaks ties.
		if patient < 0 || m.HP < party[patient].HP {
			patient = i
		}
	}
	if patient >= 0 {
		for i, m := range party {
			if conscious(m) {
				for j, entry := range m.Prepared {
					if entry.Spell == founder.Cure && entry.Remaining > 0 {
						return i, j, patient
					}
				}
			}
		}
	}
	return -1, -1, patient
}

func NextStep(party []Member, plans map[string][]founder.Preparation) string {
	healer, _, patient := cureTrade(party)
	switch {
	case healer >= 0:
		return fmt.Sprintf("%s can cast Cure on %s.", party[healer].Name, party[patient].Name)
	case needsStretch(party, plans):
		return "The company can attempt an eight-hour rest."
	default:
		return "The company can finish camp without spending time. HP and spells need no rest."
	}
}

func needsStretch(party []Member, plans map[string][]founder.Preparation) bool {
	for _, m := range party {
		if m.HP <= -10 {
			continue
		}
		if m.HP < m.MaxHP || slices.ContainsFunc(m.Prepared, func(s founder.PreparedUse) bool { return s.Remaining < s.Prepared }) {
			return true
		}
		if _, pending := plans[m.ID]; pending {
			return true
		}
	}
	return false
}

func conscious(m Member) bool { return m.HP > 0 }

func cloneParty(party []Member) []Member {
	out := slices.Clone(party)
	for i := range out {
		out[i].Prepared = slices.Clone(out[i].Prepared)
	}
	return out
}

// SplitMix64 keeps the next patrol check and cure die reproducible after a restart.
func roll(seed *uint64, sides int) int {
	*seed += 0x9e3779b97f4a7c15
	value := *seed
	value = (value ^ (value >> 30)) * 0xbf58476d1ce4e5b9
	value = (value ^ (value >> 27)) * 0x94d049bb133111eb
	value ^= value >> 31
	return int(value%uint64(sides)) + 1
}
