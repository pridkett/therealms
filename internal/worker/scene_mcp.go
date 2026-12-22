package worker

import (
	"reflect"
	"slices"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/world"
)

// Visibility of a square does not grant access to the actor's character sheet.
// Use the same readings as Inspect, Field party and the combat dashboard.
// Pointers distinguish a displayed zero from a reading the player can't see.
type mcpFigure struct {
	ID          string                `json:"id"`
	Name        string                `json:"name"`
	Kind        string                `json:"kind"`
	Team        expedition.Team       `json:"team"`
	At          expedition.Point      `json:"at"`
	Condition   expedition.Condition  `json:"condition"`
	RulerID     string                `json:"ruler_id,omitempty"`
	HP          *int                  `json:"hp,omitempty"`
	MaxHP       *int                  `json:"max_hp,omitempty"`
	AP          *int                  `json:"ap,omitempty"`
	MaxAP       *int                  `json:"max_ap,omitempty"`
	Defense     *int                  `json:"defense,omitempty"`
	WeaponRange int                   `json:"weapon_range,omitempty"`
	Weapon      string                `json:"weapon,omitempty"`
	Ammunition  *int                  `json:"ammunition,omitempty"`
	Motive      string                `json:"motive,omitempty"`
	Morale      string                `json:"morale,omitempty"`
	Carried     string                `json:"carried,omitempty"`
	Control     *mcpControl           `json:"control,omitempty"`
	Escaped     bool                  `json:"escaped,omitempty"`
	Destroyed   bool                  `json:"destroyed,omitempty"`
	Crew        expedition.CrewStatus `json:"crew,omitempty"`
}

type mcpControl struct {
	Spell     expedition.Spell `json:"spell"`
	TurnsLeft int              `json:"turns_left"`
}

func projectFigure(a expedition.Actor, active string) mcpFigure {
	f := mcpFigure{ID: a.ID, Name: a.Name, Kind: a.Kind, Team: a.Team, At: a.At, Condition: a.Condition(),
		RulerID: a.RulerID, Escaped: a.Escaped, Destroyed: a.Destroyed, Crew: a.Crew}
	if !a.Escaped && !a.Destroyed {
		if a.Motive != "" {
			f.Motive, f.Morale = a.Motive, a.Morale
		}
		if a.Carried != nil {
			f.Carried = a.Carried.Name
		}
		if a.Control != nil {
			f.Control = &mcpControl{Spell: a.Control.Spell, TurnsLeft: a.Control.TurnsLeft}
		}
		if a.Crew == "" && f.Condition == expedition.Conscious {
			f.HP, f.MaxHP = &a.HP, &a.MaxHP
		}
	}
	if a.Team == expedition.Party || a.ID == active {
		f.HP, f.MaxHP, f.AP, f.MaxAP = &a.HP, &a.MaxHP, &a.AP, &a.MaxAP
	}
	if a.ID == active {
		f.Defense = &a.Defense
	}
	if a.Team == expedition.Party && a.Founder != nil {
		f.Weapon = a.Founder.Weapon.Name
		f.WeaponRange = a.Founder.Weapon.Range
		if a.Founder.Weapon.Ammunition != "" {
			f.Ammunition = &a.Ammunition
		}
	}
	return f
}

// Match the company totals and item labels on the expedition report.
type mcpResult struct {
	Outcome   expedition.Outcome     `json:"outcome"`
	Duel      *expedition.DuelResult `json:"duel,omitempty"`
	CrewSaved int                    `json:"crew_saved"`
	Headline  string                 `json:"headline,omitempty"`
	Story     []string               `json:"story,omitempty"`
	CombatXP  float64                `json:"combat_xp"`
	MissionXP float64                `json:"mission_xp"`
	Rewards   string                 `json:"rewards,omitempty"`
	Items     []string               `json:"items,omitempty"`
	Reprieved bool                   `json:"reprieved,omitempty"`
}

func xpNumber(x founder.Experience) float64 {
	return float64(x.Numerator) / float64(max(1, x.Denominator))
}

