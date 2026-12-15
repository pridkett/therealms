package worker

import (
	"context"
	"crypto/rand"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/pridkett/therealms/world"
)

const socialMigrationNPC = `
CREATE TABLE npc_drafts(world_id TEXT NOT NULL,ruler TEXT NOT NULL,npc TEXT NOT NULL,revision INTEGER NOT NULL,profile INTEGER NOT NULL,policy INTEGER NOT NULL,line TEXT NOT NULL,PRIMARY KEY(world_id,ruler,npc)) STRICT;
CREATE TABLE npc_profiles(world_id TEXT NOT NULL REFERENCES world(id),npc TEXT NOT NULL,profile TEXT NOT NULL,PRIMARY KEY(world_id,npc)) STRICT;
CREATE TABLE npc_bonds(world_id TEXT NOT NULL,ruler TEXT NOT NULL,npc TEXT NOT NULL,bond TEXT NOT NULL,
PRIMARY KEY(world_id,ruler,npc),FOREIGN KEY(world_id,ruler) REFERENCES rulers(world_id,ruler_id)) STRICT;
CREATE TABLE npc_news(world_id TEXT NOT NULL REFERENCES world(id),id TEXT NOT NULL,sender TEXT NOT NULL,recipient TEXT NOT NULL,
body TEXT NOT NULL,day TEXT NOT NULL,hops INTEGER NOT NULL,PRIMARY KEY(world_id,id,recipient)) STRICT;
CREATE TABLE npc_heard(world_id TEXT NOT NULL,ruler TEXT NOT NULL,id TEXT NOT NULL,recipient TEXT NOT NULL,
PRIMARY KEY(world_id,ruler,id),FOREIGN KEY(world_id,id,recipient) REFERENCES npc_news(world_id,id,recipient),
FOREIGN KEY(world_id,ruler) REFERENCES rulers(world_id,ruler_id)) STRICT;`

//go:embed people.json
var peopleData []byte

func profiles(ctx context.Context, tx *sql.Tx, id string) ([]world.Persona, error) {
	var out []world.Persona
	if err := json.Unmarshal(peopleData, &out); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, "SELECT npc,profile FROM npc_profiles WHERE world_id=?", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var key, raw string
		if err := rows.Scan(&key, &raw); err != nil {
			return nil, err
		}
		for i, p := range out {
			if p.ID == key {
				var v world.Persona
				if err := json.Unmarshal([]byte(raw), &v); err != nil {
					return nil, err
				}
				out[i] = v
			}
		}
	}
	return out, rows.Err()
}
func persona(all []world.Persona, id string) (world.Persona, error) {
	for _, p := range all {
		if p.ID == id {
			return p, nil
		}
	}
	return world.Persona{}, errInput
}

