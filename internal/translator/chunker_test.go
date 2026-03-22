package translator

import (
	"testing"
)

func TestChunkChapter(t *testing.T) {
	rawText := `Paragraph 1.

Paragraph 2 is slightly longer.

Paragraph 3 is the third paragraph.

Paragraph 4 which is the final paragraph.`

	// Test 1: maxRunes is large enough for everything (1 chunk)
	chunks := ChunkChapter(rawText, 500, 2)
	if len(chunks) != 1 {
		t.Fatalf("expected 1 chunk, got %d", len(chunks))
	}
	if chunks[0].ContextText != "" {
		t.Errorf("expected empty context for the first chunk")
	}

	// Test 2: maxRunes forces splitting (approx 50 runes max)
	// P1 is 12 runes. P2 is 31 runes. (P1+P2 = 45 including double newline)
	// P3 is 35 runes. P4 is 41 runes.
	// Expected chunks:
	// Chunk 1: P1 + P2 (Context: "")
	// Chunk 2: P3 (Context: P1 + P2, assuming overlap 2)
	// Chunk 3: P4 (Context: P2 + P3 or whatever is available, depending on overlaps)
	chunks = ChunkChapter(rawText, 50, 2)

	expectedCount := 3
	if len(chunks) != expectedCount {
		t.Fatalf("expected %d chunks, got %d", expectedCount, len(chunks))
	}

	// Verify Chunk 1
	expectedText1 := "Paragraph 1.\n\nParagraph 2 is slightly longer."
	if chunks[0].TextToTranslate != expectedText1 {
		t.Errorf("chunk 1 text mismatch. got: %q, expected %q", chunks[0].TextToTranslate, expectedText1)
	}
	if chunks[0].ContextText != "" {
		t.Errorf("chunk 1 should have no context")
	}

	// Verify Chunk 2 (P3). Context should be last 2 of Chunk 1, which are P1 and P2
	expectedText2 := "Paragraph 3 is the third paragraph."
	if chunks[1].TextToTranslate != expectedText2 {
		t.Errorf("chunk 2 text mismatch. got: %q, expected %q", chunks[1].TextToTranslate, expectedText2)
	}

	expectedCtx2 := "Paragraph 1.\n\nParagraph 2 is slightly longer."
	if chunks[1].ContextText != expectedCtx2 {
		t.Errorf("chunk 2 context mismatch. got: %q, expected %q", chunks[1].ContextText, expectedCtx2)
	}
	
	// Verify Chunk 3 (P4). Context should be last 2 of Chunk 2, but Chunk 2 only has 1 paragraph (P3). 
	expectedText3 := "Paragraph 4 which is the final paragraph."
	if chunks[2].TextToTranslate != expectedText3 {
		t.Errorf("chunk 3 text mismatch. got: %q, expected %q", chunks[2].TextToTranslate, expectedText3)
	}

	expectedCtx3 := "Paragraph 3 is the third paragraph."
	if chunks[2].ContextText != expectedCtx3 {
		t.Errorf("chunk 3 context mismatch. got: %q, expected %q", chunks[2].ContextText, expectedCtx3)
	}
}

func TestChunkChapter_Empty(t *testing.T) {
	chunks := ChunkChapter("", 100, 1)
	if len(chunks) != 0 {
		t.Fatalf("expected 0 chunks, got %d", len(chunks))
	}
}

func TestChunkChapter_OversizedParagraph(t *testing.T) {
	// If a single paragraph is larger than maxRunes, it should still be yielded as one chunk
	rawText := `Very long paragraph 1.

Short paragraph 2.`

	chunks := ChunkChapter(rawText, 10, 1)
	if len(chunks) != 2 {
		t.Fatalf("expected 2 chunks, got %d", len(chunks))
	}
	if chunks[0].TextToTranslate != "Very long paragraph 1." {
		t.Errorf("expected chunk 0 to hold the oversized paragraph")
	}
}
