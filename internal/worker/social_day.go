package worker

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/pridkett/doorgames-common/doormail"
	"github.com/pridkett/therealms/internal/realmsmail"
	"github.com/pridkett/therealms/world"
)

// The preview, offline engine and clock share these priorities. An authored
// reply always wins over unsolicited correspondence.
func plan(p world.Persona, v world.Relationship, day string) world.Decision {
	d := world.Decision{Day: day, Action: "wait", Reason: "No outstanding business"}
	switch {
	case !p.Mail || p.Mode == "scripted":
		d.Reason = "Correspondence disabled"
	case v.Pending != "":
		d.Action = "reply"
		d.Reason = "Letter received"
		d.Text = "Your letter reached me. " + p.Goal + "."
		if v.Trust < 0 {
			d.Text = "I received your letter. You'll need to earn my trust."
		}
	case p.Mode != "autonomous":
		d.Reason = "Reacts only to direct requests"
	case v.LastVisit == "" || v.LastVisit >= day || v.LastLetter >= v.LastVisit:
		d.Reason = "No new visit"
	case v.Promise != "":
		d.Action = "reminder"
		d.Reason = "Open promise"
		d.Text = "Remember your word. " + v.Promise + "."
	case v.Trust >= 20 && v.Resentment < 10:
		d.Action = "thanks"
		d.Reason = "Trusted ally"
		d.Text = "I remember what you did for us. " + p.Goal + "."
	case v.Fear >= 20:
		d.Action = "warning"
		d.Reason = "Fear"
		d.Text = "Leave my people in peace."
	}
	return d
}

func (s *store) socialDay(ctx context.Context, tx *sql.Tx, day string, at time.Time) error {
	all, err := profiles(ctx, tx, s.worldID)
	if err != nil {
		return err
	}
	for _, p := range all {
		if p.Mode != "autonomous" || p.Friend == "" || p.Sociability <= p.Discretion {
			continue
		}
		// A recipient can learn a story once. The day predicate prevents a
		// story crossing multiple edges during a single pass, even in cycles.
		if _, err = tx.ExecContext(ctx, `INSERT OR IGNORE INTO npc_news
 SELECT world_id,id,recipient,?,body,?,hops+1 FROM npc_news WHERE world_id=? AND recipient=? AND day<? AND hops<3
 AND id NOT IN (SELECT id FROM npc_news WHERE world_id=? AND recipient=?) ORDER BY day,id LIMIT 4`, p.Friend, day, s.worldID, p.ID, day, s.worldID, p.Friend); err != nil {
			return err
		}
	}
	rows, err := tx.QueryContext(ctx, `SELECT bond FROM npc_bonds WHERE world_id=? AND (json_extract(bond,'$.pending') IS NOT NULL OR
 json_extract(bond,'$.last_visit')>coalesce(json_extract(bond,'$.last_letter'),'')) ORDER BY ruler,npc`, s.worldID)
	if err != nil {
		return err
	}
	defer rows.Close()
	var active []world.Relationship
	for rows.Next() {
		var raw string
		var v world.Relationship
		if err := rows.Scan(&raw); err != nil {
			return err
		}
		if err := json.Unmarshal([]byte(raw), &v); err != nil {
			return err
		}
		active = append(active, v)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(active) == 0 {
		return nil
	}
	cast, err := activeCast(ctx, tx, s.worldID)
	if err != nil {
		return err
	}
	names := map[string]string{}
	for _, n := range cast {
		names[n.ID] = n.Name
	}
	pol, err := s.policy(ctx, tx)
	if err != nil {
		return err
	}
	for _, v := range active {
		p, err := persona(all, v.NPC)
		if err != nil {
			return err
		}
		d := plan(p, v, day)
		if d.Action == "wait" {
			continue
		}
		if d.Action == "reply" && pol.Enabled && pol.Background && p.Engine != "builtin" {
			var line string
			err = tx.QueryRowContext(ctx, "SELECT line FROM npc_drafts WHERE world_id=? AND ruler=? AND npc=? AND revision=? AND profile=? AND policy=?", s.worldID, v.Ruler, v.NPC, v.Revision, p.Revision, pol.Revision).Scan(&line)
			if err != nil && err != sql.ErrNoRows {
				return err
			}
			if line != "" {
				d.Text += " " + line
			}
		}
		if s.mail != nil {
			_, err = s.mail.PublishTx(ctx, tx, realmsmail.NoticeInput{RulerID: v.Ruler, EventKey: "npc-" + callKey(v.Ruler, v.NPC+day), Kind: "campaign", Sender: names[v.NPC], Subject: "Word from " + names[v.NPC], Format: doormail.Plain, Body: d.Text, ReceivedAt: at, AllowBBSCopy: false})
			if err != nil {
				return err
			}
		}
		v.LastLetter = day
		v.Pending = ""
		v.History = append(v.History, d)
		if err = saveBond(ctx, tx, s.worldID, v); err != nil {
			return err
		}
	}
	_, err = tx.ExecContext(ctx, "DELETE FROM npc_drafts WHERE world_id=?", s.worldID)
	return err
}

// At most one pending letter per worker tick. Draft outside the calendar
// transaction. Offline replies are always ready, even after a crash.
func (s *store) draftLetter(ctx context.Context) {
	if s.inference == nil || s.inference.endpoint == "" {
		return
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return
	}
	defer tx.Rollback()
	pol, err := s.policy(ctx, tx)
	if err != nil || !pol.Enabled || !pol.Background {
		return
	}
	var raw string
	err = tx.QueryRowContext(ctx, `SELECT bond FROM npc_bonds b WHERE world_id=? AND json_extract(bond,'$.pending') IS NOT NULL
 AND NOT EXISTS(SELECT 1 FROM npc_drafts d WHERE d.world_id=b.world_id AND d.ruler=b.ruler AND d.npc=b.npc)
 ORDER BY ruler,npc LIMIT 1`, s.worldID).Scan(&raw)
	var v world.Relationship
	if err != nil || json.Unmarshal([]byte(raw), &v) != nil {
		return
	}
	all, err := profiles(ctx, tx, s.worldID)
	if err != nil {
		return
	}
	p, err := persona(all, v.NPC)
	if err != nil {
		return
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO npc_drafts VALUES(?,?,?,?,?,?,?)", s.worldID, v.Ruler, v.NPC, v.Revision, p.Revision, pol.Revision, "")
	if err != nil || tx.Commit() != nil {
		return
	}
	d := plan(p, v, v.LastLetter)
	if d.Action != "reply" || p.Engine == "builtin" {
		return
	}
	line, _ := s.generate(ctx, pol, callKey(v.Ruler, "draft/"+v.NPC+"/"+v.LastLetter), illustration(p, v, d.Action, d.Text, v.Pending), inferenceSource{kind: "letter", npc: p.ID})
	if line != "" {
		_, _ = s.db.ExecContext(ctx, "UPDATE npc_drafts SET line=? WHERE world_id=? AND ruler=? AND npc=? AND revision=?", line, s.worldID, v.Ruler, v.NPC, v.Revision)
	}
}
