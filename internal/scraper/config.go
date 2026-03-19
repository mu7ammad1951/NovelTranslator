package scraper

import (
	"net/url"
	"strings"
)

// SiteScrapeConfig dictating how the scraper extracts content for a specific domain.
type SiteScrapeConfig struct {
	// Domain is the root URL or base URL for the configuration (e.g., "https://example-novel-site.com")
	Domain string
	
	// ContentSelector is the goquery selector for the main chapter text container (e.g., "#chapter-content")
	ContentSelector string
	
	// TitleSelector is the goquery selector for the chapter title (e.g., "h1.chapter-title")
	TitleSelector string
	
	// RemoveSelectors is a list of goquery selectors to remove before extracting text 
	// (e.g., []string{".ads", ".author-note", "script", "style", "iframe"})
	RemoveSelectors []string
}

// FallbackConfig provides sensible defaults across many generic web novels
func FallbackConfig() SiteScrapeConfig {
	return SiteScrapeConfig{
		Domain:          "fallback",
		ContentSelector: "#chapter-content",
		TitleSelector:   "h1",
		RemoveSelectors: []string{"script", "style", "iframe", ".ads"},
	}
}

// ResolveConfigForURL determines the appropriate scraping configuration by examining the incoming URL
func ResolveConfigForURL(rawURL string) SiteScrapeConfig {
	u, err := url.Parse(rawURL)
	if err != nil {
		return FallbackConfig()
	}

	hostname := strings.ToLower(u.Hostname())

	// Example mappings for specific sites
	if strings.Contains(hostname, "wuxiaworld.com") {
		return SiteScrapeConfig{
			Domain:          "wuxiaworld.com",
			ContentSelector: ".chapter-content",
			TitleSelector:   ".chapter-title",
			RemoveSelectors: []string{"script", "style", "iframe", ".ads", ".bot-note"},
		}
	}

	if strings.Contains(hostname, "royalroad.com") {
		return SiteScrapeConfig{
			Domain:          "royalroad.com",
			ContentSelector: ".chapter-inner",
			TitleSelector:   "h1.font-white",
			RemoveSelectors: []string{"script", "style", "iframe", ".ads", ".author-note-portlet"},
		}
	}

	if strings.Contains(hostname, "dxmwx.org") {
		return SiteScrapeConfig{
			Domain:          "dxmwx.org",
			ContentSelector: "#Lab_Contents",
			TitleSelector:   "#ChapterTitle",
			RemoveSelectors: []string{"script", "style", "iframe", ".ads", "p:contains('大熊猫文学')", "p:empty"},
		}
	}

	// Default fallback
	return FallbackConfig()
}
