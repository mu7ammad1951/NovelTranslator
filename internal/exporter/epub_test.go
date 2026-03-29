package exporter

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/mu7ammad1951/NovelTranslator/internal/api/testutil"
)

func TestBuildNovelEPUB_CompletedChaptersOnlyAndOrdered(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	novelID := seedExportNovel(t, db, "Test Novel", "测试小说")
	completedChapterID := seedExportChapter(t, db, novelID, 2, "", "completed")
	failedChapterID := seedExportChapter(t, db, novelID, 3, "Failed Chapter", "failed")
	decimalChapterID := seedExportChapter(t, db, novelID, 10.5, "Interlude", "completed")

	seedExportChunk(t, db, completedChapterID, 1, "World")
	seedExportChunk(t, db, completedChapterID, 0, "Hello")
	seedExportChunk(t, db, decimalChapterID, 0, "Later chapter")
	seedExportChunk(t, db, failedChapterID, 0, "Should never appear")

	seedGlossaryTerm(t, db, novelID, "灵气", "spiritual energy", stringPtr("Core cultivation term"), "approved")
	seedGlossaryTerm(t, db, novelID, "禁术", "forbidden art", nil, "rejected")

	service := NewService(db)

	filename, epubBytes, err := service.BuildNovelEPUB(context.Background(), novelID, ExportOptions{
		IncludeGlossary:  true,
		IncludeTitlePage: true,
	})
	if err != nil {
		t.Fatalf("BuildNovelEPUB returned error: %v", err)
	}

	if filename != "test-novel.epub" {
		t.Fatalf("expected filename %q, got %q", "test-novel.epub", filename)
	}

	entries := unzipEPUBEntries(t, epubBytes)
	titlePage := mustReadEPUBEntryBySuffix(t, entries, "title.xhtml")
	chapterOne := mustReadEPUBEntryBySuffix(t, entries, "chapter-001.xhtml")
	chapterTwo := mustReadEPUBEntryBySuffix(t, entries, "chapter-002.xhtml")
	glossary := mustReadEPUBEntryBySuffix(t, entries, "glossary.xhtml")

	if !strings.Contains(titlePage, "Test Novel") || !strings.Contains(titlePage, "测试小说") {
		t.Fatalf("expected title page to contain both titles, got %q", titlePage)
	}

	if !strings.Contains(chapterOne, "<h1>Chapter 2</h1>") {
		t.Fatalf("expected first exported chapter to be chapter 2, got %q", chapterOne)
	}
	if !strings.Contains(chapterOne, "<p>Hello</p>") || !strings.Contains(chapterOne, "<p>World</p>") {
		t.Fatalf("expected first chapter body to contain aggregated translated chunk content, got %q", chapterOne)
	}
	if strings.Index(chapterOne, "Hello") > strings.Index(chapterOne, "World") {
		t.Fatalf("expected chunk content to preserve chunk order, got %q", chapterOne)
	}

	if !strings.Contains(chapterTwo, "<h1>Chapter 10.5 — Interlude</h1>") {
		t.Fatalf("expected second exported chapter to be decimal chapter 10.5, got %q", chapterTwo)
	}
	if !strings.Contains(chapterTwo, "Later chapter") {
		t.Fatalf("expected second chapter body to contain translated content, got %q", chapterTwo)
	}

	allText := joinEPUBEntries(entries)
	if strings.Contains(allText, "Failed Chapter") || strings.Contains(allText, "Should never appear") {
		t.Fatalf("expected failed chapter data to be absent from export, got %q", allText)
	}

	if !strings.Contains(glossary, "spiritual energy") || strings.Contains(glossary, "forbidden art") {
		t.Fatalf("expected glossary page to include only approved terms, got %q", glossary)
	}
}

func TestBuildNovelEPUB_OptionalGlossary(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	novelID := seedExportNovel(t, db, "Glossary Toggle", "词汇切换")
	chapterID := seedExportChapter(t, db, novelID, 1, "Start", "completed")
	seedExportChunk(t, db, chapterID, 0, "Content")
	seedGlossaryTerm(t, db, novelID, "道", "dao", nil, "approved")

	service := NewService(db)

	_, epubBytes, err := service.BuildNovelEPUB(context.Background(), novelID, ExportOptions{
		IncludeGlossary:  false,
		IncludeTitlePage: false,
	})
	if err != nil {
		t.Fatalf("BuildNovelEPUB returned error: %v", err)
	}

	entries := unzipEPUBEntries(t, epubBytes)
	if _, ok := readEPUBEntryBySuffix(entries, "glossary.xhtml"); ok {
		t.Fatal("expected glossary page to be omitted when IncludeGlossary is false")
	}
	if _, ok := readEPUBEntryBySuffix(entries, "title.xhtml"); ok {
		t.Fatal("expected title page to be omitted when IncludeTitlePage is false")
	}
}

