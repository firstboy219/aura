package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// SearXNG is a web.search provider backed by a self-hosted SearXNG instance (ADR-0087): one metasearch API that queries several
// engines (Google, Bing, DuckDuckGo, Brave, Wikipedia, …) and merges their results, instead of scraping one engine's HTML.
//
// The endpoint is fixed by the operator's configuration (tools.web.search.searxng_url), never by the model: the model supplies only
// the query text, so this client may reach the private address of the SearXNG container without opening an SSRF path. The result
// URLs it returns are still fetched through web.fetch and its Guard.
type SearXNG struct {
	base    string
	client  *http.Client
	engines string
}

// NewSearXNG validates base (http or https, no query, no credentials) and returns the provider.
func NewSearXNG(base string, engines []string) (*SearXNG, error) {
	u, err := url.Parse(strings.TrimRight(base, "/"))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.RawQuery != "" {
		return nil, fmt.Errorf("%w: searxng_url must be http(s)://host[:port][/path] without credentials or query", ErrSearch)
	}
	return &SearXNG{base: u.String(), engines: strings.Join(engines, ","), client: &http.Client{Timeout: 12 * time.Second,
		Transport:     &http.Transport{Proxy: nil},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

func (s *SearXNG) Name() string { return "searxng" }

// ParseSearXNG turns a SearXNG /search?format=json answer into at most n results: http(s) URLs only, one per page, best first.
func ParseSearXNG(body []byte, n int) ([]SearchResult, error) {
	var out struct {
		Results []struct {
			Title   string  `json:"title"`
			URL     string  `json:"url"`
			Content string  `json:"content"`
			Score   float64 `json:"score"`
		} `json:"results"`
		Answers []any `json:"answers"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("%w: searxng: %v", ErrSearch, err)
	}
	seen := map[string]bool{}
	var res []SearchResult
	for _, r := range out.Results {
		if len(res) >= n {
			break
		}
		u, err := url.Parse(r.URL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			continue
		}
		k := pageKey(r.URL)
		if seen[k] {
			continue
		}
		seen[k] = true
		res = append(res, SearchResult{Title: oneLineText(cleanSnippet(r.Title), 200), URL: r.URL, Snippet: oneLineText(cleanSnippet(r.Content), 400)})
	}
	return res, nil
}

func (s *SearXNG) Search(ctx context.Context, query string, n int) ([]SearchResult, error) {
	q := url.Values{"q": {query}, "format": {"json"}, "safesearch": {"1"}}
	if s.engines != "" {
		q.Set("engines", s.engines)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.base+"/search?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", userAgent)
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: searxng: %v", ErrSearch, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("%w: searxng returned HTTP %d", ErrSearch, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, fmt.Errorf("%w: searxng: %v", ErrSearch, err)
	}
	return ParseSearXNG(body, n)
}
