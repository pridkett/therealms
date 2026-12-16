package worker

import (
	"context"
	"database/sql"
	"slices"
	"strings"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

const sawyer = "westgate-sawyer"
const keeper = "keeper-halwen"

func disposition(v world.Relationship) string {
	switch {
	case v.Fear >= 20:
		return "afraid"
	case v.Resentment >= 10 || v.Trust < 0:
		return "wary"
	case v.Trust >= 20:
		return "friendly"
	case v.Respect >= 5:
		return "respectful"
	}
	return "neutral"
}

func (s *store) people(ctx context.Context, scope world.Scope) (world.People, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return world.People{}, err
	}
	defer tx.Rollback()
	if err = s.resolveSession(ctx, tx, &scope, true); err != nil {
		return world.People{}, err
	}
	v, err := peopleAt(ctx, tx, scope)
	if err != nil {
		return v, err
	}
	return v, tx.Commit()
}

func peopleAt(ctx context.Context, tx *sql.Tx, scope world.Scope) (world.People, error) {
	var out world.People
	loc, err := loadLocation(ctx, tx, scope)
	if err != nil {
		return out, err
	}
	home, err := settledAt(ctx, tx, scope)
	if err != nil {
		return out, err
	}
	cast, err := activeCast(ctx, tx, scope.WorldID)
	if err != nil {
		return out, err
	}
	all, err := profiles(ctx, tx, scope.WorldID)
	if err != nil {
		return out, err
	}
	atGate := false
	if loc.Interior == world.OrchardSite {
		current, err := loadOrchard(ctx, tx, scope)
		if err != nil {
			return out, err
		}
		if current.revision > 0 && current.state.Result == nil {
			atGate = slices.ContainsFunc(expedition.Actions(current.state), func(a expedition.Command) bool {
				return a.Kind == expedition.AskCrew || a.Kind == expedition.AskCrossing
			})
		}
	}
	for _, n := range cast {
		if n.ID == sawyer {
			n.Hex = home
		}
		near := loc.Interior == "" && loc.Hex.At == n.Hex || (atGate && n.ID == keeper)
		var seen string
		err := tx.QueryRowContext(ctx, "SELECT name FROM npc_contacts WHERE world_id=? AND ruler_id=? AND npc_id=?", scope.WorldID, scope.RulerID, n.ID).Scan(&seen)
		if err != nil && err != sql.ErrNoRows {
			return out, err
		}
		if seen == "" && !(near && n.ID == sawyer) {
			continue
		}
		if !near || atGate {
			n.Name = seen
		}
		v, err := bond(ctx, tx, scope.WorldID, scope.RulerID, n.ID)
		if err != nil {
			return out, err
		}
		p, err := persona(all, n.ID)
		if err != nil {
			return out, err
		}
		if n.ID == sawyer {
			// Use the same cycle and company progress as the mission board.
			// Edda can discuss distant work even outside a day's travel.
			site, err := readSite(ctx, tx, scope.WorldID)
			if err != nil {
				return out, err
			}
			offer, err := currentWestgateOffer(ctx, tx, scope, site.cycle, 0, true)
			if err != nil {
				return out, err
			}
			n.Quests = []string{}
			if offer.Status != "" {
				n.Quests = append(n.Quests, offer.Title)
			}
		}
		a := world.Person{ID: n.ID, Name: n.Name, Role: n.Role, Site: n.SiteName, Hex: n.Hex, Quests: n.Quests, Nearby: near, Revision: v.Revision, History: v.History, Promise: v.Promise, Pending: v.Pending != "", Disposition: disposition(v)}
		if near {
			a.Actions = []string{"greet", "ask_work"}
			if p.Mode != "scripted" {
				a.Actions = append(a.Actions, "ask_rumors", "say", "intimidate")
				if v.Fear+v.Resentment > 0 {
					a.Actions = append(a.Actions, "apologize")
				}
				if n.ID == keeper && v.Promise == "" {
					witness, err := rescueWitness(ctx, tx, scope)
					if err != nil {
						return out, err
					}
					site, err := readOrchardSite(ctx, tx, scope.WorldID)
					if err != nil {
						return out, err
					}
					if witness == "" && site.harvestRuler == "" {
						a.Actions = append(a.Actions, "promise_rescue")
					}
				}
				if v.Trust >= 10 && v.LastFavor != scope.BoardDay {
					a.Actions = append(a.Actions, "request_favor")
				}
			}
		}
		if p.Mail && p.Mode != "scripted" && seen != "" && !a.Pending && v.LastLetter != scope.BoardDay {
			a.Actions = append(a.Actions, "write_letter")
		}
		out.People = append(out.People, a)
	}
	out.Rumors, err = news(ctx, tx, scope.WorldID, scope.RulerID, "", "")
	return out, err
}

