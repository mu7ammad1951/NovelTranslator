package translator

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

// OpenAIClient implements LLMClient using the OpenAI Chat Completions API.
type OpenAIClient struct {
	apiKey      string
	model       string
	temperature float64
	httpClient  *http.Client
	logger      *slog.Logger
}

// OpenAIOption configures optional OpenAIClient parameters.
type OpenAIOption func(*OpenAIClient)

// WithOpenAIModel sets the OpenAI model name (default: gpt-5-mini).
func WithOpenAIModel(model string) OpenAIOption {
	return func(o *OpenAIClient) { o.model = model }
}

// WithOpenAITemperature sets the sampling temperature (default: 0.3).
func WithOpenAITemperature(t float64) OpenAIOption {
	return func(o *OpenAIClient) { o.temperature = t }
}

// WithOpenAILogger sets a custom logger.
func WithOpenAILogger(l *slog.Logger) OpenAIOption {
	return func(o *OpenAIClient) { o.logger = l }
}

// NewOpenAIClient creates a new OpenAI Chat Completions API client.
func NewOpenAIClient(apiKey string, opts ...OpenAIOption) *OpenAIClient {
	o := &OpenAIClient{
		apiKey:      apiKey,
		model:       "gpt-5-mini",
		temperature: 0.3,
		httpClient: &http.Client{
			Timeout: 600 * time.Second,
		},
		logger: slog.Default(),
	}
	for _, opt := range opts {
		opt(o)
	}
	return o
}

// ---------------------------------------------------------------------------
// OpenAI Chat Completions API request/response types
// ---------------------------------------------------------------------------

type openaiRequest struct {
	Model       string          `json:"model"`
	Messages    []openaiMessage `json:"messages"`
	Temperature float64         `json:"temperature"`
}

type openaiMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type openaiResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
		Type    string `json:"type"`
	} `json:"error"`
}

// ---------------------------------------------------------------------------
// LLMClient implementation
// ---------------------------------------------------------------------------

// Translate sends a translation request to the OpenAI API and parses the structured response.
func (o *OpenAIClient) Translate(ctx context.Context, req TranslateRequest) (TranslateResponse, error) {
	userPrompt := BuildUserPrompt(req)

	body := openaiRequest{
		Model:       o.model,
		Temperature: o.temperature,
		Messages: []openaiMessage{
			{Role: "system", Content: req.SystemPrompt},
			{Role: "user", Content: userPrompt},
		},
	}

	bodyBytes, err := json.Marshal(body)
	if err != nil {
		return TranslateResponse{}, fmt.Errorf("marshalling request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"https://api.openai.com/v1/chat/completions", bytes.NewReader(bodyBytes))
	if err != nil {
		return TranslateResponse{}, fmt.Errorf("creating HTTP request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+o.apiKey)

	o.logger.Debug("Sending OpenAI request", "model", o.model, "prompt_len", len(userPrompt))

	resp, err := o.httpClient.Do(httpReq)
	if err != nil {
		return TranslateResponse{}, fmt.Errorf("OpenAI API call failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return TranslateResponse{}, fmt.Errorf("reading response body: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return TranslateResponse{}, fmt.Errorf("OpenAI API returned %d: %s", resp.StatusCode, string(respBody))
	}

	var oaiResp openaiResponse
	if err := json.Unmarshal(respBody, &oaiResp); err != nil {
		return TranslateResponse{}, fmt.Errorf("parsing OpenAI response: %w", err)
	}

	if oaiResp.Error != nil {
		return TranslateResponse{}, fmt.Errorf("OpenAI API error: %s (%s)", oaiResp.Error.Message, oaiResp.Error.Type)
	}

	rawText := o.extractText(oaiResp)
	if rawText == "" {
		o.logger.Error("OpenAI returned empty text",
			"model", o.model,
			"raw_response", string(respBody),
		)
		return TranslateResponse{}, fmt.Errorf("empty response from OpenAI API")
	}

	result, err := parseLLMOutput(rawText, o.logger)
	if err != nil {
		return TranslateResponse{}, fmt.Errorf("parsing LLM output: %w", err)
	}

	o.logger.Debug("OpenAI translation complete",
		"model", o.model,
		"translated_len", len(result.TranslatedText),
		"entities", len(result.ExtractedEntities),
	)

	return TranslateResponse{
		TranslatedText:    result.TranslatedText,
		ExtractedEntities: result.ExtractedEntities,
	}, nil
}

// extractText pulls the generated text out of OpenAI's response structure.
func (o *OpenAIClient) extractText(resp openaiResponse) string {
	if len(resp.Choices) == 0 {
		return ""
	}
	return strings.TrimSpace(resp.Choices[0].Message.Content)
}
