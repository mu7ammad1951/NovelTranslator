package orchestrator

import (
	"context"
	"database/sql"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mu7ammad1951/NovelTranslator/internal/api/testutil"
	"github.com/mu7ammad1951/NovelTranslator/internal/scraper"
	"github.com/mu7ammad1951/NovelTranslator/internal/translator"
)

type mockLLMClient struct {
	CapturedRequests []translator.TranslateRequest
}

func (m *mockLLMClient) Translate(ctx context.Context, req translator.TranslateRequest) (translator.TranslateResponse, error) {
	m.CapturedRequests = append(m.CapturedRequests, req)
	return translator.TranslateResponse{
		TranslatedText:    "Mock translated text",
		ExtractedEntities: nil,
	}, nil
}

func TestOrchestrator_GlossaryScoping(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	ctx := context.Background()

	// Seed Novels
	var novelAID, novelBID string
	err := db.QueryRowContext(ctx, "INSERT INTO novels (title_chinese, title_english, source_url) VALUES ('A', 'A', 'urlA') RETURNING id").Scan(&novelAID)
	if err != nil {
		t.Fatalf("failed inserting novel A: %v", err)
	}

	err = db.QueryRowContext(ctx, "INSERT INTO novels (title_chinese, title_english, source_url) VALUES ('B', 'B', 'urlB') RETURNING id").Scan(&novelBID)
	if err != nil {
		t.Fatalf("failed inserting novel B: %v", err)
	}

	// Seed Chapters & Chunks
	var chapterAID, chapterBID string
	err = db.QueryRowContext(ctx, "INSERT INTO chapters (novel_id, chapter_number, status) VALUES ($1, 1, 'translating') RETURNING id", novelAID).Scan(&chapterAID)
	if err != nil {
		t.Fatalf("failed: %v", err)
	}

	err = db.QueryRowContext(ctx, "INSERT INTO chapters (novel_id, chapter_number, status) VALUES ($1, 2, 'translating') RETURNING id", novelBID).Scan(&chapterBID)
	if err != nil {
		t.Fatalf("failed: %v", err)
	}

	// Chunk A
	chunkAText := "Test string containing termA1 and termA2 and termB1"
	_, err = db.ExecContext(ctx, "INSERT INTO chunks (chapter_id, chunk_order, raw_text, status) VALUES ($1, 1, $2, 'pending')", chapterAID, chunkAText)
	if err != nil {
		t.Fatalf("failed: %v", err)
	}

	// Chunk B
	chunkBText := "Test string containing termA1 and termB1"
	_, err = db.ExecContext(ctx, "INSERT INTO chunks (chapter_id, chunk_order, raw_text, status) VALUES ($1, 1, $2, 'pending')", chapterBID, chunkBText)
	if err != nil {
		t.Fatalf("failed: %v", err)
	}

	// Seed Glossary
	// Novel A has termA1 (approved) and termA2 (pending_review)
	_, err = db.ExecContext(ctx, "INSERT INTO glossary_terms (novel_id, source_term, translated_term, status) VALUES ($1, 'termA1', 'TransA1', 'approved')", novelAID)
	_, err = db.ExecContext(ctx, "INSERT INTO glossary_terms (novel_id, source_term, translated_term, status) VALUES ($1, 'termA2', 'TransA2', 'pending_review')", novelAID)

	// Novel B has termB1 (approved)
	_, err = db.ExecContext(ctx, "INSERT INTO glossary_terms (novel_id, source_term, translated_term, status) VALUES ($1, 'termB1', 'TransB1', 'approved')", novelBID)

	mockLLM := &mockLLMClient{}
	reg := NewCancellationRegistry()
	orch := NewOrchestrator(db, &scraper.Scraper{}, mockLLM, reg, slog.Default())

	// Translate Novel A
	err = orch.translateChunks(ctx, chapterAID, novelAID)
	if err != nil {
		t.Fatalf("translateChunks failed: %v", err)
	}

	if len(mockLLM.CapturedRequests) != 1 {
		t.Fatalf("expected 1 captured request for A, got %d", len(mockLLM.CapturedRequests))
	}

	miniGlossaryA := mockLLM.CapturedRequests[0].MiniGlossary
	if len(miniGlossaryA) != 1 || miniGlossaryA["termA1"] != "TransA1" {
		t.Errorf("expected miniGlossary to only contain approved termA1, got: %v", miniGlossaryA)
	}

	mockLLM.CapturedRequests = nil // reset

	// Translate Novel B
	err = orch.translateChunks(ctx, chapterBID, novelBID)
	if err != nil {
		t.Fatalf("translateChunks failed: %v", err)
	}

	if len(mockLLM.CapturedRequests) != 1 {
		t.Fatalf("expected 1 captured request for B, got %d", len(mockLLM.CapturedRequests))
	}

	miniGlossaryB := mockLLM.CapturedRequests[0].MiniGlossary
	if len(miniGlossaryB) != 1 || miniGlossaryB["termB1"] != "TransB1" {
		t.Errorf("expected miniGlossary to only contain approved termB1, got: %v", miniGlossaryB)
	}
}

