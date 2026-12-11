package expedition

import (
	"slices"

	"github.com/pridkett/therealms/internal/content"
)

// BestiaryEntry is one kind of creature or person the company can meet, as
// the shipped encounters set it up. The administration bestiary lists them
// so it is plain what each one is, where it appears and how it is drawn.
type BestiaryEntry struct {
	// ID names the entry: a creature's definition, a foe's kind, or a named
	// crew member's ID.
	ID                  string
	Name                string
	Names               []string // the individuals of this kind, when they have names
	Team                Team
	Site                string // where it appears: the site's ID
	SiteName            string
	HP, Defense, AP, XP int
	Traits              []string
	Habitat, Motive     string
	Introduction        string
	// Actor is one of them as the encounter starts, for drawing.
	Actor Actor
}

// Bestiary lists every creature and person in the shipped encounters, in
// the order the sites appear.
func Bestiary() ([]BestiaryEntry, error) {
	var entries []BestiaryEntry
	index := make(map[string]int)
	add := func(s State, site, siteName string, creatures map[string]content.Creature) {
		for _, a := range s.Actors {
			if a.Team == Party {
				continue
			}
			key := a.Definition
			switch {
			case key != "":
			case a.Team == Crew || a.Kind == "" || a.Kind == "runner":
				key = a.ID
			default:
				key = a.Kind
			}
			named := a.Name
			if i, seen := index[key]; seen {
				if named != "" && !slices.Contains(entries[i].Names, named) {
					entries[i].Names = append(entries[i].Names, named)
				}
				continue
			}
			e := BestiaryEntry{ID: key, Name: a.Name, Team: a.Team, Site: site, SiteName: siteName,
				HP: a.MaxHP, Defense: a.Defense, AP: a.MaxAP, Actor: a}
			if c, ok := creatures[a.Definition]; ok {
				e.Name, e.Habitat, e.Motive, e.Introduction = c.Name, c.Habitat, c.Motive, c.Introduction
				if c.Name != a.Name {
					e.Names = []string{a.Name}
				}
			}
			if s.Signature != nil {
				if foe := s.Signature.layout().foe(a.ID); foe.ID != "" {
					e.XP, e.Traits = foe.XP, foe.Traits
				}
			}
			index[key] = len(entries)
			entries = append(entries, e)
		}
	}

	pump, err := legacyPumpHouse()
	if err != nil {
		return nil, err
	}
	for _, approach := range []Approach{ApproachLoading, ApproachToll} {
		// A full company brings out every foe the pump house can field.
		s, err := New(approach, 4, 1)
		if err != nil {
			return nil, err
		}
		if approach == ApproachLoading {
			// Silt runners join only against a company of nine or more.
			s.Actors = append(s.Actors, wildActor(pump, "silt-runner", "silt-runner", "", "runner", Foes, Point{6, 10}))
		}
		add(s, "westgate-pump-house", "Westgate pump house", pump.Creatures)
	}
	orchard, err := BuiltinOrchard()
	if err != nil {
		return nil, err
	}
	s, err := NewOrchard(orchard, ApproachOrchardLower, nil, 0, false, false)
	if err != nil {
		return nil, err
	}
	if _, ok := s.Actor("reed-boar"); !ok {
		// The boar waits in the brush only with that complication.
		s.Actors = append(s.Actors, wildActor(orchard.Manifest, "reed-boar", "reed-boar", "", "boar", Foes, point(orchard.Layout.Boar)))
	}
	add(s, OrchardSite, orchard.Manifest.Encounters[OrchardSite].Name, orchard.Manifest.Creatures)
	sites := SignatureSites()
	if !slices.ContainsFunc(sites, func(s SignatureSite) bool { return s.ID == AmbushSite }) {
		sites = append(sites, SignatureSite{ID: AmbushSite, Name: "Roadside ambush"})
	}
	for _, site := range sites {
		s, err := NewSignature(site.ID, SignatureNorth, nil, 1, 1)
		if err != nil {
			return nil, err
		}
		add(s, site.ID, site.Name, nil)
	}
	return entries, nil
}
