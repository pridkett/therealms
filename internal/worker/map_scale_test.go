package worker

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/internal/travel"
)

func TestSavedHexesMoveOntoTheLargerMarch(t *testing.T) {
	ctx := context.Background()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "old.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, statement := range []string{
		`CREATE TABLE spots (id TEXT NOT NULL, q INTEGER NOT NULL, r INTEGER NOT NULL, PRIMARY KEY(id, q, r)) STRICT`,
		`CREATE TABLE papers (id TEXT PRIMARY KEY, document BLOB NOT NULL, note TEXT NOT NULL) STRICT`,
		// (1,0) doubles onto (2,0) and (2,0) onto (4,0): the unique key must
		// not trip while rows move.
		`INSERT INTO spots VALUES ('a',1,0),('a',2,0),('a',4,0),('a',0,4),('a',0,2),('a',12,2),('a',-3,5),('a',5,1)`,
		`INSERT INTO papers VALUES ('w', CAST('{"home":{"q":0,"r":4},"route":[{"q":3,"r":0},{"q":4,"r":0},{"q":5,"r":1}],"at_ns":1765281600000000001,"label":"q"}' AS BLOB), '{"q":4,"r":0,"x":1}')`,
		mapScaleMigration,
		townMoveMigration,
	} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := moveWorldHexes(ctx, tx); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	rows, err := db.QueryContext(ctx, `SELECT q, r FROM spots ORDER BY rowid`)
	if err != nil {
		t.Fatal(err)
	}
	var got []travel.Hex
	for rows.Next() {
		var at travel.Hex
		if err := rows.Scan(&at.Q, &at.R); err != nil {
			t.Fatal(err)
		}
		got = append(got, at)
	}
	rows.Close()
	want := []travel.Hex{{Q: 1}, {Q: 2}, frontier.Market, frontier.Stoneford, frontier.Temple,
		{Q: frontier.HubSpacing, R: frontier.HubTempleR}, {Q: -6, R: 10}, {Q: 10, R: 2}}
	if len(got) != len(want) {
		t.Fatalf("rows = %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("row %d moved to %v, want %v (all %v)", i, got[i], want[i], got)
		}
	}
	var document []byte
	var note string
	if err := db.QueryRowContext(ctx, `SELECT document, note FROM papers`).Scan(&document, &note); err != nil {
		t.Fatal(err)
	}
	const wantDocument = `{"at_ns":1765281600000000001,"home":{"q":6,"r":14},"label":"q","route":[{"q":3,"r":0},{"q":18,"r":-4},{"q":10,"r":2}]}`
	if string(document) != wantDocument {
		t.Fatalf("document = %s\nwant       %s", document, wantDocument)
	}
	if note != `{"q":4,"r":0,"x":1}` {
		t.Fatalf("an object that is not a hex changed: %s", note)
	}
	var pending int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE name LIKE '%_pending'`).Scan(&pending); err != nil || pending != 0 {
		t.Fatalf("the migration marker stayed behind: %d, %v", pending, err)
	}
}