func TestOrchestrator_GlossaryRefreshAfterUpdate(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	ctx := context.Background()

	var novelID string
	db.QueryRowContext(ctx, "INSERT INTO novels (title_chinese, title_english, source_url) VALUES ('A', 'A', 'urlA') RETURNING id").Scan(&novelID)

	var chapterID string
	db.QueryRowContext(ctx, "INSERT INTO chapters (novel_id, chapter_number, status) VALUES ($1, 1, 'translating') RETURNING id", novelID).Scan(&chapterID)

	chunkText := "Test string containing termA1"
	var chunkID string
	db.QueryRowContext(ctx, "INSERT INTO chunks (chapter_id, chunk_order, raw_text, status) VALUES ($1, 1, $2, 'pending') RETURNING id", chapterID, chunkText).Scan(&chunkID)

	// Approved term
	db.ExecContext(ctx, "INSERT INTO glossary_terms (novel_id, source_term, translated_term, status) VALUES ($1, 'termA1', 'OldTrans', 'approved')", novelID)

	mockLLM := &mockLLMClient{}
	orch := NewOrchestrator(db, &scraper.Scraper{}, mockLLM, NewCancellationRegistry(), slog.Default())

	// Translate 1st time
	orch.translateChunks(ctx, chapterID, novelID)

	if len(mockLLM.CapturedRequests) != 1 {
		t.Fatalf("expected 1 captured request, got %d", len(mockLLM.CapturedRequests))
	}

	if mockLLM.CapturedRequests[0].MiniGlossary["termA1"] != "OldTrans" {
		t.Errorf("expected OldTrans, got %v", mockLLM.CapturedRequests[0].MiniGlossary)
	}

	// Update term in DB
	db.ExecContext(ctx, "UPDATE glossary_terms SET translated_term = 'NewTrans' WHERE novel_id = $1 AND source_term = 'termA1'", novelID)

	// Reset chunk to pending
	db.ExecContext(ctx, "UPDATE chunks SET status = 'pending' WHERE id = $1", chunkID)

	// Reset mock
	mockLLM.CapturedRequests = nil

	// Translate 2nd time
	orch.translateChunks(ctx, chapterID, novelID)

	if len(mockLLM.CapturedRequests) != 1 {
		t.Fatalf("expected 1 captured request, got %d", len(mockLLM.CapturedRequests))
	}

	if mockLLM.CapturedRequests[0].MiniGlossary["termA1"] != "NewTrans" {
		t.Errorf("expected updated NewTrans, got %v", mockLLM.CapturedRequests[0].MiniGlossary)
	}
}

