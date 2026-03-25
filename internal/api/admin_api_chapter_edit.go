package api

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/mu7ammad1951/NovelTranslator/internal/content"
	"github.com/mu7ammad1951/NovelTranslator/internal/translator"
)

type chapterEditMetadata struct {
	ID            string  `json:"id"`
	NovelID       string  `json:"novel_id"`
	ChapterNumber float64 `json:"chapter_number"`
	Title         *string `json:"title"`
	Status        string  `json:"status"`
	ErrorLog      *string `json:"error_log"`
}

type chapterEditResponse struct {
	Chapter           chapterEditMetadata `json:"chapter"`
	RawContent        string              `json:"raw_content"`
	TranslatedContent string              `json:"translated_content"`
}

func (s *AdminServer) handleGetChapterForEdit(w http.ResponseWriter, r *http.Request) {
	chapterID := chi.URLParam(r, "id")
	if chapterID == "" {
		http.Error(w, "Missing chapter ID", http.StatusBadRequest)
		return
	}

	ctx := r.Context()

	var chapter chapterEditMetadata
	var title sql.NullString
	var errorLog sql.NullString
	var rawContent sql.NullString
	err := s.db.QueryRowContext(ctx, `
		SELECT id, novel_id, chapter_number, title, status, error_log, raw_content
		FROM chapters
		WHERE id = $1
	`, chapterID).Scan(
		&chapter.ID,
		&chapter.NovelID,
		&chapter.ChapterNumber,
		&title,
		&chapter.Status,
		&errorLog,
		&rawContent,
	)
	if err == sql.ErrNoRows {
		http.Error(w, "Chapter not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "Failed fetching chapter", http.StatusInternalServerError)
		return
	}

	chapter.Title = nullStringPtr(title)
	chapter.ErrorLog = nullStringPtr(errorLog)

	translatedContent, err := content.LoadAggregatedTranslatedContent(ctx, s.db, chapterID)
	if err != nil {
		http.Error(w, "Failed fetching chapter content", http.StatusInternalServerError)
		return
	}

	response := chapterEditResponse{
		Chapter:           chapter,
		RawContent:        nullStringValue(rawContent),
		TranslatedContent: translatedContent,
	}
	writeJSON(w, response)
}

func (s *AdminServer) handleUpdateChapter(w http.ResponseWriter, r *http.Request) {
	chapterID := chi.URLParam(r, "id")
	if chapterID == "" {
		http.Error(w, "Missing chapter ID", http.StatusBadRequest)
		return
	}

	var req struct {
		Title             string `json:"title"`
		TranslatedContent string `json:"translated_content"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON body", http.StatusBadRequest)
		return
	}

	title := strings.TrimSpace(req.Title)
	translatedContent := strings.TrimSpace(req.TranslatedContent)
	if translatedContent == "" {
		http.Error(w, "translated_content is required", http.StatusBadRequest)
		return
	}

	chunks := translator.ChunkChapterWithDefaults(translatedContent)
	if len(chunks) == 0 {
		http.Error(w, "translated_content is required", http.StatusBadRequest)
		return
	}

	ctx := r.Context()

	// Cancel any active work before rewriting the rendered chapter storage.
	s.registry.Cancel(chapterID)

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		http.Error(w, "Database transaction error", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()

	var lockedChapterID string
	err = tx.QueryRowContext(ctx, `
		SELECT id
		FROM chapters
		WHERE id = $1
		FOR UPDATE
	`, chapterID).Scan(&lockedChapterID)
	if err == sql.ErrNoRows {
		http.Error(w, "Chapter not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "Failed locking chapter", http.StatusInternalServerError)
		return
	}

	if _, err := tx.ExecContext(ctx, `
		DELETE FROM chunks
		WHERE chapter_id = $1
	`, chapterID); err != nil {
		http.Error(w, "Failed deleting old chunks", http.StatusInternalServerError)
		return
	}

	for i, chunk := range chunks {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO chunks (chapter_id, chunk_order, raw_text, context_text, translated_text, status)
			VALUES ($1, $2, '', NULLIF($3, ''), $4, 'completed')
		`, chapterID, i, chunk.ContextText, chunk.TextToTranslate); err != nil {
			http.Error(w, "Failed saving chapter chunks", http.StatusInternalServerError)
			return
		}
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE chapters
		SET title = NULLIF($1, ''),
			status = 'completed',
			error_log = NULL,
			updated_at = NOW()
		WHERE id = $2
	`, title, chapterID); err != nil {
		http.Error(w, "Failed updating chapter", http.StatusInternalServerError)
		return
	}

	if err := tx.Commit(); err != nil {
		http.Error(w, "Transaction commit failed", http.StatusInternalServerError)
		return
	}

	writeJSON(w, map[string]any{
		"saved":      true,
		"chapter_id": chapterID,
	})
}

func nullStringPtr(value sql.NullString) *string {
	if !value.Valid {
		return nil
	}

	text := value.String
	return &text
}

func nullStringValue(value sql.NullString) string {
	if !value.Valid {
		return ""
	}

	return value.String
}
