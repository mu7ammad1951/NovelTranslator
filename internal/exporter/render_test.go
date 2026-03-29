package exporter

import (
	"strings"
	"testing"
)

func TestSanitizeFilename(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{name: "normalizes punctuation and spaces", input: "  My Novel: Vol. 1?!  ", want: "my-novel-vol-1"},
		{name: "falls back when empty", input: "   ", want: "novel"},
		{name: "preserves unicode letters", input: "小說 第一卷", want: "小說-第一卷"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := sanitizeFilename(tt.input); got != tt.want {
				t.Fatalf("sanitizeFilename(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestDisplayChapterTitle(t *testing.T) {
	tests := []struct {
		name  string
		num   float64
		title string
		want  string
	}{
		{name: "integer", num: 1, title: "Arrival", want: "Chapter 1 — Arrival"},
		{name: "decimal", num: 10.5, title: "Interlude", want: "Chapter 10.5 — Interlude"},
		{name: "missing title", num: 7, title: "   ", want: "Chapter 7"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := displayChapterTitle(tt.num, tt.title); got != tt.want {
				t.Fatalf("displayChapterTitle(%v, %q) = %q, want %q", tt.num, tt.title, got, tt.want)
			}
		})
	}
}

func TestRenderChapterXHTML(t *testing.T) {
	content := strings.TrimSpace(`
First paragraph.

Second paragraph with *emphasis*.

` + "```text\n" + `
system panel
` + "```")

	rendered, err := renderChapterXHTML("Chapter 2 — Sample", content)
	if err != nil {
		t.Fatalf("renderChapterXHTML returned error: %v", err)
	}

	expectedFragments := []string{
		"<section>",
		"<h1>Chapter 2 — Sample</h1>",
		"<p>First paragraph.</p>",
		"<p>Second paragraph with <em>emphasis</em>.</p>",
		"<pre><code class=\"language-text\">",
		"system panel",
		"</code></pre>",
		"</section>",
	}

	for _, fragment := range expectedFragments {
		if !strings.Contains(rendered, fragment) {
			t.Fatalf("expected rendered XHTML to contain %q, got %q", fragment, rendered)
		}
	}
}
