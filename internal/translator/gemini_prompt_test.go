package translator

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestBuildUserPrompt_FormatsGlossaryAsValidJSON(t *testing.T) {
	req := TranslateRequest{
		ContextText: "Previous translated context.",
		ChunkText:   "新的正文内容",
		MiniGlossary: map[string]string{
			"术":  "Technique",
			"宗门": "Sect",
		},
	}

	prompt := BuildUserPrompt(req)

	startMarker := "<glossary>\n"
	endMarker := "\n</glossary>"
	start := strings.Index(prompt, startMarker)
	end := strings.Index(prompt, endMarker)

	if start < 0 || end < 0 || end <= start+len(startMarker) {
		t.Fatalf("expected glossary block in prompt, got:\n%s", prompt)
	}

	glossaryPayload := prompt[start+len(startMarker) : end]
	if !strings.HasPrefix(glossaryPayload, "{") || !strings.HasSuffix(glossaryPayload, "}") {
		t.Fatalf("expected glossary payload to be wrapped in braces, got %q", glossaryPayload)
	}

	var parsed map[string]string
	if err := json.Unmarshal([]byte(glossaryPayload), &parsed); err != nil {
		t.Fatalf("expected glossary payload to be valid JSON, got error: %v\npayload:\n%s", err, glossaryPayload)
	}

	if len(parsed) != len(req.MiniGlossary) {
		t.Fatalf("expected %d glossary entries, got %d", len(req.MiniGlossary), len(parsed))
	}

	for source, expected := range req.MiniGlossary {
		if parsed[source] != expected {
			t.Errorf("expected glossary entry %q => %q, got %q", source, expected, parsed[source])
		}
	}
}

func TestBuildUserPrompt_OmitsGlossaryBlockWhenEmpty(t *testing.T) {
	req := TranslateRequest{
		ContextText:  "Previous translated context.",
		ChunkText:    "新的正文内容",
		MiniGlossary: nil,
	}

	prompt := BuildUserPrompt(req)

	if strings.Contains(prompt, "<glossary>") {
		t.Fatalf("expected glossary block to be omitted when glossary is empty, got:\n%s", prompt)
	}
}