func TestProcessNextPendingChapter_InvalidSourceURL(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	ctx := context.Background()

	var novelID string
	err := db.QueryRowContext(ctx, "INSERT INTO novels (title_chinese, title_english, source_url) VALUES ('Invalid URL Novel', 'Invalid', 'invalid_url') RETURNING id").Scan(&novelID)
	if err != nil {
		t.Fatalf("failed inserting novel: %v", err)
	}

	var chapterID string
	// Insert chapter with NULL source_url
	err = db.QueryRowContext(ctx, "INSERT INTO chapters (novel_id, chapter_number, status, source_url) VALUES ($1, 1, 'pending', NULL) RETURNING id", novelID).Scan(&chapterID)
	if err != nil {
		t.Fatalf("failed inserting chapter: %v", err)
	}

	orch := NewOrchestrator(db, &scraper.Scraper{}, &mockLLMClient{}, NewCancellationRegistry(), slog.Default())

	// Call processNextPendingChapter
	err = orch.processNextPendingChapter(ctx)
	if err != nil {
		t.Fatalf("expected nil error (handled gracefully), got %v", err)
	}

	// Verify chapter status
	var status string
	var errLog sql.NullString
	err = db.QueryRowContext(ctx, "SELECT status, error_log FROM chapters WHERE id = $1", chapterID).Scan(&status, &errLog)
	if err != nil {
		t.Fatalf("failed to query chapter: %v", err)
	}

	if status != "failed" {
		t.Errorf("expected chapter status 'failed', got '%s'", status)
	}
	if !errLog.Valid || errLog.String == "" {
		t.Errorf("expected error_log to be populated, got empty or null")
	}
}
func TestProcessNextPendingChapter_EmptyExtractedContentMarksChapterFailed(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	ctx := context.Background()

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(`<html><body><div id="chapter-content">    </div></body></html>`))
	}))
	defer ts.Close()

	var novelID string
	err := db.QueryRowContext(ctx, "INSERT INTO novels (title_chinese, title_english, source_url) VALUES ('Empty', 'Empty', 'empty-url') RETURNING id").Scan(&novelID)
	if err != nil {
		t.Fatalf("failed inserting novel: %v", err)
	}

	var chapterID string
	err = db.QueryRowContext(ctx, "INSERT INTO chapters (novel_id, chapter_number, status, source_url) VALUES ($1, 1, 'pending', $2) RETURNING id", novelID, ts.URL).Scan(&chapterID)
	if err != nil {
		t.Fatalf("failed inserting chapter: %v", err)
	}

	orch := NewOrchestrator(
		db,
		scraper.NewScraper(scraper.NewDynamicRateLimiter(5, 10), nil),
		&mockLLMClient{},
		NewCancellationRegistry(),
		slog.Default(),
	)

	err = orch.processNextPendingChapter(ctx)
	if err != nil {
		t.Fatalf("expected nil error (handled gracefully), got %v", err)
	}

	var status string
	var errLog sql.NullString
	err = db.QueryRowContext(ctx, "SELECT status, error_log FROM chapters WHERE id = $1", chapterID).Scan(&status, &errLog)
	if err != nil {
		t.Fatalf("failed to query chapter: %v", err)
	}

	if status != "failed" {
		t.Errorf("expected chapter status 'failed', got %q", status)
	}
	if !errLog.Valid || !strings.Contains(errLog.String, "extracted chapter content is empty") {
		t.Errorf("expected empty-content failure in error_log, got %q", errLog.String)
	}
}

