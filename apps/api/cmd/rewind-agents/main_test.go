package main

import (
	"testing"
	"time"

	"github.com/daily-market-brief/api/internal/db"
	"github.com/google/uuid"
)

func day(s string) time.Time {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return t
}

func month(s string) *time.Time {
	t := day(s)
	return &t
}

func trade(d string, ticker, side string, qty, priceCents int64) db.Trade {
	return db.Trade{
		ID:         uuid.New(),
		Ticker:     ticker,
		Side:       side,
		Quantity:   qty,
		PriceCents: priceCents,
		ExecutedAt: day(d),
	}
}

func portfolio(cashCents, allowanceCents int64, lastFunded *time.Time) db.Portfolio {
	return db.Portfolio{
		CashCents:             cashCents,
		MonthlyAllowanceCents: allowanceCents,
		LastFundedMonth:       lastFunded,
	}
}

func pos(ticker string, qty, avgCents int64) db.Position {
	return db.Position{Ticker: ticker, Quantity: qty, AvgCostCents: avgCents}
}

func qtyOf(res rewindResult, ticker string) int64 {
	for _, p := range res.Positions {
		if p.Ticker == ticker {
			return p.Quantity
		}
	}
	return 0
}

func TestRewindUndoesTradesExactly(t *testing.T) {
	// Estado actual: 10 SPY y 5 TLT, $1000 de cash.
	pf := portfolio(100_000, 500_000, month("2026-05-01"))
	positions := []db.Position{pos("SPY", 10, 60000), pos("TLT", 5, 8000)}

	// Mayo compró 3 SPY a $610 y vendió 2 TLT a $8100.
	trades := []db.Trade{
		trade("2026-04-10", "QQQ", "buy", 2, 70000), // antes del corte: se mantiene
		trade("2026-05-02", "SPY", "buy", 3, 61000),
		trade("2026-05-03", "TLT", "sell", 2, 8100),
	}

	res := rewindState(pf, positions, trades, day("2026-05-01"))

	if res.KeptTrades != 1 || res.RemovedTrades != 2 {
		t.Fatalf("kept/removed = %d/%d, want 1/2", res.KeptTrades, res.RemovedTrades)
	}
	// Deshacer una compra devuelve la plata, deshacer una venta la saca:
	// 1000.00 + (3 * 610.00) - (2 * 81.00) = $2.668.00, y menos el allowance
	// de mayo que el rewind también deshace.
	wantCash := int64(100_000 + 3*61_000 - 2*8100 - 500_000)
	if res.CashCents != wantCash {
		t.Errorf("cash = %d, want %d", res.CashCents, wantCash)
	}
	if got := qtyOf(res, "SPY"); got != 7 {
		t.Errorf("SPY = %d, want 7 (10 - 3)", got)
	}
	if got := qtyOf(res, "TLT"); got != 7 {
		t.Errorf("TLT = %d, want 7 (5 + 2)", got)
	}
	if got := qtyOf(res, "QQQ"); got != 0 {
		t.Errorf("QQQ = %d, want 0 (posición del período anterior no se toca)", got)
	}
	if res.FundingRewoundCents != 500_000 {
		t.Errorf("funding rewind = %d, want 500000", res.FundingRewoundCents)
	}
	if res.LastFundedMonth == nil || res.LastFundedMonth.Format("2006-01-02") != "2026-04-01" {
		t.Errorf("lastFundedMonth = %v, want 2026-04-01", res.LastFundedMonth)
	}
}

// Un trade del período anterior no puede afectar el resultado: el corte es
// por fecha, no por posición en la lista.
func TestRewindIgnoresOrderOfTrades(t *testing.T) {
	pf := portfolio(500_000, 500_000, month("2026-05-01"))
	positions := []db.Position{pos("XLE", 20, 6000)}
	forward := []db.Trade{
		trade("2026-05-04", "XLE", "buy", 5, 6100),
		trade("2026-05-05", "XLE", "sell", 8, 6200),
	}
	reverse := []db.Trade{forward[1], forward[0]}

	a := rewindState(pf, positions, forward, day("2026-05-01"))
	b := rewindState(pf, positions, reverse, day("2026-05-01"))

	if a.CashCents != b.CashCents {
		t.Errorf("cash depende del orden: %d vs %d", a.CashCents, b.CashCents)
	}
	if qtyOf(a, "XLE") != qtyOf(b, "XLE") {
		t.Errorf("qty depende del orden: %d vs %d", qtyOf(a, "XLE"), qtyOf(b, "XLE"))
	}
	if qtyOf(a, "XLE") != 23 { // 20 + 8 - 5
		t.Errorf("XLE = %d, want 23", qtyOf(a, "XLE"))
	}
}

