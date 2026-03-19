package orchestrator

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/cenkalti/backoff/v4"
	"github.com/mu7ammad1951/NovelTranslator/internal/scraper"
	"github.com/mu7ammad1951/NovelTranslator/internal/translator"
)

// Orchestrator coordinates the pipeline: connecting the DB queue, Scraper, and LLM translation engine.
type Orchestrator struct {
	db           *sql.DB
	scraper      *scraper.Scraper
	llmClient    translator.LLMClient
	registry     *CancellationRegistry
	logger       *slog.Logger
	promptMu     sync.RWMutex
	systemPrompt string
	paused       atomic.Bool
}

// NewOrchestrator creates a new Translation Orchestrator pipeline.
func NewOrchestrator(db *sql.DB, s *scraper.Scraper, llm translator.LLMClient, registry *CancellationRegistry, logger *slog.Logger) *Orchestrator {
	if logger == nil {
		logger = slog.Default()
	}
	return &Orchestrator{
		db:           db,
		scraper:      s,
		llmClient:    llm,
		registry:     registry,
		logger:       logger,
		systemPrompt: translator.DefaultSystemPrompt,
	}
}

// GetSystemPrompt returns the current system prompt under a read lock.
func (o *Orchestrator) GetSystemPrompt() string {
	o.promptMu.RLock()
	defer o.promptMu.RUnlock()
	return o.systemPrompt
}

// UpdateSystemPrompt replaces the active system prompt at runtime.
// Empty or whitespace-only strings are silently ignored to prevent
// accidentally clearing the prompt.
func (o *Orchestrator) UpdateSystemPrompt(newPrompt string) {
	trimmed := strings.TrimSpace(newPrompt)
	if trimmed == "" {
		o.logger.Warn("Ignoring empty system prompt update")
		return
	}
	o.promptMu.Lock()
	o.systemPrompt = trimmed
	o.promptMu.Unlock()
	o.logger.Info("System prompt updated", "length", len(trimmed))
}

// Pause stops workers from picking up new chapters.
func (o *Orchestrator) Pause() {
	if o.paused.CompareAndSwap(false, true) {
		o.logger.Info("Orchestrator paused")
	}
}

// Resume allows workers to pick up new chapters again.
func (o *Orchestrator) Resume() {
	if o.paused.CompareAndSwap(true, false) {
		o.logger.Info("Orchestrator resumed")
	}
}

// IsPaused returns true if the orchestrator is currently paused.
func (o *Orchestrator) IsPaused() bool {
	return o.paused.Load()
}

// Start initiates the crash-recovery and spins up the background workers in separate goroutines.
func (o *Orchestrator) Start(ctx context.Context, workers int) error {
	o.logger.Info("Starting orchestrator crash recovery")

	if err := o.recoverStalledChapters(ctx); err != nil {
		return fmt.Errorf("crash recovery failed: %w", err)
	}

	o.logger.Info("Starting orchestrator workers", "count", workers)

	for i := 0; i < workers; i++ {
		go o.workerLoop(ctx, i)
	}

	return nil
}

// recoverStalledChapters finds chapters and chunks stranded mid-process during a crash.
// It resets them back to pending so that workers can gracefully retry them idempotently.
func (o *Orchestrator) recoverStalledChapters(ctx context.Context) error {
	tx, err := o.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	_, err = tx.ExecContext(ctx, `UPDATE chapters SET status = 'pending' WHERE status IN ('scraping', 'translating')`)
	if err != nil {
		return err
	}

	_, err = tx.ExecContext(ctx, `UPDATE chunks SET status = 'pending' WHERE status = 'translating'`)
	if err != nil {
		return err
	}

	return tx.Commit()
}

