package translator

import (
	"log/slog"
	"testing"
)

func TestParseLLMOutput(t *testing.T) {
	logger := slog.Default()

	tests := []struct {
		name           string
		input          string
		wantText       string
		wantEntities   int
		wantErr        bool
		wantRawFallback bool // true if we expect the raw-text fallback
	}{
		{
			name: "valid JSON",
			input: `{
				"translated_text": "Hello World",
				"extracted_entities": [
					{"source": "你好", "suggested_translation": "Hello"}
				]
			}`,
			wantText:     "Hello World",
			wantEntities: 1,
		},
		{
			name: "valid JSON empty entities",
			input: `{"translated_text": "Hello World", "extracted_entities": []}`,
			wantText:     "Hello World",
			wantEntities: 0,
		},
		{
			name: "trailing comma in array",
			input: `{
				"translated_text": "Hello World",
				"extracted_entities": [
					{"source": "你好", "suggested_translation": "Hello"},
				]
			}`,
			wantText:     "Hello World",
			wantEntities: 1,
		},
		{
			name: "trailing comma in object",
			input: `{
				"translated_text": "Hello World",
				"extracted_entities": [],
			}`,
			wantText:     "Hello World",
			wantEntities: 0,
		},
		{
			name: "multiple trailing commas",
			input: `{
				"translated_text": "Test",
				"extracted_entities": [
					{"source": "A", "suggested_translation": "B",},
				],
			}`,
			wantText:     "Test",
			wantEntities: 1,
		},
		{
			name: "wrapped in markdown fences",
			input: "```json\n{\"translated_text\": \"Hello\", \"extracted_entities\": []}\n```",
			wantText:     "Hello",
			wantEntities: 0,
		},
		{
			name: "markdown fences with trailing comma",
			input: "```json\n{\"translated_text\": \"Hello\", \"extracted_entities\": [{\"source\": \"X\", \"suggested_translation\": \"Y\"},]}\n```",
			wantText:     "Hello",
			wantEntities: 1,
		},
		{
			name: "JSON with preamble text",
			input: "Here is the translation:\n{\"translated_text\": \"Hello\", \"extracted_entities\": []}",
			wantText:     "Hello",
			wantEntities: 0,
		},
		{
			name: "JSON with preamble and postamble",
			input: "Here is the JSON output:\n{\"translated_text\": \"Hello World\", \"extracted_entities\": []}\nI hope this helps!",
			wantText:     "Hello World",
			wantEntities: 0,
		},
		{
			name:            "completely non-JSON response",
			input:           "This is just plain translated text with no JSON at all.",
			wantText:        "This is just plain translated text with no JSON at all.",
			wantEntities:    0,
			wantRawFallback: true,
		},
		{
			name: "translated_text with embedded quotes",
			input: `{"translated_text": "He said \"hello\" to her.", "extracted_entities": []}`,
			wantText:     `He said "hello" to her.`,
			wantEntities: 0,
		},
		{
			name: "translated_text with newlines",
			input: `{"translated_text": "Line one.\nLine two.", "extracted_entities": []}`,
			wantText:     "Line one.\nLine two.",
			wantEntities: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := parseLLMOutput(tt.input, logger)
			if (err != nil) != tt.wantErr {
				t.Fatalf("parseLLMOutput() error = %v, wantErr %v", err, tt.wantErr)
			}
			if err != nil {
				return
			}
			if result.TranslatedText != tt.wantText {
				t.Errorf("TranslatedText = %q, want %q", result.TranslatedText, tt.wantText)
			}
			if len(result.ExtractedEntities) != tt.wantEntities {
				t.Errorf("ExtractedEntities count = %d, want %d", len(result.ExtractedEntities), tt.wantEntities)
			}
		})
	}
}

func TestFixTrailingCommas(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{`[1,2,3,]`, `[1,2,3]`},
		{`{"a": 1,}`, `{"a": 1}`},
		{`[{"a": 1,},]`, `[{"a": 1}]`},
		{`[1, 2, 3]`, `[1, 2, 3]`},           // no trailing comma
		{`{"a": 1}`, `{"a": 1}`},               // no trailing comma
		{`[1,` + "\n  " + `]`, `[1]`},                // comma + whitespace + ]
	}

	for _, tt := range tests {
		got := fixTrailingCommas(tt.input)
		if got != tt.want {
			t.Errorf("fixTrailingCommas(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

func TestExtractJSONObject(t *testing.T) {
	tests := []struct {
		input string
		want  string
		ok    bool
	}{
		{`preamble {"key": "val"} postamble`, `{"key": "val"}`, true},
		{`{"nested": {"a": 1}}`, `{"nested": {"a": 1}}`, true},
		{`no json here`, "", false},
		{`{"unclosed": "val"`, "", false},
		{`text {"key": "a}b"} more`, `{"key": "a}b"}`, true}, // } inside string
	}

	for _, tt := range tests {
		got, ok := extractJSONObject(tt.input)
		if ok != tt.ok {
			t.Errorf("extractJSONObject(%q) ok = %v, want %v", tt.input, ok, tt.ok)
		}
		if got != tt.want {
			t.Errorf("extractJSONObject(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

func TestRegexExtractTranslatedText(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{`{"translated_text": "Hello World", "other": 1}`, "Hello World"},
		{`{"translated_text":"No space", "other": 1}`, "No space"},
		{`{"translated_text": "He said \"hi\".", "other": 1}`, `He said "hi".`},
		{`no match here`, ""},
		{`{"translated_text": "Line1\nLine2", "other": 1}`, "Line1\nLine2"},
	}

	for _, tt := range tests {
		got := regexExtractTranslatedText(tt.input)
		if got != tt.want {
			t.Errorf("regexExtractTranslatedText(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}