func projectResult(v *expedition.Result) *mcpResult {
	if v == nil {
		return nil
	}
	out := &mcpResult{Outcome: v.Outcome, Duel: v.Duel, CrewSaved: v.CrewSaved, Headline: v.Headline, Story: v.Story, Reprieved: v.Reprieved != ""}
	var combat, mission founder.Experience
	for _, a := range v.Awards {
		combat = combat.Add(a.CombatExperience())
		mission = mission.Add(a.MissionExperience())
	}
	out.CombatXP, out.MissionXP = xpNumber(combat), xpNumber(mission)
	if v.Duel == nil {
		if v.Outcome == expedition.Departed {
			out.Outcome = "success"
			if out.Headline == "" {
				out.Headline = "Mission complete"
			}
		} else if v.Outcome == expedition.Withdrew && v.FoesSlain && len(v.Lost) > 0 {
			out.Headline = "Room cleared, rescue incomplete. The company withdrew."
		}
		out.Rewards = "Conscious adventurers who escape share XP equally. Signature sites pay combat XP only, including on replays. Mission XP is for eligible Westgate and Orchard rescues."
	}
	for _, item := range v.Items {
		out.Items = append(out.Items, item.Name)
	}
	return out
}

type mcpThreat struct {
	Kind  string             `json:"kind,omitempty"`
	Cells []expedition.Point `json:"cells,omitempty"`
	At    expedition.Point   `json:"at"`
}

type mcpArea struct {
	Cells []expedition.Point `json:"cells"`
}

// The engine also uses Amount for hidden saving throws and reserved AP.
// Keep only quantities printed in the event or painted on impact.
func projectEvent(e expedition.Event) expedition.Event {
	out := expedition.Event{Kind: e.Kind, Actor: e.Actor, Target: e.Target, At: e.At, Text: e.Text, Title: e.Title}
	switch e.Kind {
	case "hit", "trap_narrow_miss", "trap_triggered", "trap_critical", "control_applied":
		out.Amount = e.Amount
	}
	return out
}

func projectJournal(log world.ObservedEvents) world.ObservedEvents {
	log.Batches = slices.Clone(log.Batches)
	for i := range log.Batches {
		b := &log.Batches[i]
		b.Events = slices.Clone(b.Events)
		for j := range b.Events {
			b.Events[j].Event = projectEvent(b.Events[j].Event)
		}
	}
	return log
}

func projectEvents(events []expedition.Event) []expedition.Event {
	out := slices.Clone(events)
	for i := range out {
		out[i] = projectEvent(events[i])
	}
	return out
}

// Match the single warning or reconnect countdown on the battle board.
type mcpDeadline struct {
	DecisionSeconds  int64 `json:"decision_seconds_remaining,omitempty"`
	ReconnectSeconds int64 `json:"reconnect_seconds_remaining,omitempty"`
	Relief           bool  `json:"relief,omitempty"`
}

func projectDeadline(v world.WestgateScene) *mcpDeadline {
	d := v.BattleDeadlines
	if d == nil {
		return nil
	}
	yours := len(v.Actions) > 0
	if d.Warn && yours {
		return &mcpDeadline{DecisionSeconds: d.DecisionSeconds, Relief: d.ActingFor != ""}
	}
	for _, r := range d.Reconnect {
		if r.Seconds > 0 && (v.Site == world.DuelSite || r.RulerID == v.ActiveController) {
			return &mcpDeadline{ReconnectSeconds: r.Seconds}
		}
	}
	if yours && d.ActingFor != "" {
		return &mcpDeadline{Relief: true}
	}
	return nil
}

type mcpScene struct {
	ThreatUnchanged  bool                     `json:"threat_unchanged,omitempty"`
	Hidden           []string                 `json:"no_longer_visible,omitempty"`
	Moves            [][3]int                 `json:"moves_xy_cost,omitempty"`
	PartialActors    bool                     `json:"partial_actors,omitempty"`
	CostUnit         string                   `json:"cost_unit"`
	Exploring        bool                     `json:"exploring,omitempty"`
	Searching        bool                     `json:"searching,omitempty"`
	ExplorationTime  int                      `json:"exploration_time,omitempty"`
	ReliefCrew       bool                     `json:"relief_crew,omitempty"`
	LeverTested      bool                     `json:"lever_tested,omitempty"`
	SiteRevision     int64                    `json:"site_revision"`
	Site             string                   `json:"site,omitempty"`
	Title            string                   `json:"title,omitempty"`
	Objective        string                   `json:"objective,omitempty"`
	Goals            []expedition.Goal        `json:"goals,omitempty"`
	Initiative       []string                 `json:"initiative,omitempty"`
	Participants     []expedition.Participant `json:"participants,omitempty"`
	ActiveController string                   `json:"active_controller,omitempty"`
	BattleDeadlines  *mcpDeadline             `json:"battle_deadlines,omitempty"`
	Revision         int64                    `json:"revision"`
	Remaining        int                      `json:"remaining_movement"`
	Active           string                   `json:"active"`
	Round            int                      `json:"round"`
	Approach         expedition.Approach      `json:"approach,omitempty"`
	Actors           []mcpFigure              `json:"actors"`
	Tiles            [][]expedition.Tile      `json:"tiles,omitempty"`
	BlockedShots     []expedition.BlockedShot `json:"blocked_shots,omitempty"`
	Actions          []expedition.Command     `json:"actions"`
	Threat           *mcpThreat               `json:"threat,omitempty"`
	Areas            []mcpArea                `json:"spell_areas,omitempty"`
	PinFreed         *bool                    `json:"pin_freed,omitempty"`
	CrossingOpen     *bool                    `json:"crossing_open,omitempty"`
	LockerOpened     *bool                    `json:"locker_opened,omitempty"`
	Recent           []expedition.Event       `json:"recent,omitempty"`
	Result           *mcpResult               `json:"result,omitempty"`
}

