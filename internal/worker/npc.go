package worker

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

const npcMigration = `
 CREATE TABLE npc_names (
 world_id TEXT NOT NULL REFERENCES world(id),
 npc_id TEXT NOT NULL, name TEXT NOT NULL,
 revision INTEGER NOT NULL,
 PRIMARY KEY(world_id,npc_id)
 ) STRICT;`

var errNPCChanged = errors.New("NPC changed. Inspect it again before saving")

func orchardCast(ctx context.Context, tx *sql.Tx, id string, p expedition.OrchardPack) ([]world.OperatorNPC, error) {
	var cast []world.OperatorNPC
	add := func(actor, definition, name, role string, relief bool, post [2]int, quests ...string) {
		c := p.Manifest.Creatures[definition]
		if name == "" {
			name = c.Name
		}
		cast = append(cast, world.OperatorNPC{
			ID: expedition.OrchardNPCID(actor, relief), Name: name, Original: name, Role: role, Faction: c.Faction, Motive: c.Motive,
			Site: world.OrchardSite, SiteName: p.Manifest.Encounters[world.OrchardSite].Name, Hex: expedition.OrchardGrounds,
			Post: expedition.Point{X: post[0], Y: post[1]}, Quests: quests, Revision: p.Manifest.Version + "/0",
		})
	}
	const rescue = "Rescue the pruners"
	const inspect = "Inspect the spillway lining"
	add("orchard-keeper", "orchard-keeper", "", "Gatekeeper", false, p.Layout.Keeper, rescue, inspect)
	for _, relief := range []bool{false, true} {
		names, quest := p.Layout.WorkerNames, rescue
		if relief {
			names, quest = p.Layout.ReliefNames, inspect
		}
		for i, name := range names {
			add(fmt.Sprintf("pruner-%d", i+1), "orchard-pruner", name, "Pruner", relief, p.Layout.Workers[i], quest)
		}
	}
	cast = append(cast, world.OperatorNPC{ID: sawyer, Name: "Sawyer Edda", Original: "Sawyer Edda", Role: "Sawyer", Faction: "Westgate", Motive: "Keep timber moving", Site: "home", SiteName: "Home town", Quests: []string{"Rescue the Westgate crew"}, Revision: p.Manifest.Version + "/0"})
	rows, err := tx.QueryContext(ctx, "SELECT npc_id,name,revision FROM npc_names WHERE world_id=?", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var key, name string
		var revision int64
		if err := rows.Scan(&key, &name, &revision); err != nil {
			return nil, err
		}
		for i := range cast {
			if cast[i].ID == key {
				if name != "" {
					cast[i].Name = name
				}
				cast[i].Revision = fmt.Sprintf("%s/%d", p.Manifest.Version, revision)
			}
		}
	}
	return cast, rows.Err()
}

func activeCast(ctx context.Context, tx *sql.Tx, id string) ([]world.OperatorNPC, error) {
	site, err := readOrchardSite(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	p, err := readOrchardPack(ctx, tx, id, site.activeVersion)
	if err != nil {
		return nil, err
	}
	return orchardCast(ctx, tx, id, p)
}

// Read live positions separately. A realm can have multiple saved visits
// using different versions of the site at the same time.
func (s *store) operatorNPCs(ctx context.Context, q world.NPCQuery) (world.NPCList, error) {
	var out world.NPCList
	if q.WorldID != s.worldID {
		return out, errWorld
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	cast, err := activeCast(ctx, tx, s.worldID)
	if err != nil {
		return out, err
	}
	if q.ID == "" {
		return world.NPCList{NPCs: cast}, tx.Commit()
	}
	for _, npc := range cast {
		if npc.ID != q.ID {
			continue
		}
		rows, err := tx.QueryContext(ctx, `SELECT ruler_id,state FROM orchard_encounters WHERE world_id=? AND json_extract(CAST(state AS TEXT),'$.result') IS NULL ORDER BY ruler_id`, s.worldID)
		if err != nil {
			return out, err
		}
		defer rows.Close()
		for rows.Next() {
			var ruler string
			var raw []byte
			var state expedition.State
			if err := rows.Scan(&ruler, &raw); err != nil {
				return out, err
			}
			if err := json.Unmarshal(raw, &state); err != nil {
				return out, err
			}
			for _, a := range state.Actors {
				if !a.Escaped && expedition.OrchardNPCID(a.ID, state.ReliefCrew) == npc.ID {
					npc.Instances = append(npc.Instances, world.NPCPost{RulerID: ruler, Name: a.Name, At: a.At, PackVersion: state.PackVersion})
				}
			}
		}
		if err := rows.Err(); err != nil {
			return out, err
		}
		return world.NPCList{NPCs: []world.OperatorNPC{npc}}, tx.Commit()
	}
	return out, errInput
}

func (s *store) editNPC(ctx context.Context, q world.NPCEdit) (world.OperatorNPC, error) {
	var out world.OperatorNPC
	if q.WorldID != s.worldID {
		return out, errWorld
	}
	if strings.TrimSpace(q.Name) != q.Name || utf8.RuneCountInString(q.Name) > world.MaxOperatorHeroName ||
		strings.IndexFunc(q.Name, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 {
		return out, errInput
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	cast, err := activeCast(ctx, tx, s.worldID)
	if err != nil {
		return out, err
	}
	for _, npc := range cast {
		if npc.ID != q.ID {
			continue
		}
		if npc.Revision != q.Revision {
			return out, errNPCChanged
		}
		var rev int64
		err = tx.QueryRowContext(ctx, `INSERT INTO npc_names VALUES (?,?,?,1) ON CONFLICT(world_id,npc_id)
 DO UPDATE SET name=excluded.name,revision=revision+1 RETURNING revision`, s.worldID, q.ID, q.Name).Scan(&rev)
		if err != nil {
			return out, err
		}
		npc.Name = q.Name
		if npc.Name == "" {
			npc.Name = npc.Original
		}
		version, _, _ := strings.Cut(npc.Revision, "/")
		npc.Revision = fmt.Sprintf("%s/%d", version, rev)
		return npc, tx.Commit()
	}
	return out, errInput
}
