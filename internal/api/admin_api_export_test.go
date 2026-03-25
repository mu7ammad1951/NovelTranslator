package api

import (
	"archive/zip"
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/mu7ammad1951/NovelTranslator/internal/api/testutil"
	"github.com/mu7ammad1951/NovelTranslator/internal/exporter"
	"github.com/mu7ammad1951/NovelTranslator/internal/orchestrator"
)

func TestHandleExportNovelEPUB_Success(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	novelID := seedNovel(t, db, "Export Novel", "导出小说")
	chapterOne := seedChapter(t, db, novelID, 1, "Opening", "completed")
	chapterTwo := seedChapter(t, db, novelID, 2, "Middle", "completed")
	seedChunk(t, db, chapterOne, 0, "First chapter content.")
	seedChunk(t, db, chapterTwo, 0, "Second chapter content.")

	server := NewAdminServer(
		db,
		orchestrator.NewCancellationRegistry(),
		testAdminToken,
		nil,
		exporter.NewService(db),
		nil,
		nil,
	)
	router := chi.NewRouter()
	server.RegisterRoutes(router)

	req, _ := http.NewRequest(http.MethodGet, "/api/admin/novels/"+novelID+"/export/epub", nil)
	req.Header.Set("Authorization", "Bearer "+generateTestJWTWithRole("editor"))
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
	if got := rr.Header().Get("Content-Type"); got != "application/epub+zip" {
		t.Fatalf("expected application/epub+zip, got %q", got)
	}
	if got := rr.Header().Get("Content-Disposition"); !strings.Contains(got, "attachment") || !strings.Contains(got, "export-novel.epub") {
		t.Fatalf("expected attachment filename header, got %q", got)
	}

	zipReader, err := zip.NewReader(bytes.NewReader(rr.Body.Bytes()), int64(rr.Body.Len()))
	if err != nil {
		t.Fatalf("expected response body to be a zip/epub: %v", err)
	}

	foundChapter := false
	for _, file := range zipReader.File {
		if strings.HasSuffix(file.Name, "chapter-001.xhtml") {
			foundChapter = true
			break
		}
	}
	if !foundChapter {
		t.Fatal("expected EPUB archive to contain exported chapter content")
	}
}

func TestHandleExportNovelEPUB_NovelNotFound(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	server := NewAdminServer(
		db,
		orchestrator.NewCancellationRegistry(),
		testAdminToken,
		nil,
		exporter.NewService(db),
		nil,
		nil,
	)
	router := chi.NewRouter()
	server.RegisterRoutes(router)

	req, _ := http.NewRequest(http.MethodGet, "/api/admin/novels/00000000-0000-0000-0000-000000000000/export/epub", nil)
	req.Header.Set("Authorization", "Bearer "+generateTestJWT())
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestHandleExportNovelEPUB_NoCompletedChapters(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	novelID := seedNovel(t, db, "No Chapters", "无章节")
	seedChapter(t, db, novelID, 1, "Pending", "pending")

	server := NewAdminServer(
		db,
		orchestrator.NewCancellationRegistry(),
		testAdminToken,
		nil,
		exporter.NewService(db),
		nil,
		nil,
	)
	router := chi.NewRouter()
	server.RegisterRoutes(router)

	req, _ := http.NewRequest(http.MethodGet, "/api/admin/novels/"+novelID+"/export/epub", nil)
	req.Header.Set("Authorization", "Bearer "+generateTestJWT())
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestHandleExportNovelEPUB_AuthAndRole(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	var novelID string
	err := db.QueryRowContext(context.Background(), `
		INSERT INTO novels (title_chinese, title_english, source_url)
		VALUES ('权限导出', 'Auth Export', 'https://example.com/auth-export')
		RETURNING id
	`).Scan(&novelID)
	if err != nil {
		t.Fatalf("failed inserting novel: %v", err)
	}

	server := NewAdminServer(
		db,
		orchestrator.NewCancellationRegistry(),
		testAdminToken,
		nil,
		exporter.NewService(db),
		nil,
		nil,
	)
	router := chi.NewRouter()
	server.RegisterRoutes(router)

	t.Run("missing auth header", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodGet, "/api/admin/novels/"+novelID+"/export/epub", nil)
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, req)

		if rr.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d: %s", rr.Code, rr.Body.String())
		}
	})

	t.Run("reader role forbidden", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodGet, "/api/admin/novels/"+novelID+"/export/epub", nil)
		req.Header.Set("Authorization", "Bearer "+generateTestJWTWithRole("reader"))
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, req)

		if rr.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d: %s", rr.Code, rr.Body.String())
		}
	})
}
