package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/mu7ammad1951/NovelTranslator/internal/api/testutil"
	"github.com/mu7ammad1951/NovelTranslator/internal/orchestrator"
	"github.com/mu7ammad1951/NovelTranslator/internal/scraper"
)

func newTestAdminRouter(t *testing.T) (chi.Router, func()) {
	db, cleanup := testutil.SetupTestDB(t)
	registry := orchestrator.NewCancellationRegistry()
	server := NewAdminServer(db, registry, testAdminToken, nil, nil, nil, nil)
	r := chi.NewRouter()
	server.RegisterRoutes(r)
	return r, cleanup
}

func adminReq(method, url string, body string) *http.Request {
	var req *http.Request
	if body != "" {
		req, _ = http.NewRequest(method, url, bytes.NewBufferString(body))
	} else {
		req, _ = http.NewRequest(method, url, nil)
	}
	req.Header.Set("Authorization", "Bearer "+generateTestJWT())
	return req
}

// ---------------------------------------------------------------------------
// Novel Creation
// ---------------------------------------------------------------------------

func TestCreateNovel_Valid(t *testing.T) {
	r, cleanup := newTestAdminRouter(t)
	defer cleanup()

	req := adminReq("POST", "/api/admin/novels", `{
		"title_chinese": "斗破苍穹",
		"title_english": "Battle Through the Heavens",
		"source_url": "https://example.com/btth"
	}`)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var resp map[string]string
	json.NewDecoder(rr.Body).Decode(&resp)
	if resp["id"] == "" {
		t.Error("expected non-empty novel ID")
	}
	if resp["title_english"] != "Battle Through the Heavens" {
		t.Errorf("expected 'Battle Through the Heavens', got %q", resp["title_english"])
	}
}

func TestCreateNovel_MissingFields(t *testing.T) {
	r, cleanup := newTestAdminRouter(t)
	defer cleanup()

	req := adminReq("POST", "/api/admin/novels", `{"title_chinese": "X"}`)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for missing fields, got %d", rr.Code)
	}
}

func TestCreateNovel_DuplicateURL(t *testing.T) {
	r, cleanup := newTestAdminRouter(t)
	defer cleanup()

	body := `{"title_chinese": "A", "title_english": "A", "source_url": "https://dup.com"}`
	rr1 := httptest.NewRecorder()
	r.ServeHTTP(rr1, adminReq("POST", "/api/admin/novels", body))
	if rr1.Code != http.StatusOK {
		t.Fatalf("first insert should succeed, got %d", rr1.Code)
	}

	rr2 := httptest.NewRecorder()
	r.ServeHTTP(rr2, adminReq("POST", "/api/admin/novels", body))
	if rr2.Code != http.StatusConflict {
		t.Errorf("expected 409 for duplicate source_url, got %d", rr2.Code)
	}
}

// ---------------------------------------------------------------------------
// Batch Chapter Import
// ---------------------------------------------------------------------------

func TestBatchAddChapters_Valid(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	ctx := context.Background()
	var novelID string
	db.QueryRowContext(ctx, "INSERT INTO novels (title_chinese, title_english, source_url) VALUES ('A', 'A', 'urlA') RETURNING id").Scan(&novelID)

	registry := orchestrator.NewCancellationRegistry()
	server := NewAdminServer(db, registry, testAdminToken, nil, nil, nil, nil)
	r := chi.NewRouter()
	server.RegisterRoutes(r)

	body := `{"chapters": [
		{"chapter_number": 1.0, "title": "Ch 1", "source_url": "https://example.com/1"},
		{"chapter_number": 2.0, "source_url": "https://example.com/2"}
	]}`
	req := adminReq("POST", "/api/admin/novels/"+novelID+"/chapters", body)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var resp map[string]any
	json.NewDecoder(rr.Body).Decode(&resp)
	if int(resp["inserted"].(float64)) != 2 {
		t.Errorf("expected 2 inserted, got %v", resp["inserted"])
	}
}

