package content

import (
	"context"
	"database/sql"
	"strings"
)

type translatedContentQuerier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// LoadAggregatedTranslatedContent assembles the persisted translated chunk
// content for a chapter in chunk order.
func LoadAggregatedTranslatedContent(ctx context.Context, querier translatedContentQuerier, chapterID string) (string, error) {
	var translatedContent sql.NullString
	err := querier.QueryRowContext(ctx, `
		SELECT string_agg(translated_text, E'\n\n' ORDER BY chunk_order ASC)
		FROM chunks
		WHERE chapter_id = $1
	`, chapterID).Scan(&translatedContent)
	if err != nil {
		return "", err
	}

	if !translatedContent.Valid {
		return "", nil
	}

	return strings.TrimSpace(translatedContent.String), nil
}
