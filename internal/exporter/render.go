package exporter

import (
	"bytes"
	"fmt"
	"html"
	"strconv"
	"strings"
	"unicode"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	rendererhtml "github.com/yuin/goldmark/renderer/html"
)

var chapterMarkdownRenderer = goldmark.New(
	goldmark.WithExtensions(extension.GFM),
	goldmark.WithRendererOptions(rendererhtml.WithXHTML()),
)

func displayNovelTitle(english, chinese string) string {
	english = strings.TrimSpace(english)
	chinese = strings.TrimSpace(chinese)

	switch {
	case english == "" && chinese == "":
		return "Untitled Novel"
	case english == "":
		return chinese
	case chinese == "" || english == chinese:
		return english
	default:
		return english + " / " + chinese
	}
}

func displayChapterTitle(chNum float64, title string) string {
	chapterNumber := strconv.FormatFloat(chNum, 'f', -1, 64)
	trimmedTitle := strings.TrimSpace(title)
	if trimmedTitle == "" {
		return fmt.Sprintf("Chapter %s", chapterNumber)
	}

	return fmt.Sprintf("Chapter %s — %s", chapterNumber, trimmedTitle)
}

func sanitizeFilename(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		return "novel"
	}

	var builder strings.Builder
	lastWasDash := false

	for _, r := range name {
		switch {
		case unicode.IsLetter(r) || unicode.IsNumber(r):
			builder.WriteRune(r)
			lastWasDash = false
		default:
			if builder.Len() > 0 && !lastWasDash {
				builder.WriteByte('-')
				lastWasDash = true
			}
		}
	}

	sanitized := strings.Trim(builder.String(), "-")
	if sanitized == "" {
		return "novel"
	}

	return sanitized
}

func renderChapterXHTML(title string, content string) (string, error) {
	var rendered bytes.Buffer
	trimmedContent := strings.TrimSpace(content)
	if trimmedContent != "" {
		if err := chapterMarkdownRenderer.Convert([]byte(trimmedContent), &rendered); err != nil {
			return "", err
		}
	}

	var builder strings.Builder
	builder.WriteString("<section>")
	builder.WriteString("<h1>")
	builder.WriteString(html.EscapeString(strings.TrimSpace(title)))
	builder.WriteString("</h1>")
	if rendered.Len() > 0 {
		builder.WriteString(rendered.String())
	}
	builder.WriteString("</section>")
	return builder.String(), nil
}

func renderTitlePageXHTML(data NovelExportData) string {
	var builder strings.Builder
	builder.WriteString("<section>")
	builder.WriteString("<h1>")
	builder.WriteString(html.EscapeString(preferredNovelTitle(data)))
	builder.WriteString("</h1>")

	if english := strings.TrimSpace(data.TitleEnglish); english != "" {
		builder.WriteString("<p><strong>English title:</strong> ")
		builder.WriteString(html.EscapeString(english))
		builder.WriteString("</p>")
	}

	if chinese := strings.TrimSpace(data.TitleChinese); chinese != "" {
		builder.WriteString("<p><strong>Chinese title:</strong> ")
		builder.WriteString(html.EscapeString(chinese))
		builder.WriteString("</p>")
	}

	if status := strings.TrimSpace(data.Status); status != "" {
		builder.WriteString("<p><strong>Status:</strong> ")
		builder.WriteString(html.EscapeString(status))
		builder.WriteString("</p>")
	}

	builder.WriteString("<p><strong>Chapters included:</strong> ")
	builder.WriteString(strconv.Itoa(len(data.Chapters)))
	builder.WriteString("</p>")
	builder.WriteString("</section>")
	return builder.String()
}

func renderGlossaryXHTML(terms []GlossaryTermExportData) string {
	var builder strings.Builder
	builder.WriteString("<section>")
	builder.WriteString("<h1>Glossary</h1>")
	builder.WriteString("<dl>")

	for _, term := range terms {
		builder.WriteString("<dt><strong>")
		builder.WriteString(html.EscapeString(strings.TrimSpace(term.SourceTerm)))
		builder.WriteString("</strong> → ")
		builder.WriteString(html.EscapeString(strings.TrimSpace(term.TranslatedTerm)))
		builder.WriteString("</dt>")

		if term.Notes != nil && strings.TrimSpace(*term.Notes) != "" {
			builder.WriteString("<dd>")
			builder.WriteString(html.EscapeString(strings.TrimSpace(*term.Notes)))
			builder.WriteString("</dd>")
		}
	}

	builder.WriteString("</dl>")
	builder.WriteString("</section>")
	return builder.String()
}

func preferredNovelTitle(data NovelExportData) string {
	if english := strings.TrimSpace(data.TitleEnglish); english != "" {
		return english
	}
	if chinese := strings.TrimSpace(data.TitleChinese); chinese != "" {
		return chinese
	}
	return displayNovelTitle(data.TitleEnglish, data.TitleChinese)
}