// Plan with a read snapshot. The command transaction repeats all authorization,
// reachability and revision checks after a potentially slow provider call.
type exchange struct {
	who     world.Person
	profile world.Persona
	bond    world.Relationship
	reply   world.Decision
	rumor   *world.Rumor
}

func prepare(ctx context.Context, tx *sql.Tx, scope world.Scope, c world.Conversation) (exchange, error) {
	var x exchange
	if !displayText(c.Message, 180) || ((c.Action == "say" || c.Action == "write_letter") != (strings.TrimSpace(c.Message) != "")) {
		return x, errInput
	}
	view, err := peopleAt(ctx, tx, scope)
	if err != nil {
		return x, err
	}
	for _, a := range view.People {
		if a.ID == c.NPC {
			x.who = a
		}
	}
	if x.who.ID == "" || !slices.Contains(x.who.Actions, c.Action) {
		return x, errInput
	}
	if c.Revision != x.who.Revision {
		return x, errNPCChanged
	}
	all, err := profiles(ctx, tx, scope.WorldID)
	if err != nil {
		return x, err
	}
	x.profile, err = persona(all, c.NPC)
	if err != nil {
		return x, err
	}
	v, err := bond(ctx, tx, scope.WorldID, scope.RulerID, c.NPC)
	if err != nil {
		return x, err
	}
	day := scope.BoardDay
	d := world.Decision{Day: day, Action: c.Action, Reason: disposition(v)}
	switch c.Action {
	case "greet":
		d.Text = "Good day. " + x.profile.Goal + "."
		if v.LastVisit != "" {
			d.Text = "Back again? We last spoke on " + v.LastVisit + "."
		}
		if v.Trust < 0 {
			d.Text = "I remember how you treated me. Keep your distance."
		}
		if v.LastVisit != day {
			v.Trust += 5
			v.Respect += 2
		}
	case "say":
		d.Text = "I hear you. " + x.profile.Goal + "."
		if v.Promise != "" {
			d.Text = "Fine words. Have you forgotten your promise to the pruners?"
		}
		if len(v.Notes) > 0 && v.Notes[len(v.Notes)-1].Source == "say" && v.Promise == "" {
			d.Text = "Last time you said, “" + v.Notes[len(v.Notes)-1].Text + "”"
		}
	case "ask_work":
		d.Text = "No more work for you just now."
		if len(x.who.Quests) > 0 {
			d.Text = x.profile.Goal + ". " + strings.Join(x.who.Quests, ". ") + "."
		}
	case "ask_rumors", "request_favor":
		d.Text = "No fresh word has reached me."
		if c.Action == "request_favor" {
			v.LastFavor = day
			d.Text = "Take the maintenance stair at the orchard if the bridge is blocked."
		}
		if c.Action == "ask_rumors" && (v.Trust < 0 || v.Trust+x.profile.Sociability < x.profile.Discretion) {
			d.Text = "I keep my own counsel."
			break
		}
		rumors, err := news(ctx, tx, scope.WorldID, "", c.NPC, "")
		if err != nil {
			return x, err
		}
		for _, r := range rumors {
			if !slices.ContainsFunc(view.Rumors, func(k world.Rumor) bool { return k.ID == r.ID }) {
				x.rumor = &r
				d.Text = "Word has it that " + r.Text
				break
			}
		}
	case "promise_rescue":
		v.Promise = "Bring both pruners to shelter"
		d.Text = "I'll hold you to it. Bring both pruners home."
	case "intimidate":
		v.Trust -= 15
		v.Fear += 20
		v.Resentment += 15
		v.Respect -= 5
		d.Text = "Stay away from me. I won't forget this."
	case "apologize":
		v.Fear -= 15
		v.Resentment -= 10
		v.Trust += 5
		d.Text = "Give me time. Deeds matter more than words."
	case "write_letter":
		v.Pending = c.Message
		v.LastLetter = day
		d.Text = "Your letter is with the courier."
	default:
		return x, errInput
	}
	x.bond = v
	x.reply = d
	return x, nil
}

type narration struct {
	policy          world.InferencePolicy
	person          world.Persona
	revision        int
	day, fact, line string
}