func TestBuildNovelEPUB_NoCompletedChapters(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	novelID := seedExportNovel(t, db, "Empty Export", "空导出")
	seedExportChapter(t, db, novelID, 1, "Pending", "pending")
	seedExportChapter(t, db, novelID, 2, "Failed", "failed")

	service := NewService(db)
	_, _, err := service.BuildNovelEPUB(context.Background(), novelID, ExportOptions{})
	if !errors.Is(err, ErrNoCompletedChapters) {
		t.Fatalf("expected ErrNoCompletedChapters, got %v", err)
	}
}

func TestBuildNovelEPUB_NovelNotFound(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	service := NewService(db)
	_, _, err := service.BuildNovelEPUB(context.Background(), "00000000-0000-0000-0000-000000000000", ExportOptions{})
	if !errors.Is(err, ErrNovelNotFound) {
		t.Fatalf("expected ErrNovelNotFound, got %v", err)
	}
}

func seedExportNovel(t *testing.T, db *sql.DB, titleEnglish, titleChinese string) string {
	t.Helper()

	var novelID string
	err := db.QueryRowContext(context.Background(), `
		INSERT INTO novels (title_chinese, title_english, source_url)
		VALUES ($1, $2, $3)
		RETURNING id
	`, titleChinese, titleEnglish, "https://example.com/"+sanitizeFilename(titleEnglish)).Scan(&novelID)
	if err != nil {
		t.Fatalf("failed inserting novel: %v", err)
	}

	return novelID
}

func seedExportChapter(t *testing.T, db *sql.DB, novelID string, chapterNumber float64, title string, status string) string {
	t.Helper()

	var chapterID string
	err := db.QueryRowContext(context.Background(), `
		INSERT INTO chapters (novel_id, chapter_number, title, status)
		VALUES ($1, $2, NULLIF($3, ''), $4)
		RETURNING id
	`, novelID, chapterNumber, title, status).Scan(&chapterID)
	if err != nil {
		t.Fatalf("failed inserting chapter: %v", err)
	}

	return chapterID
}

func seedExportChunk(t *testing.T, db *sql.DB, chapterID string, chunkOrder int, translatedText string) {
	t.Helper()

	_, err := db.ExecContext(context.Background(), `
		INSERT INTO chunks (chapter_id, chunk_order, raw_text, translated_text, status)
		VALUES ($1, $2, 'raw', $3, 'completed')
	`, chapterID, chunkOrder, translatedText)
	if err != nil {
		t.Fatalf("failed inserting chunk: %v", err)
	}
}

func seedGlossaryTerm(t *testing.T, db *sql.DB, novelID, sourceTerm, translatedTerm string, notes *string, status string) {
	t.Helper()

	_, err := db.ExecContext(context.Background(), `
		INSERT INTO glossary_terms (novel_id, source_term, translated_term, notes, status)
		VALUES ($1, $2, $3, $4, $5)
	`, novelID, sourceTerm, translatedTerm, notes, status)
	if err != nil {
		t.Fatalf("failed inserting glossary term: %v", err)
	}
}

func unzipEPUBEntries(t *testing.T, data []byte) map[string]string {
	t.Helper()

	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("failed opening EPUB zip: %v", err)
	}

	entries := make(map[string]string, len(reader.File))
	for _, file := range reader.File {
		rc, err := file.Open()
		if err != nil {
			t.Fatalf("failed opening %s: %v", file.Name, err)
		}

		payload, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatalf("failed reading %s: %v", file.Name, err)
		}

		entries[file.Name] = string(payload)
	}

	return entries
}

func mustReadEPUBEntryBySuffix(t *testing.T, entries map[string]string, suffix string) string {
	t.Helper()

	entry, ok := readEPUBEntryBySuffix(entries, suffix)
	if !ok {
		t.Fatalf("expected EPUB to contain a file ending with %q", suffix)
	}

	return entry
}

func readEPUBEntryBySuffix(entries map[string]string, suffix string) (string, bool) {
	for name, content := range entries {
		if strings.HasSuffix(name, suffix) {
			return content, true
		}
	}

	return "", false
}

func joinEPUBEntries(entries map[string]string) string {
	var builder strings.Builder
	for _, content := range entries {
		builder.WriteString(content)
		builder.WriteString("\n")
	}
	return builder.String()
}

func stringPtr(value string) *string {
	return &value
}