func TestProcessNextPendingChapter_RetranslateCancellationDoesNotOverwritePending(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	ctx := context.Background()
	requestStarted := make(chan struct{}, 1)
	requestCanceled := make(chan struct{}, 1)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case requestStarted <- struct{}{}:
		default:
		}

		<-r.Context().Done()

		select {
		case requestCanceled <- struct{}{}:
		default:
		}
	}))
	defer ts.Close()

	var novelID string
	err := db.QueryRowContext(ctx, "INSERT INTO novels (title_chinese, title_english, source_url) VALUES ('Retry Race', 'Retry Race', 'retry-race-url') RETURNING id").Scan(&novelID)
	if err != nil {
		t.Fatalf("failed inserting novel: %v", err)
	}

	var chapterID string
	err = db.QueryRowContext(ctx, "INSERT INTO chapters (novel_id, chapter_number, status, source_url, error_log) VALUES ($1, 1, 'pending', $2, 'old error') RETURNING id", novelID, ts.URL).Scan(&chapterID)
	if err != nil {
		t.Fatalf("failed inserting chapter: %v", err)
	}

	_, err = db.ExecContext(ctx, "INSERT INTO chunks (chapter_id, chunk_order, raw_text, status) VALUES ($1, 0, 'stale chunk', 'failed')", chapterID)
	if err != nil {
		t.Fatalf("failed seeding stale chunk: %v", err)
	}

	reg := NewCancellationRegistry()
	orch := NewOrchestrator(
		db,
		scraper.NewScraper(scraper.NewDynamicRateLimiter(5, 10), nil),
		&mockLLMClient{},
		reg,
		slog.Default(),
	)

	errCh := make(chan error, 1)
	go func() {
		errCh <- orch.processNextPendingChapter(ctx)
	}()

	select {
	case <-requestStarted:
	case <-time.After(5 * time.Second):
		t.Fatal("worker never started scraping request")
	}

	var statusBeforeReset string
	err = db.QueryRowContext(ctx, "SELECT status FROM chapters WHERE id = $1", chapterID).Scan(&statusBeforeReset)
	if err != nil {
		t.Fatalf("failed querying chapter before reset: %v", err)
	}
	if statusBeforeReset != "scraping" {
		t.Fatalf("expected chapter to be in scraping before retranslate reset, got %q", statusBeforeReset)
	}

	reg.Cancel(chapterID)

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("failed beginning reset tx: %v", err)
	}

	if _, err := tx.ExecContext(ctx, "DELETE FROM chunks WHERE chapter_id = $1", chapterID); err != nil {
		tx.Rollback()
		t.Fatalf("failed deleting chunks during simulated retranslate: %v", err)
	}
	if _, err := tx.ExecContext(ctx, "UPDATE chapters SET status = 'pending', error_log = NULL, updated_at = NOW() WHERE id = $1", chapterID); err != nil {
		tx.Rollback()
		t.Fatalf("failed resetting chapter during simulated retranslate: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("failed committing simulated retranslate reset: %v", err)
	}

	select {
	case <-requestCanceled:
	case <-time.After(5 * time.Second):
		t.Fatal("worker request was not canceled")
	}

	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("processNextPendingChapter returned error: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("worker did not finish after cancellation")
	}

	var finalStatus string
	var finalErrorLog sql.NullString
	err = db.QueryRowContext(ctx, "SELECT status, error_log FROM chapters WHERE id = $1", chapterID).Scan(&finalStatus, &finalErrorLog)
	if err != nil {
		t.Fatalf("failed querying final chapter state: %v", err)
	}
	if finalStatus != "pending" {
		t.Fatalf("expected chapter to remain pending after retranslate cancellation, got %q", finalStatus)
	}
	if finalErrorLog.Valid {
		t.Fatalf("expected error_log to remain NULL after retranslate cancellation, got %q", finalErrorLog.String)
	}

	var chunkCount int
	err = db.QueryRowContext(ctx, "SELECT COUNT(*) FROM chunks WHERE chapter_id = $1", chapterID).Scan(&chunkCount)
	if err != nil {
		t.Fatalf("failed counting chunks after retranslate cancellation: %v", err)
	}
	if chunkCount != 0 {
		t.Fatalf("expected no chunks after retranslate reset, got %d", chunkCount)
	}
}

func TestProcessChapter_PreservesCompletedChunkTranslationsDuringRetry(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	ctx := context.Background()

	firstChunk := strings.Repeat("A", 1500)
	secondChunk := strings.Repeat("B", 1500)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(`<html><body><div id="chapter-content"><p>` + firstChunk + `</p><p>` + secondChunk + `</p></div></body></html>`))
	}))
	defer ts.Close()

	var novelID string
	err := db.QueryRowContext(ctx, "INSERT INTO novels (title_chinese, title_english, source_url) VALUES ('Retry', 'Retry', 'retry-url') RETURNING id").Scan(&novelID)
	if err != nil {
		t.Fatalf("failed inserting novel: %v", err)
	}

	var chapterID string
	err = db.QueryRowContext(ctx, "INSERT INTO chapters (novel_id, chapter_number, status, source_url) VALUES ($1, 1, 'pending', $2) RETURNING id", novelID, ts.URL).Scan(&chapterID)
	if err != nil {
		t.Fatalf("failed inserting chapter: %v", err)
	}

	_, err = db.ExecContext(ctx, `
		INSERT INTO chunks (chapter_id, chunk_order, raw_text, context_text, translated_text, status)
		VALUES
			($1, 0, $2, '', 'preserved translation', 'completed'),
			($1, 1, 'stale raw text', 'stale context', NULL, 'failed')
	`, chapterID, firstChunk)
	if err != nil {
		t.Fatalf("failed seeding chunks: %v", err)
	}

	mockLLM := &mockLLMClient{}
	orch := NewOrchestrator(
		db,
		scraper.NewScraper(scraper.NewDynamicRateLimiter(5, 10), nil),
		mockLLM,
		NewCancellationRegistry(),
		slog.Default(),
	)

	err = orch.processChapter(ctx, chapterID, novelID, ts.URL)
	if err != nil {
		t.Fatalf("processChapter failed: %v", err)
	}

	if len(mockLLM.CapturedRequests) != 1 {
		t.Fatalf("expected exactly 1 chunk translation request, got %d", len(mockLLM.CapturedRequests))
	}
	if mockLLM.CapturedRequests[0].ChunkText != secondChunk {
		t.Errorf("expected retry to translate only the unfinished chunk, got %q", mockLLM.CapturedRequests[0].ChunkText)
	}

	var chunk0Status, chunk0Raw, chunk0Translated string
	err = db.QueryRowContext(ctx, `
		SELECT status, raw_text, translated_text
		FROM chunks
		WHERE chapter_id = $1 AND chunk_order = 0
	`, chapterID).Scan(&chunk0Status, &chunk0Raw, &chunk0Translated)
	if err != nil {
		t.Fatalf("failed querying preserved chunk: %v", err)
	}
	if chunk0Status != "completed" {
		t.Errorf("expected chunk 0 to remain completed, got %q", chunk0Status)
	}
	if chunk0Raw != firstChunk {
		t.Errorf("expected chunk 0 raw_text to be preserved, got %q", chunk0Raw)
	}
	if chunk0Translated != "preserved translation" {
		t.Errorf("expected chunk 0 translation to be preserved, got %q", chunk0Translated)
	}

	var chunk1Status, chunk1Raw, chunk1Translated string
	err = db.QueryRowContext(ctx, `
		SELECT status, raw_text, translated_text
		FROM chunks
		WHERE chapter_id = $1 AND chunk_order = 1
	`, chapterID).Scan(&chunk1Status, &chunk1Raw, &chunk1Translated)
	if err != nil {
		t.Fatalf("failed querying retried chunk: %v", err)
	}
	if chunk1Status != "completed" {
		t.Errorf("expected chunk 1 to complete after retry, got %q", chunk1Status)
	}
	if chunk1Raw != secondChunk {
		t.Errorf("expected chunk 1 raw_text to be refreshed, got %q", chunk1Raw)
	}
	if chunk1Translated != "Mock translated text" {
		t.Errorf("expected chunk 1 to receive a fresh translation, got %q", chunk1Translated)
	}
}