func (n narration) apply(ctx context.Context, tx *sql.Tx, s *store, p world.Persona, v world.Relationship, day, text string) string {
	if n.line == "" || n.person != p || n.revision != v.Revision || n.day != day || n.fact != text {
		return text
	}
	if live, err := s.policy(ctx, tx); err != nil || live != n.policy {
		return text
	}
	return text + " " + n.line
}
func illustration(p world.Persona, v world.Relationship, topic, fact, message string) prompt {
	var notes []string
	for i, m := range v.Notes {
		if (m.Pinned || i >= len(v.Notes)-4) && len(notes) < 8 {
			notes = append(notes, m.Text)
		}
	}
	return prompt{Voice: p.Voice + ". " + p.Goal + ". " + disposition(v), Topic: topic, Fact: fact, History: strings.Join(notes, " / "), Message: message}
}
func (s *store) narrate(ctx context.Context, scope world.Scope, key string, read func(*sql.Tx, world.Scope) (exchange, error), message string) (n narration) {
	if s.inference == nil || s.inference.endpoint == "" || !validID.MatchString(key) {
		return
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return
	}
	defer tx.Rollback()
	if s.resolveSession(ctx, tx, &scope, true) != nil {
		return
	}
	n.policy, err = s.policy(ctx, tx)
	if err != nil || !n.policy.Enabled {
		return
	}
	var one int
	if tx.QueryRowContext(ctx, "SELECT 1 FROM command_receipts WHERE world_id=? AND ruler_id=? AND command_id=?", scope.WorldID, scope.RulerID, key).Scan(&one) != sql.ErrNoRows {
		return
	}
	x, err := read(tx, scope)
	if err != nil || x.profile.Engine == "builtin" || x.profile.Mode == "scripted" {
		return
	}
	n.person = x.profile
	n.revision = x.bond.Revision
	n.day = scope.BoardDay
	n.fact = x.reply.Text
	if tx.Rollback() != nil {
		return
	}
	n.line, _ = s.generate(ctx, n.policy, callKey(scope.RulerID, key), illustration(n.person, x.bond, x.reply.Action, n.fact, message), inferenceSource{kind: "dialogue", npc: n.person.ID})
	return
}
func (s *store) converse(ctx context.Context, req world.ConversationOrder) (world.Decision, error) {
	read := func(tx *sql.Tx, scope world.Scope) (exchange, error) {
		return prepare(ctx, tx, scope, req.Conversation)
	}
	var n narration
	if req.Action != "write_letter" {
		n = s.narrate(ctx, req.Scope, req.CommandID, read, req.Message)
	}
	return commitGameCommand(ctx, s, req.Scope, req.CommandID, req, func(tx *sql.Tx, scope world.Scope) (world.Decision, error) {
		x, err := read(tx, scope)
		if err != nil {
			return world.Decision{}, err
		}
		v, d := x.bond, x.reply
		d.Text = n.apply(ctx, tx, s, x.profile, v, scope.BoardDay, d.Text)
		if x.who.Nearby && req.Action != "write_letter" {
			v.LastVisit = scope.BoardDay
			if _, err = tx.ExecContext(ctx, `INSERT INTO npc_contacts VALUES(?,?,?,?,?) ON CONFLICT(world_id,ruler_id,npc_id) DO UPDATE SET name=excluded.name,board_day=excluded.board_day`, scope.WorldID, scope.RulerID, v.NPC, x.who.Name, scope.BoardDay); err != nil {
				return d, err
			}
		}
		if x.rumor != nil {
			if _, err = tx.ExecContext(ctx, "INSERT OR IGNORE INTO npc_heard VALUES(?,?,?,?)", scope.WorldID, scope.RulerID, x.rumor.ID, v.NPC); err != nil {
				return d, err
			}
		}
		note := req.Message
		if note == "" {
			note = req.Action
		}
		recall(&v, scope.BoardDay, req.Action, note, false)
		if req.Message != "" {
			d.Message = req.Message
		}
		v.History = append(v.History, d)
		return d, saveBond(ctx, tx, scope.WorldID, v)
	})
}

func (s *store) orchardLine(ctx context.Context, req world.WestgateOrder) narration {
	if req.Order.Kind != expedition.AskCrew && req.Order.Kind != expedition.AskCrossing {
		return narration{}
	}
	return s.narrate(ctx, req.Scope, req.CommandID, func(tx *sql.Tx, scope world.Scope) (exchange, error) {
		var x exchange
		cur, err := loadOrchard(ctx, tx, scope)
		if err != nil || cur.revision != req.Revision || cur.revision == 0 {
			return x, errInput
		}
		_, ev, err := expedition.Apply(cur.state, req.Order)
		if err != nil || len(ev) == 0 {
			return x, errInput
		}
		all, err := profiles(ctx, tx, scope.WorldID)
		if err != nil {
			return x, err
		}
		x.profile, err = persona(all, keeper)
		if err != nil {
			return x, err
		}
		x.bond, err = bond(ctx, tx, scope.WorldID, scope.RulerID, keeper)
		x.reply = world.Decision{Action: ev[0].Kind, Text: ev[0].Text}
		return x, err
	}, "")
}