func TestBatchAddChapters_Duplicates(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	ctx := context.Background()
	var novelID string
	db.QueryRowContext(ctx, "INSERT INTO novels (title_chinese, title_english, source_url) VALUES ('A', 'A', 'urlB') RETURNING id").Scan(&novelID)

	registry := orchestrator.NewCancellationRegistry()
	server := NewAdminServer(db, registry, testAdminToken, nil, nil, nil, nil)
	r := chi.NewRouter()
	server.RegisterRoutes(r)

	body := `{"chapters": [{"chapter_number": 1.0, "source_url": "https://example.com/1"}]}`

	// First insert
	rr1 := httptest.NewRecorder()
	r.ServeHTTP(rr1, adminReq("POST", "/api/admin/novels/"+novelID+"/chapters", body))

	// Second insert (duplicate)
	rr2 := httptest.NewRecorder()
	r.ServeHTTP(rr2, adminReq("POST", "/api/admin/novels/"+novelID+"/chapters", body))

	var resp map[string]any
	json.NewDecoder(rr2.Body).Decode(&resp)
	if int(resp["skipped"].(float64)) != 1 {
		t.Errorf("expected 1 skipped duplicate, got %v", resp["skipped"])
	}
}

func TestBatchAddChapters_NovelNotFound(t *testing.T) {
	r, cleanup := newTestAdminRouter(t)
	defer cleanup()

	body := `{"chapters": [{"chapter_number": 1.0, "source_url": "https://x.com/1"}]}`
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, adminReq("POST", "/api/admin/novels/00000000-0000-0000-0000-000000000000/chapters", body))

	if rr.Code != http.StatusNotFound {
		t.Errorf("expected 404 for missing novel, got %d", rr.Code)
	}
}
func TestAutoImportChapters_NovelNotFound(t *testing.T) {
	r, cleanup := newTestAdminRouter(t)
	defer cleanup()

	body := `{"toc_url":"https://example.com/toc","link_selector":"a"}`
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, adminReq("POST", "/api/admin/novels/00000000-0000-0000-0000-000000000000/auto-import", body))

	if rr.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for missing novel, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestAutoImportChapters_InsertFailureRollsBack(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	ctx := context.Background()
	var novelID string
	err := db.QueryRowContext(ctx, "INSERT INTO novels (title_chinese, title_english, source_url) VALUES ('A', 'A', 'url-auto-import') RETURNING id").Scan(&novelID)
	if err != nil {
		t.Fatalf("failed inserting novel: %v", err)
	}

	longTitle := strings.Repeat("X", 260)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(`<html><body>
			<a class="chapter-link" href="/chapter-1">Chapter 1</a>
			<a class="chapter-link" href="/chapter-2">` + longTitle + `</a>
		</body></html>`))
	}))
	defer ts.Close()

	registry := orchestrator.NewCancellationRegistry()
	server := NewAdminServer(
		db,
		registry,
		testAdminToken,
		nil,
		nil,
		nil,
		scraper.NewScraper(scraper.NewDynamicRateLimiter(5, 10), nil),
	)
	r := chi.NewRouter()
	server.RegisterRoutes(r)

	body := `{"toc_url":"` + ts.URL + `","link_selector":"a.chapter-link"}`
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, adminReq("POST", "/api/admin/novels/"+novelID+"/auto-import", body))

	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 when a chapter insert fails, got %d: %s", rr.Code, rr.Body.String())
	}
	if !strings.Contains(rr.Body.String(), "Failed importing scraped chapters") {
		t.Errorf("expected insert failure message, got %q", rr.Body.String())
	}

	var chapterCount int
	err = db.QueryRowContext(ctx, "SELECT COUNT(*) FROM chapters WHERE novel_id = $1", novelID).Scan(&chapterCount)
	if err != nil {
		t.Fatalf("failed counting imported chapters: %v", err)
	}
	if chapterCount != 0 {
		t.Errorf("expected auto-import transaction rollback, found %d persisted chapters", chapterCount)
	}
}

// ---------------------------------------------------------------------------
// Novel Status
// ---------------------------------------------------------------------------

