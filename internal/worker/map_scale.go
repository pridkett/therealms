package worker

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/internal/travel"
)

// Saved worlds hold hexes in integer q and r columns and inside JSON
// documents. When the map's grid or its fixed towns move, a marker migration
// in the SQL list asks moveWorldHexes to carry every saved hex across in Go.
type hexMove struct {
	marker string
	move   func(travel.Hex) travel.Hex
}

var hexMoves = []hexMove{
	{"map_scale_pending", rescaledHex},
	{"town_move_pending", movedTownHex},
}

// The March map was drawn again at twice the scale (region map revision 3):
// every hex became two, and the towns around Westgate moved further apart.
const mapScaleMigration = `CREATE TABLE map_scale_pending (done INTEGER NOT NULL) STRICT;
	INSERT INTO map_scale_pending VALUES (0);`

// The March grew into a wide atlas (region map revision 4) and the towns
// moved twice as far apart again.
const townMoveMigration = `CREATE TABLE town_move_pending (done INTEGER NOT NULL) STRICT;
	INSERT INTO town_move_pending VALUES (0);`

// rescaledHex maps a hex from the revision 2 grid to the revision 3 grid.
// Westgate's own grounds (the causeway, river bend, meadow, reedbank and pump
// house) keep their hexes, the three towns near Westgate have new places of
// their own, and every other hex doubles. Each kept or moved hex has an odd
// coordinate or is the image of a kept hex, so no doubled hex lands on one.
func rescaledHex(old travel.Hex) travel.Hex {
	if _, grounds := travel.At(old); grounds {
		return old
	}
	switch old {
	case travel.Hex{Q: 4}:
		return travel.Hex{Q: 9, R: -1} // Old March Market in revision 3
	case travel.Hex{R: 2}:
		return travel.Hex{Q: -5, R: 9} // Lantern Abbey in revision 3
	case travel.Hex{R: 4}:
		return travel.Hex{Q: 3, R: 7} // Stoneford Rise in revision 3
	}
	return travel.Hex{Q: 2 * old.Q, R: 2 * old.R}
}

// movedTownHex maps a hex from revision 3 to revision 4. The grid is the
// same; only the fixed towns and the road hubs move. A hub stood every 24
// hexes with its temple four hexes south; now every 48, temple six north.
func movedTownHex(old travel.Hex) travel.Hex {
	switch old {
	case travel.Hex{Q: 9, R: -1}:
		return frontier.Market
	case travel.Hex{Q: -5, R: 9}:
		return frontier.Temple
	case travel.Hex{Q: 3, R: 7}:
		return frontier.Stoneford
	}
	if old.Q >= 24 && old.Q%24 == 0 {
		switch old.R {
		case 0:
			return travel.Hex{Q: 2 * old.Q}
		case 4:
			return travel.Hex{Q: 2 * old.Q, R: frontier.HubTempleR}
		}
	}
	return old
}

func moveWorldHexes(ctx context.Context, tx *sql.Tx) error {
	for _, m := range hexMoves {
		var pending int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?`, m.marker).Scan(&pending); err != nil {
			return err
		}
		if pending == 0 {
			continue
		}
		tables, err := worldTables(ctx, tx)
		if err != nil {
			return err
		}
		for _, table := range tables {
			if err := moveTableHexes(ctx, tx, table, m.move); err != nil {
				return fmt.Errorf("move hexes in %s: %w", table.name, err)
			}
		}
		if _, err := tx.ExecContext(ctx, `DROP TABLE `+m.marker); err != nil {
			return err
		}
	}
	return nil
}

type worldTable struct {
	name      string
	hexColumn bool     // has integer q and r columns
	documents []string // TEXT, BLOB or ANY columns that may hold JSON
}

func worldTables(ctx context.Context, tx *sql.Tx) ([]worldTable, error) {
	rows, err := tx.QueryContext(ctx, `SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' AND name NOT LIKE '%_pending' ORDER BY name`)
	if err != nil {
		return nil, err
	}
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			rows.Close()
			return nil, err
		}
		names = append(names, name)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var tables []worldTable
	for _, name := range names {
		columns, err := tx.QueryContext(ctx, `SELECT name, type FROM pragma_table_info(?)`, name)
		if err != nil {
			return nil, err
		}
		table, q, r := worldTable{name: name}, false, false
		for columns.Next() {
			var column, kind string
			if err := columns.Scan(&column, &kind); err != nil {
				columns.Close()
				return nil, err
			}
			switch kind = strings.ToUpper(kind); {
			case column == "q" && kind == "INTEGER":
				q = true
			case column == "r" && kind == "INTEGER":
				r = true
			case kind == "TEXT" || kind == "BLOB" || kind == "ANY" || kind == "":
				table.documents = append(table.documents, column)
			}
		}
		columns.Close()
		table.hexColumn = q && r
		if table.hexColumn || len(table.documents) > 0 {
			tables = append(tables, table)
		}
	}
	return tables, nil
}

