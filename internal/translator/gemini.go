package translator

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// GeminiClient implements LLMClient using the Google Gemini REST API.
type GeminiClient struct {
	apiKey      string
	model       string
	temperature float64
	httpClient  *http.Client
	logger      *slog.Logger
}

// GeminiOption configures optional GeminiClient parameters.
type GeminiOption func(*GeminiClient)

// WithModel sets the Gemini model name (default: gemini-3-flash-preview).
func WithModel(model string) GeminiOption {
	return func(g *GeminiClient) { g.model = model }
}

// WithTemperature sets the sampling temperature (default: 0.3).
func WithTemperature(t float64) GeminiOption {
	return func(g *GeminiClient) { g.temperature = t }
}

// WithHTTPClient sets a custom HTTP client for the Gemini API calls.
func WithHTTPClient(c *http.Client) GeminiOption {
	return func(g *GeminiClient) { g.httpClient = c }
}

// WithLogger sets a custom logger.
func WithLogger(l *slog.Logger) GeminiOption {
	return func(g *GeminiClient) { g.logger = l }
}

// NewGeminiClient creates a new Gemini REST API client.
func NewGeminiClient(apiKey string, opts ...GeminiOption) *GeminiClient {
	g := &GeminiClient{
		apiKey:      apiKey,
		model:       "gemini-3-flash-preview",
		temperature: 0.3,
		httpClient: &http.Client{
			Timeout: 600 * time.Second,
		},
		logger: slog.Default(),
	}
	for _, opt := range opts {
		opt(g)
	}
	return g
}

// ---------------------------------------------------------------------------
// Gemini REST API request/response types
// ---------------------------------------------------------------------------

type geminiRequest struct {
	SystemInstruction *geminiContent  `json:"systemInstruction,omitempty"`
	Contents          []geminiContent `json:"contents"`
	GenerationConfig  *genConfig      `json:"generationConfig,omitempty"`
	SafetySettings    []safetySetting `json:"safetySettings,omitempty"`
}

type geminiContent struct {
	Parts []geminiPart `json:"parts"`
}

type geminiPart struct {
	Text string `json:"text"`
}

type genConfig struct {
	Temperature      float64 `json:"temperature"`
	ResponseMIMEType string  `json:"responseMimeType,omitempty"`
}

type safetySetting struct {
	Category  string `json:"category"`
	Threshold string `json:"threshold"`
}

// defaultSafetySettings disables all content filters so novel/literary
// content is never blocked by Gemini's safety system.
func defaultSafetySettings() []safetySetting {
	categories := []string{
		"HARM_CATEGORY_HARASSMENT",
		"HARM_CATEGORY_HATE_SPEECH",
		"HARM_CATEGORY_SEXUALLY_EXPLICIT",
		"HARM_CATEGORY_DANGEROUS_CONTENT",
		"HARM_CATEGORY_CIVIC_INTEGRITY",
	}
	settings := make([]safetySetting, len(categories))
	for i, cat := range categories {
		settings[i] = safetySetting{Category: cat, Threshold: "BLOCK_NONE"}
	}
	return settings
}

