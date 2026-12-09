package expedition

import "slices"

// InitiativeRoll retains the rolled totals that fixed the order. A patrol can
// join at its own result without rerolling any present figure's initiative.
type InitiativeRoll struct {
	Actor     string `json:"actor"`
	Total     int    `json:"total"`
	Dexterity int    `json:"dexterity"`
	Tie       int    `json:"tie"`
}

func (b *battle) initiativeFor(a Actor) InitiativeRoll {
	dex := a.initiativeDexterity()
	return InitiativeRoll{Actor: a.ID, Total: b.roll(20) + dex, Dexterity: dex, Tie: b.roll(20)}
}

func compareInitiative(a, b InitiativeRoll) int {
	switch {
	case a.Total != b.Total:
		return b.Total - a.Total
	case a.Dexterity != b.Dexterity:
		return b.Dexterity - a.Dexterity
	default:
		return b.Tie - a.Tie
	}
}

func (b *battle) rollInitiative() {
	order := make([]InitiativeRoll, 0, len(b.state.Actors))
	for _, a := range b.state.Actors {
		order = append(order, b.initiativeFor(a))
	}
	slices.SortStableFunc(order, compareInitiative)
	b.state.InitiativeRolls = order
	b.state.Initiative = make([]string, 0, len(order))
	for _, item := range order {
		b.state.Initiative = append(b.state.Initiative, item.Actor)
	}
}

func (b *battle) joinInitiative(a Actor) {
	roll := b.initiativeFor(a)
	order := slices.Clone(b.state.InitiativeRolls)
	if !slices.EqualFunc(order, b.state.Initiative, func(item InitiativeRoll, id string) bool { return item.Actor == id }) {
		// Older saves stored only the sorted IDs. Give them ordinal keys
		// without changing their established relative order or rolling again.
		order = make([]InitiativeRoll, len(b.state.Initiative))
		for i, id := range b.state.Initiative {
			order[i] = InitiativeRoll{Actor: id, Total: len(order) - i}
		}
	}
	at := len(order)
	for i, entry := range order {
		if compareInitiative(roll, entry) < 0 {
			at = i
			break
		}
	}
	b.state.InitiativeRolls = slices.Insert(order, at, roll)
	b.state.Initiative = slices.Insert(slices.Clone(b.state.Initiative), at, a.ID)
	b.state.Turn = slices.Index(b.state.Initiative, b.state.Active)
}

func patrolLookout(s State, ambusher Actor) (Actor, bool) {
	const passiveDifficulty, sightRange = 13, 6
	for _, a := range s.Actors {
		if a.Team != Party || a.allegiance() != Party || a.Escaped || a.Concealed || a.Condition() != Conscious ||
			(a.GuardAP == 0 && a.passivePerception() < passiveDifficulty) || distance(a.At, ambusher.At) > sightRange {
			continue
		}
		if clear, _ := sightline(s, a.At, ambusher.At); clear {
			return a, true
		}
	}
	return Actor{}, false
}

func (a Actor) passivePerception() int {
	if a.Perception == 0 && a.Founder == nil && a.Kind == "thief" {
		// The sample lookout is also present in saves made before this skill
		// was projected onto tactical actors.
		return 13
	}
	return a.Perception
}