func TestWorkerLoop_ContextCancellation(t *testing.T) {
	// We want to test that when context is cancelled during the sleep backoff, it exits promptly.
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	orch := NewOrchestrator(db, nil, nil, nil, slog.Default())

	ctx, cancel := context.WithCancel(context.Background())

	doneCh := make(chan struct{})
	go func() {
		orch.workerLoop(ctx, 1)
		close(doneCh)
	}()

	// Let the worker start the loop and enter backoff
	time.Sleep(100 * time.Millisecond)

	startTime := time.Now()
	cancel() // Trigger cancellation

	select {
	case <-doneCh:
		elapsed := time.Since(startTime)
		// Should exit almost immediately, well before the 5 second backoff
		if elapsed > 1*time.Second {
			t.Errorf("workerLoop took too long to exit: %v", elapsed)
		}
	case <-time.After(2 * time.Second):
		t.Errorf("workerLoop did not exit after context cancellation")
	}
}

func TestSchemaConstraints(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	ctx := context.Background()

	// Should succeed (valid status)
	_, err := db.ExecContext(ctx, "INSERT INTO novels (title_chinese, title_english, source_url, status) VALUES ('A', 'A', 'url_valid', 'ongoing')")
	if err != nil {
		t.Fatalf("expected success for valid status 'ongoing', got: %v", err)
	}

	// Should fail (invalid status)
	_, err = db.ExecContext(ctx, "INSERT INTO novels (title_chinese, title_english, source_url, status) VALUES ('B', 'B', 'url_invalid', 'invalid_status_xyz')")
	if err == nil {
		t.Errorf("expected failure for invalid status 'invalid_status_xyz', but insert succeeded")
	}
}

// ---------------------------------------------------------------------------
// Prompt refactor tests
// ---------------------------------------------------------------------------

func TestOrchestrator_DefaultPrompt(t *testing.T) {
	orch := NewOrchestrator(nil, nil, nil, nil, slog.Default())

	got := orch.GetSystemPrompt()
	if got != translator.DefaultSystemPrompt {
		t.Errorf("expected default system prompt from translator.DefaultSystemPrompt, got length %d", len(got))
	}
}