// workerLoop infinitely polls the database until the global context cancels.
func (o *Orchestrator) workerLoop(ctx context.Context, workerID int) {
	o.logger.Info("Worker started", "worker_id", workerID)
	for {
		select {
		case <-ctx.Done():
			o.logger.Info("Worker shutting down", "worker_id", workerID)
			return
		default:
			if o.IsPaused() {
				select {
				case <-ctx.Done():
					o.logger.Info("Worker shutting down during pause", "worker_id", workerID)
					return
				case <-time.After(2 * time.Second):
				}
				continue
			}

			err := o.processNextPendingChapter(ctx)
			if err != nil {
				if err == sql.ErrNoRows {
					// No pending chapters, backoff briefly
					select {
					case <-ctx.Done():
						o.logger.Info("Worker shutting down during backoff", "worker_id", workerID)
						return
					case <-time.After(5 * time.Second):
					}
					continue
				}
				o.logger.Error("Worker encountered an error while polling", "worker_id", workerID, "error", err)
				select {
				case <-ctx.Done():
					o.logger.Info("Worker shutting down during error backoff", "worker_id", workerID)
					return
				case <-time.After(2 * time.Second):
				}
			}
		}
	}
}

// processNextPendingChapter grabs one atomic row via SKIP LOCKED to prevent race conditions.
func (o *Orchestrator) processNextPendingChapter(ctx context.Context) error {
	tx, err := o.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var chapterID string
	var novelID string
	var sourceURL sql.NullString

	// Step 2: Atomic DB Queue Poll
	err = tx.QueryRowContext(ctx, `
		SELECT id, novel_id, source_url 
		FROM chapters 
		WHERE status = 'pending' 
		ORDER BY created_at ASC 
		LIMIT 1 FOR UPDATE SKIP LOCKED
	`).Scan(&chapterID, &novelID, &sourceURL)

	if err != nil {
		return err // Could be sql.ErrNoRows which is handled gracefully by the loop
	}

	if !sourceURL.Valid || strings.TrimSpace(sourceURL.String) == "" {
		errLog := "Invalid source_url: NULL or empty"
		_, _ = tx.ExecContext(ctx, `UPDATE chapters SET status = 'failed', error_log = $1, updated_at = NOW() WHERE id = $2`, errLog, chapterID)
		return tx.Commit() // Commit the failure state and return nil to resume polling
	}

	_, err = tx.ExecContext(ctx, `UPDATE chapters SET status = 'scraping', updated_at = NOW() WHERE id = $1`, chapterID)
	if err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return err
	}

	// Step 3: Processing Pipeline
	o.logger.Info("Grabbed chapter for processing", "chapter_id", chapterID, "source_url", sourceURL.String)

	if err := o.processChapter(ctx, chapterID, novelID, sourceURL.String); err != nil {
		if errors.Is(err, context.Canceled) {
			o.logger.Info("Chapter processing canceled", "chapter_id", chapterID, "error", err)
			return nil
		}
		o.logger.Error("Chapter pipeline fatally failed", "chapter_id", chapterID, "error", err)
		o.markChapterFailedIfStillActive(ctx, chapterID, err.Error())
		return nil
	}

	return nil
}

func (o *Orchestrator) markChapterFailedIfStillActive(ctx context.Context, chapterID, errLog string) {
	res, err := o.db.ExecContext(ctx, `
		UPDATE chapters
		SET status = 'failed', error_log = $1, updated_at = NOW()
		WHERE id = $2 AND status IN ('scraping', 'translating')
	`, errLog, chapterID)
	if err != nil {
		o.logger.Warn("Failed to persist chapter failure", "chapter_id", chapterID, "error", err)
		return
	}

	affected, err := res.RowsAffected()
	if err != nil {
		o.logger.Warn("Failed to read chapter failure update result", "chapter_id", chapterID, "error", err)
		return
	}
	if affected == 0 {
		o.logger.Info("Skipped stale chapter failure update", "chapter_id", chapterID)
	}
}

