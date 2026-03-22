package translator

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// TranslateRequest encapsulates everything the LLM needs to structurally translate a chunk.
type TranslateRequest struct {
	// ChunkText is the actual Chinese text to translate.
	ChunkText string
	
	// ContextText contains the last few paragraphs of the previous chunk for contextual continuity.
	// This text is NOT to be translated.
	ContextText string
	
	// MiniGlossary contains only the glossary terms relevant to this specific chunk.
	MiniGlossary map[string]string
	
	// SystemPrompt is the core instruction set for the LLM.
	SystemPrompt string
}

// ExtractedEntity pairs a source term with the LLM's suggested translation.
type ExtractedEntity struct {
	Source    string `json:"source"`
	Suggested string `json:"suggested_translation"`
}

// TranslateResponse is the structured output returned from the LLM.
type TranslateResponse struct {
	// TranslatedText is the completed English translation.
	TranslatedText string
	
	// ExtractedEntities are newly recognized names/terms the LLM suggests adding to the project glossary.
	ExtractedEntities []ExtractedEntity
}

// Issue defines the structure the LLM should return when identifying an error during an audit.
type Issue struct {
	SourceContext string `json:"source_context"`
	Description   string `json:"description"`
	ChapterID     string `json:"chapter_id,omitempty"`
}

// Fingerprint generates a stable sha256 hash of the normalized description and source context.
func (i Issue) Fingerprint() string {
	normDesc := strings.TrimSpace(strings.ToLower(i.Description))
	normCtx := strings.TrimSpace(strings.ToLower(i.SourceContext))

	combined := normDesc + "|||" + normCtx
	hash := sha256.Sum256([]byte(combined))
	return hex.EncodeToString(hash[:])
}

// AuditClient represents an LLM capability to audit text for consistency.
type AuditClient interface {
	AuditText(ctx context.Context, text string, glossary map[string]string, prompt string) ([]Issue, error)
}

// LLMClient represents the interface any LLM provider (Gemini, OpenAI, etc.) must implement.
type LLMClient interface {
	Translate(ctx context.Context, req TranslateRequest) (TranslateResponse, error)
}
