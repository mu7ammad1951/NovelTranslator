package api

import (
	"database/sql"
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/mu7ammad1951/NovelTranslator/internal/content"
)

// ReaderServer houses the handler dependencies for the public read-only API.
type ReaderServer struct {
	db *sql.DB
}

// NewReaderServer constructs the Reader API dependencies.
func NewReaderServer(db *sql.DB) *ReaderServer {
	return &ReaderServer{db: db}
}

// NewCORSMiddleware returns a middleware that adds configurable CORS headers.
func NewCORSMiddleware(allowedOrigin string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if allowedOrigin == "" {
				allowedOrigin = "*"
			}
			w.Header().Set("Access-Control-Allow-Origin", allowedOrigin)
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")

			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

// RegisterRoutes wires up the Chi router with all public reader endpoints.
func (s *ReaderServer) RegisterRoutes(r chi.Router) {
	r.Route("/api", func(r chi.Router) {
		r.Get("/novels", s.handleListNovels)
		r.Get("/novels/{id}", s.handleGetNovel)
		r.Get("/chapters/{id}", s.handleGetChapter)
	})
}

// ---------------------------------------------------------------------------
// Response types
// ---------------------------------------------------------------------------

type novelListItem struct {
	ID           string `json:"id"`
	TitleEnglish string `json:"title_english"`
	TitleChinese string `json:"title_chinese"`
	Status       string `json:"status"`
}

type chapterListItem struct {
	ID            string  `json:"id"`
	ChapterNumber float64 `json:"chapter_number"`
	Title         *string `json:"title"`
}

type novelDetailResponse struct {
	Novel    novelListItem     `json:"novel"`
	Chapters []chapterListItem `json:"chapters"`
}

type chapterDetailResponse struct {
	Chapter       chapterListItem `json:"chapter"`
	NovelID       string          `json:"novel_id"`
	Content       string          `json:"content"`
	PrevChapterID *string         `json:"prev_chapter_id"`
	NextChapterID *string         `json:"next_chapter_id"`
}

// ---------------------------------------------------------------------------
// Handlers
// ---------------------------------------------------------------------------

// handleListNovels returns all novels ordered by title_english.
func (s *ReaderServer) handleListNovels(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.QueryContext(r.Context(), `
		SELECT id, title_english, title_chinese, status
		FROM novels
		ORDER BY title_english ASC
	`)
	if err != nil {
		http.Error(w, "Failed fetching novels", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	items := make([]novelListItem, 0)
	for rows.Next() {
		var n novelListItem
		if err := rows.Scan(&n.ID, &n.TitleEnglish, &n.TitleChinese, &n.Status); err != nil {
			http.Error(w, "Error scanning novel row", http.StatusInternalServerError)
			return
		}
		items = append(items, n)
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "Error iterating novel rows", http.StatusInternalServerError)
		return
	}

	writeJSON(w, items)
}

// handleGetNovel returns novel metadata and its completed chapters.
func (s *ReaderServer) handleGetNovel(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if id == "" {
		http.Error(w, "Missing novel ID", http.StatusBadRequest)
		return
	}
	ctx := r.Context()

	// Fetch novel metadata.
	var novel novelListItem
	err := s.db.QueryRowContext(ctx, `
		SELECT id, title_english, title_chinese, status
		FROM novels
		WHERE id = $1
	`, id).Scan(&novel.ID, &novel.TitleEnglish, &novel.TitleChinese, &novel.Status)
	if err == sql.ErrNoRows {
		http.Error(w, "Novel not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "Failed fetching novel", http.StatusInternalServerError)
		return
	}

	// Fetch completed chapters.
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, chapter_number, title
		FROM chapters
		WHERE novel_id = $1 AND status = 'completed'
		ORDER BY chapter_number ASC
	`, id)
	if err != nil {
		http.Error(w, "Failed fetching chapters", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	chapters := make([]chapterListItem, 0)
	for rows.Next() {
		var ch chapterListItem
		if err := rows.Scan(&ch.ID, &ch.ChapterNumber, &ch.Title); err != nil {
			http.Error(w, "Error scanning chapter row", http.StatusInternalServerError)
			return
		}
		chapters = append(chapters, ch)
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "Error iterating chapter rows", http.StatusInternalServerError)
		return
	}

	writeJSON(w, novelDetailResponse{Novel: novel, Chapters: chapters})
}

// handleGetChapter returns the full translated content of a completed chapter
// together with prev/next navigation IDs.
func (s *ReaderServer) handleGetChapter(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if id == "" {
		http.Error(w, "Missing chapter ID", http.StatusBadRequest)
		return
	}
	ctx := r.Context()

	// Fetch chapter metadata and verify it is completed.
	var ch chapterListItem
	var novelID string
	err := s.db.QueryRowContext(ctx, `
		SELECT id, novel_id, chapter_number, title
		FROM chapters
		WHERE id = $1 AND status = 'completed'
	`, id).Scan(&ch.ID, &novelID, &ch.ChapterNumber, &ch.Title)
	if err == sql.ErrNoRows {
		http.Error(w, "Chapter not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "Failed fetching chapter", http.StatusInternalServerError)
		return
	}

	contentStr, err := content.LoadAggregatedTranslatedContent(ctx, s.db, id)
	if err != nil {
		http.Error(w, "Failed fetching chapter content", http.StatusInternalServerError)
		return
	}

	// Prev/next completed chapter lookup in one query using LEAD/LAG window
	// functions over the set of completed chapters for this novel.
	var prevID, nextID *string
	err = s.db.QueryRowContext(ctx, `
		WITH completed AS (
			SELECT id, chapter_number,
				LAG(id)  OVER (ORDER BY chapter_number ASC) AS prev_id,
				LEAD(id) OVER (ORDER BY chapter_number ASC) AS next_id
			FROM chapters
			WHERE novel_id = $1 AND status = 'completed'
		)
		SELECT prev_id, next_id
		FROM completed
		WHERE id = $2
	`, novelID, id).Scan(&prevID, &nextID)
	if err != nil && err != sql.ErrNoRows {
		http.Error(w, "Failed computing navigation", http.StatusInternalServerError)
		return
	}

	writeJSON(w, chapterDetailResponse{
		Chapter:       ch,
		NovelID:       novelID,
		Content:       contentStr,
		PrevChapterID: prevID,
		NextChapterID: nextID,
	})
}

// writeJSON encodes v as JSON and writes it to w.
func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		http.Error(w, "Failed encoding response", http.StatusInternalServerError)
	}
}