func TestOrchestrator_UpdateSystemPrompt(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	ctx := context.Background()

	var novelID string
	db.QueryRowContext(ctx, "INSERT INTO novels (title_chinese, title_english, source_url) VALUES ('P', 'P', 'urlP') RETURNING id").Scan(&novelID)

	var chapterID string
	db.QueryRowContext(ctx, "INSERT INTO chapters (novel_id, chapter_number, status) VALUES ($1, 1, 'translating') RETURNING id", novelID).Scan(&chapterID)

	db.ExecContext(ctx, "INSERT INTO chunks (chapter_id, chunk_order, raw_text, status) VALUES ($1, 0, 'test text', 'pending')", chapterID)

	mockLLM := &mockLLMClient{}
	orch := NewOrchestrator(db, &scraper.Scraper{}, mockLLM, NewCancellationRegistry(), slog.Default())

	customPrompt := "Custom translation prompt for testing"
	orch.UpdateSystemPrompt(customPrompt)

	err := orch.translateChunks(ctx, chapterID, novelID)
	if err != nil {
		t.Fatalf("translateChunks failed: %v", err)
	}

	if len(mockLLM.CapturedRequests) != 1 {
		t.Fatalf("expected 1 captured request, got %d", len(mockLLM.CapturedRequests))
	}

	if mockLLM.CapturedRequests[0].SystemPrompt != customPrompt {
		t.Errorf("expected custom prompt %q, got %q", customPrompt, mockLLM.CapturedRequests[0].SystemPrompt)
	}
}

func TestOrchestrator_UpdateSystemPrompt_EmptyIgnored(t *testing.T) {
	orch := NewOrchestrator(nil, nil, nil, nil, slog.Default())

	originalPrompt := orch.GetSystemPrompt()

	// Try to set empty prompts
	orch.UpdateSystemPrompt("")
	orch.UpdateSystemPrompt("   ")
	orch.UpdateSystemPrompt("\t\n")

	got := orch.GetSystemPrompt()
	if got != originalPrompt {
		t.Errorf("empty prompt should not replace existing prompt; length changed from %d to %d", len(originalPrompt), len(got))
	}
}

func TestOrchestrator_ExtractionPersistence(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	ctx := context.Background()

	var novelID string
	db.QueryRowContext(ctx, "INSERT INTO novels (title_chinese, title_english, source_url) VALUES ('E', 'E', 'urlE') RETURNING id").Scan(&novelID)

	var chapterID string
	db.QueryRowContext(ctx, "INSERT INTO chapters (novel_id, chapter_number, status) VALUES ($1, 1, 'translating') RETURNING id", novelID).Scan(&chapterID)

	db.ExecContext(ctx, "INSERT INTO chunks (chapter_id, chunk_order, raw_text, status) VALUES ($1, 0, 'some chinese text', 'pending')", chapterID)

	// Mock LLM that returns extracted entities
	mockLLM := &mockLLMClientWithEntities{
		entities: []translator.ExtractedEntity{
			{Source: "某某宗", Suggested: "Some Sect"},
			{Source: "天河剑诀", Suggested: "Heavenly River Sword Art"},
		},
	}

	orch := NewOrchestrator(db, &scraper.Scraper{}, mockLLM, NewCancellationRegistry(), slog.Default())

	err := orch.translateChunks(ctx, chapterID, novelID)
	if err != nil {
		t.Fatalf("translateChunks failed: %v", err)
	}

	// Verify entities persisted as pending_review
	rows, err := db.QueryContext(ctx, "SELECT source_term, status FROM glossary_terms WHERE novel_id = $1 ORDER BY source_term", novelID)
	if err != nil {
		t.Fatalf("failed querying glossary: %v", err)
	}
	defer rows.Close()

	found := make(map[string]string)
	for rows.Next() {
		var term, status string
		rows.Scan(&term, &status)
		found[term] = status
	}

	if len(found) != 2 {
		t.Fatalf("expected 2 glossary entries, got %d: %v", len(found), found)
	}

	for _, entity := range []string{"某某宗", "天河剑诀"} {
		status, ok := found[entity]
		if !ok {
			t.Errorf("expected entity %q in glossary_terms, not found", entity)
		} else if status != "pending_review" {
			t.Errorf("expected status 'pending_review' for %q, got %q", entity, status)
		}
	}
}

// mockLLMClientWithEntities returns configurable extracted entities.
type mockLLMClientWithEntities struct {
	entities []translator.ExtractedEntity
}

func (m *mockLLMClientWithEntities) Translate(ctx context.Context, req translator.TranslateRequest) (translator.TranslateResponse, error) {
	return translator.TranslateResponse{
		TranslatedText:    "Mock translated text with entities",
		ExtractedEntities: m.entities,
	}, nil
}
