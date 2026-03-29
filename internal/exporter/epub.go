package exporter

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"strings"

	epub "github.com/go-shiori/go-epub"
	"github.com/mu7ammad1951/NovelTranslator/internal/content"
)

type Service struct {
	db *sql.DB
}

func NewService(db *sql.DB) *Service {
	return &Service{db: db}
}

func (s *Service) BuildNovelEPUB(ctx context.Context, novelID string, opts ExportOptions) (filename string, contentBytes []byte, err error) {
	data, err := s.loadNovelExportData(ctx, novelID, opts)
	if err != nil {
		return "", nil, err
	}

	book, err := epub.NewEpub(preferredNovelTitle(data))
	if err != nil {
		return "", nil, fmt.Errorf("create epub: %w", err)
	}

	book.SetIdentifier(data.NovelID)
	book.SetLang("en")
	book.SetAuthor("Unknown")

	if opts.IncludeTitlePage {
		if _, err := book.AddSection(renderTitlePageXHTML(data), "Title Page", "title.xhtml", ""); err != nil {
			return "", nil, fmt.Errorf("add title page: %w", err)
		}
	}

	for index, chapter := range data.Chapters {
		chapterTitle := displayChapterTitle(chapter.ChapterNumber, chapter.Title)
		chapterBody, err := renderChapterXHTML(chapterTitle, chapter.Content)
		if err != nil {
			return "", nil, fmt.Errorf("render chapter %s: %w", chapter.ID, err)
		}

		internalFilename := fmt.Sprintf("chapter-%03d.xhtml", index+1)
		if _, err := book.AddSection(chapterBody, chapterTitle, internalFilename, ""); err != nil {
			return "", nil, fmt.Errorf("add chapter %s: %w", chapter.ID, err)
		}
	}

	if opts.IncludeGlossary && len(data.GlossaryTerms) > 0 {
		if _, err := book.AddSection(renderGlossaryXHTML(data.GlossaryTerms), "Glossary", "glossary.xhtml", ""); err != nil {
			return "", nil, fmt.Errorf("add glossary: %w", err)
		}
	}

	var buffer bytes.Buffer
	if _, err := book.WriteTo(&buffer); err != nil {
		return "", nil, fmt.Errorf("write epub: %w", err)
	}

	filename = sanitizeFilename(preferredNovelTitle(data)) + ".epub"
	return filename, buffer.Bytes(), nil
}

func (s *Service) loadNovelExportData(ctx context.Context, novelID string, opts ExportOptions) (NovelExportData, error) {
	var data NovelExportData
	data.NovelID = novelID

	err := s.db.QueryRowContext(ctx, `
		SELECT id, title_english, title_chinese, status
		FROM novels
		WHERE id = $1
	`, novelID).Scan(&data.NovelID, &data.TitleEnglish, &data.TitleChinese, &data.Status)
	if err == sql.ErrNoRows {
		return NovelExportData{}, ErrNovelNotFound
	}
	if err != nil {
		return NovelExportData{}, fmt.Errorf("load novel: %w", err)
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT id, chapter_number, title
		FROM chapters
		WHERE novel_id = $1 AND status = 'completed'
		ORDER BY chapter_number ASC
	`, novelID)
	if err != nil {
		return NovelExportData{}, fmt.Errorf("load chapters: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var chapter ChapterExportData
		var title sql.NullString
		if err := rows.Scan(&chapter.ID, &chapter.ChapterNumber, &title); err != nil {
			return NovelExportData{}, fmt.Errorf("scan chapter: %w", err)
		}

		chapter.Title = strings.TrimSpace(title.String)

		chapter.Content, err = content.LoadAggregatedTranslatedContent(ctx, s.db, chapter.ID)
		if err != nil {
			return NovelExportData{}, fmt.Errorf("load chapter content %s: %w", chapter.ID, err)
		}

		data.Chapters = append(data.Chapters, chapter)
	}

	if err := rows.Err(); err != nil {
		return NovelExportData{}, fmt.Errorf("iterate chapters: %w", err)
	}

	if len(data.Chapters) == 0 {
		return NovelExportData{}, ErrNoCompletedChapters
	}

	if opts.IncludeGlossary {
		data.GlossaryTerms, err = s.loadGlossaryTerms(ctx, novelID)
		if err != nil {
			return NovelExportData{}, err
		}
	}

	return data, nil
}

func (s *Service) loadGlossaryTerms(ctx context.Context, novelID string) ([]GlossaryTermExportData, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT source_term, translated_term, notes
		FROM glossary_terms
		WHERE novel_id = $1 AND status = 'approved'
		ORDER BY created_at ASC
	`, novelID)
	if err != nil {
		return nil, fmt.Errorf("load glossary: %w", err)
	}
	defer rows.Close()

	var terms []GlossaryTermExportData
	for rows.Next() {
		var term GlossaryTermExportData
		var notes sql.NullString
		if err := rows.Scan(&term.SourceTerm, &term.TranslatedTerm, &notes); err != nil {
			return nil, fmt.Errorf("scan glossary term: %w", err)
		}
		if notes.Valid {
			noteText := notes.String
			term.Notes = &noteText
		}
		terms = append(terms, term)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate glossary terms: %w", err)
	}

	return terms, nil
}
