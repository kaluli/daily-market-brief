package news

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// GDELT DOC 2.0 API: free, no key, and (unlike the RSS feeds) it can search a
// past date range — up to ~3 months back. Used only by cmd/backfill to
// recover days the daily ingest missed.
var gdeltDocAPI = "https://api.gdeltproject.org/api/v2/doc/doc"

// Domains of the same outlets the daily RSS ingest uses, mapped to the source
// names in news_sources.json so ranking weights apply the same way.
var gdeltDomains = map[string]string{
	"bloomberg.com": "Bloomberg Markets",
	"cnbc.com":      "CNBC",
	"ft.com":        "Financial Times",
	"wsj.com":       "Wall Street Journal",
	"reuters.com":   "Reuters",
}

func gdeltQuery() string {
	parts := make([]string, 0, len(gdeltDomains))
	for d := range gdeltDomains {
		parts = append(parts, "domainis:"+d)
	}
	return "(" + strings.Join(parts, " OR ") + ") sourcelang:english"
}

// FetchGDELTRange returns English articles from the known outlets seen by
// GDELT between start and end (UTC). GDELT caps one call at 250 articles.
func FetchGDELTRange(ctx context.Context, start, end time.Time) ([]RawItem, error) {
	q := url.Values{}
	q.Set("query", gdeltQuery())
	q.Set("mode", "artlist")
	q.Set("format", "json")
	q.Set("maxrecords", "250")
	q.Set("sort", "datedesc")
	q.Set("startdatetime", start.UTC().Format("20060102150405"))
	q.Set("enddatetime", end.UTC().Format("20060102150405"))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, gdeltDocAPI+"?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; MarketBrief/1.0; +https://github.com/daily-market-brief)")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("gdelt status %d", resp.StatusCode)
	}
	var out struct {
		Articles []struct {
			URL      string `json:"url"`
			Title    string `json:"title"`
			SeenDate string `json:"seendate"` // 20261210T143000Z
			Domain   string `json:"domain"`
		} `json:"articles"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		// GDELT answers plain text (not JSON) for rate limits or bad queries.
		return nil, fmt.Errorf("gdelt: unexpected response: %w", err)
	}
	items := make([]RawItem, 0, len(out.Articles))
	for _, a := range out.Articles {
		if a.URL == "" || strings.TrimSpace(a.Title) == "" {
			continue
		}
		t, err := time.Parse("20060102T150405Z", a.SeenDate)
		if err != nil {
			continue
		}
		src := gdeltDomains[strings.TrimPrefix(strings.ToLower(a.Domain), "www.")]
		if src == "" {
			continue
		}
		items = append(items, RawItem{
			Title:       strings.TrimSpace(a.Title),
			URL:         a.URL,
			Source:      src,
			PublishedAt: t,
			Raw:         map[string]interface{}{"backfill": "gdelt", "domain": a.Domain},
		})
	}
	return items, nil
}
