package database

import (
	"bytes"
	"encoding/gob"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/tailscale/squibble"

	"github.com/juanfont/juango/database/sqliteconfig"
	"github.com/juanfont/juango/types"
)

const (
	schemaV1 = `CREATE TABLE IF NOT EXISTS items (id INTEGER PRIMARY KEY, name TEXT NOT NULL);`
	schemaV2 = `CREATE TABLE IF NOT EXISTS items (id INTEGER PRIMARY KEY, name TEXT NOT NULL, note TEXT NOT NULL DEFAULT '');`
)

// v1ToV2 is the rule that takes a database at schemaV1 to schemaV2.
func v1ToV2(t *testing.T) squibble.UpdateRule {
	t.Helper()
	source, err := squibble.SQLDigest(schemaV1)
	if err != nil {
		t.Fatal(err)
	}
	target, err := squibble.SQLDigest(schemaV2)
	if err != nil {
		t.Fatal(err)
	}
	return squibble.UpdateRule{
		Source: source,
		Target: target,
		Apply:  squibble.Exec(`ALTER TABLE items ADD COLUMN note TEXT NOT NULL DEFAULT ''`),
	}
}

// seedV1 creates a database at schemaV1 holding one row, and closes it.
func seedV1(t *testing.T, path string) {
	t.Helper()
	db, err := New(path, schemaV1)
	if err != nil {
		t.Fatalf("creating the database at v1: %v", err)
	}
	if _, err := db.DB().Exec(`INSERT INTO items (id, name) VALUES (1, 'kept')`); err != nil {
		t.Fatalf("seeding: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
}

// checkMigrated checks the row from v1 is still there and reads through the v2 column.
func checkMigrated(t *testing.T, db *Database) {
	t.Helper()
	var name, note string
	if err := db.DB().QueryRow(`SELECT name, note FROM items WHERE id = 1`).Scan(&name, &note); err != nil {
		t.Fatalf("reading the migrated row: %v", err)
	}
	if name != "kept" || note != "" {
		t.Errorf("migrated row = (%q, %q), want (\"kept\", \"\")", name, note)
	}
}

// A database that holds data cannot be recreated when the schema changes: an update
// rule says how to get from the schema it has to the current one. Without one the
// database is refused, and with one it is migrated in place.
func TestNewAppliesUpdateRules(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.db")
	seedV1(t, path)

	if db, err := New(path, schemaV2); err == nil {
		db.Close()
		t.Fatal("a schema change with no update rule was accepted")
	} else if !errors.Is(err, ErrApplySchema) {
		t.Fatalf("error = %v, want ErrApplySchema", err)
	}

	db, err := New(path, schemaV2, v1ToV2(t))
	if err != nil {
		t.Fatalf("opening with the update rule: %v", err)
	}
	defer db.Close()
	checkMigrated(t, db)
}

// Once applied, a rule is history: the same call opens the migrated database again.
func TestNewWithAppliedUpdateRuleOpensAgain(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.db")
	seedV1(t, path)

	for i := range 2 {
		db, err := New(path, schemaV2, v1ToV2(t))
		if err != nil {
			t.Fatalf("open %d with the update rule: %v", i+1, err)
		}
		checkMigrated(t, db)
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestNewWithConfigAppliesUpdateRules(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.db")
	seedV1(t, path)

	db, err := NewWithConfig(sqliteconfig.Default(path), schemaV2, v1ToV2(t))
	if err != nil {
		t.Fatalf("opening with the update rule: %v", err)
	}
	defer db.Close()
	checkMigrated(t, db)
}

// Session values are gob-encoded behind an interface, so each concrete type stored in
// one has to be registered. The nullable types are registered next to the
// database/sql ones they replaced.
func TestNullableTypesCanBeStoredInASession(t *testing.T) {
	registerGobTypes()

	values := map[interface{}]interface{}{
		"link":    types.NewNullString("/items/7"),
		"read_at": types.NewNullTime(time.Date(2026, 11, 24, 0, 0, 0, 0, time.UTC)),
	}
	if err := gob.NewEncoder(&bytes.Buffer{}).Encode(values); err != nil {
		t.Fatalf("encoding session values: %v", err)
	}
}
