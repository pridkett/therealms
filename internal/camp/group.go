package camp

import (
	"maps"
	"slices"
)

const (
	Join Action = "join"
	Skip Action = "skip"

	Proposed Phase = "proposed"
)

type Attendance string

const (
	Invited  Attendance = "invited"
	Staying  Attendance = "staying"
	Departed Attendance = "departed"
)

type SiteCompany struct {
	RulerID    string     `json:"ruler_id"`
	Attendance Attendance `json:"attendance"`
	Camp       State      `json:"camp"`
}

// Group records one campsite clock beside each ruler's prepared plan.
type Group struct {
	Site      Site          `json:"site"`
	Phase     Phase         `json:"phase"`
	Companies []SiteCompany `json:"companies"`
	Elapsed   int64         `json:"elapsed"`
	Last      Event         `json:"last"`
	LastRuler string        `json:"last_ruler,omitempty"`
	Seed      uint64        `json:"seed"`
}

func NewGroup(members []string, proposer string, site Site, seed uint64, rosters map[string][]Member) (Group, error) {
	if len(members) != 2 || members[0] == "" || members[0] == members[1] || members[1] == "" || !slices.Contains(members, proposer) {
		return Group{}, reject("camp requires two distinct companies at the same site")
	}
	group := Group{Site: site, Phase: Proposed, Seed: seed}
	for i, id := range members {
		company := SiteCompany{RulerID: id, Attendance: Invited, Camp: State{
			Phase: Ready, Seed: seed + uint64(i+1)*0x9e3779b97f4a7c15,
		}}
		if id == proposer {
			state, _, err := Apply(company.Camp, rosters[id], site, Command{Action: Begin})
			if err != nil {
				return Group{}, err
			}
			company.Camp, company.Attendance = state, Staying
		}
		group.Companies = append(group.Companies, company)
	}
	group.Last = Event{Kind: "proposed", Text: "One company proposes making camp."}
	group.LastRuler = proposer
	return group, nil
}

func (g Group) Apply(rulerID string, order Command, rosters map[string][]Member) (Group, map[string][]Member, error) {
	member := slices.IndexFunc(g.Companies, func(company SiteCompany) bool { return company.RulerID == rulerID })
	if member < 0 || g.Phase == Closed || g.Phase == Ambushed {
		return g, rosters, reject("that company has no available campsite")
	}
	next := g
	next.Companies = slices.Clone(g.Companies)
	company := &next.Companies[member]
	switch order.Action {
	case Join:
		if company.Attendance != Invited || g.Phase != Proposed {
			return g, rosters, reject("there is no invitation to rest at this campsite")
		}
		state, _, err := Apply(company.Camp, rosters[rulerID], g.Site, Command{Action: Begin})
		if err != nil {
			return g, rosters, err
		}
		company.Attendance, company.Camp = Staying, state
		next.Last = Event{Kind: "joined", Text: "The other company joins the campsite."}
	case Skip, Break:
		if company.Attendance == Departed || order.Action == Skip && g.Elapsed > 0 {
			return g, rosters, reject("that company has missed the chance to skip camp")
		}
		company.Attendance, company.Camp.Phase = Departed, Closed
		company.Camp.Plans = nil
		next.Last = Event{Kind: "skipped", Text: "One company leaves the campsite."}
	case Step:
		if company.Attendance != Staying || g.Phase != Resting {
			return g, rosters, reject("resolve the campsite invitations or resume recovery first")
		}
		return next.step(rosters)
	case Pause, Resume, Prepare:
		if company.Attendance != Staying {
			return g, rosters, reject("join the campsite to change recovery or spells")
		}
		state, _, err := Apply(company.Camp, rosters[rulerID], g.Site, order)
		if err != nil {
			return g, rosters, err
		}
		company.Camp = state
		next.Last = state.Last
	default:
		return g, rosters, reject("choose a shared camp action")
	}
	next.LastRuler = rulerID
	next.updatePhase()
	return next, rosters, nil
}

func (g Group) step(rosters map[string][]Member) (Group, map[string][]Member, error) {
	var stretch bool
	for i := range g.Companies {
		company := &g.Companies[i]
		if company.Attendance != Staying || company.Camp.Phase != Resting {
			continue
		}
		party := rosters[company.RulerID]
		if healer, _, _ := cureTrade(party); healer >= 0 {
			state, healed, err := Apply(company.Camp, party, g.Site, Command{Action: Step})
			if err != nil {
				return g, rosters, err
			}
			next := maps.Clone(rosters)
			next[company.RulerID] = healed
			company.Camp = state
			g.Last, g.LastRuler = state.Last, company.RulerID
			return g, next, nil
		}
		stretch = stretch || needsStretch(party, company.Camp.Plans)
	}

	if stretch {
		if risk := g.Site.Risk(); risk > 0 && roll(&g.Seed, risk) == 1 {
			return g.interruptGroup(), rosters, nil
		}
		g.Elapsed += StretchSeconds
	}
	next := maps.Clone(rosters)
	for i := range g.Companies {
		company := &g.Companies[i]
		if company.Attendance != Staying || company.Camp.Phase != Resting {
			continue
		}
		state, recovered, err := Apply(company.Camp, rosters[company.RulerID], Inn, Command{Action: Step})
		if err != nil {
			return g, rosters, err
		}
		company.Camp = state
		next[company.RulerID] = recovered
	}
	g.LastRuler = ""
	g.updatePhase()
	switch {
	case stretch:
		g.Last = Event{Kind: "rest", Seconds: StretchSeconds, Text: "Eight hours pass at the campsite."}
	case g.Phase == Treatment:
		g.Last = Event{Kind: "treatment", Text: "Some injuries need care beyond this campsite."}
	default:
		g.Last = Event{Kind: "recovered", Text: "Recovery is complete."}
	}
	return g, next, nil
}

func (g Group) interruptGroup() Group {
	g.Elapsed += StretchSeconds / 2
	g.Phase = Ambushed
	g.LastRuler = ""
	g.Last = Event{Kind: "ambush", Seconds: StretchSeconds / 2, Text: "A patrol interrupts the shared campsite after four hours."}
	for i := range g.Companies {
		company := &g.Companies[i]
		if company.Attendance == Staying {
			company.Camp.Phase = Ambushed
			company.Camp.Last = g.Last
		}
	}
	return g
}

func (g *Group) updatePhase() {
	var invited, staying, resting, paused, treatment bool
	for _, company := range g.Companies {
		invited = invited || company.Attendance == Invited
		if company.Attendance != Staying {
			continue
		}
		staying = true
		resting = resting || company.Camp.Phase == Resting
		paused = paused || company.Camp.Phase == Paused
		treatment = treatment || company.Camp.Phase == Treatment
	}
	switch {
	case !staying:
		g.Phase = Closed
	case invited:
		g.Phase = Proposed
	case paused:
		g.Phase = Paused
	case resting:
		g.Phase = Resting
	case treatment:
		g.Phase = Treatment
	default:
		g.Phase = Recovered
	}
}