// processChapter executes the State Machine sequentially: Scrape -> Chunk -> Translate
func (o *Orchestrator) processChapter(ctx context.Context, chapterID, novelID, sourceURL string) error {
	childCtx, cancel := o.registry.Register(ctx, chapterID)
	defer cancel()
	defer o.registry.Deregister(chapterID)
	ctx = childCtx // Propagate cancellation downward to all nested DB and LLM steps

	// Step A: Scrape
	scrapingConfig := scraper.ResolveConfigForURL(sourceURL)

	rawHTML, err := o.scraper.FetchHTML(ctx, sourceURL)
	if err != nil {
		return fmt.Errorf("failed to fetch HTML: %w", err)
	}

	title, rawContent, err := o.scraper.ExtractChapterText(rawHTML, scrapingConfig)
	if err != nil {
		return fmt.Errorf("failed to extract chapter text: %w", err)
	}
	if strings.TrimSpace(rawContent) == "" {
		return fmt.Errorf("extracted chapter content is empty")
	}

	// Null out empty title to prevent erasing existings
	_, err = o.db.ExecContext(ctx, `UPDATE chapters SET raw_content = $1, title = COALESCE(NULLIF($2, ''), title) WHERE id = $3`, rawContent, title, chapterID)
	if err != nil {
		return fmt.Errorf("failed saving raw content: %w", err)
	}

	// Step B: Chunk
	chunks := translator.ChunkChapterWithDefaults(rawContent)
	if len(chunks) == 0 {
		return fmt.Errorf("chapter chunking produced no chunks")
	}

	tx, err := o.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	for i, chunkPayload := range chunks {
		// Use chunk_order to gracefully skip insertion if recovering mid-process
		_, err = tx.ExecContext(ctx, `
			INSERT INTO chunks (chapter_id, chunk_order, raw_text, context_text, status) 
			VALUES ($1, $2, $3, $4, 'pending') 
			ON CONFLICT (chapter_id, chunk_order) DO UPDATE 
			SET
				raw_text = CASE
					WHEN chunks.status = 'completed' AND chunks.translated_text IS NOT NULL THEN chunks.raw_text
					ELSE EXCLUDED.raw_text
				END,
				context_text = CASE
					WHEN chunks.status = 'completed' AND chunks.translated_text IS NOT NULL THEN chunks.context_text
					ELSE EXCLUDED.context_text
				END,
				status = CASE
					WHEN chunks.status = 'completed' AND chunks.translated_text IS NOT NULL THEN chunks.status
					ELSE 'pending'
				END,
				translated_text = CASE
					WHEN chunks.status = 'completed' AND chunks.translated_text IS NOT NULL THEN chunks.translated_text
					ELSE NULL
				END
		`, chapterID, i, chunkPayload.TextToTranslate, chunkPayload.ContextText)
		if err != nil {
			return fmt.Errorf("failed inserting chunk %d: %w", i, err)
		}
	}

	_, err = tx.ExecContext(ctx, `UPDATE chapters SET status = 'translating', updated_at = NOW() WHERE id = $1`, chapterID)
	if err != nil {
		return fmt.Errorf("failed updating chapter to translating: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return err
	}

	// Step C: Translate Loop
	return o.translateChunks(ctx, chapterID, novelID)
}

func (o *Orchestrator) loadApprovedGlossary(ctx context.Context, novelID string) (map[string]string, error) {
	rows, err := o.db.QueryContext(ctx, `
		SELECT source_term, translated_term 
		FROM glossary_terms 
		WHERE novel_id = $1 AND status = 'approved'
	`, novelID)
	if err != nil {
		return nil, fmt.Errorf("failed to query approved glossary: %w", err)
	}
	defer rows.Close()

	terms := make(map[string]string)
	for rows.Next() {
		var src, trans string
		if err := rows.Scan(&src, &trans); err != nil {
			return nil, fmt.Errorf("failed to scan glossary row: %w", err)
		}
		terms[src] = trans
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("glossary rows error: %w", err)
	}
	return terms, nil
}

func (o *Orchestrator) translateChunks(ctx context.Context, chapterID, novelID string) error {
	rows, err := o.db.QueryContext(ctx, `SELECT id, chunk_order, raw_text, context_text, status FROM chunks WHERE chapter_id = $1 ORDER BY chunk_order ASC`, chapterID)
	if err != nil {
		return fmt.Errorf("failed to fetch chunks: %w", err)
	}
	defer rows.Close()

	var chTitle sql.NullString
	var chapterNum float64
	var extractGlossary bool
	err = o.db.QueryRowContext(ctx, `
		SELECT c.title, c.chapter_number, n.extract_glossary 
		FROM chapters c 
		JOIN novels n ON c.novel_id = n.id 
		WHERE c.id = $1
	`, chapterID).Scan(&chTitle, &chapterNum, &extractGlossary)
	if err != nil && err != sql.ErrNoRows {
		return fmt.Errorf("failed to fetch chapter info: %w", err)
	}

	type chunkRow struct {
		ID          string
		ChunkOrder  int
		RawText     string
		ContextText sql.NullString
		Status      string
	}
	var chunks []chunkRow
	for rows.Next() {
		var c chunkRow
		if err := rows.Scan(&c.ID, &c.ChunkOrder, &c.RawText, &c.ContextText, &c.Status); err != nil {
			return fmt.Errorf("failed scanning chunk: %w", err)
		}
		chunks = append(chunks, c)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("chunks rows error: %w", err)
	}

	approvedTerms, err := o.loadApprovedGlossary(ctx, novelID)
	if err != nil {
		o.logger.Error("Failed to load approved glossary, proceeding with empty glossary", "novel_id", novelID, "error", err)
		approvedTerms = make(map[string]string)
	}

	localFilter := translator.NewGlossaryFilter()
	localFilter.BuildMachine(approvedTerms)

	prompt := o.GetSystemPrompt()

	// 1. Translate title if present
	if chTitle.Valid && strings.TrimSpace(chTitle.String) != "" {
		systemPrompt := translator.BuildSystemPrompt(prompt, extractGlossary)

		titleReq := translator.TranslateRequest{
			ChunkText:    chTitle.String,
			ContextText:  "This is a chapter title. IMPORTANT: Format the translated title exactly as 'Chapter <Number>: <Title Name>'. Exceptions: If the title is a Prologue, Epilogue, Author's Note, Afterword, or Announcement, do NOT add the 'Chapter' prefix.",
			MiniGlossary: localFilter.FindRelevantTerms(chTitle.String),
			SystemPrompt: systemPrompt,
		}

		titleOp := func() (translator.TranslateResponse, error) {
			return o.llmClient.Translate(ctx, titleReq)
		}

		expBackoff := backoff.NewExponentialBackOff()
		expBackoff.InitialInterval = 1 * time.Second
		expBackoff.MaxElapsedTime = 3 * time.Minute

		resp, err := backoff.RetryWithData(titleOp, backoff.WithContext(expBackoff, ctx))
		if err == nil && resp.TranslatedText != "" {
			// Strip markdown headings if the LLM adds them
			cleanTitle := strings.TrimLeft(resp.TranslatedText, "# \t\n")

			// Normalize title format (strip leading "Chapter X: ", "X - ", etc.)
			titleRe := regexp.MustCompile(`^(?i)(?:chapter\s+\d+\s*[:\-]\s*|\d+\s*[-:]\s*)?(.*?)$`)
			matches := titleRe.FindStringSubmatch(cleanTitle)
			if len(matches) == 2 {
				coreTitle := strings.TrimSpace(matches[1])

				// Don't inject "Chapter X:" for special non-story chapters
				lowerTitle := strings.ToLower(coreTitle)
				isSpecial := strings.Contains(lowerTitle, "prologue") ||
					strings.Contains(lowerTitle, "epilogue") ||
					strings.Contains(lowerTitle, "author's note") ||
					strings.Contains(lowerTitle, "authors note") ||
					strings.Contains(lowerTitle, "afterword") ||
					strings.Contains(lowerTitle, "announcement")

				if isSpecial {
					cleanTitle = coreTitle
				} else {
					cleanTitle = fmt.Sprintf("Chapter %g: %s", chapterNum, coreTitle)
				}
			}

			_, dbErr := o.db.ExecContext(ctx, `UPDATE chapters SET title = $1, updated_at = NOW() WHERE id = $2`, cleanTitle, chapterID)
			if dbErr != nil {
				o.logger.Warn("Failed to persist translated title", "chapter_id", chapterID, "error", dbErr)
			}

			// Extract entities from title translation
			if extractGlossary {
				for _, entity := range resp.ExtractedEntities {
					_, _ = o.db.ExecContext(ctx, `
						INSERT INTO glossary_terms (novel_id, source_term, translated_term, status) 
						VALUES ($1, $2, $3, 'pending_review') 
						ON CONFLICT (novel_id, source_term) DO NOTHING
					`, novelID, entity.Source, entity.Suggested)
				}
			}
		} else {
			o.logger.Warn("Failed to translate chapter title", "chapter_id", chapterID, "error", err)
		}
	}

	// 2. Translate actual chunks
	for _, chunk := range chunks {
		if chunk.Status == "completed" {
			continue // Idempotency check met, safely ignore translating
		}

		_, err = o.db.ExecContext(ctx, `UPDATE chunks SET status = 'translating', updated_at = NOW() WHERE id = $1`, chunk.ID)
		if err != nil {
			return fmt.Errorf("failed to set chunk translating: %w", err)
		}

		miniGlossary := localFilter.FindRelevantTerms(chunk.RawText)

		systemPrompt := translator.BuildSystemPrompt(o.GetSystemPrompt(), extractGlossary)

		req := translator.TranslateRequest{
			ChunkText:    chunk.RawText,
			ContextText:  chunk.ContextText.String,
			MiniGlossary: miniGlossary,
			SystemPrompt: systemPrompt,
		}

		// Translation API call with exponential backoff for resilience
		operation := func() (translator.TranslateResponse, error) {
			return o.llmClient.Translate(ctx, req)
		}

		expBackoff := backoff.NewExponentialBackOff()
		expBackoff.InitialInterval = 1 * time.Second
		expBackoff.MaxElapsedTime = 15 * time.Minute // Give up after 15 minutes for API outage

		resp, err := backoff.RetryWithData(operation, backoff.WithContext(expBackoff, ctx))
		if err != nil {
			_, _ = o.db.ExecContext(ctx, `UPDATE chunks SET status = 'failed', updated_at = NOW() WHERE id = $1`, chunk.ID)
			return fmt.Errorf("LLM translation failed for chunk %d: %w", chunk.ChunkOrder, err)
		}

		// Transactionally update chunk and insert potential extracted entities safely
		tx, err := o.db.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("failed beginning tx for chunk completion: %w", err)
		}

		_, err = tx.ExecContext(ctx, `
			UPDATE chunks SET translated_text = $1, status = 'completed', updated_at = NOW() WHERE id = $2
		`, resp.TranslatedText, chunk.ID)
		if err != nil {
			tx.Rollback()
			return fmt.Errorf("failed to update completed chunk: %w", err)
		}

		if extractGlossary {
			for _, entity := range resp.ExtractedEntities {
				// Leverage the newly created Unique Constraint across novel_id + source_term
				_, err = tx.ExecContext(ctx, `
					INSERT INTO glossary_terms (novel_id, source_term, translated_term, status) 
					VALUES ($1, $2, $3, 'pending_review') 
					ON CONFLICT (novel_id, source_term) DO NOTHING
				`, novelID, entity.Source, entity.Suggested)
				if err != nil {
					tx.Rollback()
					return fmt.Errorf("failed persisting extracted entity %s: %w", entity.Source, err)
				}
			}
		}

		if err := tx.Commit(); err != nil {
			return fmt.Errorf("failed committing chunk %d completion: %w", chunk.ChunkOrder, err)
		}
	}

	// Step D: Completion
	_, err = o.db.ExecContext(ctx, `UPDATE chapters SET status = 'completed', updated_at = NOW() WHERE id = $1`, chapterID)
	if err != nil {
		return fmt.Errorf("failed to set chapter to completed: %w", err)
	}

	o.logger.Info("Chapter fully completed", "chapter_id", chapterID)
	return nil
}
