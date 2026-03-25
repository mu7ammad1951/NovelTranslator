package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/mu7ammad1951/NovelTranslator/internal/api/testutil"
	"github.com/mu7ammad1951/NovelTranslator/internal/orchestrator"
)

func TestHandleRetranslateChapter(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	ctx := context.Background()

	// Seed novel
	var novelID string
	err := db.QueryRowContext(ctx, "INSERT INTO novels (title_chinese, title_english, source_url) VALUES ('A', 'A', 'urlA') RETURNING id").Scan(&novelID)
	if err != nil {
		t.Fatalf("failed inserting novel: %v", err)
	}

	// Seed chapter
	var chapterID string
	err = db.QueryRowContext(ctx, "INSERT INTO chapters (novel_id, chapter_number, status, error_log) VALUES ($1, 1, 'completed', 'some old error') RETURNING id", novelID).Scan(&chapterID)
	if err != nil {
		t.Fatalf("failed inserting chapter: %v", err)
	}

	// Seed mock chunk
	_, err = db.ExecContext(ctx, "INSERT INTO chunks (chapter_id, chunk_order, raw_text, status) VALUES ($1, 1, 'mock text', 'completed')", chapterID)
	if err != nil {
		t.Fatalf("failed inserting chunk: %v", err)
	}

	registry := orchestrator.NewCancellationRegistry()
	server := NewAdminServer(db, registry, "test-secret-token", nil, nil, nil, nil)
	r := chi.NewRouter()
	server.RegisterRoutes(r)

	req, err := http.NewRequest("POST", "/api/admin/chapters/"+chapterID+"/retranslate", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+generateTestJWT())

	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if status := rr.Code; status != http.StatusOK {
		t.Errorf("handler returned wrong status code: got %v want %v", status, http.StatusOK)
	}

	// Verify chapter reset
	var status string
	var errorLog *string
	err = db.QueryRowContext(ctx, "SELECT status, error_log FROM chapters WHERE id = $1", chapterID).Scan(&status, &errorLog)
	if err != nil {
		t.Fatalf("failed querying chapter: %v", err)
	}

	if status != "pending" {
		t.Errorf("expected chapter status 'pending', got %q", status)
	}
	if errorLog != nil {
		t.Errorf("expected chapter error_log to be NULL, got %q", *errorLog)
	}

	// Verify chunks deleted
	var count int
	err = db.QueryRowContext(ctx, "SELECT COUNT(*) FROM chunks WHERE chapter_id = $1", chapterID).Scan(&count)
	if err != nil {
		t.Fatalf("failed querying chunks count: %v", err)
	}

	if count != 0 {
		t.Errorf("expected chunks to be deleted (0 count), got %d", count)
	}
}
