package news

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/daily-market-brief/api/internal/config"
	"github.com/daily-market-brief/api/internal/db"
)

// GDELT throttles hard (HTTP 429) when it sees several requests in a row,
// even 6 s apart. So Backfill makes a single request per day and backs off
// for minutes, not seconds, when GDELT says no. cmd/backfill also pauses
// between days (DayPause).
const DayPause = 30 * time.Second

var gdeltBackoff = []time.Duration{time.Minute, 2 * time.Minute, 4 * time.Minute}

// Backfill recovers one past UTC day the daily ingest missed: it pulls the
// day's articles from GDELT in one request (GDELT returns at most 250) and
// stores them with the same dedupe and impact scoring as Harvest. URLs already
// in news_items are skipped, so it is safe to re-run.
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
	all, err := fetchGDELTRetry(ctx, start, start.Add(24*time.Hour-time.Second))
	if err != nil {
		return 0, fmt.Errorf("%s: %w", start.Format("2006-01-02"), err)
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

// fetchGDELTRetry retries when GDELT refuses (429 or its rate-limit text),
// waiting 1, 2 and then 4 minutes.
func fetchGDELTRetry(ctx context.Context, from, to time.Time) ([]RawItem, error) {
	items, err := FetchGDELTRange(ctx, from, to)
	for _, wait := range gdeltBackoff {
		if err == nil {
			return items, nil
		}
		log.Printf("gdelt: %v; retrying in %s", err, wait)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(wait):
		}
		items, err = FetchGDELTRange(ctx, from, to)
	}
	return items, err
}
