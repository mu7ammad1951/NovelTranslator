package dbmigrate

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mu7ammad1951/NovelTranslator/internal/api/testutil"
)

func TestRunMigrations_Idempotent(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	// Clear out the tables testutil creates because we want to test dbmigrate directly
	_, err := db.Exec(`
		DROP TABLE IF EXISTS translation_sweep_flags CASCADE;
		DROP TABLE IF EXISTS chunks CASCADE;
		DROP TABLE IF EXISTS chapters CASCADE;
		DROP TABLE IF EXISTS glossary_terms CASCADE;
		DROP TABLE IF EXISTS novels CASCADE;
		DROP TABLE IF EXISTS schema_migrations CASCADE;
		DROP TABLE IF EXISTS users CASCADE;
	`)
	if err != nil {
		t.Fatalf("failed to drops tables: %v", err)
	}

	migrationsDir := "../../db/migrations"
	
	// First run
	err = RunMigrations(db, migrationsDir)
	if err != nil {
		t.Fatalf("first RunMigrations failed: %v", err)
	}

	var count int
	err = db.QueryRow("SELECT COUNT(*) FROM schema_migrations").Scan(&count)
	if err != nil {
		t.Fatalf("failed counting migrations: %v", err)
	}

	entries, _ := os.ReadDir(migrationsDir)
	expectedCount := 0
	for _, e := range entries {
		if !e.IsDir() && filepath.Ext(e.Name()) == ".sql" && len(e.Name()) > 7 && e.Name()[len(e.Name())-7:] == ".up.sql" {
			expectedCount++
		}
	}

	if count != expectedCount {
		t.Errorf("expected %d migrations applied, got %d", expectedCount, count)
	}

	// Verify chapter_number type
	var dataType string
	err = db.QueryRow(`
		SELECT data_type 
		FROM information_schema.columns 
		WHERE table_name = 'chapters' AND column_name = 'chapter_number'
	`).Scan(&dataType)
	if err != nil {
		t.Fatalf("failed querying column type: %v", err)
	}

	if dataType != "numeric" { // Postgres reports NUMERIC as "numeric"
		t.Errorf("expected chapter_number to be numeric, got %s", dataType)
	}

	// Second run (should be completely a no-op / skip all)
	err = RunMigrations(db, migrationsDir)
	if err != nil {
		t.Fatalf("second run failed: %v", err)
	}

	// Ensure no new ones ran.
	var newCount int
	db.QueryRow("SELECT COUNT(*) FROM schema_migrations").Scan(&newCount)
	if newCount != count {
		t.Errorf("expected %d migrations on second run, got %d", count, newCount)
	}
}

func TestRunMigrations_ChecksumMismatch(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	// Clear out tables
	_, err := db.Exec(`
		DROP TABLE IF EXISTS translation_sweep_flags CASCADE;
		DROP TABLE IF EXISTS chunks CASCADE;
		DROP TABLE IF EXISTS chapters CASCADE;
		DROP TABLE IF EXISTS glossary_terms CASCADE;
		DROP TABLE IF EXISTS novels CASCADE;
		DROP TABLE IF EXISTS schema_migrations CASCADE;
		DROP TABLE IF EXISTS users CASCADE;
		
		CREATE TABLE schema_migrations (
			filename TEXT PRIMARY KEY,
			checksum TEXT NOT NULL,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)
	`)
	if err != nil {
		t.Fatalf("failed creating schema_migrations: %v", err)
	}

	// Inject a faulty checksum for the first file
	_, err = db.Exec(`INSERT INTO schema_migrations (filename, checksum) VALUES ('000001_init_schema.up.sql', 'badchecksum')`)
	if err != nil {
		t.Fatalf("failed seeding bad checksum: %v", err)
	}

	err = RunMigrations(db, "../../db/migrations")
	if err == nil {
		t.Fatalf("expected error due to checksum mismatch, got nil")
	}
}
