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

// OpenAIAuditor implements the AuditClient interface using OpenAI.
type OpenAIAuditor struct {
	client *OpenAIClient
}

// NewOpenAIAuditor creates a new auditor that wraps an existing OpenAIClient.
func NewOpenAIAuditor(client *OpenAIClient) *OpenAIAuditor {
	return &OpenAIAuditor{client: client}
}

// AuditText sends a block of text and a glossary to OpenAI to identify consistency issues.
func (a *OpenAIAuditor) AuditText(ctx context.Context, text string, glossary map[string]string, systemPrompt string) ([]Issue, error) {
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

	body := openaiRequest{
		Model:       a.client.model,
		Temperature: a.client.temperature,
		Messages: []openaiMessage{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: userPrompt},
		},
	}

	bodyBytes, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("marshalling request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"https://api.openai.com/v1/chat/completions", bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, fmt.Errorf("creating HTTP request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+a.client.apiKey)

	a.client.logger.Debug("Sending OpenAI audit request", "model", a.client.model, "text_len", len(text))

	resp, err := a.client.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("OpenAI API call failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("reading response body: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("OpenAI API returned %d: %s", resp.StatusCode, string(respBody))
	}

	var oaiResp openaiResponse
	if err := json.Unmarshal(respBody, &oaiResp); err != nil {
		return nil, fmt.Errorf("parsing OpenAI response: %w", err)
	}

	if oaiResp.Error != nil {
		return nil, fmt.Errorf("OpenAI API error: %s (%s)", oaiResp.Error.Message, oaiResp.Error.Type)
	}

	rawText := a.client.extractText(oaiResp)
	if rawText == "" {
		return nil, fmt.Errorf("empty response from OpenAI API")
	}

	// Clean markdown fences if present
	cleaned := strings.TrimSpace(rawText)
	if strings.HasPrefix(cleaned, "```") {
		if idx := strings.Index(cleaned[3:], "\n"); idx >= 0 {
			cleaned = cleaned[3+idx+1:]
		}
		cleaned = strings.TrimSpace(cleaned)
		cleaned = strings.TrimSuffix(cleaned, "```")
	}
	cleaned = strings.TrimSpace(cleaned)

	var issues []Issue
	if err := json.Unmarshal([]byte(cleaned), &issues); err != nil {
		return nil, fmt.Errorf("parsing auditor JSON output: %w (raw response: %s)", err, rawText)
	}

	return issues, nil
}
