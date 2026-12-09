// Package missions ranks existing public opportunities for an individual ruler.
package missions

import (
	"cmp"
	"slices"

	"github.com/pridkett/therealms/internal/travel"
)

type Offer struct {
	ID           string     `json:"id"`
	Title        string     `json:"title"`
	Site         string     `json:"site"`
	At           travel.Hex `json:"at"`
	Verb         string     `json:"verb"`
	Opposition   string     `json:"opposition,omitempty"`
	Patron       string     `json:"patron"`
	Rumor        string     `json:"rumor"`
	Objective    string     `json:"objective"`
	Approaches   []string   `json:"approaches,omitempty"`
	Reward       string     `json:"reward"`
	Availability string     `json:"availability"`
}

type Candidate struct {
	Offer    Offer
	Urgency  int
	Distance int
}

type History struct {
	Verb, Site, Opposition string
}

// Highlight uses settled history to rank competing needs. Distances and history
// affect the ruler's board order. The same event keeps its ID, terms and site.
func Highlight(eligible, fallback []Candidate, recent []History) []Offer {
	if len(eligible) == 0 {
		if len(fallback) == 0 {
			return []Offer{}
		}
		return []Offer{slices.MinFunc(fallback, func(a, b Candidate) int {
			return cmp.Or(cmp.Compare(a.Distance, b.Distance), cmp.Compare(a.Offer.ID, b.Offer.ID))
		}).Offer}
	}
	recent = recent[:min(len(recent), 3)]
	variety := func(offer Offer) int {
		score := 0
		for _, past := range recent {
			if offer.Verb == past.Verb {
				score++
			}
			if offer.Site == past.Site {
				score++
			}
			if offer.Opposition != "" && offer.Opposition == past.Opposition {
				score++
			}
		}
		return score
	}
	ranked := slices.Clone(eligible)
	slices.SortFunc(ranked, func(a, b Candidate) int {
		return cmp.Or(cmp.Compare(b.Urgency, a.Urgency), cmp.Compare(variety(a.Offer), variety(b.Offer)),
			cmp.Compare(a.Distance, b.Distance), cmp.Compare(a.Offer.ID, b.Offer.ID))
	})
	offers := make([]Offer, 0, min(len(ranked), 3))
	verbs := make(map[string]bool, len(ranked))
	for _, candidate := range ranked {
		if verbs[candidate.Offer.Verb] {
			continue
		}
		offers = append(offers, candidate.Offer)
		verbs[candidate.Offer.Verb] = true
		if len(offers) == 3 {
			break
		}
	}
	return offers
}
