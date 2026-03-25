package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/mu7ammad1951/NovelTranslator/internal/api/testutil"
)

// ---------------------------------------------------------------------------
// Seed helpers
// ---------------------------------------------------------------------------

// seedNovel inserts a novel and returns its id.
func seedNovel(t *testing.T, db *sql.DB, titleEn, titleCn string) string {
	t.Helper()
	var id string
	err := db.QueryRowContext(context.Background(), `
		INSERT INTO novels (title_chinese, title_english, source_url)
		VALUES ($1, $2, $3)
		RETURNING id
	`, titleCn, titleEn, "http://example.com/"+titleEn).Scan(&id)
	if err != nil {
		t.Fatalf("seedNovel: %v", err)
	}
	return id
}

// seedChapter inserts a chapter and returns its id.
func seedChapter(t *testing.T, db *sql.DB, novelID string, num int, title, status string) string {
	t.Helper()
	var id string
	err := db.QueryRowContext(context.Background(), `
		INSERT INTO chapters (novel_id, chapter_number, title, status)
		VALUES ($1, $2, $3, $4)
		RETURNING id
	`, novelID, num, title, status).Scan(&id)
	if err != nil {
		t.Fatalf("seedChapter: %v", err)
	}
	return id
}

// seedChunk inserts a chunk for the given chapter.
func seedChunk(t *testing.T, db *sql.DB, chapterID string, order int, translatedText string) {
	t.Helper()
	_, err := db.ExecContext(context.Background(), `
		INSERT INTO chunks (chapter_id, chunk_order, raw_text, translated_text, status)
		VALUES ($1, $2, 'raw', $3, 'completed')
	`, chapterID, order, translatedText)
	if err != nil {
		t.Fatalf("seedChunk: %v", err)
	}
}

// newReaderRouter creates a chi router wired to a ReaderServer for testing.
func newReaderRouter(t *testing.T) (*chi.Mux, *sql.DB, func()) {
	t.Helper()
	db, cleanup := testutil.SetupTestDB(t)
	server := NewReaderServer(db)
	r := chi.NewRouter()
	server.RegisterRoutes(r)
	return r, db, cleanup
}

// ---------------------------------------------------------------------------
// Tests
// ---------------------------------------------------------------------------

func TestReaderListNovels(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	server := NewReaderServer(db)
	r := chi.NewRouter()
	server.RegisterRoutes(r)

	// Seed two novels – "Beta" and "Alpha"; expect alphabetical ordering.
	seedNovel(t, db, "Beta Novel", "贝塔")
	seedNovel(t, db, "Alpha Novel", "阿尔法")

	req, _ := http.NewRequest("GET", "/api/novels", nil)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var items []novelListItem
	if err := json.NewDecoder(rr.Body).Decode(&items); err != nil {
		t.Fatalf("failed decoding response: %v", err)
	}

	if len(items) != 2 {
		t.Fatalf("expected 2 novels, got %d", len(items))
	}

	// Alphabetical order by title_english.
	if items[0].TitleEnglish != "Alpha Novel" {
		t.Errorf("expected first novel 'Alpha Novel', got %q", items[0].TitleEnglish)
	}
	if items[1].TitleEnglish != "Beta Novel" {
		t.Errorf("expected second novel 'Beta Novel', got %q", items[1].TitleEnglish)
	}
}

func TestReaderGetNovel_CompletedChaptersOnly(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	server := NewReaderServer(db)
	r := chi.NewRouter()
	server.RegisterRoutes(r)

	novelID := seedNovel(t, db, "Test Novel", "测试小说")
	seedChapter(t, db, novelID, 1, "Chapter 1", "completed")
	seedChapter(t, db, novelID, 2, "Chapter 2", "pending")
	seedChapter(t, db, novelID, 3, "Chapter 3", "completed")
	seedChapter(t, db, novelID, 4, "Chapter 4", "failed")

	req, _ := http.NewRequest("GET", "/api/novels/"+novelID, nil)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var resp novelDetailResponse
	if err := json.NewDecoder(rr.Body).Decode(&resp); err != nil {
		t.Fatalf("failed decoding response: %v", err)
	}

	if resp.Novel.ID != novelID {
		t.Errorf("expected novel ID %s, got %s", novelID, resp.Novel.ID)
	}

	// Only chapters 1 and 3 are completed.
	if len(resp.Chapters) != 2 {
		t.Fatalf("expected 2 completed chapters, got %d", len(resp.Chapters))
	}
	if resp.Chapters[0].ChapterNumber != 1 {
		t.Errorf("expected first chapter number 1, got %g", resp.Chapters[0].ChapterNumber)
	}
	if resp.Chapters[1].ChapterNumber != 3 {
		t.Errorf("expected second chapter number 3, got %g", resp.Chapters[1].ChapterNumber)
	}
}

