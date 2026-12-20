package expedition

import (
	"fmt"
	"github.com/pridkett/therealms/internal/travel"
	"slices"

	"github.com/pridkett/therealms/internal/founder"
)

// OrchardState keeps the validated definitions and geometry that were active
// at entry. Later installations can never change a committed action or map.
type OrchardState struct {
	KeeperInfluence int         `json:"keeper_influence,omitempty"`
	RescueWitness   string      `json:"rescue_witness,omitempty"`
	AskedCrossing   bool        `json:"asked_crossing,omitempty"`
	AskedCrew       bool        `json:"asked_crew,omitempty"`
	Pack            OrchardPack `json:"pack"`
	Complication    string      `json:"complication"`
	UpperOpen       bool        `json:"upper_open"`
}

func NewOrchard(pack OrchardPack, approach Approach, company []founder.Hero, seed uint64, relief, salvageTaken bool) (State, error) {
	var heroes []Actor
	if len(company) == 0 {
		heroes = sampleCompany()[:1]
	} else {
		var err error
		heroes, err = companyActors(company)
		if err != nil {
			return State{}, err
		}
	}
	layout := pack.Layout
	positions := layout.Entrances[approach]
	if len(positions) < len(heroes) {
		return State{}, illegal("choose the keeper's crossing or maintenance stair")
	}
	complication := layout.Complications[seed%uint64(len(layout.Complications))]
	state := State{
		Approach: approach, PackNamespace: pack.Manifest.Namespace, PackVersion: pack.Manifest.Version,
		Seed: seed, Turn: -1, Round: 1, CrossingOpen: relief, ReliefCrew: relief, LockerOpened: salvageTaken,
		Orchard: &OrchardState{Pack: pack, Complication: complication},
	}
	for i, actor := range heroes {
		actor.At = point(positions[i])
		state.Actors = append(state.Actors, actor)
	}
	state.Actors = append(state.Actors, wildActor(pack.Manifest, "orchard-keeper", "orchard-keeper", "", "orchard-keeper", Foes, point(layout.Keeper)))
	if complication == "boar-in-brush" {
		boar := wildActor(pack.Manifest, "reed-boar", "reed-boar", "", "boar", Foes, point(layout.Boar))
		boar.Concealed = true
		state.Actors = append(state.Actors, boar)
	}
	names := layout.WorkerNames
	if relief {
		names = layout.ReliefNames
	}
	for i, cell := range layout.Workers {
		pruner := wildActor(pack.Manifest, "orchard-pruner", fmt.Sprintf("pruner-%d", i+1), names[i], "pruner", Crew, point(cell))
		pruner.Crew = Waiting
		state.Actors = append(state.Actors, pruner)
	}
	spaceEntrance(state, len(heroes))
	distinguishNames(state.Actors)
	b := battle{state: state}
	b.rollInitiative()
	b.advance()
	if b.err != nil {
		return State{}, b.err
	}
	return b.state, nil
}

func (s State) SiteID() string {
	if s.Signature != nil {
		return s.Signature.Site
	}
	if s.Orchard != nil {
		return OrchardSite
	}
	return "westgate-pump-house"
}

func (s State) orchardTile(p Point) Tile {
	pack := s.Orchard.Pack
	layout := pack.Layout
	if p.Y < 1 || p.Y > len(layout.Terrain) || p.X < 1 || p.X > len(layout.Terrain[p.Y-1]) {
		return Tile{Kind: Wall, Opaque: true}
	}
	if p == point(layout.Exit) {
		return Tile{Kind: Stair, Exit: true, Passable: true, Cost: 1}
	}
	if p == point(layout.Shelter) {
		return Tile{Kind: Floor, Passable: true, Cost: 1, Object: OrchardShelter}
	}
	if p == point(layout.UpperGate) {
		if s.Orchard.UpperOpen {
			return Tile{Kind: Bridge, Passable: true, Cost: 1, Object: OrchardBridge}
		}
		return Tile{Kind: Fixture, Cover: true, Object: OrchardBridge}
	}
	if p == point(pack.Manifest.Features[OrchardStair].At) {
		if s.PinFreed {
			return Tile{Kind: Crossing, Passable: true, Cost: 1, Object: OrchardStair}
		}
		return Tile{Kind: Fixture, Cover: true, Object: OrchardStair}
	}
	for _, id := range []string{OrchardSpillway, OrchardSalvage} {
		if p == point(pack.Manifest.Features[id].At) {
			return Tile{Kind: Fixture, Cover: true, Object: id}
		}
	}
	switch layout.Terrain[p.Y-1][p.X-1] {
	case '#':
		return Tile{Kind: Wall, Opaque: true}
	case '~':
		return Tile{Kind: Water}
	case ',':
		return Tile{Kind: Boards, Passable: true, Cost: 1, Cover: true}
	default:
		return Tile{Kind: Floor, Passable: true, Cost: 1}
	}
}

