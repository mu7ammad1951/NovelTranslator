package translator

import (
	"strings"
)

const (
	// DefaultChapterChunkMaxRunes mirrors the orchestrator's existing chapter chunk size.
	DefaultChapterChunkMaxRunes = 2000
	// DefaultChapterChunkOverlapParagraphs mirrors the orchestrator's existing overlap window.
	DefaultChapterChunkOverlapParagraphs = 2
)

// ChunkPayload holds a segment of text ready for the LLM, alongside its preceding context.
type ChunkPayload struct {
	TextToTranslate string
	ContextText     string
}

// ChunkChapterWithDefaults splits text using the application's default chapter chunking strategy.
func ChunkChapterWithDefaults(rawText string) []ChunkPayload {
	return ChunkChapter(rawText, DefaultChapterChunkMaxRunes, DefaultChapterChunkOverlapParagraphs)
}

// ChunkChapter splits a raw markdown-like chapter into overlapping semantic chunks.
// It strictly respects paragraph boundaries (double newlines).
func ChunkChapter(rawText string, maxRunes int, overlapParagraphs int) []ChunkPayload {
	if rawText == "" {
		return nil
	}

	rawText = strings.TrimSpace(rawText)

	// We split by double newline as per requirements to preserve semantic paragraphs
	paragraphs := strings.Split(rawText, "\n\n")

	var chunks []ChunkPayload
	var currentParagraphs []string
	var currentRunes int

	var lastChunkTail []string

	for i := 0; i < len(paragraphs); i++ {
		p := strings.TrimSpace(paragraphs[i])
		if p == "" {
			continue
		}

		// Calculate characters (runes) instead of rough bytes for better token proxying
		pRunes := len([]rune(p))
		delimiterRunes := 2 // represents "\n\n"

		// If this is the start of a chunk, we just add it, even if a single paragraph exceeds maxRunes
		if len(currentParagraphs) == 0 {
			currentParagraphs = append(currentParagraphs, p)
			currentRunes = pRunes
			continue
		}

		// Check if adding this paragraph exceeds the limit
		if currentRunes+delimiterRunes+pRunes > maxRunes {
			// Complete the current chunk
			chunks = append(chunks, buildPayload(currentParagraphs, lastChunkTail))

			// Update lastChunkTail for the next chunk's context
			lastChunkTail = extractTail(currentParagraphs, overlapParagraphs)

			// Start a new chunk with the current paragraph
			currentParagraphs = []string{p}
			currentRunes = pRunes
		} else {
			// Add to the current chunk
			currentParagraphs = append(currentParagraphs, p)
			currentRunes += delimiterRunes + pRunes
		}
	}

	// Add any remainder paragraphs as the final chunk
	if len(currentParagraphs) > 0 {
		chunks = append(chunks, buildPayload(currentParagraphs, lastChunkTail))
	}

	return chunks
}

func buildPayload(paragraphs []string, contextParagraphs []string) ChunkPayload {
	return ChunkPayload{
		TextToTranslate: strings.Join(paragraphs, "\n\n"),
		ContextText:     strings.Join(contextParagraphs, "\n\n"),
	}
}

func extractTail(paragraphs []string, count int) []string {
	if count <= 0 || len(paragraphs) == 0 {
		return nil
	}
	start := len(paragraphs) - count
	if start < 0 {
		start = 0
	}

	// Create a copy so we don't accidentally link slice capacities
	tail := make([]string, len(paragraphs[start:]))
	copy(tail, paragraphs[start:])
	return tail
}