func bond(ctx context.Context, tx *sql.Tx, id, ruler, npc string) (world.Relationship, error) {
	v := world.Relationship{NPC: npc, Ruler: ruler}
	var raw string
	err := tx.QueryRowContext(ctx, "SELECT bond FROM npc_bonds WHERE world_id=? AND ruler=? AND npc=?", id, ruler, npc).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return v, nil
	}
	if err != nil {
		return v, err
	}
	err = json.Unmarshal([]byte(raw), &v)
	return v, err
}
func saveBond(ctx context.Context, tx *sql.Tx, id string, v world.Relationship) error {
	v.Revision++
	v.Trust = min(100, max(-100, v.Trust))
	v.Respect = min(100, max(-100, v.Respect))
	v.Fear = min(100, max(0, v.Fear))
	v.Resentment = min(100, max(0, v.Resentment))
	v.History = v.History[max(0, len(v.History)-24):]
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO npc_bonds VALUES(?,?,?,?) ON CONFLICT(world_id,ruler,npc) DO UPDATE SET bond=excluded.bond`, id, v.Ruler, v.NPC, string(raw))
	return err
}
func recall(v *world.Relationship, day, source, text string, pinned bool) {
	v.Notes = append(v.Notes, world.Memory{ID: rand.Text(), Day: day, Source: source, Text: text, Pinned: pinned})
	compact(v, 24)
}
func compact(v *world.Relationship, keep int) {
	// The durable journal retains original replies. Keep significant and
	// pinned events independently of the rolling conversational window.
	for len(v.Notes) > keep {
		i := slices.IndexFunc(v.Notes, func(m world.Memory) bool { return !m.Pinned })
		if i < 0 {
			break
		}
		v.Notes = slices.Delete(v.Notes, i, i+1)
	}
}
func changeMemory(v *world.Relationship, c world.MemoryChange, day string) error {
	if v.Revision != c.Revision {
		return errNPCChanged
	}
	if !displayText(c.Text, 220) {
		return errInput
	}
	switch c.Operation {
	case "add":
		if strings.TrimSpace(c.Text) == "" || (len(v.Notes) >= 24 && !slices.ContainsFunc(v.Notes, func(m world.Memory) bool { return !m.Pinned })) {
			return errInput
		}
		recall(v, day, "operator", c.Text, false)
	case "relationship":
		if c.Feeling == nil || c.Feeling.Trust < -100 || c.Feeling.Trust > 100 || c.Feeling.Respect < -100 || c.Feeling.Respect > 100 || c.Feeling.Fear < 0 || c.Feeling.Fear > 100 || c.Feeling.Resentment < 0 || c.Feeling.Resentment > 100 {
			return errInput
		}
		v.Feeling = *c.Feeling
	case "clear":
		v.Notes = nil
	case "consolidate":
		compact(v, 8)
	case "edit", "forget", "pin", "unpin":
		i := slices.IndexFunc(v.Notes, func(n world.Memory) bool { return n.ID == c.ID })
		if i < 0 {
			return errInput
		}
		switch c.Operation {
		case "edit":
			if strings.TrimSpace(c.Text) == "" {
				return errInput
			}
			v.Notes[i].Text = c.Text
			v.Notes[i].Source = "operator"
		case "forget":
			v.Notes = slices.Delete(v.Notes, i, i+1)
		default:
			v.Notes[i].Pinned = c.Operation == "pin"
		}
	default:
		return errInput
	}
	return nil
}
func (s *store) socialAdmin(ctx context.Context, q world.SocialRequest) (world.SocialView, error) {
	var out world.SocialView
	if q.WorldID != s.worldID {
		return out, errWorld
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	all, err := profiles(ctx, tx, s.worldID)
	if err != nil {
		return out, err
	}
	cal, err := s.loadCalendar(ctx, tx)
	if err != nil {
		return out, err
	}
	if q.Profile != nil {
		p := *q.Profile
		old, err := persona(all, p.ID)
		if err != nil {
			return out, err
		}
		if old.Revision != p.Revision {
			return out, errNPCChanged
		}
		if !slices.Contains([]string{"scripted", "reactive", "autonomous"}, p.Mode) ||
			!slices.Contains([]string{"inherit", "llm", "builtin"}, p.Engine) || !displayText(p.Voice, 128) || !displayText(p.Goal, 160) ||
			strings.TrimSpace(p.Voice) == "" || strings.TrimSpace(p.Goal) == "" || p.Sociability < 0 || p.Sociability > 100 || p.Discretion < 0 || p.Discretion > 100 || p.Friend == p.ID {
			return out, errInput
		}
		if p.Friend != "" {
			if _, err := persona(all, p.Friend); err != nil {
				return out, err
			}
		}
		p.Revision++
		raw, _ := json.Marshal(p)
		if _, err = tx.ExecContext(ctx, `INSERT INTO npc_profiles VALUES(?,?,?) ON CONFLICT(world_id,npc) DO UPDATE SET profile=excluded.profile`, s.worldID, p.ID, string(raw)); err != nil {
			return out, err
		}
		out.Profiles = []world.Persona{p}
		return out, tx.Commit()
	}
	if q.Change != nil {
		q.NPC = q.Change.NPC
		q.Ruler = q.Change.Ruler
	}
	if q.Seed != nil {
		q.NPC = q.Seed.NPC
	}
	if q.NPC != "" {
		p, err := persona(all, q.NPC)
		if err != nil {
			return out, err
		}
		out.Profiles = []world.Persona{p}
	} else {
		out.Profiles = all
	}
	if q.Seed != nil {
		if q.NPC == "" || strings.TrimSpace(q.Seed.Text) == "" || !displayText(q.Seed.Text, 180) {
			return out, errInput
		}
		q.Rumor = rand.Text()
		_, err = tx.ExecContext(ctx, "INSERT INTO npc_news VALUES(?,?,?,?,?,?,0)", s.worldID, q.Rumor, "operator", q.NPC, q.Seed.Text, cal.BoardDay)
		if err != nil {
			return out, err
		}
	}
	if q.NPC != "" && q.Ruler != "" {
		var ok int
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM rulers WHERE world_id=? AND ruler_id=?", s.worldID, q.Ruler).Scan(&ok); err != nil || ok != 1 {
			return out, errInput
		}
		v, err := bond(ctx, tx, s.worldID, q.Ruler, q.NPC)
		if err != nil {
			return out, err
		}
		if q.Change != nil {
			if err = changeMemory(&v, *q.Change, cal.BoardDay); err != nil {
				return out, err
			}
			if err = saveBond(ctx, tx, s.worldID, v); err != nil {
				return out, err
			}
			v, err = bond(ctx, tx, s.worldID, q.Ruler, q.NPC)
			if err != nil {
				return out, err
			}
		}
		out.Bonds = []world.Relationship{v}
		d := plan(out.Profiles[0], v, cal.BoardDay)
		out.Preview = &d
	} else {
		if q.Change != nil {
			return out, errInput
		}
		rows, err := tx.QueryContext(ctx, `SELECT bond FROM npc_bonds WHERE world_id=? AND (?='' OR npc=?) AND (?='' OR ruler=?) ORDER BY ruler,npc LIMIT 50`, s.worldID, q.NPC, q.NPC, q.Ruler, q.Ruler)
		if err != nil {
			return out, err
		}
		defer rows.Close()
		for rows.Next() {
			var raw string
			var v world.Relationship
			if err := rows.Scan(&raw); err != nil {
				return out, err
			}
			if err := json.Unmarshal([]byte(raw), &v); err != nil {
				return out, err
			}
			out.Bonds = append(out.Bonds, v)
		}
		if err := rows.Err(); err != nil {
			return out, err
		}
	}
	out.News, err = news(ctx, tx, s.worldID, "", q.NPC, q.Rumor)
	if err != nil {
		return out, err
	}
	return out, tx.Commit()
}
func news(ctx context.Context, tx *sql.Tx, id, ruler, npc, key string) ([]world.Rumor, error) {
	rows, err := tx.QueryContext(ctx, `SELECT n.id,n.sender,n.recipient,n.body,n.day,n.hops FROM npc_news n
 WHERE n.world_id=? AND (?='' OR n.recipient=?) AND (?='' OR n.id=?)
 AND (?='' OR EXISTS(SELECT 1 FROM npc_heard h WHERE h.world_id=n.world_id AND h.ruler=? AND h.id=n.id AND h.recipient=n.recipient))
 ORDER BY n.day DESC,n.hops,n.id LIMIT 60`, id, npc, npc, key, key, ruler, ruler)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []world.Rumor
	for rows.Next() {
		var r world.Rumor
		if err := rows.Scan(&r.ID, &r.From, &r.To, &r.Text, &r.Day, &r.Hops); err != nil {
			return nil, err
		}
		if ruler != "" {
			r.From = ""
			r.Hops = 0
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