func projectScene(v world.WestgateScene) mcpScene {
	out := mcpScene{
		CostUnit:         "action_points",
		Exploring:        v.Exploring,
		Searching:        v.Searching,
		ExplorationTime:  v.ExplorationTime,
		ReliefCrew:       v.ReliefCrew,
		LeverTested:      v.LeverTested,
		SiteRevision:     v.SiteRevision,
		Site:             v.Site,
		Title:            v.Title,
		Objective:        v.Objective,
		Goals:            v.Goals,
		Initiative:       v.Initiative,
		Participants:     v.Participants,
		ActiveController: v.ActiveController,
		BattleDeadlines:  projectDeadline(v),
		Revision:         v.Revision,
		Remaining:        v.Remaining,
		Active:           v.Active,
		Round:            v.Round,
		Approach:         v.Approach,
		Tiles:            v.Tiles,
		Actions:          v.Actions,
		BlockedShots:     v.BlockedShots,
		Recent:           projectEvents(v.Recent),
		Result:           projectResult(v.Result),
	}
	if v.Exploring {
		out.CostUnit = "movement"
	}
	if v.Site == world.OrchardSite || v.Site == world.WestgateSite {
		out.PinFreed, out.CrossingOpen, out.LockerOpened = &v.PinFreed, &v.CrossingOpen, &v.LockerOpened
	}
	if t := v.Threat; t != nil {
		out.Threat = &mcpThreat{Kind: t.Kind, Cells: t.Cells, At: t.At}
	}
	for _, a := range v.Actors {
		f := projectFigure(a, v.Active)
		// Duel snapshots clear other companies' ammunition. A cleared
		// counter must not be shown as a real zero.
		if v.Site == world.DuelSite {
			f.Ammunition = nil
		}
		out.Actors = append(out.Actors, f)
	}
	for _, area := range v.Areas {
		out.Areas = append(out.Areas, mcpArea{Cells: area.Cells})
	}
	return out
}

// Save the delta alongside the full receipt so retries are independent of
// later orders. Compare only readings that the controller can see.
func encounterReceipt(id string, before expedition.State, viewer string, scene world.WestgateScene, events []expedition.Event) world.WestgateReceipt {
	out := world.WestgateReceipt{CommandID: id, Scene: scene, Events: events}
	out.GoalsUnchanged = reflect.DeepEqual(before.Goals(), scene.Goals)
	threat := before.EncounterThreat()
	if len(before.Participants) > 0 {
		threat = before.VisibleThreatFor(viewer)
	}
	out.ThreatUnchanged = scene.Threat != nil && reflect.DeepEqual(threat, scene.Threat)
	visible := before.VisibleActorsFor(viewer)
	for _, a := range scene.Actors {
		i := slices.IndexFunc(visible, func(old expedition.Actor) bool { return old.ID == a.ID })
		if i < 0 || !reflect.DeepEqual(projectFigure(visible[i], before.Active), projectFigure(a, scene.Active)) {
			out.Changed = append(out.Changed, a.ID)
		}
	}
	for _, a := range visible {
		if !slices.ContainsFunc(scene.Actors, func(now expedition.Actor) bool { return now.ID == a.ID }) {
			out.Hidden = append(out.Hidden, a.ID)
		}
	}
	return out
}