func TestReaderGetChapter_ContentAndNavigation(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	server := NewReaderServer(db)
	r := chi.NewRouter()
	server.RegisterRoutes(r)

	novelID := seedNovel(t, db, "Nav Novel", "导航小说")
	ch1 := seedChapter(t, db, novelID, 1, "Chapter 1", "completed")
	ch2 := seedChapter(t, db, novelID, 2, "Chapter 2", "completed")
	ch3 := seedChapter(t, db, novelID, 3, "Chapter 3", "completed")

	// Seed chunks for chapter 2.
	seedChunk(t, db, ch2, 1, "Hello")
	seedChunk(t, db, ch2, 2, "World!")

	// Request chapter 2 — should have prev=ch1, next=ch3.
	req, _ := http.NewRequest("GET", "/api/chapters/"+ch2, nil)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var resp chapterDetailResponse
	if err := json.NewDecoder(rr.Body).Decode(&resp); err != nil {
		t.Fatalf("failed decoding response: %v", err)
	}

	// Verify content concatenation preserves the chunk boundary.
	if resp.Content != "Hello\n\nWorld!" {
		t.Errorf("expected content %q, got %q", "Hello\n\nWorld!", resp.Content)
	}

	// Verify navigation.
	if resp.PrevChapterID == nil || *resp.PrevChapterID != ch1 {
		t.Errorf("expected prev_chapter_id=%s, got %v", ch1, resp.PrevChapterID)
	}
	if resp.NextChapterID == nil || *resp.NextChapterID != ch3 {
		t.Errorf("expected next_chapter_id=%s, got %v", ch3, resp.NextChapterID)
	}

	// Request chapter 1 — should have prev=nil, next=ch2.
	req, _ = http.NewRequest("GET", "/api/chapters/"+ch1, nil)
	rr = httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var resp1 chapterDetailResponse
	if err := json.NewDecoder(rr.Body).Decode(&resp1); err != nil {
		t.Fatalf("failed decoding response: %v", err)
	}
	if resp1.PrevChapterID != nil {
		t.Errorf("expected prev_chapter_id=nil for first chapter, got %v", resp1.PrevChapterID)
	}
	if resp1.NextChapterID == nil || *resp1.NextChapterID != ch2 {
		t.Errorf("expected next_chapter_id=%s, got %v", ch2, resp1.NextChapterID)
	}

	// Request chapter 3 — should have prev=ch2, next=nil.
	req, _ = http.NewRequest("GET", "/api/chapters/"+ch3, nil)
	rr = httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var resp3 chapterDetailResponse
	if err := json.NewDecoder(rr.Body).Decode(&resp3); err != nil {
		t.Fatalf("failed decoding response: %v", err)
	}
	if resp3.PrevChapterID == nil || *resp3.PrevChapterID != ch2 {
		t.Errorf("expected prev_chapter_id=%s, got %v", ch2, resp3.PrevChapterID)
	}
	if resp3.NextChapterID != nil {
		t.Errorf("expected next_chapter_id=nil for last chapter, got %v", resp3.NextChapterID)
	}
}

func TestReaderGetNovel_NotFound(t *testing.T) {
	r, _, cleanup := newReaderRouter(t)
	defer cleanup()

	req, _ := http.NewRequest("GET", "/api/novels/00000000-0000-0000-0000-000000000000", nil)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", rr.Code)
	}
}

func TestReaderGetChapter_NotFound(t *testing.T) {
	r, _, cleanup := newReaderRouter(t)
	defer cleanup()

	req, _ := http.NewRequest("GET", "/api/chapters/00000000-0000-0000-0000-000000000000", nil)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", rr.Code)
	}
}

func TestReaderCORSHeaders(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	server := NewReaderServer(db)

	t.Run("Wildcard Origin", func(t *testing.T) {
		r := chi.NewRouter()
		r.Use(NewCORSMiddleware("")) // Empty = wildcard
		server.RegisterRoutes(r)

		req, _ := http.NewRequest("OPTIONS", "/api/novels", nil)
		rr := httptest.NewRecorder()
		r.ServeHTTP(rr, req)

		if rr.Code != http.StatusNoContent {
			t.Errorf("expected 204 for OPTIONS, got %d", rr.Code)
		}
		if got := rr.Header().Get("Access-Control-Allow-Origin"); got != "*" {
			t.Errorf("expected CORS origin '*', got %q", got)
		}
	})

	t.Run("Specific Origin", func(t *testing.T) {
		r := chi.NewRouter()
		r.Use(NewCORSMiddleware("http://trusted.com"))
		server.RegisterRoutes(r)

		req, _ := http.NewRequest("GET", "/api/novels", nil)
		rr := httptest.NewRecorder()
		r.ServeHTTP(rr, req)

		if got := rr.Header().Get("Access-Control-Allow-Origin"); got != "http://trusted.com" {
			t.Errorf("expected CORS origin 'http://trusted.com', got %q", got)
		}
		if got := rr.Header().Get("Access-Control-Allow-Methods"); !strings.Contains(got, "DELETE") {
			t.Errorf("expected methods to include DELETE, got %q", got)
		}
		if got := rr.Header().Get("Access-Control-Allow-Headers"); !strings.Contains(got, "Authorization") {
			t.Errorf("expected headers to include Authorization, got %q", got)
		}
	})
}
