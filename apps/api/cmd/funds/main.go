// funds downloads the price history of every fund in the catalog and stores
// it month by month. It is safe to run as often as wanted.
package main

import (
	"context"
	"flag"
	"log"
	"os"
	"time"

	"github.com/daily-market-brief/api/internal/db"
	"github.com/daily-market-brief/api/internal/funds"
)

func main() {
	// February is the starting point: March's return is measured from its last close.
	fromStr := flag.String("from", "2026-02-01", "primer día YYYY-MM-DD; el primer mes solo sirve de punto de partida")
	flag.Parse()
	from, err := time.Parse("2006-01-02", *fromStr)
	if err != nil {
		log.Fatalf("-from: %v", err)
	}
	database, err := db.New(os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer database.Close()
	ctx := context.Background()
	if _, err := database.ExecContext(ctx, db.MigrationFundMonths); err != nil {
		log.Fatalf("tabla fund_months: %v", err)
	}

	// The euro market opens on days Wall Street does not, but not the other way
	// round; a few extra days guarantee a rate for the first close.
	fx, err := funds.FetchDaily(ctx, funds.FXTicker, from.AddDate(0, 0, -7))
	if err != nil {
		log.Fatalf("%s: %v", funds.FXTicker, err)
	}
	failed := 0
	for _, f := range funds.Catalog {
		t := f.Ticker
		closes, err := funds.FetchDaily(ctx, t, from)
		var months []funds.Month
		if err == nil {
			months, err = funds.ByMonth(closes, fx)
		}
		if err == nil {
			if err = database.ReplaceFundMonths(ctx, t, months); err == nil {
				last := months[len(months)-1]
				log.Printf("%s: %d meses, último cierre %s", t, len(months), last.Day.Format("2006-01-02"))
			}
		}
		if err != nil {
			failed++
			log.Printf("%s: %v (queda lo que ya estaba guardado)", t, err)
		}
		time.Sleep(time.Second) // stay well below Yahoo's rate limit
	}
	if failed > 0 {
		log.Fatalf("%d de %d no se pudieron actualizar", failed, len(funds.Catalog))
	}
}
