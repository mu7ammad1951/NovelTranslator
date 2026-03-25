package api

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/mu7ammad1951/NovelTranslator/internal/api/testutil"
	sharedcontent "github.com/mu7ammad1951/NovelTranslator/internal/content"
	"github.com/mu7ammad1951/NovelTranslator/internal/orchestrator"
)

func newAdminChapterEditRouter(db *sql.DB, registry *orchestrator.CancellationRegistry) *chi.Mux {
	server := NewAdminServer(db, registry, testAdminToken, nil, nil, nil, nil)
	r := chi.NewRouter()
	server.RegisterRoutes(r)
	return r
}

func performAuthorizedRequest(r http.Handler, method, path string, token string, body []byte) *httptest.ResponseRecorder {
	var reader *bytes.Reader
	if body == nil {
		reader = bytes.NewReader(nil)
	} else {
		reader = bytes.NewReader(body)
	}

	req, _ := http.NewRequest(method, path, reader)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	return rr
}

func TestHandleGetChapterForEdit(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	novelID := seedNovel(t, db, "Editable Novel", "可编辑小说")
	chapterID := seedChapter(t, db, novelID, 12, "Chapter Title", "completed")

	if _, err := db.ExecContext(context.Background(), `
		UPDATE chapters
		SET raw_content = $1
		WHERE id = $2
	`, "原始章节内容", chapterID); err != nil {
		t.Fatalf("failed seeding raw_content: %v", err)
	}

	seedChunk(t, db, chapterID, 1, "Second translated paragraph.")
	seedChunk(t, db, chapterID, 0, "First translated paragraph.")

	router := newAdminChapterEditRouter(db, orchestrator.NewCancellationRegistry())

	for _, role := range []string{"admin", "editor"} {
		t.Run(role, func(t *testing.T) {
			rr := performAuthorizedRequest(
				router,
				http.MethodGet,
				"/api/admin/chapters/"+chapterID,
				generateTestJWTWithRole(role),
				nil,
			)

			if rr.Code != http.StatusOK {
				t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
			}

			var resp chapterEditResponse
			if err := json.NewDecoder(rr.Body).Decode(&resp); err != nil {
				t.Fatalf("failed decoding response: %v", err)
			}

			if resp.Chapter.ID != chapterID {
				t.Fatalf("expected chapter ID %s, got %s", chapterID, resp.Chapter.ID)
			}
			if resp.Chapter.NovelID != novelID {
				t.Fatalf("expected novel ID %s, got %s", novelID, resp.Chapter.NovelID)
			}
			if resp.Chapter.ChapterNumber != 12 {
				t.Fatalf("expected chapter number 12, got %g", resp.Chapter.ChapterNumber)
			}
			if resp.Chapter.Title == nil || *resp.Chapter.Title != "Chapter Title" {
				t.Fatalf("expected title %q, got %v", "Chapter Title", resp.Chapter.Title)
			}
			if resp.Chapter.Status != "completed" {
				t.Fatalf("expected status completed, got %q", resp.Chapter.Status)
			}
			if resp.Chapter.ErrorLog != nil {
				t.Fatalf("expected nil error_log, got %v", resp.Chapter.ErrorLog)
			}
			if resp.RawContent != "原始章节内容" {
				t.Fatalf("expected raw_content to round-trip, got %q", resp.RawContent)
			}
			if resp.TranslatedContent != "First translated paragraph.\n\nSecond translated paragraph." {
				t.Fatalf("expected aggregated translated content, got %q", resp.TranslatedContent)
			}
		})
	}
}

func TestChapterEditEndpointsPermissions(t *testing.T) {
	tests := []struct {
		name           string
		method         string
		body           []byte
		expectedByRole map[string]int
	}{
		{
			name:   "get",
			method: http.MethodGet,
			expectedByRole: map[string]int{
				"admin":           http.StatusOK,
				"editor":          http.StatusOK,
				"reader":          http.StatusForbidden,
				"unauthenticated": http.StatusUnauthorized,
			},
		},
		{
			name:   "put",
			method: http.MethodPut,
			body:   mustMarshalJSON(t, map[string]string{"title": "Edited", "translated_content": "Edited content"}),
			expectedByRole: map[string]int{
				"admin":           http.StatusOK,
				"editor":          http.StatusOK,
				"reader":          http.StatusForbidden,
				"unauthenticated": http.StatusUnauthorized,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, cleanup := testutil.SetupTestDB(t)
			defer cleanup()

			novelID := seedNovel(t, db, "Permissions Novel", "权限小说")
			chapterID := seedChapter(t, db, novelID, 1, "Chapter 1", "completed")
			seedChunk(t, db, chapterID, 0, "Existing content")

			router := newAdminChapterEditRouter(db, orchestrator.NewCancellationRegistry())

			cases := []struct {
				name   string
				token  string
				status int
			}{
				{name: "admin", token: generateTestJWTWithRole("admin"), status: tt.expectedByRole["admin"]},
				{name: "editor", token: generateTestJWTWithRole("editor"), status: tt.expectedByRole["editor"]},
				{name: "reader", token: generateTestJWTWithRole("reader"), status: tt.expectedByRole["reader"]},
				{name: "unauthenticated", token: "", status: tt.expectedByRole["unauthenticated"]},
			}

			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					path := "/api/admin/chapters/" + chapterID
					rr := performAuthorizedRequest(router, tt.method, path, tc.token, tt.body)
					if rr.Code != tc.status {
						t.Fatalf("expected %d, got %d: %s", tc.status, rr.Code, rr.Body.String())
					}
				})
			}
		})
	}
}