func TestNovelStatus(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	ctx := context.Background()
	var novelID string
	db.QueryRowContext(ctx, "INSERT INTO novels (title_chinese, title_english, source_url) VALUES ('S', 'Status Test', 'urlS') RETURNING id").Scan(&novelID)

	// Add chapters with various statuses
	db.ExecContext(ctx, "INSERT INTO chapters (novel_id, chapter_number, status) VALUES ($1, 1, 'completed')", novelID)
	db.ExecContext(ctx, "INSERT INTO chapters (novel_id, chapter_number, status, error_log) VALUES ($1, 2, 'failed', 'some error')", novelID)
	db.ExecContext(ctx, "INSERT INTO chapters (novel_id, chapter_number, status) VALUES ($1, 3, 'pending')", novelID)

	registry := orchestrator.NewCancellationRegistry()
	server := NewAdminServer(db, registry, testAdminToken, nil, nil, nil, nil)
	r := chi.NewRouter()
	server.RegisterRoutes(r)

	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, adminReq("GET", "/api/admin/novels/"+novelID+"/status", ""))

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var resp map[string]any
	json.NewDecoder(rr.Body).Decode(&resp)

	if int(resp["total_chapters"].(float64)) != 3 {
		t.Errorf("expected 3 total chapters, got %v", resp["total_chapters"])
	}

	chapters := resp["chapters"].([]any)
	if len(chapters) != 3 {
		t.Errorf("expected 3 chapter details, got %d", len(chapters))
	}
}

func TestNovelStatus_NotFound(t *testing.T) {
	r, cleanup := newTestAdminRouter(t)
	defer cleanup()

	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, adminReq("GET", "/api/admin/novels/00000000-0000-0000-0000-000000000000/status", ""))

	if rr.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", rr.Code)
	}
}

// ---------------------------------------------------------------------------
// Restart Failed
// ---------------------------------------------------------------------------

