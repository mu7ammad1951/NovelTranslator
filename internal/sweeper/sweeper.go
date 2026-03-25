package sweeper

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"

	"github.com/mu7ammad1951/NovelTranslator/internal/translator"
)

// AuditClient extends the LLM capabilities to request JSON arrays specifically.
// This interface is now defined in the translator package.

// Sweeper orchestrates the LLM to read over completed chapters and flag stylistic or terminology breaks.
type Sweeper struct {
	db      *sql.DB
	auditor translator.AuditClient
	logger  *slog.Logger
}

// NewSweeper creates a Consistency Sweeper background job.
func NewSweeper(db *sql.DB, auditor translator.AuditClient, logger *slog.Logger) *Sweeper {
	if logger == nil {
		logger = slog.Default()
	}
	return &Sweeper{
		db:      db,
		auditor: auditor,
		logger:  logger,
	}
}

// RunAudit performs a semantic analysis over the last N complete chapters of a novel.
func (s *Sweeper) RunAudit(ctx context.Context, novelID string, lastXChapters int) error {
	s.logger.Info("Starting consistency audit", "novel_id", novelID, "depth", lastXChapters)

	// Step 1: Fetch the accepted terminology
	glossary, err := s.fetchApprovedGlossary(ctx, novelID)
	if err != nil {
		return fmt.Errorf("failed fetching glossary: %w", err)
	}

	// Step 2: Fetch the concatenated text of the last X chapters
	concatText, err := s.fetchRecentChapterText(ctx, novelID, lastXChapters)
	if err != nil {
		return fmt.Errorf("failed fetching chapter texts: %w", err)
	}

	if concatText == "" {
		s.logger.Info("No text found to audit", "novel_id", novelID)
		return nil
	}

	// Step 3: Run the LLM JSON auditor on chunks to avoid context window limits
	prompt := `You are an expert editor reviewing a translated Chinese web novel. 
	Compare the text against the provided glossary. Ensure terms, spellings, and formatting 
	remain perfectly consistent. Return an array of JSON objects describing any breaks in consistency.`

	// Chunk the potentially massive text string using a large rune limit (e.g. 8000 runes approx 2k tokens)
	// and 2 paragraphs of overlap to maintain context between chunks.
	chunks := translator.ChunkChapter(concatText, 8000, 2)
	
	var allIssues []translator.Issue
	for i, chunk := range chunks {
		s.logger.Info("Auditing chunk", "novel_id", novelID, "chunk", i+1, "total_chunks", len(chunks))
		
		issues, err := s.auditor.AuditText(ctx, chunk.TextToTranslate, glossary, prompt)
		if err != nil {
			return fmt.Errorf("audit inference failed on chunk %d: %w", i+1, err)
		}
		
		allIssues = append(allIssues, issues...)
	}

	// Step 4: Persist issues uniquely
	if err := s.persistIssues(ctx, novelID, allIssues); err != nil {
		return fmt.Errorf("failed persisting issues: %w", err)
	}

	s.logger.Info("Consistency audit complete", "novel_id", novelID, "issues_found", len(allIssues))
	return nil
}

func (s *Sweeper) fetchApprovedGlossary(ctx context.Context, novelID string) (map[string]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT source_term, translated_term FROM glossary_terms WHERE novel_id = $1 AND status = 'approved'`, novelID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	glossary := make(map[string]string)
	for rows.Next() {
		var src, trans string
		if err := rows.Scan(&src, &trans); err != nil {
			return nil, err
		}
		glossary[src] = trans
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return glossary, nil
}

func (s *Sweeper) fetchRecentChapterText(ctx context.Context, novelID string, limit int) (string, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT c.id 
		FROM chapters c
		WHERE c.novel_id = $1 AND c.status = 'completed'
		ORDER BY c.chapter_number DESC
		LIMIT $2
	`, novelID, limit)
	if err != nil {
		return "", err
	}
	defer rows.Close()

	var chapterIDs []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return "", err
		}
		chapterIDs = append(chapterIDs, id)
	}
	if err := rows.Err(); err != nil {
		return "", err
	}

	// Extract chunks for these chapters, reverse chronological so it reads correctly
	var sb strings.Builder
	for i := len(chapterIDs) - 1; i >= 0; i-- {
		chRows, err := s.db.QueryContext(ctx, `
			SELECT translated_text FROM chunks WHERE chapter_id = $1 ORDER BY chunk_order ASC
		`, chapterIDs[i])
		if err != nil {
			return "", err
		}

		for chRows.Next() {
			var text sql.NullString
			if err := chRows.Scan(&text); err != nil {
				chRows.Close()
				return "", err
			}
			if text.Valid {
				sb.WriteString(text.String)
				sb.WriteString("\n\n")
			}
		}
		
		if err := chRows.Err(); err != nil {
			chRows.Close()
			return "", err
		}
		chRows.Close()
	}

	return sb.String(), nil
}

func (s *Sweeper) persistIssues(ctx context.Context, novelID string, issues []translator.Issue) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	seen := make(map[string]bool)

	for _, issue := range issues {
		fp := issue.Fingerprint()
		
		if seen[fp] {
			continue // Deduplicate entirely within this batch
		}
		seen[fp] = true

		descBytes, _ := json.Marshal(issue)

		// Create an open sweep flag without locking down a specific chapter_id
		// since the issue could span across multiple chapters generically.
		// Use ON CONFLICT to avoid duplicate issues globally via the unique index.
		_, err = tx.ExecContext(ctx, `
			INSERT INTO translation_sweep_flags (novel_id, issue_description, status, issue_fingerprint)
			VALUES ($1, $2, 'open', $3)
			ON CONFLICT (novel_id, issue_fingerprint) WHERE issue_fingerprint IS NOT NULL DO NOTHING
		`, novelID, string(descBytes), fp)
		
		if err != nil {
			return err
		}
	}

	return tx.Commit()
}