func (p OrchardPack) validateRoutes() error {
	layout := p.Layout
	state := State{Orchard: &OrchardState{Pack: p}}
	used := make(map[Point]bool)
	anchors := append(slices.Clone(layout.Workers), layout.Keeper, layout.Boar, layout.Exit, layout.Shelter)
	for _, raw := range anchors {
		cell := point(raw)
		if !TileAt(state, cell).Passable || used[cell] {
			return fmt.Errorf("blocked or reused actor and exit square %v", cell)
		}
		used[cell] = true
	}
	for _, raw := range append([][2]int{layout.UpperGate}, p.Manifest.Features[OrchardStair].At, p.Manifest.Features[OrchardSpillway].At, p.Manifest.Features[OrchardSalvage].At) {
		cell := point(raw)
		if cell.X < 2 || cell.X >= len(layout.Terrain[0]) || cell.Y < 2 || cell.Y >= len(layout.Terrain) || used[cell] {
			return fmt.Errorf("blocked or reused fixture square %v", cell)
		}
		used[cell] = true
	}
	for _, approach := range []Approach{ApproachOrchardUpper, ApproachOrchardLower} {
		positions := layout.Entrances[approach]
		if len(positions) < founder.MaxHeroes {
			return fmt.Errorf("approach %q must place six adventurers", approach)
		}
		placed := make(map[Point]bool)
		for _, raw := range positions {
			cell := point(raw)
			if !TileAt(state, cell).Passable || used[cell] || placed[cell] {
				return fmt.Errorf("approach %q has an invalid or overlapping deployment at %v", approach, cell)
			}
			placed[cell] = true
		}
		lead := point(positions[0])
		route := findPaths(state, lead, roomCostLimit)
		for _, worker := range layout.Workers {
			if _, ok := route.costs[point(worker)]; ok {
				return fmt.Errorf("approach %q can bypass both gates", approach)
			}
		}
		for _, gate := range []string{OrchardBridge, OrchardStair} {
			open := state
			open.Orchard = &OrchardState{Pack: p, UpperOpen: gate == OrchardBridge}
			open.PinFreed = gate == OrchardStair
			route := findPaths(open, lead, roomCostLimit)
			for _, raw := range append(slices.Clone(layout.Workers), layout.Shelter, layout.Exit) {
				if _, ok := route.costs[point(raw)]; !ok {
					return fmt.Errorf("approach %q cannot reach %v with %q open", approach, raw, gate)
				}
			}
			spillway := point(p.Manifest.Features[OrchardSpillway].At)
			if !slices.ContainsFunc(steps[:], func(delta Point) bool {
				_, ok := route.costs[add(spillway, delta)]
				return ok && touch(open, add(spillway, delta), spillway)
			}) {
				return fmt.Errorf("approach %q cannot reach the spillway with %q open", approach, gate)
			}
		}
	}
	return nil
}

var OrchardGrounds = travel.Hex{Q: 2}

func (s State) rescueComplete() bool {
	if s.Signature != nil {
		layout := s.Signature.layout()
		if layout.ID == AmbushSite {
			return !slices.ContainsFunc(s.Actors, activeAmbusher)
		}
		return s.savedCrew() == len(layout.Crew) && (layout.Ledger == nil || s.Signature.Ledger)
	}
	if s.Orchard != nil {
		return s.CrossingOpen && s.savedCrew() == 2 && (!s.ReliefCrew || s.LeverTested)
	}
	return s.westgateRescueComplete()
}

func (b *battle) revealOrchardBoar(actor *Actor) {
	if b.state.Orchard == nil || actor.Team != Party {
		return
	}
	boar := b.actor("reed-boar")
	if boar == nil || !boar.Concealed || distance(boar.At, actor.At) > 3 {
		return
	}
	if visible, _ := sightline(b.state, actor.At, boar.At); visible {
		boar.Concealed = false
		intro := b.state.Orchard.Pack.Manifest.Creatures[boar.Definition].Introduction
		b.emit("orchard_boar_seen", boar.ID, "", boar.At, 0, intro, "notification")
	}
}