func TestRestartFailed(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	ctx := context.Background()
	var novelID string
	if err := db.QueryRowContext(ctx, "INSERT INTO novels (title_chinese, title_english, source_url) VALUES ('R', 'Restart', 'urlR') RETURNING id").Scan(&novelID); err != nil {
		t.Fatalf("failed inserting novel: %v", err)
	}

	var failedChapterWithChunks string
	if err := db.QueryRowContext(ctx, "INSERT INTO chapters (novel_id, chapter_number, status, error_log, source_url) VALUES ($1, 1, 'failed', 'err1', 'resume-url') RETURNING id", novelID).Scan(&failedChapterWithChunks); err != nil {
		t.Fatalf("failed inserting failed chapter with chunks: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO chunks (chapter_id, chunk_order, raw_text, context_text, translated_text, status)
		VALUES
			($1, 0, 'preserved raw', '', 'preserved translation', 'completed'),
			($1, 1, 'unfinished raw', '', NULL, 'failed')
	`, failedChapterWithChunks); err != nil {
		t.Fatalf("failed seeding chunks for failed chapter: %v", err)
	}

	if _, err := db.ExecContext(ctx, "INSERT INTO chapters (novel_id, chapter_number, status, error_log) VALUES ($1, 2, 'failed', 'err2')", novelID); err != nil {
		t.Fatalf("failed inserting second failed chapter: %v", err)
	}
	if _, err := db.ExecContext(ctx, "INSERT INTO chapters (novel_id, chapter_number, status) VALUES ($1, 3, 'completed')", novelID); err != nil {
		t.Fatalf("failed inserting completed chapter: %v", err)
	}

	registry := orchestrator.NewCancellationRegistry()
	server := NewAdminServer(db, registry, testAdminToken, nil, nil, nil, nil)
	r := chi.NewRouter()
	server.RegisterRoutes(r)

	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, adminReq("POST", "/api/admin/novels/"+novelID+"/restart", ""))

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}

	var resp map[string]any
	json.NewDecoder(rr.Body).Decode(&resp)
	if int(resp["restarted_count"].(float64)) != 2 {
		t.Errorf("expected 2 restarted, got %v", resp["restarted_count"])
	}

	// Verify completed chapter was NOT touched
	var status string
	db.QueryRowContext(ctx, "SELECT status FROM chapters WHERE novel_id = $1 AND chapter_number = 3", novelID).Scan(&status)
	if status != "completed" {
		t.Errorf("completed chapter should remain unchanged, got %q", status)
	}

	// Verify failed chapters are now pending with cleared error_log
	rows, err := db.QueryContext(ctx, "SELECT status, error_log FROM chapters WHERE novel_id = $1 AND chapter_number IN (1, 2) ORDER BY chapter_number", novelID)
	if err != nil {
		t.Fatalf("failed querying restarted chapters: %v", err)
	}
	defer rows.Close()
	for rows.Next() {
		var s string
		var errLog *string
		if err := rows.Scan(&s, &errLog); err != nil {
			t.Fatalf("failed scanning restarted chapter row: %v", err)
		}
		if s != "pending" {
			t.Errorf("expected pending, got %q", s)
		}
		if errLog != nil {
			t.Errorf("expected error_log to be NULL, got %q", *errLog)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("failed iterating restarted chapters: %v", err)
	}

	var preservedChunkCount int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM chunks WHERE chapter_id = $1", failedChapterWithChunks).Scan(&preservedChunkCount); err != nil {
		t.Fatalf("failed counting preserved chunks: %v", err)
	}
	if preservedChunkCount != 2 {
		t.Fatalf("expected restart to preserve 2 existing chunks for resume, got %d", preservedChunkCount)
	}

	var completedChunkStatus, completedChunkTranslation string
	if err := db.QueryRowContext(ctx, `
		SELECT status, translated_text
		FROM chunks
		WHERE chapter_id = $1 AND chunk_order = 0
	`, failedChapterWithChunks).Scan(&completedChunkStatus, &completedChunkTranslation); err != nil {
		t.Fatalf("failed querying preserved completed chunk: %v", err)
	}
	if completedChunkStatus != "completed" {
		t.Errorf("expected completed chunk to remain completed after restart, got %q", completedChunkStatus)
	}
	if completedChunkTranslation != "preserved translation" {
		t.Errorf("expected completed chunk translation to be preserved, got %q", completedChunkTranslation)
	}

	var failedChunkStatus string
	var failedChunkTranslationIsNull bool
	if err := db.QueryRowContext(ctx, `
		SELECT status, translated_text IS NULL
		FROM chunks
		WHERE chapter_id = $1 AND chunk_order = 1
	`, failedChapterWithChunks).Scan(&failedChunkStatus, &failedChunkTranslationIsNull); err != nil {
		t.Fatalf("failed querying preserved failed chunk: %v", err)
	}
	if failedChunkStatus != "failed" {
		t.Errorf("expected unfinished chunk to remain unchanged after restart, got %q", failedChunkStatus)
	}
	if !failedChunkTranslationIsNull {
		t.Errorf("expected unfinished chunk translation to remain NULL after restart")
	}
}

// ---------------------------------------------------------------------------
// Delete Chapter
// ---------------------------------------------------------------------------

func TestDeleteChapter(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	ctx := context.Background()
	var novelID string
	db.QueryRowContext(ctx, "INSERT INTO novels (title_chinese, title_english, source_url) VALUES ('D', 'Delete', 'urlD') RETURNING id").Scan(&novelID)

	var chapterID string
	db.QueryRowContext(ctx, "INSERT INTO chapters (novel_id, chapter_number, status) VALUES ($1, 1, 'completed') RETURNING id", novelID).Scan(&chapterID)
	db.ExecContext(ctx, "INSERT INTO chunks (chapter_id, chunk_order, raw_text, status) VALUES ($1, 0, 'text', 'completed')", chapterID)

	registry := orchestrator.NewCancellationRegistry()
	server := NewAdminServer(db, registry, testAdminToken, nil, nil, nil, nil)
	r := chi.NewRouter()
	server.RegisterRoutes(r)

	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, adminReq("DELETE", "/api/admin/chapters/"+chapterID, ""))

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}

	// Verify chapter/chunks gone (cascade)
	var count int
	db.QueryRowContext(ctx, "SELECT COUNT(*) FROM chapters WHERE id = $1", chapterID).Scan(&count)
	if count != 0 {
		t.Error("expected chapter to be deleted")
	}
	db.QueryRowContext(ctx, "SELECT COUNT(*) FROM chunks WHERE chapter_id = $1", chapterID).Scan(&count)
	if count != 0 {
		t.Error("expected chunks to be cascade-deleted")
	}
}

func TestDeleteChapter_NotFound(t *testing.T) {
	r, cleanup := newTestAdminRouter(t)
	defer cleanup()

	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, adminReq("DELETE", "/api/admin/chapters/00000000-0000-0000-0000-000000000000", ""))

	if rr.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", rr.Code)
	}
}
