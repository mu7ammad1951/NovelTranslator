package scraper

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"golang.org/x/text/encoding/charmap"
)

func TestResolveConfigForURL(t *testing.T) {
	tests := []struct {
		url          string
		expectedDom  string
		expectedTitle string
	}{
		{"https://www.wuxiaworld.com/novel/ martial-god-asura/mga-chapter-1", "wuxiaworld.com", ".chapter-title"},
		{"https://royalroad.com/fiction/123/chapter/1", "royalroad.com", "h1.font-white"},
		{"http://unknown-site.com/foo", "fallback", "h1"},
		{"in!!valid url format", "fallback", "h1"},
	}

	for _, tc := range tests {
		cfg := ResolveConfigForURL(tc.url)
		if cfg.Domain != tc.expectedDom {
			t.Errorf("expected domain %q, got %q", tc.expectedDom, cfg.Domain)
		}
		if cfg.TitleSelector != tc.expectedTitle {
			t.Errorf("expected title selector %q, got %q", tc.expectedTitle, cfg.TitleSelector)
		}
	}
}

func TestFetchHTML_Charset(t *testing.T) {
	// Original characters: "测试"
	// GBK encoded representation of "测试"
	gbkBytes := []byte{0xb2, 0xe2, 0xca, 0xd4}

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=gbk")
		w.Write(gbkBytes)
	}))
	defer ts.Close()

	scraper := NewScraper(NewDynamicRateLimiter(5, 10), nil)
	
	html, err := scraper.FetchHTML(context.Background(), ts.URL)
	if err != nil {
		t.Fatalf("unexpected error fetching HTML: %v", err)
	}

	if html != "测试" {
		t.Errorf("expected decoded string '测试', got %q", html)
	}
}

func TestFetchHTML_Windows1252(t *testing.T) {
	// Let's test French characters encoded in windows-1252: "café"
	encodedString, _ := charmap.Windows1252.NewEncoder().String("café")

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=windows-1252")
		w.Write([]byte(encodedString))
	}))
	defer ts.Close()

	scraper := NewScraper(NewDynamicRateLimiter(5, 10), nil)
	html, err := scraper.FetchHTML(context.Background(), ts.URL)
	if err != nil {
		t.Fatalf("unexpected error fetching HTML: %v", err)
	}

	if html != "café" {
		t.Errorf("expected decoded string 'café', got %q", html)
	}
}

func TestExtractChapterText(t *testing.T) {
	htmlBody := `
		<html>
		<head><title>Test Page</title></head>
		<body>
			<h1 class="chapter-title">Chapter 1: The Beginning</h1>
			<div class="entry-content">
				<p>This is the first paragraph.</p>
				<p>This is the second paragraph.</p>
				<div class="ads">Buy our stuff!</div>
				<script>console.log("tracker code");</script>
				This is text followed by a break.<br>And here is more text.
				<p class="author-note">Translations by me, buy me a coffee.</p>
			</div>
		</body>
		</html>
	`

	cfg := SiteScrapeConfig{
		Domain:          "https://example.com",
		ContentSelector: ".entry-content",
		TitleSelector:   "h1.chapter-title",
		RemoveSelectors: []string{".ads", ".author-note", "script", "style", "iframe"},
	}

	scraper := NewScraper(NewDynamicRateLimiter(5, 10), nil)

	title, content, err := scraper.ExtractChapterText(htmlBody, cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	expectedTitle := "Chapter 1: The Beginning"
	if title != expectedTitle {
		t.Errorf("expected title %q, got %q", expectedTitle, title)
	}

	expectedContent := strings.Join([]string{
		"This is the first paragraph.",
		"This is the second paragraph.",
		"This is text followed by a break.",
		"And here is more text.",
	}, "\n\n")

	if content != expectedContent {
		t.Errorf("expected content:\n%q\n\ngot:\n%q", expectedContent, content)
	}
}
