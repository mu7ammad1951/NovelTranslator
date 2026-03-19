package scraper

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/cenkalti/backoff/v4"
	"golang.org/x/net/html/charset"
)

// Scraper represents the HTTP scraping client with its own dynamic rate limiter.
type Scraper struct {
	client  *http.Client
	limiter *DynamicRateLimiter
	logger  *slog.Logger
}

// NewScraper creates a new Scraper with a default HTTP timeout of 15 seconds.
func NewScraper(limiter *DynamicRateLimiter, logger *slog.Logger) *Scraper {
	if logger == nil {
		logger = slog.Default()
	}
	return &Scraper{
		client: &http.Client{
			Timeout: 15 * time.Second,
		},
		limiter: limiter,
		logger:  logger,
	}
}

// FetchHTML retrieves the text payload from the provided URL. It honors the dynamic
// rate limiter and uses exponential backoff to handle HTTP 429 and 5xx errors.
func (s *Scraper) FetchHTML(ctx context.Context, url string) (string, error) {
	var bodyBytes []byte

	operation := func() error {
		// Enforce rate limits before creating the HTTP request
		if err := s.limiter.Wait(ctx); err != nil {
			return backoff.Permanent(fmt.Errorf("rate limiter wait failed: %w", err))
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return backoff.Permanent(fmt.Errorf("failed to create request: %w", err))
		}

		// Realistic headers to avoid basic bot-blocking
		req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")
		req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,*/*;q=0.8")
		req.Header.Set("Accept-Language", "en-US,en;q=0.9,zh-CN;q=0.8,zh;q=0.7")

		resp, err := s.client.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return backoff.Permanent(fmt.Errorf("request canceled: %w", ctx.Err()))
			}
			s.logger.Warn("HTTP request failed, returning error to retry", "url", url, "error", err)
			return fmt.Errorf("http request failed: %w", err)
		}
		defer resp.Body.Close()

		// Handle retries for rate limits and server errors
		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
			s.logger.Warn("Received retryable status code", "url", url, "status", resp.StatusCode)
			return fmt.Errorf("retryable status code: %d", resp.StatusCode)
		}

		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return backoff.Permanent(fmt.Errorf("unexpected status code: %d", resp.StatusCode))
		}

		contentType := resp.Header.Get("Content-Type")
		decodedReader, err := charset.NewReader(resp.Body, contentType)
		if err != nil {
			// If charset detection fails on setup, just try to read raw body
			s.logger.Warn("Failed to determine charset, falling back to raw body", "url", url, "error", err)
			decodedReader = resp.Body
		}

		bodyBytes, err = io.ReadAll(decodedReader)
		if err != nil {
			s.logger.Warn("Failed to read response body, retrying", "url", url, "error", err)
			return fmt.Errorf("failed to read response body: %w", err)
		}

		return nil
	}

	expBackoff := backoff.NewExponentialBackOff()
	expBackoff.InitialInterval = 500 * time.Millisecond
	expBackoff.MaxElapsedTime = 2 * time.Minute // Stop retrying after 2 minutes

	err := backoff.Retry(operation, backoff.WithContext(expBackoff, ctx))
	if err != nil {
		return "", fmt.Errorf("failed to fetch URL %s after retries: %w", url, err)
	}

	return string(bodyBytes), nil
}

// ExtractChapterText parses the raw HTML, applies the SiteScrapeConfig rules, and returns the parsed chapter title and cleaned text payload.
func (s *Scraper) ExtractChapterText(htmlBody string, config SiteScrapeConfig) (string, string, error) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(htmlBody))
	if err != nil {
		return "", "", fmt.Errorf("failed to parse HTML: %w", err)
	}

	var title string
	if config.TitleSelector != "" {
		titleNode := doc.Find(config.TitleSelector)
		if titleNode.Length() > 0 {
			title = strings.TrimSpace(titleNode.First().Text())
		}
	}

	if config.ContentSelector == "" {
		return "", "", fmt.Errorf("ContentSelector is required in SiteScrapeConfig")
	}

	contentDiv := doc.Find(config.ContentSelector)
	if contentDiv.Length() == 0 {
		return title, "", fmt.Errorf("could not find content container using selector: %s", config.ContentSelector)
	}

	// Clean up unwanted tags or elements dictated by config.RemoveSelectors
	for _, selector := range config.RemoveSelectors {
		contentDiv.Find(selector).Remove()
	}

	// Convert <br> tags to a safe placeholder so goquery's Text() doesn't swallow adjacent text
	contentDiv.Find("br").ReplaceWithHtml("|||BREAK|||")
	
	// Prepend/append newlines to <p> tags just in case
	contentDiv.Find("p").Each(func(_ int, sel *goquery.Selection) {
		sel.BeforeHtml("\n")
		sel.AfterHtml("\n")
	})

	rawText := contentDiv.Text()
	rawText = strings.ReplaceAll(rawText, "|||BREAK|||", "\n")

	// Split lines, trim whitespace, and preserve paragraph boundaries (double newlines)
	var paragraphs []string
	lines := strings.Split(rawText, "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line != "" {
			paragraphs = append(paragraphs, line)
		}
	}

	return title, strings.Join(paragraphs, "\n\n"), nil
}

// ScrapedChapter represents a single chapter link extracted from a novel's Table of Contents.
type ScrapedChapter struct {
	Title         string
	URL           string
	ChapterNumber float64
}

// FetchTOC retrieves the Table of Contents HTML from tocURL, parses it using goquery,
// and extracts all chapter links matching linkSelector. Relative URLs are resolved against tocURL.
func (s *Scraper) FetchTOC(ctx context.Context, tocURL string, linkSelector string) ([]ScrapedChapter, error) {
	htmlBody, err := s.FetchHTML(ctx, tocURL)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch TOC HTML: %w", err)
	}

	doc, err := goquery.NewDocumentFromReader(strings.NewReader(htmlBody))
	if err != nil {
		return nil, fmt.Errorf("failed to parse TOC HTML: %w", err)
	}

	baseURL, err := url.Parse(tocURL)
	if err != nil {
		return nil, fmt.Errorf("invalid TOC URL: %w", err)
	}

	var chapters []ScrapedChapter
	doc.Find(linkSelector).Each(func(i int, sel *goquery.Selection) {
		title := strings.TrimSpace(sel.Text())
		href, exists := sel.Attr("href")
		if !exists || href == "" {
			return // Skip links without href
		}

		hrefURL, err := url.Parse(href)
		if err != nil {
			s.logger.Warn("Failed to parse chapter href", "href", href, "error", err)
			return
		}

		absoluteURL := baseURL.ResolveReference(hrefURL).String()

		chapters = append(chapters, ScrapedChapter{
			Title:         title,
			URL:           absoluteURL,
			ChapterNumber: float64(i + 1), // 1-based index
		})
	})

	return chapters, nil
}
