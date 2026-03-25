package testutil

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/lib/pq"
)

// SetupTestDB connects to a local Postgres and sets up schemas purely for testing HTTP logic.
func SetupTestDB(t *testing.T) (*sql.DB, func()) {
	t.Helper()
	// Attempt to connect to local Postgres for testing. We fallback to skipping if not available.
	baseDBURL := os.Getenv("TEST_DATABASE_URL")
	if baseDBURL == "" {
		baseDBURL = "postgres://postgres:postgres@localhost:5432/noveldb_test?sslmode=disable"
	}

	dbName, err := databaseNameFromURL(baseDBURL)
	if err != nil {
		t.Fatalf("failed parsing TEST_DATABASE_URL: %v", err)
	}
	if !strings.Contains(strings.ToLower(dbName), "test") {
		t.Fatalf("refusing to run tests against non-test database %q; set TEST_DATABASE_URL to a dedicated test database", dbName)
	}
	schemaName := fmt.Sprintf("test_%d", time.Now().UnixNano())
	dbURL, err := withSearchPath(baseDBURL, schemaName)
	if err != nil {
		t.Fatalf("failed applying test search_path: %v", err)
	}

	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		t.Skipf("skipping test: failed to open db: %v", err)
	}

	if err := db.PingContext(context.Background()); err != nil {
		t.Skipf("skipping test: database unreachable: %v", err)
	}

	// Extremely simplified schema tear-up and tear-down for the admin tests
	// Ignore error for extension creation to avoid concurrent duplicate type crashes across test processes
	db.Exec(`CREATE EXTENSION IF NOT EXISTS "uuid-ossp";`)
	if _, err := db.Exec(`CREATE SCHEMA IF NOT EXISTS ` + schemaName); err != nil {
		t.Fatalf("failed creating test schema %s: %v", schemaName, err)
	}
	_, err = db.Exec(`

		CREATE TABLE novels (
			id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
			title_chinese VARCHAR(255) NOT NULL,
			title_english VARCHAR(255) NOT NULL,
			source_url VARCHAR(2048) UNIQUE NOT NULL,
			status VARCHAR(50) NOT NULL DEFAULT 'ongoing',
			created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
			extract_glossary BOOLEAN NOT NULL DEFAULT true,
			CONSTRAINT novels_status_check CHECK (status IN ('ongoing', 'completed', 'paused'))
		);

		CREATE TABLE glossary_terms (
			id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
			novel_id UUID NOT NULL REFERENCES novels(id) ON DELETE CASCADE,
			source_term VARCHAR(255) NOT NULL,
			translated_term VARCHAR(255) NOT NULL,
			notes TEXT,
			status VARCHAR(50) NOT NULL DEFAULT 'pending_review',
			created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
			UNIQUE(novel_id, source_term),
			CONSTRAINT glossary_terms_status_check CHECK (status IN ('pending_review', 'approved', 'rejected'))
		);

		CREATE TABLE chapters (
			id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
			novel_id UUID NOT NULL REFERENCES novels(id) ON DELETE CASCADE,
			chapter_number NUMERIC(10,2) NOT NULL,
			source_url VARCHAR(2048),
			title VARCHAR(255),
			raw_content TEXT,
			status VARCHAR(50) NOT NULL DEFAULT 'pending',
			error_log TEXT,
			created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
			UNIQUE(novel_id, chapter_number),
			CONSTRAINT chapters_status_check CHECK (status IN ('pending', 'scraping', 'translating', 'failed', 'completed'))
		);

		CREATE TABLE chunks (
			id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
			chapter_id UUID NOT NULL REFERENCES chapters(id) ON DELETE CASCADE,
			chunk_order INTEGER NOT NULL,
			raw_text TEXT NOT NULL,
			context_text TEXT,
			translated_text TEXT,
			status VARCHAR(50) NOT NULL DEFAULT 'pending',
			created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
			UNIQUE(chapter_id, chunk_order),
			CONSTRAINT chunks_status_check CHECK (status IN ('pending', 'translating', 'failed', 'completed'))
		);

		CREATE TABLE translation_sweep_flags (
			id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
			novel_id UUID NOT NULL REFERENCES novels(id) ON DELETE CASCADE,
			chapter_id UUID REFERENCES chapters(id) ON DELETE CASCADE,
			issue_description TEXT NOT NULL,
			status VARCHAR(50) NOT NULL DEFAULT 'open',
			issue_fingerprint VARCHAR(64),
			created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
			CONSTRAINT translation_sweep_flags_status_check CHECK (status IN ('open', 'resolved'))
		);

		CREATE UNIQUE INDEX idx_translation_sweep_flags_unique_issue ON translation_sweep_flags(novel_id, issue_fingerprint) WHERE issue_fingerprint IS NOT NULL;
	`)
	if err != nil {
		t.Fatalf("failed migrating test db: %v", err)
	}

	cleanup := func() {
		db.Exec(`DROP SCHEMA IF EXISTS ` + schemaName + ` CASCADE;`)
		db.Close()
	}

	return db, cleanup
}

func databaseNameFromURL(dbURL string) (string, error) {
	if strings.Contains(dbURL, "://") {
		parsed, err := url.Parse(dbURL)
		if err != nil {
			return "", fmt.Errorf("parse url: %w", err)
		}
		name := strings.TrimPrefix(parsed.Path, "/")
		if name == "" {
			return "", fmt.Errorf("missing database name in url")
		}
		return name, nil
	}

	for _, part := range strings.Fields(dbURL) {
		if strings.HasPrefix(part, "dbname=") {
			name := strings.TrimPrefix(part, "dbname=")
			if name == "" {
				return "", fmt.Errorf("missing database name in dbname parameter")
			}
			return name, nil
		}
	}

	return "", fmt.Errorf("could not determine database name")
}

func withSearchPath(dbURL, searchPath string) (string, error) {
	if strings.Contains(dbURL, "://") {
		parsed, err := url.Parse(dbURL)
		if err != nil {
			return "", fmt.Errorf("parse url: %w", err)
		}
		query := parsed.Query()
		query.Set("search_path", searchPath+",public")
		parsed.RawQuery = query.Encode()
		return parsed.String(), nil
	}

	return dbURL + " search_path=" + searchPath + ",public", nil
}
