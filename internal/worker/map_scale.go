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

// The March map was drawn again at twice the scale (region map revision 3):
// every hex became two, and the towns around Westgate moved further apart.
// This migration carries saved worlds onto the new grid. It is a marker in
// the SQL list; rescaleWorldHexes does the work in Go because hexes also live
// inside JSON documents.
const mapScaleMigration = `CREATE TABLE map_scale_pending (done INTEGER NOT NULL) STRICT;
	INSERT INTO map_scale_pending VALUES (0);`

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
		return frontier.Market
	case travel.Hex{R: 2}:
		return frontier.Temple
	case travel.Hex{R: 4}:
		return frontier.Stoneford
	}
	return travel.Hex{Q: 2 * old.Q, R: 2 * old.R}
}

func keptOrMovedHexes() []travel.Hex {
	out := []travel.Hex{{Q: 4}, {R: 2}, {R: 4}}
	for _, landmark := range travel.Nearby() {
		out = append(out, landmark.At)
	}
	return out
}

func rescaleWorldHexes(ctx context.Context, tx *sql.Tx) error {
	var pending int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='map_scale_pending'`).Scan(&pending); err != nil || pending == 0 {
		return err
	}
	tables, err := worldTables(ctx, tx)
	if err != nil {
		return err
	}
	for _, table := range tables {
		if err := rescaleTable(ctx, tx, table); err != nil {
			return fmt.Errorf("rescale hexes in %s: %w", table.name, err)
		}
	}
	_, err = tx.ExecContext(ctx, `DROP TABLE map_scale_pending`)
	return err
}

type worldTable struct {
	name      string
	hexColumn bool     // has integer q and r columns
	documents []string // TEXT, BLOB or ANY columns that may hold JSON
}

func worldTables(ctx context.Context, tx *sql.Tx) ([]worldTable, error) {
	rows, err := tx.QueryContext(ctx, `SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' AND name <> 'map_scale_pending' ORDER BY name`)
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

func rescaleTable(ctx context.Context, tx *sql.Tx, table worldTable) error {
	name := `"` + table.name + `"`
	if table.hexColumn {
		// Move every row out of the way first so that no new hex collides with
		// an old one still waiting under a unique key.
		const away = 1 << 40
		if _, err := tx.ExecContext(ctx, `UPDATE `+name+` SET q = q + ?`, away); err != nil {
			return err
		}
		// SQLite evaluates every SET expression against the old row, so q and
		// r can both be decided from the original pair.
		qCase, rCase := "CASE", "CASE"
		for _, old := range keptOrMovedHexes() {
			to := rescaledHex(old)
			qCase += fmt.Sprintf(" WHEN q-%d=%d AND r=%d THEN %d", away, old.Q, old.R, to.Q)
			rCase += fmt.Sprintf(" WHEN q-%d=%d AND r=%d THEN %d", away, old.Q, old.R, to.R)
		}
		qCase += fmt.Sprintf(" ELSE 2*(q-%d) END", away)
		rCase += " ELSE 2*r END"
		if _, err := tx.ExecContext(ctx, `UPDATE `+name+` SET q = `+qCase+`, r = `+rCase+` WHERE q >= ?`, away/2); err != nil {
			return err
		}
	}
	for _, column := range table.documents {
		if err := rescaleDocuments(ctx, tx, name, `"`+column+`"`); err != nil {
			return err
		}
	}
	return nil
}

func rescaleDocuments(ctx context.Context, tx *sql.Tx, table, column string) error {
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
		document, changed := rescaleJSON(document)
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

// rescaleJSON rewrites every {"q": int, "r": int} object in a decoded
// document. Hexes are only ever written as an object with exactly those two
// keys.
func rescaleJSON(value any) (any, bool) {
	switch v := value.(type) {
	case map[string]any:
		if len(v) == 2 {
			q, qok := jsonInt(v["q"])
			r, rok := jsonInt(v["r"])
			if qok && rok {
				to := rescaledHex(travel.Hex{Q: q, R: r})
				return map[string]any{"q": to.Q, "r": to.R}, true
			}
		}
		changed := false
		for key, inner := range v {
			if next, ok := rescaleJSON(inner); ok {
				v[key], changed = next, true
			}
		}
		return v, changed
	case []any:
		changed := false
		for i, inner := range v {
			if next, ok := rescaleJSON(inner); ok {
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