// Keep complete snapshots in durable receipts. Compact only the MCP copy.
// On an order, include the active figure and visible participants in its
// events. A get_scene read always supplies the complete visible roster.
func (s *mcpScene) compact(order *world.WestgateReceipt) {
	s.Tiles, s.Recent = nil, nil
	var actions []expedition.Command
	for _, a := range s.Actions {
		if a.Kind == expedition.Move && a.Cost != nil {
			s.Moves = append(s.Moves, [3]int{a.At.X, a.At.Y, *a.Cost})
		} else {
			actions = append(actions, a)
		}
	}
	s.Actions = actions
	if order == nil {
		return
	}
	if order.ThreatUnchanged {
		s.Threat = nil
		s.ThreatUnchanged = true
	}
	s.Hidden = order.Hidden
	touched := map[string]bool{s.Active: true}
	for _, id := range order.Changed {
		touched[id] = true
	}
	for _, event := range order.Events {
		touched[event.Actor], touched[event.Target] = true, true
	}
	n := len(s.Actors)
	s.Actors = slices.DeleteFunc(s.Actors, func(a mcpFigure) bool { return !touched[a.ID] })
	s.PartialActors = len(s.Actors) < n
	s.Participants = nil
	s.Title, s.Objective, s.Approach = "", "", ""
	if order.GoalsUnchanged {
		s.Goals = nil
	}
}

type mcpReceipt struct {
	Notice    string             `json:"notice,omitempty"`
	EntryCost int                `json:"entry_cost_charged,omitempty"`
	CommandID string             `json:"command_id"`
	Scene     mcpScene           `json:"scene"`
	Events    []expedition.Event `json:"events,omitempty"`
}

func projectReceipt(v world.WestgateReceipt) mcpReceipt {
	return mcpReceipt{
		EntryCost: v.EntryCost, CommandID: v.CommandID,
		Scene:  projectScene(v.Scene),
		Events: projectEvents(v.Events),
	}
}

type mcpDuel struct {
	ID       string               `json:"id"`
	Revision int64                `json:"revision"`
	Status   world.DuelStatus     `json:"status"`
	Terms    world.DuelTerms      `json:"terms"`
	Parties  [2]world.DuelProfile `json:"parties"`
	Location string               `json:"location"`
	Scene    *mcpScene            `json:"scene,omitempty"`
	Recap    *world.DuelRecap     `json:"recap,omitempty"`
}

func projectDuel(v world.Duel) mcpDuel {
	out := mcpDuel{
		ID:       v.ID,
		Revision: v.Revision,
		Status:   v.Status,
		Terms:    v.Terms,
		Parties:  v.Parties,
		Location: v.Location,
		Recap:    v.Recap,
	}
	if v.Scene != nil {
		s := projectScene(*v.Scene)
		out.Scene = &s
	}
	return out
}

type mcpDuelList struct {
	Candidates []world.PublicRuler `json:"candidates"`
	Duels      []mcpDuel           `json:"duels"`
}

func projectDuelList(v world.DuelList) mcpDuelList {
	out := mcpDuelList{
		Candidates: v.Candidates,
	}
	for _, d := range v.Duels {
		out.Duels = append(out.Duels, projectDuel(d))
	}
	return out
}

type mcpDuelReceipt struct {
	CommandID string             `json:"command_id"`
	Duel      mcpDuel            `json:"duel"`
	Events    []expedition.Event `json:"events,omitempty"`
}

func projectDuelReceipt(v world.DuelReceipt) mcpDuelReceipt {
	return mcpDuelReceipt{
		CommandID: v.CommandID,
		Duel:      projectDuel(v.Duel),
		Events:    projectEvents(v.Events),
	}
}

type mcpTravelReceipt struct {
	Steps      []world.TravelStep `json:"steps,omitempty"`
	CommandID  string             `json:"command_id"`
	Cost       int                `json:"cost"`
	View       world.TravelView   `json:"view"`
	Ambush     *mcpScene          `json:"ambush,omitempty"`
	FirstVisit bool               `json:"first_visit,omitempty"`
}

func projectTravelReceipt(v world.TravelReceipt) mcpTravelReceipt {
	out := mcpTravelReceipt{
		Steps:      v.Steps,
		CommandID:  v.CommandID,
		Cost:       v.Cost,
		View:       v.View,
		FirstVisit: v.FirstVisit,
	}
	if v.Ambush != nil {
		s := projectScene(*v.Ambush)
		out.Ambush = &s
	}
	return out
}