type geminiResponse struct {
	Candidates []struct {
		Content struct {
			Parts []struct {
				Text string `json:"text"`
			} `json:"parts"`
		} `json:"content"`
	} `json:"candidates"`
	PromptFeedback *struct {
		BlockReason string `json:"blockReason"`
	} `json:"promptFeedback"`
	Error *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// ---------------------------------------------------------------------------
// LLM response parsing
// ---------------------------------------------------------------------------

type llmOutput struct {
	TranslatedText    string            `json:"translated_text"`
	ExtractedEntities []ExtractedEntity `json:"extracted_entities"`
}

// fallbackModel is used when the primary model returns PROHIBITED_CONTENT.
const fallbackModel = "gemini-2.5-flash"

// Translate sends a translation request to the Gemini API and parses the structured response.
func (g *GeminiClient) Translate(ctx context.Context, req TranslateRequest) (TranslateResponse, error) {
	res, blocked, err := g.doTranslate(ctx, req, g.model)
	if err != nil && blocked && g.model != fallbackModel {
		g.logger.Warn("Primary model blocked content, retrying with fallback model",
			"primary_model", g.model, "fallback_model", fallbackModel)
		res, _, err = g.doTranslate(ctx, req, fallbackModel)
	}
	return res, err
}

// doTranslate performs the actual API call to a specific model.
// Returns (response, wasContentBlocked, error).
func (g *GeminiClient) doTranslate(ctx context.Context, req TranslateRequest, model string) (TranslateResponse, bool, error) {
	// Build the user prompt
	userPrompt := BuildUserPrompt(req)

	// Build the API request body
	body := geminiRequest{
		SystemInstruction: &geminiContent{
			Parts: []geminiPart{{Text: req.SystemPrompt}},
		},
		Contents: []geminiContent{
			{Parts: []geminiPart{{Text: userPrompt}}},
		},
		GenerationConfig: &genConfig{
			Temperature: g.temperature,
		},
		SafetySettings: defaultSafetySettings(),
	}

	bodyBytes, err := json.Marshal(body)
	if err != nil {
		return TranslateResponse{}, false, fmt.Errorf("marshalling request: %w", err)
	}

	// Call the Gemini API
	url := fmt.Sprintf(
		"https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent?key=%s",
		model, g.apiKey,
	)

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(bodyBytes))
	if err != nil {
		return TranslateResponse{}, false, fmt.Errorf("creating HTTP request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	g.logger.Debug("Sending Gemini request", "model", model, "prompt_len", len(userPrompt))

	resp, err := g.httpClient.Do(httpReq)
	if err != nil {
		return TranslateResponse{}, false, fmt.Errorf("Gemini API call failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return TranslateResponse{}, false, fmt.Errorf("reading response body: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return TranslateResponse{}, false, fmt.Errorf("Gemini API returned %d: %s", resp.StatusCode, string(respBody))
	}

	// Parse API response
	var geminiResp geminiResponse
	if err := json.Unmarshal(respBody, &geminiResp); err != nil {
		return TranslateResponse{}, false, fmt.Errorf("parsing Gemini response: %w", err)
	}

	if geminiResp.Error != nil {
		return TranslateResponse{}, false, fmt.Errorf("Gemini API error %d: %s", geminiResp.Error.Code, geminiResp.Error.Message)
	}

	// Check for prompt-level content blocks
	if geminiResp.PromptFeedback != nil && geminiResp.PromptFeedback.BlockReason != "" {
		g.logger.Warn("Gemini blocked content",
			"model", model,
			"block_reason", geminiResp.PromptFeedback.BlockReason,
		)
		return TranslateResponse{}, true, fmt.Errorf("content blocked by Gemini safety filter: %s", geminiResp.PromptFeedback.BlockReason)
	}

	// Extract the text content
	rawText := g.extractText(geminiResp)
	if rawText == "" {
		g.logger.Error("Gemini returned empty text",
			"model", model,
			"raw_response", string(respBody),
			"candidates_count", len(geminiResp.Candidates),
		)
		return TranslateResponse{}, false, fmt.Errorf("empty response from Gemini API")
	}

	// Parse the JSON output from the LLM
	result, err := parseLLMOutput(rawText, g.logger)
	if err != nil {
		return TranslateResponse{}, false, fmt.Errorf("parsing LLM output: %w", err)
	}

	g.logger.Debug("Gemini translation complete",
		"model", model,
		"translated_len", len(result.TranslatedText),
		"entities", len(result.ExtractedEntities),
	)

	return TranslateResponse{
		TranslatedText:    result.TranslatedText,
		ExtractedEntities: result.ExtractedEntities,
	}, false, nil
}

// BuildUserPrompt constructs the user-facing prompt securely wrapping context,
// glossary, and the target text within clear XML tags.
func BuildUserPrompt(req TranslateRequest) string {
	var b strings.Builder

	if req.ContextText != "" {
		b.WriteString(fmt.Sprintf("<context>\n%s\n</context>\n\n", req.ContextText))
	}

	if len(req.MiniGlossary) > 0 {
		glossaryJSON, err := json.MarshalIndent(req.MiniGlossary, "", "  ")
		if err != nil {
			glossaryJSON = []byte("{}")
		}
		b.WriteString("<glossary>\n")
		b.Write(glossaryJSON)
		b.WriteString("\n")
		b.WriteString("</glossary>\n\n")
	}

	b.WriteString(fmt.Sprintf("<target_text>\n%s\n</target_text>", req.ChunkText))

	return b.String()
}

// extractText pulls the generated text out of Gemini's response structure.
func (g *GeminiClient) extractText(resp geminiResponse) string {
	if len(resp.Candidates) == 0 {
		return ""
	}
	parts := resp.Candidates[0].Content.Parts
	if len(parts) == 0 {
		return ""
	}
	return strings.TrimSpace(parts[0].Text)
}

// parseLLMOutput handles JSON parsing from the LLM, including stripping markdown fences
// and repairing common JSON errors (trailing commas, mixed text around JSON).
func parseLLMOutput(raw string, logger *slog.Logger) (llmOutput, error) {
	cleaned := stripMarkdownFences(raw)

	// Stage 1: Try parsing as-is (fast path for well-formed JSON).
	var out llmOutput
	if err := json.Unmarshal([]byte(cleaned), &out); err == nil {
		if out.TranslatedText != "" {
			return out, nil
		}
	}

	// Stage 2: Repair trailing commas (,] and ,}) — the most common LLM JSON error.
	repaired := fixTrailingCommas(cleaned)
	if err := json.Unmarshal([]byte(repaired), &out); err == nil {
		if out.TranslatedText != "" {
			logger.Info("JSON parsed after trailing-comma repair")
			return out, nil
		}
	}

	// Stage 3: Extract the outermost JSON object from mixed text.
	if extracted, ok := extractJSONObject(cleaned); ok {
		fixed := fixTrailingCommas(extracted)
		if err := json.Unmarshal([]byte(fixed), &out); err == nil {
			if out.TranslatedText != "" {
				logger.Info("JSON parsed after substring extraction")
				return out, nil
			}
		}
	}

	// Stage 4: Regex fallback — pull translated_text value directly.
	if text := regexExtractTranslatedText(cleaned); text != "" {
		logger.Warn("Fell back to regex extraction for translated_text",
			"raw_len", len(raw))
		return llmOutput{
			TranslatedText:    text,
			ExtractedEntities: nil,
		}, nil
	}

	// Final fallback: use the raw text as the translation.
	logger.Warn("LLM response is not valid JSON, using raw text as translation",
		"raw_len", len(raw))
	return llmOutput{
		TranslatedText:    raw,
		ExtractedEntities: nil,
	}, nil
}

// stripMarkdownFences removes ```json ... ``` wrappers that LLMs sometimes add.
func stripMarkdownFences(raw string) string {
	cleaned := strings.TrimSpace(raw)
	if strings.HasPrefix(cleaned, "```") {
		if idx := strings.Index(cleaned[3:], "\n"); idx >= 0 {
			cleaned = cleaned[3+idx+1:]
		}
		cleaned = strings.TrimSpace(cleaned)
		cleaned = strings.TrimSuffix(cleaned, "```")
	}
	return strings.TrimSpace(cleaned)
}

// trailingCommaRe matches a comma followed by optional whitespace and then a closing ] or }.
var trailingCommaRe = regexp.MustCompile(`,\s*([}\]])`)

// fixTrailingCommas removes trailing commas before ] and } — valid in JS but not JSON.
func fixTrailingCommas(s string) string {
	return trailingCommaRe.ReplaceAllString(s, "$1")
}

// extractJSONObject finds the outermost { ... } in a string, handling nesting.
func extractJSONObject(s string) (string, bool) {
	start := strings.IndexByte(s, '{')
	if start < 0 {
		return "", false
	}
	depth := 0
	inString := false
	escaped := false
	for i := start; i < len(s); i++ {
		c := s[i]
		if escaped {
			escaped = false
			continue
		}
		if c == '\\' && inString {
			escaped = true
			continue
		}
		if c == '"' {
			inString = !inString
			continue
		}
		if inString {
			continue
		}
		switch c {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return s[start : i+1], true
			}
		}
	}
	return "", false
}

// translatedTextRe captures the value of the "translated_text" field from raw JSON-like text.
// It matches both "translated_text": "..." and "translated_text": "..." patterns.
var translatedTextRe = regexp.MustCompile(`"translated_text"\s*:\s*"`)

// regexExtractTranslatedText extracts the translated_text value by finding the key
// and then scanning forward for the matching closing quote (respecting escapes).
func regexExtractTranslatedText(s string) string {
	loc := translatedTextRe.FindStringIndex(s)
	if loc == nil {
		return ""
	}
	// loc[1] is right after the opening quote of the value.
	valueStart := loc[1]
	escaped := false
	for i := valueStart; i < len(s); i++ {
		c := s[i]
		if escaped {
			escaped = false
			continue
		}
		if c == '\\' {
			escaped = true
			continue
		}
		if c == '"' {
			raw := s[valueStart:i]
			// Unescape basic JSON escapes.
			raw = strings.ReplaceAll(raw, `\"`, `"`)
			raw = strings.ReplaceAll(raw, `\\`, `\`)
			raw = strings.ReplaceAll(raw, `\n`, "\n")
			raw = strings.ReplaceAll(raw, `\t`, "\t")
			return raw
		}
	}
	return ""
}
