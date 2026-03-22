package dbmigrate

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// RunMigrations ensures the schema_migrations ledger exists and applies all pending .up.sql files.
func RunMigrations(db *sql.DB, migrationsDir string) error {
	// 1. Ensure migrations ledger exists
	_, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS schema_migrations (
			filename TEXT PRIMARY KEY,
			checksum TEXT NOT NULL,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)
	`)
	if err != nil {
		return fmt.Errorf("failed creating schema_migrations table: %w", err)
	}

	// 2. Read and sort all `.up.sql` files
	entries, err := os.ReadDir(migrationsDir)
	if err != nil {
		return fmt.Errorf("failed reading migrations directory %s: %w", migrationsDir, err)
	}

	var upFiles []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".up.sql") {
			upFiles = append(upFiles, e.Name())
		}
	}
	sort.Strings(upFiles)

	// 3. Process each migration
	for _, filename := range upFiles {
		err := processMigration(db, migrationsDir, filename)
		if err != nil {
			return err
		}
	}

	return nil
}

func processMigration(db *sql.DB, dir, filename string) error {
	path := filepath.Join(dir, filename)
	content, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("failed reading migration %s: %w", filename, err)
	}

	checksum := computeChecksum(content)

	// Check ledger
	var recordedChecksum string
	err = db.QueryRow("SELECT checksum FROM schema_migrations WHERE filename = $1", filename).Scan(&recordedChecksum)
	
	if err == sql.ErrNoRows {
		// Needs to be applied
		return applyMigration(db, filename, content, checksum)
	} else if err != nil {
		return fmt.Errorf("failed querying migrations ledger for %s: %w", filename, err)
	}

	// Already applied - verify checksum
	if recordedChecksum != checksum {
		return fmt.Errorf("checksum mismatch for migration %s: recorded %s, file has %s", filename, recordedChecksum, checksum)
	}

	// Already applied and checksum matches
	return nil
}

func applyMigration(db *sql.DB, filename string, content []byte, checksum string) error {
	slog.Info("Applying migration", "file", filename)

	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("begin tx for %s: %w", filename, err)
	}
	defer tx.Rollback()

	if _, err := tx.Exec(string(content)); err != nil {
		return fmt.Errorf("executing migration %s: %w", filename, err)
	}

	if _, err := tx.Exec("INSERT INTO schema_migrations (filename, checksum) VALUES ($1, $2)", filename, checksum); err != nil {
		return fmt.Errorf("recording migration %s: %w", filename, err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit tx for %s: %w", filename, err)
	}

	return nil
}

func computeChecksum(data []byte) string {
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:])
}
