package translator

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// GeminiAuditor implements the AuditClient interface using Google Gemini.
type GeminiAuditor struct {
	client *GeminiClient
}

// NewGeminiAuditor creates a new auditor that wraps an existing GeminiClient.
func NewGeminiAuditor(client *GeminiClient) *GeminiAuditor {
	return &GeminiAuditor{client: client}
}

// AuditText sends a block of text and a glossary to Gemini to identify consistency issues.
func (a *GeminiAuditor) AuditText(ctx context.Context, text string, glossary map[string]string, systemPrompt string) ([]Issue, error) {
	// Build user prompt
	var b strings.Builder
	if len(glossary) > 0 {
		b.WriteString("## Approved Glossary\n\n")
		for src, trans := range glossary {
			b.WriteString(fmt.Sprintf("- %s → %s\n", src, trans))
		}
		b.WriteString("\n---\n\n")
	}
	b.WriteString("## Text to Audit\n\n")
	b.WriteString(text)

	userPrompt := b.String()

	// Build API request
	body := geminiRequest{
		SystemInstruction: &geminiContent{
			Parts: []geminiPart{{Text: systemPrompt}},
		},
		Contents: []geminiContent{
			{Parts: []geminiPart{{Text: userPrompt}}},
		},
		GenerationConfig: &genConfig{
			Temperature: a.client.temperature,
		},
		SafetySettings: defaultSafetySettings(),
	}

	bodyBytes, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("marshalling request: %w", err)
	}

	url := fmt.Sprintf(
		"https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent?key=%s",
		a.client.model, a.client.apiKey,
	)

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, fmt.Errorf("creating HTTP request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	a.client.logger.Debug("Sending Gemini audit request", "model", a.client.model, "text_len", len(text))

	resp, err := a.client.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("Gemini API call failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("reading response body: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Gemini API returned %d: %s", resp.StatusCode, string(respBody))
	}

	var geminiResp geminiResponse
	if err := json.Unmarshal(respBody, &geminiResp); err != nil {
		return nil, fmt.Errorf("parsing Gemini response: %w", err)
	}

	if geminiResp.Error != nil {
		return nil, fmt.Errorf("Gemini API error %d: %s", geminiResp.Error.Code, geminiResp.Error.Message)
	}

	rawText := a.client.extractText(geminiResp)
	if rawText == "" {
		return nil, fmt.Errorf("empty response from Gemini API")
	}

	// Clean markdown fences if present
	cleaned := strings.TrimSpace(rawText)
	if strings.HasPrefix(cleaned, "```") {
		if idx := strings.Index(cleaned[3:], "\n"); idx >= 0 {
			cleaned = cleaned[3+idx+1:]
		}
		cleaned = strings.TrimSpace(cleaned) // MUST trim space BEFORE removing suffix
		cleaned = strings.TrimSuffix(cleaned, "```")
	}
	cleaned = strings.TrimSpace(cleaned)

	var issues []Issue
	if err := json.Unmarshal([]byte(cleaned), &issues); err != nil {
		return nil, fmt.Errorf("parsing auditor JSON output: %w (raw response: %s)", err, rawText)
	}

	return issues, nil
}