// Un historial incompleto (el período dice "compré 5" pero la cartera hoy
// solo tiene 2 y no hay ventas registradas) tiene que quedar reportado, no
// producir una posición negativa silenciosa.
func TestRewindReportsInconsistentHistory(t *testing.T) {
	pf := portfolio(100_000, 500_000, month("2026-04-01"))
	positions := []db.Position{pos("TLT", 2, 8400)}
	trades := []db.Trade{trade("2026-05-02", "TLT", "buy", 5, 8500)}

	res := rewindState(pf, positions, trades, day("2026-05-01"))

	if len(res.NegativePositions) != 1 {
		t.Fatalf("NegativePositions = %v, want 1 entry", res.NegativePositions)
	}
	if got := qtyOf(res, "TLT"); got != 0 {
		t.Errorf("TLT = %d, want 0 (no se escribe una posición negativa)", got)
	}
	// Mayo nunca se fondeó, así que el allowance no se toca.
	if res.FundingRewoundCents != 0 {
		t.Errorf("funding rewind = %d, want 0", res.FundingRewoundCents)
	}
	if res.LastFundedMonth == nil || res.LastFundedMonth.Format("2006-01-02") != "2026-04-01" {
		t.Errorf("lastFundedMonth = %v, want 2026-04-01 (sin cambios)", res.LastFundedMonth)
	}
}

// El caso real que rompía el rewind: una venta sin compra previa. Deshacerla
// agranda la posición (no la achica), así que la inversión no inventa la
// posición fantasma que sí inventaba el replay secuencial.
func TestRewindSellWithoutRecordedBuy(t *testing.T) {
	pf := portfolio(100_000, 500_000, month("2026-05-01"))
	positions := []db.Position{pos("TLT", 9, 8400)}
	trades := []db.Trade{
		trade("2026-03-13", "TLT", "sell", 17, 8654), // sin compra previa en el log
		trade("2026-03-16", "TLT", "buy", 17, 8721),
	}

	res := rewindState(pf, positions, trades, day("2026-05-01"))

	if len(res.NegativePositions) != 0 {
		t.Errorf("NegativePositions = %v, want ninguna", res.NegativePositions)
	}
	if got := qtyOf(res, "TLT"); got != 9 {
		t.Errorf("TLT = %d, want 9 (la venta huérfana queda fuera del corte)", got)
	}
}

// Re-simular un mes a mitad de camino no puede foundationar dos veces.
func TestRewindFundingPerMonth(t *testing.T) {
	cases := []struct {
		name       string
		lastFunded *time.Time
		from       string
		wantRefund int64
		wantFunded string
	}{
		{"mayo completo", month("2026-05-01"), "2026-05-01", 500_000, "2026-04-01"},
		{"mayo a mitad", month("2026-05-01"), "2026-05-15", 500_000, "2026-04-01"},
		{"marzo y abril", month("2026-04-01"), "2026-03-01", 1_000_000, "2026-02-01"},
		{"anterior al funding", month("2026-03-01"), "2026-03-01", 500_000, "2026-02-01"},
		{"mes sin funding", month("2026-03-01"), "2026-04-01", 0, "2026-03-01"},
		{"sin funding nunca", nil, "2026-05-01", 0, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := rewindState(portfolio(0, 500_000, tc.lastFunded), nil, nil, day(tc.from))
			if res.FundingRewoundCents != tc.wantRefund {
				t.Errorf("funding rewind = %d, want %d", res.FundingRewoundCents, tc.wantRefund)
			}
			if tc.wantFunded == "" {
				if res.LastFundedMonth != nil {
					t.Errorf("lastFundedMonth = %v, want nil", res.LastFundedMonth)
				}
				return
			}
			if res.LastFundedMonth == nil || res.LastFundedMonth.Format("2006-01-02") != tc.wantFunded {
				t.Errorf("lastFundedMonth = %v, want %s", res.LastFundedMonth, tc.wantFunded)
			}
		})
	}
}

func TestRewindWithoutTradesIsNoop(t *testing.T) {
	pf := portfolio(250_000, 500_000, month("2026-03-01"))
	positions := []db.Position{pos("SPY", 3, 70000)}

	res := rewindState(pf, positions, []db.Trade{trade("2026-03-10", "QQQ", "buy", 1, 69000)}, day("2026-05-01"))

	if res.RemovedTrades != 0 {
		t.Errorf("RemovedTrades = %d, want 0", res.RemovedTrades)
	}
	if res.CashCents != 250_000 {
		t.Errorf("cash = %d, want 250000 (sin cambios)", res.CashCents)
	}
	if qtyOf(res, "SPY") != 3 {
		t.Errorf("SPY = %d, want 3 (sin cambios)", qtyOf(res, "SPY"))
	}
}
