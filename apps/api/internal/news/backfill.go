package news

import (
	"context"
	"fmt"
	"time"

	"github.com/daily-market-brief/api/internal/config"
	"github.com/daily-market-brief/api/internal/db"
)

// gdeltPause respects GDELT's limit of one request every 5 seconds.
const gdeltPause = 6 * time.Second

// Backfill recovers one past UTC day the daily ingest missed: it pulls the
// day's articles from GDELT (in 4 slices of 6 h, to stay under GDELT's
// 250-article cap) and stores them with the same dedupe and impact scoring
// as Harvest. URLs already in news_items are skipped, so it is safe to re-run.
func Backfill(ctx context.Context, database *db.DB, configDir string, day time.Time) (int, error) {
	sourcesCfg, err := config.LoadNewsSources(configDir)
	if err != nil {
		return 0, err
	}
	weightsCfg, err := config.LoadRankingWeights(configDir)
	if err != nil {
		return 0, err
	}
	start := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
	var all []RawItem
	for i := 0; i < 4; i++ {
		if i > 0 {
			select {
			case <-ctx.Done():
				return 0, ctx.Err()
			case <-time.After(gdeltPause):
			}
		}
		from := start.Add(time.Duration(i) * 6 * time.Hour)
		items, err := fetchGDELTRetry(ctx, from, from.Add(6*time.Hour-time.Second))
		if err != nil {
			return 0, fmt.Errorf("%s %02d h: %w", start.Format("2006-01-02"), from.Hour(), err)
		}
		all = append(all, items...)
	}
	// Keep only items whose timestamp falls on the requested UTC day.
	kept := all[:0]
	for _, it := range all {
		if it.PublishedAt.UTC().Format("2006-01-02") == start.Format("2006-01-02") {
			kept = append(kept, it)
		}
	}
	return persist(ctx, database, sourcesCfg, weightsCfg, kept)
}

// fetchGDELTRetry retries when GDELT answers with its rate-limit text
// instead of JSON, waiting a little longer each time.
func fetchGDELTRetry(ctx context.Context, from, to time.Time) ([]RawItem, error) {
	var lastErr error
	for attempt := 1; attempt <= 6; attempt++ {
		items, err := FetchGDELTRange(ctx, from, to)
		if err == nil {
			return items, nil
		}
		lastErr = err
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Duration(attempt) * 10 * time.Second):
		}
	}
	return nil, lastErr
}