func moveTableHexes(ctx context.Context, tx *sql.Tx, table worldTable, move func(travel.Hex) travel.Hex) error {
	name := `"` + table.name + `"`
	if table.hexColumn {
		type change struct {
			rowid int64
			to    travel.Hex
		}
		rows, err := tx.QueryContext(ctx, `SELECT rowid, q, r FROM `+name)
		if err != nil {
			return err
		}
		var changes []change
		for rows.Next() {
			var rowid int64
			var at travel.Hex
			if err := rows.Scan(&rowid, &at.Q, &at.R); err != nil {
				rows.Close()
				return err
			}
			if to := move(at); to != at {
				changes = append(changes, change{rowid, to})
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		// Move the changing rows out of the way first so that no new hex
		// collides with an old one still waiting under a unique key.
		const away = 1 << 40
		for _, c := range changes {
			if _, err := tx.ExecContext(ctx, `UPDATE `+name+` SET q = q + ? WHERE rowid = ?`, away, c.rowid); err != nil {
				return err
			}
		}
		// A row already standing on a town's new hex gives way to the town's.
		for _, c := range changes {
			if _, err := tx.ExecContext(ctx, `UPDATE OR REPLACE `+name+` SET q = ?, r = ? WHERE rowid = ?`, c.to.Q, c.to.R, c.rowid); err != nil {
				return err
			}
		}
	}
	for _, column := range table.documents {
		if err := moveDocumentHexes(ctx, tx, name, `"`+column+`"`, move); err != nil {
			return err
		}
	}
	return nil
}

func moveDocumentHexes(ctx context.Context, tx *sql.Tx, table, column string, move func(travel.Hex) travel.Hex) error {
	rows, err := tx.QueryContext(ctx, `SELECT rowid, `+column+` FROM `+table+` WHERE CAST(`+column+` AS TEXT) LIKE '%"q":%'`)
	if err != nil {
		if strings.Contains(err.Error(), "no such column: rowid") {
			return nil
		}
		return err
	}
	type change struct {
		rowid int64
		value any
	}
	var changes []change
	for rows.Next() {
		var rowid int64
		var value any
		if err := rows.Scan(&rowid, &value); err != nil {
			rows.Close()
			return err
		}
		var raw []byte
		switch v := value.(type) {
		case string:
			raw = []byte(v)
		case []byte:
			raw = v
		default:
			continue
		}
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.UseNumber()
		var document any
		if decoder.Decode(&document) != nil {
			continue
		}
		document, changed := moveJSONHexes(document, move)
		if !changed {
			continue
		}
		out, err := json.Marshal(document)
		if err != nil {
			rows.Close()
			return err
		}
		if _, isText := value.(string); isText {
			changes = append(changes, change{rowid, string(out)})
		} else {
			changes = append(changes, change{rowid, out})
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, c := range changes {
		if _, err := tx.ExecContext(ctx, `UPDATE `+table+` SET `+column+` = ? WHERE rowid = ?`, c.value, c.rowid); err != nil {
			return err
		}
	}
	return nil
}

// moveJSONHexes rewrites every {"q": int, "r": int} object in a decoded
// document that the move changes. Hexes are only ever written as an object
// with exactly those two keys.
func moveJSONHexes(value any, move func(travel.Hex) travel.Hex) (any, bool) {
	switch v := value.(type) {
	case map[string]any:
		if len(v) == 2 {
			q, qok := jsonInt(v["q"])
			r, rok := jsonInt(v["r"])
			if qok && rok {
				from := travel.Hex{Q: q, R: r}
				to := move(from)
				return map[string]any{"q": to.Q, "r": to.R}, to != from
			}
		}
		changed := false
		for key, inner := range v {
			if next, ok := moveJSONHexes(inner, move); ok {
				v[key], changed = next, true
			}
		}
		return v, changed
	case []any:
		changed := false
		for i, inner := range v {
			if next, ok := moveJSONHexes(inner, move); ok {
				v[i], changed = next, true
			}
		}
		return v, changed
	}
	return value, false
}

func jsonInt(value any) (int, bool) {
	number, ok := value.(json.Number)
	if !ok {
		return 0, false
	}
	n, err := number.Int64()
	return int(n), err == nil
}
