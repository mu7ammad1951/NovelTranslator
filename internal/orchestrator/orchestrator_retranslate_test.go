package orchestrator

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mu7ammad1951/NovelTranslator/internal/api/testutil"
	"github.com/mu7ammad1951/NovelTranslator/internal/scraper"
)

func TestOrchestrator_RetranslationChunkReset(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	ctx := context.Background()

	// 1. Setup Mock Server that delivers differing HTML sizes
	serveLongContent := true
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		var htmlContent string
		if serveLongContent {
			// Generate long text with double-newlines to result in multiple chunks
			longText := strings.Repeat("This is a very long sentence to create a large chunk of text to surpass the two thousand character limit and force multiple chunks to be created during orchestrator scraping and chunking process.\n\n", 50)
			htmlContent = `<html><head><title>Chapter 1</title></head><body><div id="chapter-content"><p>` + longText + `</p></div></body></html>`
		} else {
			// Generate short text to result in exactly one chunk
			htmlContent = `<html><head><title>Chapter 1</title></head><body><div id="chapter-content"><p>Short text</p></div></body></html>`
		}
		w.Write([]byte(htmlContent))
	}))
	defer ts.Close()

	// 2. Setup Orchestrator
	var novelID string
	err := db.QueryRowContext(ctx, "INSERT INTO novels (title_chinese, title_english, source_url) VALUES ('A', 'A', 'urlA') RETURNING id").Scan(&novelID)
	if err != nil {
		t.Fatalf("failed inserting novel: %v", err)
	}

	var chapterID string
	err = db.QueryRowContext(ctx, "INSERT INTO chapters (novel_id, chapter_number, status) VALUES ($1, 1, 'pending') RETURNING id", novelID).Scan(&chapterID)
	if err != nil {
		t.Fatalf("failed inserting chapter: %v", err)
	}

	mockLLM := &mockLLMClient{}
	reg := NewCancellationRegistry()
	orch := NewOrchestrator(db, scraper.NewScraper(scraper.NewDynamicRateLimiter(5, 10), nil), mockLLM, reg, slog.Default())

	// 3. First execution (Long Content)
	err = orch.processChapter(ctx, chapterID, novelID, ts.URL)
	if err != nil {
		t.Fatalf("processChapter failed: %v", err)
	}

	var count1 int
	err = db.QueryRowContext(ctx, "SELECT COUNT(*) FROM chunks WHERE chapter_id = $1", chapterID).Scan(&count1)
	if err != nil {
		t.Fatalf("failed checking chunk count: %v", err)
	}
	if count1 <= 1 {
		t.Fatalf("expected multiple chunks from long content, got %d", count1)
	}

	// 4. Manually trigger standard retranslation deletion
	_, err = db.ExecContext(ctx, "DELETE FROM chunks WHERE chapter_id = $1", chapterID)
	if err != nil {
		t.Fatalf("failed deleting chunks: %v", err)
	}
	_, err = db.ExecContext(ctx, "UPDATE chapters SET status = 'pending' WHERE id = $1", chapterID)
	if err != nil {
		t.Fatalf("failed resetting chapter: %v", err)
	}

	// 5. Second execution (Short Content)
	serveLongContent = false
	err = orch.processChapter(ctx, chapterID, novelID, ts.URL)
	if err != nil {
		t.Fatalf("processChapter failed (2nd time): %v", err)
	}

	var count2 int
	err = db.QueryRowContext(ctx, "SELECT COUNT(*) FROM chunks WHERE chapter_id = $1", chapterID).Scan(&count2)
	if err != nil {
		t.Fatalf("failed checking chunk count (2nd time): %v", err)
	}
	if count2 != 1 {
		t.Fatalf("expected exactly 1 chunk from short content, got %d (proving stale chunks survived)", count2)
	}

	// Verify no stale old rows survive
	rows, err := db.QueryContext(ctx, "SELECT chunk_order, raw_text FROM chunks WHERE chapter_id = $1 ORDER BY chunk_order ASC", chapterID)
	if err != nil {
		t.Fatalf("failed querying verified chunks: %v", err)
	}
	defer rows.Close()

	var actualOrder int
	var rawText string
	rowCount := 0
	for rows.Next() {
		if err := rows.Scan(&actualOrder, &rawText); err != nil {
			t.Fatalf("failed scanning row: %v", err)
		}
		if actualOrder != rowCount {
			t.Errorf("chunk order mismatch: expected %d, got %d", rowCount, actualOrder)
		}
		if rawText != "Short text" {
			t.Errorf("stale text found: expected 'Short text', got %q", rawText)
		}
		rowCount++
	}

	if rowCount != 1 {
		t.Errorf("expected EXACTLY 1 row, got %d - this proves old rows were not effectively purged", rowCount)
	}
}
