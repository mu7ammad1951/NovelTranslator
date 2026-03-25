package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/lib/pq"
	"github.com/mu7ammad1951/NovelTranslator/internal/exporter"
	"github.com/mu7ammad1951/NovelTranslator/internal/orchestrator"
	"github.com/mu7ammad1951/NovelTranslator/internal/scraper"
	"github.com/mu7ammad1951/NovelTranslator/internal/sweeper"
)

// OrchestratorAPI provides control over the translation system orchestration.
type OrchestratorAPI interface {
	GetSystemPrompt() string
	UpdateSystemPrompt(newPrompt string)
	Pause()
	Resume()
	IsPaused() bool
}

func parseOptionalBoolQuery(r *http.Request, key string, defaultValue bool) (bool, error) {
	rawValue := strings.TrimSpace(r.URL.Query().Get(key))
	if rawValue == "" {
		return defaultValue, nil
	}

	value, err := strconv.ParseBool(rawValue)
	if err != nil {
		return false, errors.New(key + " must be a boolean")
	}

	return value, nil
}

// AdminServer houses the handler dependencies for the admin REST API.
type AdminServer struct {
	db        *sql.DB
	registry  *orchestrator.CancellationRegistry
	jwtSecret string
	orchAPI   OrchestratorAPI
	exporter  *exporter.Service
	sweeper   sweeper.SweeperService
	scraper   *scraper.Scraper
}

// NewAdminServer constructs the Admin API dependencies.
// jwtSecret must be non-empty; the server will return 401 for requests without a valid JWT.
func NewAdminServer(db *sql.DB, registry *orchestrator.CancellationRegistry, jwtSecret string, orchAPI OrchestratorAPI, exp *exporter.Service, sw sweeper.SweeperService, scr *scraper.Scraper) *AdminServer {
	return &AdminServer{db: db, registry: registry, jwtSecret: jwtSecret, orchAPI: orchAPI, exporter: exp, sweeper: sw, scraper: scr}
}

// Old RequireAdminAuth has been removed in favor of JWT middleware.

// RegisterRoutes wires up the Chi router with all admin endpoints.
func (s *AdminServer) RegisterRoutes(r chi.Router) {
	r.Route("/api/admin", func(r chi.Router) {
		r.Use(NewAuthMiddleware(s.jwtSecret))

		// -------------------------------------------------------------------
		// Editor Level Permissions
		// -------------------------------------------------------------------
		r.Group(func(r chi.Router) {
			r.Use(RequireRole("admin", "editor"))

			// Glossary
			r.Get("/glossary/pending", s.handleGetPendingGlossary)
			r.Put("/glossary/{id}", s.handleUpdateGlossary)

			// Sweeps
			r.Get("/sweeps/open", s.handleGetOpenSweeps)
			r.Put("/sweeps/{id}/resolve", s.handleResolveSweep)

			// Chapters
			r.Get("/chapters/{id}", s.handleGetChapterForEdit)
			r.Put("/chapters/{id}", s.handleUpdateChapter)
			r.Post("/chapters/{id}/retranslate", s.handleRetranslateChapter)

			// Novels Data
			r.Get("/novels/{id}/status", s.handleNovelStatus)
			r.Get("/novels/{id}/glossary", s.handleGetNovelGlossary)
			r.Get("/novels/{id}/export/epub", s.handleExportNovelEPUB)
			r.Get("/novels/{id}/search", s.handleSearchNovelChunks)
			r.Post("/novels/{id}/replace", s.handleReplaceNovelChunks)

			// System Prompt Read (Editors can read the prompt, Admins can edit it)
			r.Get("/prompt", s.handleGetPrompt)
		})

		// -------------------------------------------------------------------
		// Admin Level Permissions
		// -------------------------------------------------------------------
		r.Group(func(r chi.Router) {
			r.Use(RequireRole("admin"))

			// Chapter Management & System Commands
			r.Delete("/chapters/{id}", s.handleDeleteChapter)

			// Novels Management
			r.Post("/novels", s.handleCreateNovel)
			r.Post("/novels/{id}/chapters", s.handleBatchAddChapters)
			r.Post("/novels/{id}/auto-import", s.handleAutoImportChapters)
			r.Post("/novels/{id}/restart", s.handleRestartFailed)
			r.Post("/novels/{id}/sweep", s.handleTriggerSweep)
			r.Patch("/novels/{id}/settings", s.handleUpdateNovelSettings)
			r.Delete("/novels/{id}", s.handleDeleteNovel)

			// Prompt Management
			r.Put("/prompt", s.handleUpdatePrompt)

			// System Control
			r.Post("/system/pause", s.handlePauseSystem)
			r.Post("/system/resume", s.handleResumeSystem)
			r.Get("/system/status", s.handleSystemStatus)

			// User Management
			r.Get("/users", s.handleGetUsers)
			r.Patch("/users/{id}/role", s.handleUpdateUserRole)
		})
	})

	r.Route("/api/auth", func(r chi.Router) {
		r.Post("/login", s.handleLogin)
	})
}

