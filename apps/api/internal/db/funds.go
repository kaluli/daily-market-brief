package db

import (
	"context"
	"time"

	"github.com/daily-market-brief/api/internal/funds"
)

// MigrationFundMonths stores one row per fund and month. close and low are
// adjusted for dividends, so past rows change a little with each payment:
// writers replace a fund's whole history, never just the last month.
const MigrationFundMonths = `
CREATE TABLE IF NOT EXISTS fund_months (
    ticker TEXT NOT NULL,
    month DATE NOT NULL,
    day DATE NOT NULL,
    close NUMERIC(14,6) NOT NULL,
    low NUMERIC(14,6) NOT NULL,
    close_eur NUMERIC(14,6) NOT NULL,
    low_eur NUMERIC(14,6) NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (ticker, month)
);
`

// ReplaceFundMonths swaps a fund's stored history for months, atomically.
func (db *DB) ReplaceFundMonths(ctx context.Context, ticker string, months []funds.Month) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM fund_months WHERE ticker = $1`, ticker); err != nil {
		return err
	}
	for _, m := range months {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO fund_months (ticker, month, day, close, low, close_eur, low_eur)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
		`, ticker, m.Month.Format("2006-01-02"), m.Day.Format("2006-01-02"), m.Close, m.Low, m.CloseEUR, m.LowEUR); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// FundMonths returns every stored month per ticker, oldest first, and when
// the data was last refreshed.
func (db *DB) FundMonths(ctx context.Context) (map[string][]funds.Month, time.Time, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT ticker, month, day, close, low, close_eur, low_eur, updated_at FROM fund_months ORDER BY ticker, month
	`)
	if err != nil {
		return nil, time.Time{}, err
	}
	defer rows.Close()
	out := map[string][]funds.Month{}
	var updated time.Time
	for rows.Next() {
		var ticker string
		var m funds.Month
		var at time.Time
		if err := rows.Scan(&ticker, &m.Month, &m.Day, &m.Close, &m.Low, &m.CloseEUR, &m.LowEUR, &at); err != nil {
			return nil, time.Time{}, err
		}
		out[ticker] = append(out[ticker], m)
		if at.After(updated) {
			updated = at
		}
	}
	return out, updated, rows.Err()
}
