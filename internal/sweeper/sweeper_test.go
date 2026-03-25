package sweeper

import (
	"context"
	"log/slog"
	"testing"

	"github.com/mu7ammad1951/NovelTranslator/internal/api/testutil"
	"github.com/mu7ammad1951/NovelTranslator/internal/translator"
)

// mockAuditClient allows us to stub out the LLM inference
type mockAuditClient struct {
	IssuesToReturn []translator.Issue
	ErrToReturn    error
}

func (m *mockAuditClient) AuditText(ctx context.Context, text string, glossary map[string]string, prompt string) ([]translator.Issue, error) {
	return m.IssuesToReturn, m.ErrToReturn
}

func TestIssueFingerprint(t *testing.T) {
	tests := []struct {
		name  string
		issue translator.Issue
	}{
		{
			name: "normal",
			issue: translator.Issue{
				SourceContext: "He walk to the store",
				Description:   "Grammar error: walk should be walked",
			},
		},
		{
			name: "different casing",
			issue: translator.Issue{
				SourceContext: "HE WALK TO THE STORE",
				Description:   "GRAMMAR ERROR: WALK SHOULD BE WALKED",
			},
		},
		{
			name: "with spaces",
			issue: translator.Issue{
				SourceContext: "  he walk to the store  ",
				Description:   "\nGrammar error: walk should be walked\t",
			},
		},
	}

	// All these variations should produce the exact same fingerprint
	baseFp := tests[0].issue.Fingerprint()
	for i, tc := range tests {
		if fp := tc.issue.Fingerprint(); fp != baseFp {
			t.Errorf("test %d (%s): expected fingerprint %s, got %s", i, tc.name, baseFp, fp)
		}
	}
}

func TestSweeper_PersistIssuesDeduplication(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	ctx := context.Background()

	var novelAID, novelBID string
	db.QueryRowContext(ctx, "INSERT INTO novels (title_chinese, title_english, source_url) VALUES ('A', 'A', 'urlA') RETURNING id").Scan(&novelAID)
	db.QueryRowContext(ctx, "INSERT INTO novels (title_chinese, title_english, source_url) VALUES ('B', 'B', 'urlB') RETURNING id").Scan(&novelBID)

	s := NewSweeper(db, nil, slog.Default())

	issue1 := translator.Issue{
		SourceContext: "Some context A",
		Description:   "An Error A",
	}
	issue2 := translator.Issue{
		SourceContext: "Some Context A", // casing change
		Description:   "  An Error A  ", // space change
	}
	issue3 := translator.Issue{
		SourceContext: "Some other context B",
		Description:   "An Error B",
	}

	// 1. In-memory batch deduplication test
	// We pass issue1 and issue2 (which map to the same fingerprint) in the same call
	// Expectation: Only 1 row gets inserted.
	err := s.persistIssues(ctx, novelAID, []translator.Issue{issue1, issue2, issue3})
	if err != nil {
		t.Fatalf("first persist failed: %v", err)
	}

	var countA int
	db.QueryRowContext(ctx, "SELECT COUNT(*) FROM translation_sweep_flags WHERE novel_id = $1", novelAID).Scan(&countA)
	if countA != 2 {
		t.Errorf("expected 2 issues inserted for novel A, got %d", countA)
	}

	// 2. DB layer deduplication test (ON CONFLICT DO NOTHING)
	// We run another batch with the same issues on the same novel.
	// Expectation: Count remains 2
	err = s.persistIssues(ctx, novelAID, []translator.Issue{issue1})
	if err != nil {
		t.Fatalf("second persist failed: %v", err)
	}

	db.QueryRowContext(ctx, "SELECT COUNT(*) FROM translation_sweep_flags WHERE novel_id = $1", novelAID).Scan(&countA)
	if countA != 2 {
		t.Errorf("expected 2 issues inserted for novel A after dup attempt, got %d", countA)
	}

	// 3. Different novel isolation
	// The same fingerprint can exist in a different novel without violating unique constraints due to (novel_id, issue_fingerprint)
	err = s.persistIssues(ctx, novelBID, []translator.Issue{issue1})
	if err != nil {
		t.Fatalf("novel B persist failed: %v", err)
	}

	var countB int
	db.QueryRowContext(ctx, "SELECT COUNT(*) FROM translation_sweep_flags WHERE novel_id = $1", novelBID).Scan(&countB)
	if countB != 1 {
		t.Errorf("expected 1 issue inserted for novel B, got %d", countB)
	}
}

func TestSweeper_FetchRecentChapterText(t *testing.T) {
	// This test ensures the loop iterations correctly close rows and don't panic.
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	ctx := context.Background()

	var novelID string
	db.QueryRowContext(ctx, "INSERT INTO novels (title_chinese, title_english, source_url) VALUES ('A', 'A', 'urlA') RETURNING id").Scan(&novelID)

	var chapter1ID, chapter2ID string
	db.QueryRowContext(ctx, "INSERT INTO chapters (novel_id, chapter_number, status) VALUES ($1, 1, 'completed') RETURNING id", novelID).Scan(&chapter1ID)
	db.QueryRowContext(ctx, "INSERT INTO chapters (novel_id, chapter_number, status) VALUES ($1, 2, 'completed') RETURNING id", novelID).Scan(&chapter2ID)

	// Add chunks to c1
	db.ExecContext(ctx, "INSERT INTO chunks (chapter_id, chunk_order, raw_text, translated_text) VALUES ($1, 1, 'raw', 'c1-t1')", chapter1ID)
	
	// Add chunks to c2
	db.ExecContext(ctx, "INSERT INTO chunks (chapter_id, chunk_order, raw_text, translated_text) VALUES ($1, 1, 'raw', 'c2-t1')", chapter2ID)

	s := NewSweeper(db, nil, slog.Default())

	text, err := s.fetchRecentChapterText(ctx, novelID, 2)
	if err != nil {
		t.Fatalf("fetchRecentChapterText failed: %v", err)
	}

	expected := "c1-t1\n\nc2-t1\n\n"
	if text != expected {
		t.Errorf("expected %q, got %q", expected, text)
	}
}
