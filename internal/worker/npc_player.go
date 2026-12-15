package worker

import (
	"context"
	"database/sql"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

const npcJournalMigration = `
 CREATE TABLE npc_contacts (
 world_id TEXT NOT NULL,ruler_id TEXT NOT NULL,npc_id TEXT NOT NULL,
 name TEXT NOT NULL,board_day TEXT NOT NULL,
 PRIMARY KEY(world_id,ruler_id,npc_id),
 FOREIGN KEY(world_id,ruler_id) REFERENCES rulers(world_id,ruler_id)
 ) STRICT;
 CREATE TABLE npc_journal (
 world_id TEXT NOT NULL,ruler_id TEXT NOT NULL,npc_id TEXT NOT NULL,
 revision INTEGER NOT NULL,board_day TEXT NOT NULL,topic TEXT NOT NULL,reply TEXT NOT NULL,
 PRIMARY KEY(world_id,ruler_id,revision),
 FOREIGN KEY(world_id,ruler_id,npc_id) REFERENCES npc_contacts(world_id,ruler_id,npc_id)
 ) STRICT;`

// Store what the ruler saw, including the name from the pinned encounter.
// Subsequent admin edits must not disclose a name to absent rulers.
func rememberOrchardCast(ctx context.Context, tx *sql.Tx, scope world.Scope, state expedition.State) error {
	for _, a := range state.VisibleActors() {
		id := expedition.OrchardNPCID(a.ID, state.ReliefCrew)
		if id == "" || a.Escaped {
			continue
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO npc_contacts VALUES(?,?,?,?,?)
 ON CONFLICT(world_id,ruler_id,npc_id) DO UPDATE SET name=excluded.name,board_day=excluded.board_day`,
			scope.WorldID, scope.RulerID, id, a.Name, scope.BoardDay)
		if err != nil {
			return err
		}
	}
	return nil
}

func recordQuestions(ctx context.Context, tx *sql.Tx, scope world.Scope, current savedOrchard, events []expedition.Event) error {
	for _, event := range events {
		if event.Kind != string(expedition.AskCrew) && event.Kind != string(expedition.AskCrossing) {
			continue
		}
		// Visits already in progress at the time of the migration have no contacts.
		if err := rememberOrchardCast(ctx, tx, scope, current.state); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO npc_journal VALUES(?,?,?,?,?,?,?)`, scope.WorldID, scope.RulerID,
			expedition.OrchardNPCID(event.Actor, current.state.ReliefCrew), current.revision, scope.BoardDay, event.Kind, event.Text)
		if err != nil {
			return err
		}
	}
	return nil
}

type knownNPC struct {
	ID       string `json:"npc_id"`
	Name     string `json:"name"`
	LastSeen string `json:"last_seen_day"`
	Site     string `json:"site"`
}
type npcContacts struct {
	NPCs []knownNPC `json:"npcs"`
}

func (s *store) knownNPCs(ctx context.Context, scope world.Scope) (npcContacts, error) {
	out := npcContacts{NPCs: []knownNPC{}}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	if err := s.resolveSession(ctx, tx, &scope, true); err != nil {
		return out, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT npc_id,name,board_day FROM npc_contacts WHERE world_id=? AND ruler_id=? ORDER BY npc_id`, scope.WorldID, scope.RulerID)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		n := knownNPC{Site: world.OrchardSite}
		if err := rows.Scan(&n.ID, &n.Name, &n.LastSeen); err != nil {
			return out, err
		}
		if n.ID == sawyer {
			n.Site = "home"
		}
		out.NPCs = append(out.NPCs, n)
	}
	if err := rows.Err(); err != nil {
		return out, err
	}
	return out, tx.Commit()
}

type npcJournalEntry struct {
	ID       string `json:"npc_id"`
	Revision int64  `json:"revision"`
	BoardDay string `json:"board_day"`
	Topic    string `json:"topic"`
	Reply    string `json:"reply"`
}
type npcJournal struct {
	Entries []npcJournalEntry `json:"entries"`
	Next    int64             `json:"next_cursor"`
	More    bool              `json:"more"`
}

func (s *store) npcJournal(ctx context.Context, scope world.Scope, after int64) (npcJournal, error) {
	out := npcJournal{Entries: []npcJournalEntry{}, Next: after}
	if after < 0 {
		return out, errInput
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	if err := s.resolveSession(ctx, tx, &scope, true); err != nil {
		return out, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT npc_id,revision,board_day,topic,reply FROM npc_journal
 WHERE world_id=? AND ruler_id=? AND revision>? ORDER BY revision LIMIT 26`, scope.WorldID, scope.RulerID, after)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		if len(out.Entries) == 25 {
			out.More = true
			break
		}
		var e npcJournalEntry
		if err := rows.Scan(&e.ID, &e.Revision, &e.BoardDay, &e.Topic, &e.Reply); err != nil {
			return out, err
		}
		out.Entries = append(out.Entries, e)
		out.Next = e.Revision
	}
	if err := rows.Err(); err != nil {
		return out, err
	}
	return out, tx.Commit()
}

type npcView struct {
	knownNPC
	Revision int64                `json:"scene_revision,omitempty"`
	FigureID string               `json:"figure_id,omitempty"`
	Actions  []expedition.Command `json:"actions,omitempty"`
}

func (s *store) registerNPCTools(server *doormcp.Server) {
	s.registerPeople(server)
	doormcp.AddTool(server, "list_known_npcs", "List people this ruler has met, with their last observed names.", false,
		func(ctx context.Context, c doormcp.Caller, in mcpSessionInput) (npcContacts, error) {
			out, err := s.knownNPCs(ctx, mcpScope(c, in.Session))
			return out, mcpGameError(err)
		})
	doormcp.AddTool(server, "inspect_npc", "Inspect a known contact. Send available questions to act with the site and scene revision.", false,
		func(ctx context.Context, c doormcp.Caller, in struct {
			mcpSessionInput
			ID string `json:"npc_id"`
		}) (npcView, error) {
			scope := mcpScope(c, in.Session)
			contacts, err := s.knownNPCs(ctx, scope)
			if err != nil {
				return npcView{}, mcpGameError(err)
			}
			for _, n := range contacts.NPCs {
				if n.ID != in.ID {
					continue
				}
				v := npcView{knownNPC: n}
				scene, err := s.orchard(ctx, scope)
				if err != nil {
					return npcView{}, mcpExpeditionError(err)
				}
				if scene.Result == nil {
					for _, a := range scene.Actors {
						if a.Escaped || expedition.OrchardNPCID(a.ID, scene.ReliefCrew) != n.ID {
							continue
						}
						v.Revision, v.FigureID = scene.Revision, a.ID
						for _, order := range scene.Actions {
							if order.Target == a.ID && (order.Kind == expedition.AskCrew || order.Kind == expedition.AskCrossing) {
								v.Actions = append(v.Actions, order)
							}
						}
					}
				}
				return v, nil
			}
			return npcView{}, doormcp.Refuse("That contact is unknown to this ruler.")
		})
	doormcp.AddTool(server, "get_social_journal", "Read this ruler's Orchard conversations. Continue with next_cursor while more is true.", false,
		func(ctx context.Context, c doormcp.Caller, in struct {
			mcpSessionInput
			After int64 `json:"after_cursor,omitempty"`
		}) (npcJournal, error) {
			out, err := s.npcJournal(ctx, mcpScope(c, in.Session), in.After)
			return out, mcpGameError(err)
		})
}
