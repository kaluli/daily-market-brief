// Command backfill recovers days the daily ingest missed (for example when
// GitHub paused the scheduled workflow). For each UTC day in [from, to] it
// fetches that day's news from GDELT, stores it like `ingest` does, and then
// regenerates the day's summary like `summarize` does.
//
//	go run cmd/backfill/main.go -from=2026-12-06 -to=2026-12-19
//
// GDELT only searches about 3 months back. Re-running a range is safe:
// existing URLs are skipped and the summary is overwritten.
package main

import (
	"context"
	"flag"
	"log"
	"os"
	"time"

	"github.com/daily-market-brief/api/internal/config"
	"github.com/daily-market-brief/api/internal/db"
	"github.com/daily-market-brief/api/internal/news"
	"github.com/daily-market-brief/api/internal/summarizer"
)

func main() {
	fromStr := flag.String("from", "", "first day YYYY-MM-DD (UTC)")
	toStr := flag.String("to", "", "last day YYYY-MM-DD (UTC), defaults to -from")
	flag.Parse()
	from, err := time.Parse("2006-01-02", *fromStr)
	if err != nil {
		log.Fatalf("invalid -from: %v", err)
	}
	to := from
	if *toStr != "" {
		if to, err = time.Parse("2006-01-02", *toStr); err != nil {
			log.Fatalf("invalid -to: %v", err)
		}
	}
	if to.Before(from) {
		log.Fatalf("-to is before -from")
	}
	if time.Since(from) > 90*24*time.Hour {
		log.Printf("warning: %s is more than ~3 months ago; GDELT may return nothing", from.Format("2006-01-02"))
	}

	configDir := config.FindConfigDir()
	if configDir == "" {
		configDir = os.Getenv("CONFIG_DIR")
	}
	if configDir == "" {
		configDir = "config"
	}
	summariesPath := os.Getenv("SUMMARIES_PATH")
	if summariesPath == "" {
		summariesPath = "./summaries"
	}
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		databaseURL = "postgres://marketbrief:marketbrief_secret@localhost:5432/marketbrief?sslmode=disable"
	}
	d, err := db.New(databaseURL)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer d.Close()
	ctx := context.Background()

	failed := 0
	for day := from; !day.After(to); day = day.AddDate(0, 0, 1) {
		if !day.Equal(from) {
			time.Sleep(news.DayPause) // GDELT throttles bursts of requests
		}
		label := day.Format("2006-01-02")
		n, err := news.Backfill(ctx, d, configDir, day)
		if err != nil {
			log.Printf("%s: backfill error: %v", label, err)
			failed++
			continue
		}
		items, err := d.NewsItemsByDay(ctx, day)
		if err != nil {
			log.Printf("%s: news by day: %v", label, err)
			failed++
			continue
		}
		if len(items) == 0 {
			log.Printf("%s: 0 news items, no summary written", label)
			continue
		}
		res, err := summarizer.NewExtractive().Summarize(ctx, day, items)
		if err != nil {
			log.Printf("%s: summarize: %v", label, err)
			failed++
			continue
		}
		textPath, sha, err := summarizer.WriteResult(summariesPath, day, res)
		if err != nil {
			log.Printf("%s: write result: %v", label, err)
			failed++
			continue
		}
		if err := d.InsertDailySummary(ctx, summarizer.ToDailySummary(day, res, textPath, sha)); err != nil {
			log.Printf("%s: insert summary: %v", label, err)
			failed++
			continue
		}
		log.Printf("%s: %d new items, summary over %d items", label, n, res.ItemsAnalyzed)
	}
	if failed > 0 {
		log.Fatalf("backfill finished with %d failed day(s); re-run the same range to retry them", failed)
	}
	log.Printf("backfill ok")
}
