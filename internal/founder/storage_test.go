package founder

import (
	"database/sql"
	"errors"
	"net/url"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	_ "modernc.org/sqlite"
)

func TestSaveAndReopenFoundingInPartyOrder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "world.sqlite")
	ctx := t.Context()
	key := Key{"test-world", "founder"}
	db := openTestWorld(t, path)
	if _, err := db.ExecContext(ctx, `
		CREATE TABLE rulers (world_id TEXT, ruler_id TEXT, PRIMARY KEY (world_id, ruler_id));
		INSERT INTO rulers VALUES ('test-world', 'founder'), ('test-world', 'neighbor'), ('other-world', 'founder');
		`+Migration); err != nil {
		t.Fatal(err)
	}

	initial := load(t, db, key)
	town := apply(t, initial, Command{Kind: ChooseTown, TownID: "westgate-ford"})
	town = save(t, db, key, town)
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db = openTestWorld(t, path)
	reopened := load(t, db, key)
	if !reflect.DeepEqual(reopened, town) || reopened.Purse != FoundingPurse ||
		len(reopened.Heroes) != 0 || reopened.Town.Stores[0].Item != "stone" {
		t.Fatalf("reopen after town selection = %+v", reopened)
	}
	retry := apply(t, reopened, Command{Kind: ChooseTown, TownID: town.Town.ID})
	if !reflect.DeepEqual(reopened, retry) {
		t.Fatal("retrying town selection recreated starting assets")
	}
	rejected(t, reopened, Command{Kind: ChooseTown, TownID: "stoneford-rise"}, ErrInvalid)

	state := apply(t, reopened, Command{Kind: BeginHero, Class: Fighter})
	state = apply(t, state, Command{Kind: SaveHero})
	state = apply(t, state, Command{Kind: BeginHero, Class: Wizard})
	custom := *state.Pending
	custom.Name = "Iona"
	custom.Appearance = Appearance{Face: "round", Scar: true, FacialHair: "moustache", HairColor: "blue", Palette: "slate", Seed: 31}
	state = apply(t, state, Command{Kind: UpdateDraft, Draft: &custom})
	state = save(t, db, key, state)
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db = openTestWorld(t, path)
	next := load(t, db, key)
	if !reflect.DeepEqual(next, state) || next.Pending == nil || next.Pending.Name != custom.Name {
		t.Fatalf("reopen while editing second hero = %+v", next)
	}
	next = apply(t, next, Command{Kind: SaveHero})
	savedOrder := heroIDs(next)
	slices.Reverse(savedOrder)
	next = apply(t, next, Command{Kind: Reorder, Order: savedOrder})
	next = apply(t, next, Command{Kind: Confirm})
	next = save(t, db, key, next)
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db = openTestWorld(t, path)
	got := load(t, db, key)
	if !reflect.DeepEqual(got, next) || !slices.Equal(heroIDs(got), savedOrder) ||
		!got.Confirmed || got.Heroes[0].Prepared[0].Remaining != 1 {
		t.Fatalf("confirmed company after reopen = %+v", got)
	}
	for _, other := range []Key{{"test-world", "neighbor"}, {"other-world", "founder"}} {
		if unrelated := load(t, db, other); unrelated.Revision != 0 || len(unrelated.Heroes) != 0 {
			t.Fatalf("ruler state leaked across storage scope: %+v", unrelated)
		}
	}
}

func TestSaveRejectsStaleRevisionAndFollowsTransaction(t *testing.T) {
	ctx := t.Context()
	key := Key{"west", "ruler"}
	db := openTestWorld(t, filepath.Join(t.TempDir(), "world.sqlite"))
	if _, err := db.ExecContext(ctx, `
		CREATE TABLE rulers (world_id TEXT, ruler_id TEXT, PRIMARY KEY (world_id, ruler_id));
		INSERT INTO rulers VALUES ('west', 'ruler');
		`+Migration); err != nil {
		t.Fatal(err)
	}
	initial := apply(t, State{}, Command{Kind: ChooseTown, TownID: "stoneford-rise"})
	revisionOne := save(t, db, key, initial)
	updated := apply(t, revisionOne, Command{Kind: BeginHero, Class: Ranger})
	revisionTwo := save(t, db, key, updated)

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := Save(ctx, tx, key, initial); !errors.Is(err, ErrRevision) {
		t.Fatalf("stale insert: %v", err)
	}
	if _, err := Save(ctx, tx, key, revisionOne); !errors.Is(err, ErrRevision) {
		t.Fatalf("stale update: %v", err)
	}
	uncommitted := apply(t, revisionTwo, Command{Kind: SaveHero})
	if _, err := Save(ctx, tx, key, uncommitted); err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if got := load(t, db, key); !reflect.DeepEqual(got, revisionTwo) {
		t.Fatalf("rollback left a published roster: %+v", got)
	}
}

func openTestWorld(t *testing.T, path string) *sql.DB {
	t.Helper()
	query := url.Values{"_pragma": {"foreign_keys(ON)"}}
	dsn := url.URL{Scheme: "file", Path: filepath.ToSlash(path), RawQuery: query.Encode()}
	db, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func load(t *testing.T, db *sql.DB, key Key) State {
	t.Helper()
	tx, err := db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	state, err := Load(t.Context(), tx, key)
	if err != nil {
		t.Fatal(err)
	}
	return state
}

func save(t *testing.T, db *sql.DB, key Key, state State) State {
	t.Helper()
	ctx := t.Context()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	next, err := Save(ctx, tx, key, state)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	return next
}
