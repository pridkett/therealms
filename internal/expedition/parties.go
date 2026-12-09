package expedition

import (
	"net/url"
	"slices"

	"github.com/pridkett/therealms/internal/content"
	"github.com/pridkett/therealms/internal/founder"
)

// PartyInput is a company frozen at the threshold by the world worker.
type PartyInput struct {
	RulerID  string
	Approach Approach
	Heroes   []founder.Hero
}

// Participant records the original owner and approach independently of who
// temporarily controls each adventurer in the encounter.
type Participant struct {
	RulerID  string   `json:"ruler_id"`
	Approach Approach `json:"approach"`
}

// ActiveController returns the ruler who can order the current actor. Solo
// scenes use an empty ruler ID, which still identifies a player activation.
func (s State) ActiveController() (string, bool) {
	a, found := s.Actor(s.Active)
	if !found || a.Escaped || a.Condition() != Conscious {
		return "", false
	}
	return a.playerController()
}

func (s State) ControlsActive(rulerID string) bool {
	controller, active := s.ActiveController()
	return active && controller == rulerID && (rulerID != "" || len(s.Participants) == 0)
}

func (a Actor) SavedHeroID() string {
	if a.HeroID != "" {
		return a.HeroID
	}
	return a.ID
}

// NewWithParties creates one initiative sequence for two companies. Their
// battle IDs are scoped by ruler while their saved hero IDs stay intact.
func NewWithParties(parties []PartyInput, seed uint64, override ...content.Pack) (State, error) {
	if len(parties) != 2 {
		return State{}, illegal("a shared Westgate expedition requires two companies")
	}

	var deployed []Actor
	participants := make([]Participant, 0, len(parties))
	occupied := make(map[Point]bool)
	for _, party := range parties {
		if party.RulerID == "" || slices.ContainsFunc(participants, func(p Participant) bool { return p.RulerID == party.RulerID }) {
			return State{}, illegal("choose two distinct rulers")
		}
		if party.Approach != ApproachLoading && party.Approach != ApproachGallery {
			return State{}, illegal("choose the loading doors or gallery stairs for each company")
		}
		actors, err := companyActors(party.Heroes)
		if err != nil {
			return State{}, err
		}
		if err := placeCompany(actors, party.RulerID, party.Approach, occupied); err != nil {
			return State{}, err
		}
		deployed = append(deployed, actors...)
		participants = append(participants, Participant{RulerID: party.RulerID, Approach: party.Approach})
	}
	return deployedEncounter(parties[0].Approach, deployed, participants, seed, false, override...)
}

func approachPositions(approach Approach) []Point {
	if approach == ApproachGallery || approach == ApproachToll {
		return []Point{{11, 3}, {12, 3}, {11, 2}, {12, 2}, {13, 2}, {14, 2}}
	}
	return []Point{{3, 7}, {3, 8}, {2, 7}, {2, 8}, {3, 9}, {2, 9}}
}

func placeCompany(actors []Actor, rulerID string, approach Approach, occupied map[Point]bool) error {
	squares := approachPositions(approach)
	if approach == ApproachGallery {
		squares = append(squares, Point{10, 3}, Point{10, 2}, Point{12, 4}, Point{13, 3}, Point{15, 2}, Point{15, 3})
	} else {
		squares = append(squares, Point{4, 7}, Point{4, 8}, Point{4, 9}, Point{3, 10}, Point{2, 10}, Point{4, 10})
	}
	for i := range actors {
		slot := slices.IndexFunc(squares, func(p Point) bool { return !occupied[p] && TileAt(State{}, p).Passable })
		if slot < 0 {
			return illegal("matching approaches leave no legal square for this company")
		}
		a := &actors[i]
		a.At = squares[slot]
		occupied[a.At] = true
		assignActorOwner(a, rulerID)
	}
	return nil
}

func assignActorOwner(a *Actor, rulerID string) {
	a.HeroID, a.RulerID = a.ID, rulerID
	a.ID = "party/" + url.PathEscape(rulerID) + "/" + url.PathEscape(a.HeroID)
}
