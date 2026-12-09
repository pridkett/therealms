package expedition

import "slices"

const DuelSettled Outcome = "duel_settled"

type DuelResult struct {
	Winner string `json:"winner,omitempty"`
	Reason string `json:"reason"`
}

// NewDuel stages two confirmed companies in a practice yard. Each adventurer
// keeps their original ruler and hero IDs through changes of spell control.
func NewDuel(parties [2]PartyInput, seed uint64, practice bool) (State, error) {
	if parties[0].RulerID == "" || parties[1].RulerID == "" || parties[0].RulerID == parties[1].RulerID {
		return State{}, illegal("choose two distinct rulers")
	}
	b := battle{state: State{Duel: true, Seed: seed, Round: 1, Turn: -1}}
	for side, input := range parties {
		actors, err := companyActors(input.Heroes)
		if err != nil {
			return State{}, err
		}
		b.state.Participants = append(b.state.Participants, Participant{RulerID: input.RulerID})
		for slot, actor := range actors {
			x := 5 - slot/2
			if side == 1 {
				x = Width + 1 - x
				actor.DuelSide = Foes
			}
			actor.At = Point{X: x, Y: 6 + slot%2}
			if practice && actor.Kind == "wizard" {
				for _, spell := range []Spell{CharmPerson, DominatePerson} {
					if !slices.ContainsFunc(actor.Spells, func(use SpellUse) bool {
						return use.Spell == spell && use.Remaining > 0
					}) {
						actor.Spells = append(slices.DeleteFunc(actor.Spells, func(use SpellUse) bool {
							return use.Spell == spell
						}), SpellUse{Spell: spell, Remaining: 1})
					}
				}
			}
			assignActorOwner(&actor, input.RulerID)
			b.state.Actors = append(b.state.Actors, actor)
		}
	}
	b.rollInitiative()
	b.advance()
	return b.state, b.err
}

// YieldDuel is an owner decision, independent of who controls each active
// adventurer. A spell never conveys authority to yield an opposing company.
func YieldDuel(s State, rulerID string) (State, []Event, error) {
	if !s.Duel || s.Result != nil || !s.hasParticipant(rulerID) {
		return s, nil, illegal("only a participant can yield an ongoing duel")
	}
	b := battle{state: s}
	for _, p := range s.Participants {
		if p.RulerID != rulerID {
			b.finishDuel(p.RulerID, "yielded")
			break
		}
	}
	return b.applied(s)
}

func DrawDuel(s State) (State, []Event, error) {
	if !s.Duel || s.Result != nil {
		return s, nil, illegal("the duel has concluded")
	}
	b := battle{state: s}
	b.finishDuel("", "both_disconnected")
	return b.applied(s)
}

func (b *battle) finishDuelIfDecided() {
	if !b.state.Duel || b.state.Result != nil {
		return
	}
	var capable []string
	for _, p := range b.state.Participants {
		if slices.ContainsFunc(b.state.Actors, func(a Actor) bool {
			return a.RulerID == p.RulerID && a.Condition() == Conscious
		}) {
			capable = append(capable, p.RulerID)
		}
	}
	switch len(capable) {
	case 0:
		b.finishDuel("", "both_fallen")
	case 1:
		b.finishDuel(capable[0], "company_defeated")
	}
}

func (b *battle) finishDuel(winner, reason string) {
	b.state.Active = ""
	b.state.Result = &Result{Outcome: DuelSettled, Duel: &DuelResult{Winner: winner, Reason: reason},
		Awards: []Award{}, Items: []Item{}}
	text := "The duel ends in a draw."
	if winner != "" {
		text = "The duel has a victor."
	}
	b.emit("duel_settled", "", "", Point{}, 0, text, "notification")
}

func duelTile(p Point) Tile {
	if p.X <= 1 || p.X >= Width || p.Y <= 1 || p.Y >= Height {
		return Tile{Kind: Wall, Opaque: true}
	}
	switch p {
	case Point{7, 4}, Point{10, 4}, Point{7, 9}, Point{10, 9}:
		return Tile{Kind: Bin, Cover: true}
	default:
		return Tile{Kind: Floor, Passable: true, Cost: 1}
	}
}

func duelSiteOrder(action Action) bool {
	switch action {
	case WedgeChain, FreePin, TurnWinch, TestLever, Escort, OpenLocker, OpenDoor, SearchMode, DisarmTrap, Leave, Retreat,
		OfferSafePassage, Bluff, Intimidate:
		return true
	default:
		return false
	}
}