func TestHandleUpdateChapterPersistsRenderedContent(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	ctx := context.Background()

	novelID := seedNovel(t, db, "Persistence Novel", "持久化小说")
	chapterID := seedChapter(t, db, novelID, 7, "Old Chapter Title", "failed")

	if _, err := db.ExecContext(ctx, `
		UPDATE chapters
		SET raw_content = $1, error_log = $2
		WHERE id = $3
	`, "原始中文内容", "previous failure", chapterID); err != nil {
		t.Fatalf("failed preparing chapter: %v", err)
	}

	var oldChunkOneID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO chunks (chapter_id, chunk_order, raw_text, translated_text, status)
		VALUES ($1, 0, 'old raw 1', 'Old translated 1', 'completed')
		RETURNING id
	`, chapterID).Scan(&oldChunkOneID); err != nil {
		t.Fatalf("failed inserting old chunk 1: %v", err)
	}

	var oldChunkTwoID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO chunks (chapter_id, chunk_order, raw_text, translated_text, status)
		VALUES ($1, 1, 'old raw 2', 'Old translated 2', 'completed')
		RETURNING id
	`, chapterID).Scan(&oldChunkTwoID); err != nil {
		t.Fatalf("failed inserting old chunk 2: %v", err)
	}

	paragraphOne := strings.TrimSpace(strings.Repeat("alpha ", 200))
	paragraphTwo := strings.TrimSpace(strings.Repeat("beta ", 220))
	paragraphThree := strings.TrimSpace(strings.Repeat("gamma ", 210))
	translatedContent := strings.Join([]string{paragraphOne, paragraphTwo, paragraphThree}, "\n\n")

	payload := mustMarshalJSON(t, map[string]string{
		"title":              "Updated Chapter Title",
		"translated_content": translatedContent,
	})

	router := newAdminChapterEditRouter(db, orchestrator.NewCancellationRegistry())
	rr := performAuthorizedRequest(
		router,
		http.MethodPut,
		"/api/admin/chapters/"+chapterID,
		generateTestJWTWithRole("editor"),
		payload,
	)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var saveResp map[string]any
	if err := json.NewDecoder(rr.Body).Decode(&saveResp); err != nil {
		t.Fatalf("failed decoding save response: %v", err)
	}
	if saveResp["saved"] != true {
		t.Fatalf("expected saved=true, got %+v", saveResp)
	}
	if saveResp["chapter_id"] != chapterID {
		t.Fatalf("expected chapter_id %s, got %+v", chapterID, saveResp["chapter_id"])
	}

	var title sql.NullString
	var status string
	var errorLog sql.NullString
	if err := db.QueryRowContext(ctx, `
		SELECT title, status, error_log
		FROM chapters
		WHERE id = $1
	`, chapterID).Scan(&title, &status, &errorLog); err != nil {
		t.Fatalf("failed querying updated chapter: %v", err)
	}

	if !title.Valid || title.String != "Updated Chapter Title" {
		t.Fatalf("expected updated title, got %+v", title)
	}
	if status != "completed" {
		t.Fatalf("expected completed status, got %q", status)
	}
	if errorLog.Valid {
		t.Fatalf("expected cleared error_log, got %+v", errorLog)
	}

	var oldChunkCount int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM chunks
		WHERE id = $1 OR id = $2
	`, oldChunkOneID, oldChunkTwoID).Scan(&oldChunkCount); err != nil {
		t.Fatalf("failed checking old chunks: %v", err)
	}
	if oldChunkCount != 0 {
		t.Fatalf("expected old chunks to be deleted, found %d", oldChunkCount)
	}

	rows, err := db.QueryContext(ctx, `
		SELECT chunk_order, translated_text, status
		FROM chunks
		WHERE chapter_id = $1
		ORDER BY chunk_order ASC
	`, chapterID)
	if err != nil {
		t.Fatalf("failed querying rebuilt chunks: %v", err)
	}
	defer rows.Close()

	expectedChunks := []string{paragraphOne, paragraphTwo, paragraphThree}
	index := 0
	for rows.Next() {
		var chunkOrder int
		var translatedText sql.NullString
		var chunkStatus string
		if err := rows.Scan(&chunkOrder, &translatedText, &chunkStatus); err != nil {
			t.Fatalf("failed scanning rebuilt chunk: %v", err)
		}

		if chunkOrder != index {
			t.Fatalf("expected chunk_order %d, got %d", index, chunkOrder)
		}
		if !translatedText.Valid || translatedText.String != expectedChunks[index] {
			t.Fatalf("expected chunk %d text to match rebuilt content", index)
		}
		if chunkStatus != "completed" {
			t.Fatalf("expected chunk %d status completed, got %q", index, chunkStatus)
		}

		index++
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("rebuilt chunks rows error: %v", err)
	}
	if index != len(expectedChunks) {
		t.Fatalf("expected %d rebuilt chunks, got %d", len(expectedChunks), index)
	}

	storedContent, err := sharedcontent.LoadAggregatedTranslatedContent(ctx, db, chapterID)
	if err != nil {
		t.Fatalf("failed aggregating stored content: %v", err)
	}
	if storedContent != translatedContent {
		t.Fatalf("expected stored translated content to match edit payload")
	}

	readerRouter := chi.NewRouter()
	NewReaderServer(db).RegisterRoutes(readerRouter)

	readerResp := performAuthorizedRequest(readerRouter, http.MethodGet, "/api/chapters/"+chapterID, "", nil)
	if readerResp.Code != http.StatusOK {
		t.Fatalf("expected reader endpoint 200, got %d: %s", readerResp.Code, readerResp.Body.String())
	}

	var chapterResp chapterDetailResponse
	if err := json.NewDecoder(readerResp.Body).Decode(&chapterResp); err != nil {
		t.Fatalf("failed decoding reader chapter response: %v", err)
	}
	if chapterResp.Content != translatedContent {
		t.Fatalf("expected reader content to reflect manual edit")
	}
	if chapterResp.Chapter.Title == nil || *chapterResp.Chapter.Title != "Updated Chapter Title" {
		t.Fatalf("expected reader title to reflect manual edit, got %v", chapterResp.Chapter.Title)
	}
}

func TestHandleUpdateChapterCancelsActiveWork(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	novelID := seedNovel(t, db, "Cancellation Novel", "取消小说")
	chapterID := seedChapter(t, db, novelID, 3, "Cancelable Chapter", "translating")

	if _, err := db.ExecContext(context.Background(), `
		UPDATE chapters
		SET error_log = $1
		WHERE id = $2
	`, "translation still running", chapterID); err != nil {
		t.Fatalf("failed preparing translating chapter: %v", err)
	}

	registry := orchestrator.NewCancellationRegistry()
	chapterCtx, cancel := registry.Register(context.Background(), chapterID)
	defer cancel()

	cancelObserved := make(chan struct{})
	go func() {
		<-chapterCtx.Done()
		close(cancelObserved)
	}()

	payload := mustMarshalJSON(t, map[string]string{
		"title":              "Manually Completed Chapter",
		"translated_content": "Edited text that should immediately become the rendered reader content.",
	})

	router := newAdminChapterEditRouter(db, registry)
	rr := performAuthorizedRequest(
		router,
		http.MethodPut,
		"/api/admin/chapters/"+chapterID,
		generateTestJWTWithRole("editor"),
		payload,
	)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}

	select {
	case <-cancelObserved:
	case <-time.After(250 * time.Millisecond):
		t.Fatal("expected active chapter work to be canceled before save completed")
	}

	var status string
	var errorLog sql.NullString
	if err := db.QueryRowContext(context.Background(), `
		SELECT status, error_log
		FROM chapters
		WHERE id = $1
	`, chapterID).Scan(&status, &errorLog); err != nil {
		t.Fatalf("failed querying saved chapter: %v", err)
	}

	if status != "completed" {
		t.Fatalf("expected completed status after save, got %q", status)
	}
	if errorLog.Valid {
		t.Fatalf("expected error_log to be cleared, got %+v", errorLog)
	}
	if status == "scraping" || status == "translating" || status == "failed" {
		t.Fatalf("chapter should not remain in an active or failed state after save, got %q", status)
	}
}

func mustMarshalJSON(t *testing.T, value any) []byte {
	t.Helper()

	payload, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("failed marshaling json: %v", err)
	}

	return payload
}
