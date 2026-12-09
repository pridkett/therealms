package worker

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
)

// Backup creates a standalone snapshot of a world, including committed WAL data.
// The source worker can stay online while SQLite makes the snapshot.
func Backup(ctx context.Context, database, backup, worldID string) error {
	return copyWorld(ctx, database, backup, worldID, false)
}

// Restore recovers a snapshot into a new database under the worker's writer lock.
func Restore(ctx context.Context, backup, database, worldID string) error {
	return copyWorld(ctx, backup, database, worldID, true)
}

func copyWorld(ctx context.Context, source, destination, worldID string, restoring bool) error {
	if !validID.MatchString(worldID) || source == "" || destination == "" {
		return errors.New("a valid world ID, database path and backup path are required")
	}
	source, err := filepath.Abs(source)
	if err != nil {
		return err
	}
	info, err := os.Stat(source)
	if err != nil {
		return fmt.Errorf("open source world: %w", err)
	}
	if !info.Mode().IsRegular() {
		return errors.New("source world must be a regular file")
	}
	destination, err = storagePath(destination)
	if err != nil {
		return fmt.Errorf("prepare destination: %w", err)
	}
	if restoring {
		lock, err := acquireLock(destination + ".lock")
		if err != nil {
			return fmt.Errorf("acquire restore destination: %w", err)
		}
		defer lock.Close()
	}
	// A leftover journal can change the content SQLite opens, even if the
	// database filename itself is absent. Require a clean destination.
	for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
		path := destination + suffix
		if _, err := os.Lstat(path); err == nil {
			return fmt.Errorf("destination already exists: %s", path)
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}

	db, err := openRecoverySource(source)
	if err != nil {
		return err
	}
	defer db.Close()
	dir := filepath.Dir(destination)
	file, err := os.CreateTemp(dir, ".realms-recovery-*")
	if err != nil {
		return err
	}
	staged := file.Name()
	defer os.Remove(staged)
	if err := file.Close(); err != nil {
		return err
	}
	if _, err := db.ExecContext(ctx, "VACUUM INTO ?", staged); err != nil {
		return fmt.Errorf("snapshot world database: %w", err)
	}
	if err := checkRecoverySnapshot(ctx, staged, worldID); err != nil {
		return fmt.Errorf("verify world snapshot: %w", err)
	}
	if err := syncRecoveryPath(staged); err != nil {
		return fmt.Errorf("sync world snapshot: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// Linking into the final path publishes a complete snapshot while atomically
	// refusing to overwrite another operator's file.
	if err := os.Link(staged, destination); err != nil {
		return fmt.Errorf("publish world snapshot: %w", err)
	}
	if err := syncRecoveryPath(dir); err != nil {
		return fmt.Errorf("snapshot published at %s but syncing its directory failed: %w", destination, err)
	}
	return nil
}

func openRecoverySource(path string) (*sql.DB, error) {
	query := url.Values{"mode": {"ro"}, "_pragma": {"busy_timeout(5000)", "trusted_schema(OFF)"}}
	dsn := url.URL{Scheme: "file", Path: filepath.ToSlash(path), RawQuery: query.Encode()}
	return sql.Open("sqlite", dsn.String())
}

func checkRecoverySnapshot(ctx context.Context, path, worldID string) error {
	db, err := openRecoverySource(path)
	if err != nil {
		return err
	}
	defer db.Close()
	var version int
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version < 1 || version > len(migrations) {
		return fmt.Errorf("unsupported world database schema version %d", version)
	}
	var installedID string
	if err := db.QueryRowContext(ctx, `SELECT id FROM world WHERE installation = 1`).Scan(&installedID); err != nil {
		return err
	}
	if installedID != worldID {
		return fmt.Errorf("%w: database belongs to %q", errWorld, installedID)
	}
	var result string
	if err := db.QueryRowContext(ctx, "PRAGMA quick_check").Scan(&result); err != nil {
		return err
	}
	if result != "ok" {
		return fmt.Errorf("SQLite integrity check failed: %s", result)
	}
	var badTable string
	err = db.QueryRowContext(ctx, `SELECT "table" FROM pragma_foreign_key_check LIMIT 1`).Scan(&badTable)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return fmt.Errorf("world snapshot contains an invalid reference in table %q", badTable)
}

func syncRecoveryPath(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	return file.Sync()
}