// ---------------------------------------------------------------------------
// Glossary Management
// ---------------------------------------------------------------------------

func (s *AdminServer) handleGetPendingGlossary(w http.ResponseWriter, r *http.Request) {
	pageStr := r.URL.Query().Get("page")
	limitStr := r.URL.Query().Get("limit")

	page := 1
	limit := 50

	if p, err := strconv.Atoi(pageStr); err == nil && p > 0 {
		page = p
	}
	if l, err := strconv.Atoi(limitStr); err == nil && l > 0 && l <= 1000 {
		limit = l
	}
	offset := (page - 1) * limit

	ctx := r.Context()
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, novel_id, source_term, translated_term, notes 
		FROM glossary_terms 
		WHERE status = 'pending_review'
		ORDER BY created_at ASC
		LIMIT $1 OFFSET $2
	`, limit, offset)
	if err != nil {
		http.Error(w, "Failed fetching glossary", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	type GlossaryItem struct {
		ID             string `json:"id"`
		NovelID        string `json:"novel_id"`
		SourceTerm     string `json:"source_term"`
		TranslatedTerm string `json:"translated_term"`
		Notes          string `json:"notes"`
	}

	var items []GlossaryItem
	for rows.Next() {
		var item GlossaryItem
		var notes sql.NullString
		if err := rows.Scan(&item.ID, &item.NovelID, &item.SourceTerm, &item.TranslatedTerm, &notes); err != nil {
			http.Error(w, "Error mapping results", http.StatusInternalServerError)
			return
		}
		if notes.Valid {
			item.Notes = notes.String
		}
		items = append(items, item)
	}

	if err := rows.Err(); err != nil {
		http.Error(w, "Error iterating results", http.StatusInternalServerError)
		return
	}

	writeJSON(w, items)
}

func (s *AdminServer) handleUpdateGlossary(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if id == "" {
		http.Error(w, "Missing ID", http.StatusBadRequest)
		return
	}

	var req struct {
		TranslatedTerm string `json:"translated_term"`
		Notes          string `json:"notes"`
		Status         string `json:"status"` // 'approved' or 'rejected'
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON body", http.StatusBadRequest)
		return
	}

	req.TranslatedTerm = strings.TrimSpace(req.TranslatedTerm)

	if req.Status != "approved" && req.Status != "rejected" {
		http.Error(w, "Status must be 'approved' or 'rejected'", http.StatusBadRequest)
		return
	}

	if req.Status == "approved" && req.TranslatedTerm == "" {
		http.Error(w, "Translated term cannot be empty for approved status", http.StatusBadRequest)
		return
	}

	ctx := r.Context()
	res, err := s.db.ExecContext(ctx, `
		UPDATE glossary_terms 
		SET translated_term = $1, notes = $2, status = $3, updated_at = NOW() 
		WHERE id = $4
	`, req.TranslatedTerm, req.Notes, req.Status, id)

	if err != nil {
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}

	affected, _ := res.RowsAffected()
	if affected == 0 {
		http.Error(w, "Item not found", http.StatusNotFound)
		return
	}

	w.WriteHeader(http.StatusOK)
}

// ---------------------------------------------------------------------------
// Sweep Flag Management
// ---------------------------------------------------------------------------

func (s *AdminServer) handleGetOpenSweeps(w http.ResponseWriter, r *http.Request) {
	pageStr := r.URL.Query().Get("page")
	limitStr := r.URL.Query().Get("limit")

	page := 1
	limit := 50

	if p, err := strconv.Atoi(pageStr); err == nil && p > 0 {
		page = p
	}
	if l, err := strconv.Atoi(limitStr); err == nil && l > 0 && l <= 1000 {
		limit = l
	}
	offset := (page - 1) * limit

	ctx := r.Context()
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, novel_id, issue_description 
		FROM translation_sweep_flags 
		WHERE status = 'open'
		ORDER BY created_at DESC
		LIMIT $1 OFFSET $2
	`, limit, offset)
	if err != nil {
		http.Error(w, "Failed fetching sweeps", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	type SweepFlag struct {
		ID               string `json:"id"`
		NovelID          string `json:"novel_id"`
		IssueDescription string `json:"issue_description"`
	}

	var flags []SweepFlag
	for rows.Next() {
		var flag SweepFlag
		if err := rows.Scan(&flag.ID, &flag.NovelID, &flag.IssueDescription); err != nil {
			http.Error(w, "Error mapping results", http.StatusInternalServerError)
			return
		}
		flags = append(flags, flag)
	}

	if err := rows.Err(); err != nil {
		http.Error(w, "Error iterating results", http.StatusInternalServerError)
		return
	}

	writeJSON(w, flags)
}

func (s *AdminServer) handleResolveSweep(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	res, err := s.db.ExecContext(r.Context(), `UPDATE translation_sweep_flags SET status = 'resolved', updated_at = NOW() WHERE id = $1`, id)
	if err != nil {
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}

	affected, _ := res.RowsAffected()
	if affected == 0 {
		http.Error(w, "Sweep flag not found", http.StatusNotFound)
		return
	}

	w.WriteHeader(http.StatusOK)
}

// ---------------------------------------------------------------------------
// Chapter Retranslation
// ---------------------------------------------------------------------------

func (s *AdminServer) handleRetranslateChapter(w http.ResponseWriter, r *http.Request) {
	chapterID := chi.URLParam(r, "id")
	ctx := r.Context()

	// Immediately halt any active translation workers for this chapter
	s.registry.Cancel(chapterID)

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		http.Error(w, "Database transaction error", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()

	// Delete all existing chunks for this chapter to ensure a clean slate
	_, err = tx.ExecContext(ctx, `
		DELETE FROM chunks 
		WHERE chapter_id = $1
	`, chapterID)
	if err != nil {
		http.Error(w, "Failed deleting old chunks", http.StatusInternalServerError)
		return
	}

	// Reset chapter to pending and clear error_log so Orchestrator picks it up again
	res, err := tx.ExecContext(ctx, `
		UPDATE chapters 
		SET status = 'pending', error_log = NULL, updated_at = NOW() 
		WHERE id = $1
	`, chapterID)
	if err != nil {
		http.Error(w, "Failed resetting chapter", http.StatusInternalServerError)
		return
	}

	affected, _ := res.RowsAffected()
	if affected == 0 {
		http.Error(w, "Chapter not found", http.StatusNotFound)
		return
	}

	if err := tx.Commit(); err != nil {
		http.Error(w, "Transaction commit failed", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
}

// ---------------------------------------------------------------------------
// Chapter Deletion
// ---------------------------------------------------------------------------

func (s *AdminServer) handleDeleteNovel(w http.ResponseWriter, r *http.Request) {
	novelID := chi.URLParam(r, "id")
	if novelID == "" {
		http.Error(w, "missing novel ID", http.StatusBadRequest)
		return
	}

	// Because of ON DELETE CASCADE on our schema, deleting the novel naturally drops chapters, chunks, glossary, and sweeps
	_, err := s.db.ExecContext(r.Context(), "DELETE FROM novels WHERE id = $1", novelID)
	if err != nil {
		log.Printf("error deleting novel: %v", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (s *AdminServer) handleDeleteChapter(w http.ResponseWriter, r *http.Request) {
	chapterID := chi.URLParam(r, "id")
	ctx := r.Context()

	// Cancel any active work before deleting
	s.registry.Cancel(chapterID)

	res, err := s.db.ExecContext(ctx, `DELETE FROM chapters WHERE id = $1`, chapterID)
	if err != nil {
		http.Error(w, "Failed deleting chapter", http.StatusInternalServerError)
		return
	}

	affected, _ := res.RowsAffected()
	if affected == 0 {
		http.Error(w, "Chapter not found", http.StatusNotFound)
		return
	}

	w.WriteHeader(http.StatusOK)
}

// ---------------------------------------------------------------------------
// Novel Management
// ---------------------------------------------------------------------------

func (s *AdminServer) handleCreateNovel(w http.ResponseWriter, r *http.Request) {
	var req struct {
		TitleChinese string `json:"title_chinese"`
		TitleEnglish string `json:"title_english"`
		SourceURL    string `json:"source_url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON body", http.StatusBadRequest)
		return
	}

	req.TitleChinese = strings.TrimSpace(req.TitleChinese)
	req.TitleEnglish = strings.TrimSpace(req.TitleEnglish)
	req.SourceURL = strings.TrimSpace(req.SourceURL)

	if req.TitleChinese == "" || req.TitleEnglish == "" || req.SourceURL == "" {
		http.Error(w, "title_chinese, title_english, and source_url are required", http.StatusBadRequest)
		return
	}

	var id string
	err := s.db.QueryRowContext(r.Context(), `
		INSERT INTO novels (title_chinese, title_english, source_url)
		VALUES ($1, $2, $3)
		RETURNING id
	`, req.TitleChinese, req.TitleEnglish, req.SourceURL).Scan(&id)
	if err != nil {
		if pgErr, ok := err.(*pq.Error); ok {
			if pgErr.Code == "23505" { // unique_violation
				http.Error(w, "A novel with this source_url already exists", http.StatusConflict)
				return
			}
		}
		http.Error(w, "Failed creating novel", http.StatusInternalServerError)
		return
	}

	writeJSON(w, map[string]string{
		"id":            id,
		"title_chinese": req.TitleChinese,
		"title_english": req.TitleEnglish,
		"source_url":    req.SourceURL,
	})
}

func (s *AdminServer) handleBatchAddChapters(w http.ResponseWriter, r *http.Request) {
	novelID := chi.URLParam(r, "id")
	ctx := r.Context()

	// Verify novel exists
	var exists bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM novels WHERE id = $1)`, novelID).Scan(&exists)
	if err != nil || !exists {
		http.Error(w, "Novel not found", http.StatusNotFound)
		return
	}

	var req struct {
		Chapters []struct {
			ChapterNumber float64 `json:"chapter_number"`
			Title         string  `json:"title"`
			SourceURL     string  `json:"source_url"`
		} `json:"chapters"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON body", http.StatusBadRequest)
		return
	}

	if len(req.Chapters) == 0 {
		http.Error(w, "At least one chapter is required", http.StatusBadRequest)
		return
	}

	inserted := 0
	skipped := 0
	var skippedNumbers []float64

	for _, ch := range req.Chapters {
		if ch.SourceURL == "" {
			skipped++
			skippedNumbers = append(skippedNumbers, ch.ChapterNumber)
			continue
		}

		res, err := s.db.ExecContext(ctx, `
			INSERT INTO chapters (novel_id, chapter_number, title, source_url, status)
			VALUES ($1, $2, NULLIF($3, ''), $4, 'pending')
			ON CONFLICT (novel_id, chapter_number) DO NOTHING
		`, novelID, ch.ChapterNumber, strings.TrimSpace(ch.Title), strings.TrimSpace(ch.SourceURL))
		if err != nil {
			http.Error(w, "Failed inserting chapter: "+err.Error(), http.StatusInternalServerError)
			return
		}

		affected, _ := res.RowsAffected()
		if affected > 0 {
			inserted++
		} else {
			skipped++
			skippedNumbers = append(skippedNumbers, ch.ChapterNumber)
		}
	}

	writeJSON(w, map[string]any{
		"inserted":        inserted,
		"skipped":         skipped,
		"skipped_numbers": skippedNumbers,
	})
}

func (s *AdminServer) handleAutoImportChapters(w http.ResponseWriter, r *http.Request) {
	novelID := chi.URLParam(r, "id")
	if novelID == "" {
		http.Error(w, "Invalid novel ID", http.StatusBadRequest)
		return
	}

	var req struct {
		TocUrl       string `json:"toc_url"`
		LinkSelector string `json:"link_selector"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON body", http.StatusBadRequest)
		return
	}

	req.TocUrl = strings.TrimSpace(req.TocUrl)
	req.LinkSelector = strings.TrimSpace(req.LinkSelector)

	if req.TocUrl == "" || req.LinkSelector == "" {
		http.Error(w, "toc_url and link_selector are required", http.StatusBadRequest)
		return
	}
	var exists bool
	err := s.db.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM novels WHERE id = $1)`, novelID).Scan(&exists)
	if err != nil {
		http.Error(w, "Failed fetching novel", http.StatusInternalServerError)
		return
	}
	if !exists {
		http.Error(w, "Novel not found", http.StatusNotFound)
		return
	}

	if s.scraper == nil {
		http.Error(w, "Scraper not configured", http.StatusInternalServerError)
		return
	}

	scrapedChaps, err := s.scraper.FetchTOC(r.Context(), req.TocUrl, req.LinkSelector)
	if err != nil {
		http.Error(w, "Failed to scrape TOC: "+err.Error(), http.StatusInternalServerError)
		return
	}
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		http.Error(w, "Database transaction error", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()

	inserted := 0
	for _, ch := range scrapedChaps {
		res, err := tx.ExecContext(r.Context(), `
			INSERT INTO chapters (novel_id, chapter_number, title, source_url, status) 
			VALUES ($1, $2, $3, $4, 'pending') 
			ON CONFLICT (novel_id, chapter_number) DO NOTHING
		`, novelID, ch.ChapterNumber, ch.Title, ch.URL)

		if err != nil {
			http.Error(w, "Failed importing scraped chapters: "+err.Error(), http.StatusInternalServerError)
			return
		}

		affected, _ := res.RowsAffected()
		if affected > 0 {
			inserted++
		}
	}
	if err := tx.Commit(); err != nil {
		http.Error(w, "Failed finalizing chapter import", http.StatusInternalServerError)
		return
	}

	writeJSON(w, map[string]any{
		"message":     "success",
		"total_found": len(scrapedChaps),
		"inserted":    inserted,
	})
}

func (s *AdminServer) handleNovelStatus(w http.ResponseWriter, r *http.Request) {
	novelID := chi.URLParam(r, "id")
	ctx := r.Context()

	// Novel metadata
	type novelMeta struct {
		ID              string `json:"id"`
		TitleEnglish    string `json:"title_english"`
		TitleChinese    string `json:"title_chinese"`
		Status          string `json:"status"`
		ExtractGlossary bool   `json:"extract_glossary"`
	}
	var novel novelMeta
	err := s.db.QueryRowContext(ctx, `
		SELECT id, title_english, title_chinese, status, extract_glossary FROM novels WHERE id = $1
	`, novelID).Scan(&novel.ID, &novel.TitleEnglish, &novel.TitleChinese, &novel.Status, &novel.ExtractGlossary)
	if err == sql.ErrNoRows {
		http.Error(w, "Novel not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "Failed fetching novel", http.StatusInternalServerError)
		return
	}

	// Chapter status counts
	type statusCount struct {
		Status string `json:"status"`
		Count  int    `json:"count"`
	}
	countRows, err := s.db.QueryContext(ctx, `
		SELECT status, COUNT(*) FROM chapters WHERE novel_id = $1 GROUP BY status ORDER BY status
	`, novelID)
	if err != nil {
		http.Error(w, "Failed fetching status counts", http.StatusInternalServerError)
		return
	}
	defer countRows.Close()

	counts := make([]statusCount, 0)
	totalChapters := 0
	for countRows.Next() {
		var sc statusCount
		if err := countRows.Scan(&sc.Status, &sc.Count); err != nil {
			http.Error(w, "Error scanning status counts", http.StatusInternalServerError)
			return
		}
		counts = append(counts, sc)
		totalChapters += sc.Count
	}
	if err := countRows.Err(); err != nil {
		http.Error(w, "Error iterating status counts", http.StatusInternalServerError)
		return
	}

	// Chapter details
	type chapterDetail struct {
		ID            string  `json:"id"`
		ChapterNumber float64 `json:"chapter_number"`
		Title         *string `json:"title"`
		Status        string  `json:"status"`
		ErrorLog      *string `json:"error_log"`
		UpdatedAt     string  `json:"updated_at"`
	}
	chRows, err := s.db.QueryContext(ctx, `
		SELECT id, chapter_number, title, status, error_log, updated_at
		FROM chapters WHERE novel_id = $1
		ORDER BY chapter_number ASC
	`, novelID)
	if err != nil {
		http.Error(w, "Failed fetching chapters", http.StatusInternalServerError)
		return
	}
	defer chRows.Close()

	chapters := make([]chapterDetail, 0)
	for chRows.Next() {
		var ch chapterDetail
		if err := chRows.Scan(&ch.ID, &ch.ChapterNumber, &ch.Title, &ch.Status, &ch.ErrorLog, &ch.UpdatedAt); err != nil {
			http.Error(w, "Error scanning chapters", http.StatusInternalServerError)
			return
		}
		chapters = append(chapters, ch)
	}
	if err := chRows.Err(); err != nil {
		http.Error(w, "Error iterating chapters", http.StatusInternalServerError)
		return
	}

	// Pending glossary count
	var pendingGlossary int
	if err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM glossary_terms WHERE novel_id = $1 AND status = 'pending_review'
	`, novelID).Scan(&pendingGlossary); err != nil {
		http.Error(w, "Failed fetching pending glossary count", http.StatusInternalServerError)
		return
	}

	// Open sweep count
	var openSweeps int
	if err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM translation_sweep_flags WHERE novel_id = $1 AND status = 'open'
	`, novelID).Scan(&openSweeps); err != nil {
		http.Error(w, "Failed fetching open sweep count", http.StatusInternalServerError)
		return
	}

	writeJSON(w, map[string]any{
		"novel":            novel,
		"total_chapters":   totalChapters,
		"status_counts":    counts,
		"chapters":         chapters,
		"pending_glossary": pendingGlossary,
		"open_sweeps":      openSweeps,
	})
}

func (s *AdminServer) handleExportNovelEPUB(w http.ResponseWriter, r *http.Request) {
	if s.exporter == nil {
		http.Error(w, "Exporter service not available", http.StatusServiceUnavailable)
		return
	}

	novelID := chi.URLParam(r, "id")
	if novelID == "" {
		http.Error(w, "Missing novel ID", http.StatusBadRequest)
		return
	}

	includeGlossary, err := parseOptionalBoolQuery(r, "include_glossary", true)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	includeTitlePage, err := parseOptionalBoolQuery(r, "include_title_page", true)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	filename, contentBytes, err := s.exporter.BuildNovelEPUB(r.Context(), novelID, exporter.ExportOptions{
		IncludeGlossary:  includeGlossary,
		IncludeTitlePage: includeTitlePage,
	})
	if err != nil {
		switch {
		case errors.Is(err, exporter.ErrNovelNotFound):
			http.Error(w, "Novel not found", http.StatusNotFound)
		case errors.Is(err, exporter.ErrNoCompletedChapters):
			http.Error(w, "Novel has no completed chapters to export", http.StatusConflict)
		default:
			http.Error(w, "Failed exporting EPUB", http.StatusInternalServerError)
		}
		return
	}

	contentDisposition := mime.FormatMediaType("attachment", map[string]string{"filename": filename})
	w.Header().Set("Content-Type", "application/epub+zip")
	w.Header().Set("Content-Disposition", contentDisposition)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(contentBytes)
}

func (s *AdminServer) handleRestartFailed(w http.ResponseWriter, r *http.Request) {
	novelID := chi.URLParam(r, "id")
	ctx := r.Context()

	// Verify novel exists
	var exists bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM novels WHERE id = $1)`, novelID).Scan(&exists)
	if err != nil || !exists {
		http.Error(w, "Novel not found", http.StatusNotFound)
		return
	}
	// Intentionally preserve existing chunks so restart behaves as "resume failed work"
	// rather than a clean-slate retranslation. Full reruns should use chapter retranslate.

	res, err := s.db.ExecContext(ctx, `
		UPDATE chapters 
		SET status = 'pending', error_log = NULL, updated_at = NOW()
		WHERE novel_id = $1 AND status = 'failed'
	`, novelID)
	if err != nil {
		http.Error(w, "Failed restarting chapters", http.StatusInternalServerError)
		return
	}

	affected, _ := res.RowsAffected()
	writeJSON(w, map[string]any{
		"restarted_count": affected,
	})
}

func (s *AdminServer) handleUpdateNovelSettings(w http.ResponseWriter, r *http.Request) {
	novelID := chi.URLParam(r, "id")
	if novelID == "" {
		http.Error(w, "Missing ID", http.StatusBadRequest)
		return
	}

	var req struct {
		ExtractGlossary *bool `json:"extract_glossary"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON body", http.StatusBadRequest)
		return
	}

	if req.ExtractGlossary == nil {
		http.Error(w, "Nothing to update", http.StatusBadRequest)
		return
	}

	res, err := s.db.ExecContext(r.Context(), `
		UPDATE novels 
		SET extract_glossary = $1, updated_at = NOW() 
		WHERE id = $2
	`, *req.ExtractGlossary, novelID)

	if err != nil {
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}

	affected, _ := res.RowsAffected()
	if affected == 0 {
		http.Error(w, "Novel not found", http.StatusNotFound)
		return
	}

	w.WriteHeader(http.StatusOK)
}

// ---------------------------------------------------------------------------
// System Prompt
// ---------------------------------------------------------------------------

func (s *AdminServer) handleGetPrompt(w http.ResponseWriter, r *http.Request) {
	if s.orchAPI == nil {
		http.Error(w, "System control not available", http.StatusServiceUnavailable)
		return
	}
	writeJSON(w, map[string]string{
		"prompt": s.orchAPI.GetSystemPrompt(),
	})
}

func (s *AdminServer) handleUpdatePrompt(w http.ResponseWriter, r *http.Request) {
	if s.orchAPI == nil {
		http.Error(w, "System control not available", http.StatusServiceUnavailable)
		return
	}

	var req struct {
		Prompt string `json:"prompt"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON body", http.StatusBadRequest)
		return
	}

	if strings.TrimSpace(req.Prompt) == "" {
		http.Error(w, "Prompt cannot be empty", http.StatusBadRequest)
		return
	}

	s.orchAPI.UpdateSystemPrompt(req.Prompt)

	writeJSON(w, map[string]string{
		"prompt": s.orchAPI.GetSystemPrompt(),
	})
}

// ---------------------------------------------------------------------------
// User Management
// ---------------------------------------------------------------------------

func (s *AdminServer) handleGetUsers(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	rows, err := s.db.QueryContext(ctx, "SELECT id, username, role, created_at FROM users ORDER BY id ASC")
	if err != nil {
		http.Error(w, "Failed fetching users", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	type User struct {
		ID        int       `json:"id"`
		Username  string    `json:"username"`
		Role      string    `json:"role"`
		CreatedAt time.Time `json:"created_at"`
	}

	var users []User
	for rows.Next() {
		var u User
		if err := rows.Scan(&u.ID, &u.Username, &u.Role, &u.CreatedAt); err != nil {
			http.Error(w, "Failed scanning user row", http.StatusInternalServerError)
			return
		}
		users = append(users, u)
	}

	if err := rows.Err(); err != nil {
		http.Error(w, "Failed iterating rows", http.StatusInternalServerError)
		return
	}

	writeJSON(w, users)
}

func (s *AdminServer) handleUpdateUserRole(w http.ResponseWriter, r *http.Request) {
	userID := chi.URLParam(r, "id")
	if userID == "" {
		http.Error(w, "Missing ID", http.StatusBadRequest)
		return
	}

	var req struct {
		Role string `json:"role"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON body", http.StatusBadRequest)
		return
	}

	validRoles := map[string]bool{"reader": true, "editor": true, "admin": true}
	if !validRoles[req.Role] {
		http.Error(w, "Invalid role. Must be 'reader', 'editor', or 'admin'", http.StatusBadRequest)
		return
	}

	ctx := r.Context()
	res, err := s.db.ExecContext(ctx, "UPDATE users SET role = $1 WHERE id = $2", req.Role, userID)
	if err != nil {
		http.Error(w, "Failed updating user role", http.StatusInternalServerError)
		return
	}

	affected, err := res.RowsAffected()
	if err != nil {
		http.Error(w, "Failed determining whether the user was updated", http.StatusInternalServerError)
		return
	}
	if affected == 0 {
		http.Error(w, "User not found", http.StatusNotFound)
		return
	}

	w.WriteHeader(http.StatusOK)
}

// ---------------------------------------------------------------------------
// System Control
// ---------------------------------------------------------------------------

func (s *AdminServer) handlePauseSystem(w http.ResponseWriter, r *http.Request) {
	if s.orchAPI == nil {
		http.Error(w, "System control not available", http.StatusServiceUnavailable)
		return
	}

	s.orchAPI.Pause()
	writeJSON(w, map[string]bool{"paused": true})
}

func (s *AdminServer) handleResumeSystem(w http.ResponseWriter, r *http.Request) {
	if s.orchAPI == nil {
		http.Error(w, "System control not available", http.StatusServiceUnavailable)
		return
	}

	s.orchAPI.Resume()
	writeJSON(w, map[string]bool{"paused": false})
}

func (s *AdminServer) handleSystemStatus(w http.ResponseWriter, r *http.Request) {
	if s.orchAPI == nil {
		http.Error(w, "System control not available", http.StatusServiceUnavailable)
		return
	}

	writeJSON(w, map[string]bool{"paused": s.orchAPI.IsPaused()})
}

// ---------------------------------------------------------------------------
// Consistency Sweeper Trigger
// ---------------------------------------------------------------------------

func (s *AdminServer) handleTriggerSweep(w http.ResponseWriter, r *http.Request) {
	novelID := chi.URLParam(r, "id")
	if novelID == "" {
		http.Error(w, "Missing ID", http.StatusBadRequest)
		return
	}

	var req struct {
		Depth int `json:"depth"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON body", http.StatusBadRequest)
		return
	}

	// Default depth if not provided or invalid
	if req.Depth <= 0 {
		req.Depth = 5
	}
	if req.Depth > 50 {
		req.Depth = 50 // Bounded depth
	}

	if s.sweeper == nil {
		http.Error(w, "Sweeper service not available", http.StatusServiceUnavailable)
		return
	}
	ctx := r.Context()
	username, _ := ctx.Value(userContextKey).(string)
	role, _ := ctx.Value(roleContextKey).(string)
	_ = username
	_ = role
	err := s.sweeper.RunNovelSweepAsync(ctx, novelID, req.Depth)
	if err != nil {
		if errors.Is(err, sweeper.ErrSweepAlreadyRunning) {
			w.WriteHeader(http.StatusConflict)
			writeJSON(w, map[string]string{"error": err.Error()})
			return
		}
		log.Printf("failed to trigger sweep for novel %s: %v", novelID, err)
		http.Error(w, "Failed to trigger sweep", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusAccepted)
	writeJSON(w, map[string]string{"status": "sweep started in background"})
}

// ---------------------------------------------------------------------------
// Glossary Application to Chapters
// ---------------------------------------------------------------------------

func (s *AdminServer) handleGetNovelGlossary(w http.ResponseWriter, r *http.Request) {
	novelID := chi.URLParam(r, "id")
	if novelID == "" {
		http.Error(w, "Missing novel ID", http.StatusBadRequest)
		return
	}

	ctx := r.Context()
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, source_term, translated_term, notes, status 
		FROM glossary_terms 
		WHERE novel_id = $1 AND status = 'approved'
		ORDER BY created_at ASC
	`, novelID)
	if err != nil {
		http.Error(w, "Failed fetching glossary", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	type GlossaryItem struct {
		ID             string `json:"id"`
		SourceTerm     string `json:"source_term"`
		TranslatedTerm string `json:"translated_term"`
		Notes          string `json:"notes"`
		Status         string `json:"status"`
	}

	var items []GlossaryItem
	for rows.Next() {
		var item GlossaryItem
		var notes sql.NullString
		if err := rows.Scan(&item.ID, &item.SourceTerm, &item.TranslatedTerm, &notes, &item.Status); err != nil {
			http.Error(w, "Error mapping results", http.StatusInternalServerError)
			return
		}
		if notes.Valid {
			item.Notes = notes.String
		}
		items = append(items, item)
	}

	if err := rows.Err(); err != nil {
		http.Error(w, "Error iterating results", http.StatusInternalServerError)
		return
	}

	writeJSON(w, items)
}

func (s *AdminServer) handleSearchNovelChunks(w http.ResponseWriter, r *http.Request) {
	novelID := chi.URLParam(r, "id")
	if novelID == "" {
		http.Error(w, "Missing novel ID", http.StatusBadRequest)
		return
	}

	query := r.URL.Query().Get("query")
	if query == "" {
		writeJSON(w, []any{})
		return
	}

	// We look for chapters of this novel, and chunks within them that contain the query
	ctx := r.Context()
	rows, err := s.db.QueryContext(ctx, `
		SELECT c.id, c.chapter_id, ch.chapter_number, ch.title, c.chunk_order, c.context_text, c.translated_text
		FROM chunks c
		JOIN chapters ch ON c.chapter_id = ch.id
		WHERE ch.novel_id = $1 AND POSITION($2 IN COALESCE(c.translated_text, '')) > 0
		ORDER BY ch.chapter_number ASC, c.chunk_order ASC
		LIMIT 200
	`, novelID, query)
	if err != nil {
		http.Error(w, "Failed searching chunks: "+err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	type SearchResult struct {
		ID             string  `json:"id"`
		ChapterID      string  `json:"chapter_id"`
		ChapterNumber  float64 `json:"chapter_number"`
		ChapterTitle   *string `json:"chapter_title"`
		ChunkOrder     int     `json:"chunk_order"`
		ContextText    string  `json:"context_text"`
		TranslatedText string  `json:"translated_text"`
	}

	var results []SearchResult
	for rows.Next() {
		var res SearchResult
		var ctxText sql.NullString
		if err := rows.Scan(&res.ID, &res.ChapterID, &res.ChapterNumber, &res.ChapterTitle, &res.ChunkOrder, &ctxText, &res.TranslatedText); err != nil {
			http.Error(w, "Error mapping results: "+err.Error(), http.StatusInternalServerError)
			return
		}
		if ctxText.Valid {
			res.ContextText = ctxText.String
		}
		results = append(results, res)
	}

	if err := rows.Err(); err != nil {
		http.Error(w, "Error iterating results", http.StatusInternalServerError)
		return
	}

	writeJSON(w, results)
}

func (s *AdminServer) handleReplaceNovelChunks(w http.ResponseWriter, r *http.Request) {
	novelID := chi.URLParam(r, "id")
	if novelID == "" {
		http.Error(w, "Missing novel ID", http.StatusBadRequest)
		return
	}

	var req struct {
		SearchTerm  string   `json:"search_term"`
		ReplaceTerm string   `json:"replace_term"`
		ChunkIDs    []string `json:"chunk_ids"`
		UpdateAll   bool     `json:"update_all"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON body", http.StatusBadRequest)
		return
	}

	if req.SearchTerm == "" {
		http.Error(w, "search_term is required", http.StatusBadRequest)
		return
	}

	ctx := r.Context()

	if req.UpdateAll {
		// Update ALL occurrences in ALL translated texts for chapters belonging to the given novel
		res, err := s.db.ExecContext(ctx, `
			UPDATE chunks c
			SET translated_text = REPLACE(translated_text, $1, $2), updated_at = NOW()
			FROM chapters ch
			WHERE c.chapter_id = ch.id
			  AND ch.novel_id = $3
			  AND POSITION($1 IN COALESCE(c.translated_text, '')) > 0
		`, req.SearchTerm, req.ReplaceTerm, novelID)
		if err != nil {
			http.Error(w, "Failed replacing text across novel: "+err.Error(), http.StatusInternalServerError)
			return
		}

		affected, _ := res.RowsAffected()
		writeJSON(w, map[string]any{"updated_count": affected})
	} else {
		if len(req.ChunkIDs) == 0 {
			writeJSON(w, map[string]any{"updated_count": 0})
			return
		}

		// Ensure chunk IDs are valid to avoid SQL injection via ANY($3)
		var args []interface{}
		args = append(args, req.SearchTerm, req.ReplaceTerm)
		placeholders := []string{}
		for i, id := range req.ChunkIDs {
			placeholders = append(placeholders, "$"+strconv.Itoa(i+3))
			args = append(args, id)
		}

		// Only update specific chunks if they belong to this novel
		query := `
			UPDATE chunks c
			SET translated_text = REPLACE(translated_text, $1, $2), updated_at = NOW()
			FROM chapters ch
			WHERE c.chapter_id = ch.id
			  AND ch.novel_id = ` + " $" + strconv.Itoa(len(args)+1) + `
			  AND c.id IN (` + strings.Join(placeholders, ",") + `)
			  AND POSITION($1 IN COALESCE(c.translated_text, '')) > 0
		`
		args = append(args, novelID)

		res, err := s.db.ExecContext(ctx, query, args...)
		if err != nil {
			http.Error(w, "Failed replacing text in chunks: "+err.Error(), http.StatusInternalServerError)
			return
		}

		affected, _ := res.RowsAffected()
		writeJSON(w, map[string]any{"updated_count": affected})
	}
}
