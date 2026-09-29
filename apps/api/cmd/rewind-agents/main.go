package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"sort"
	"time"

	"github.com/daily-market-brief/api/internal/agents"
	"github.com/daily-market-brief/api/internal/db"
)

// rewind-agents "pisa" (borra) los trades de los agentes desde -from en
// adelante y devuelve cash y posiciones al estado que tenían antes de ese
// día, para volver a correr cmd/simulate sobre el tramo sin duplicar
// operaciones. Es la forma segura de rehacer un periodo ya simulado.
//
// La reconstrucción es por INVERSIÓN: en vez de reproducir la historia desde
// SimulationStart, deshace sobre el estado actual los trades que se borran.
// ExecuteTrade sólo suma y resta cash y cantidades, así que la operación
// inversa es exacta y no depende del orden en que quedaron grabados los
// trades. Esto importa porque el método anterior (replay secuencial) dependía
// del orden y, cuando el historial tiene una venta sin compra previa,
// inventaba posiciones fantasma y bloqueaba la corrida con un error.
//
// Lo que el rewind NO puede recuperar es el error histórico acumulado antes de
// -from: si el historial anterior a esa fecha ya no cuadra (trades borrados sin
// restaurar cash, etc.), esa diferencia se hereda. El dry-run lo reporta.
//
// También borra las filas de simulation_runs y agent_feedback del rango: si
// no, cmd/simulate saltearía los días "ya procesados" y no reprocesaría nada.
//
// Por defecto corre en modo -dry-run=true: solo muestra qué haría, no toca
// nada. Revisá la salida y después corré con -dry-run=false para aplicar.
//
// ejemplos:
//
//	./scripts/rewind-agents-neon.sh -from=2026-05-01
//	./scripts/rewind-agents-neon.sh -from=2026-05-01 -dry-run=false
func main() {
	fromStr := flag.String("from", "", "primer día a borrar y re-simular, YYYY-MM-DD (requerido)")
	dryRun := flag.Bool("dry-run", true, "true: solo muestra qué haría. false: aplica los cambios")
	flag.Parse()

	if *fromStr == "" {
		log.Fatal("uso: go run cmd/rewind-agents/main.go -from=YYYY-MM-DD [-dry-run=false]")
	}
	from, err := time.Parse("2006-01-02", *fromStr)
	if err != nil {
		log.Fatalf("invalid -from: %v", err)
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

	// Mismo lock que cmd/simulate: reescribir el estado mientras corre una
	// simulación es exactamente la corrupción que este comando viene a
	// reparar.
	release, ok, err := d.AcquireSimulationLock(ctx, db.SimulationLockKey)
	if err != nil {
		log.Fatalf("lock: %v", err)
	}
	if !ok {
		log.Fatalf("otra simulación está corriendo contra esta base (pg_try_advisory_lock=%q en la sesión). Terminá esa antes de hacer un rewind.", db.SimulationLockKey)
	}
	defer release()

	if *dryRun {
		fmt.Println("=== DRY RUN: no se va a modificar nada. Corré con -dry-run=false para aplicar. ===")
	}

	blocked := false
	for _, profile := range agents.All {
		pf, err := d.GetPortfolioByRiskProfile(ctx, profile.Name)
		if err != nil {
			log.Fatalf("%s: %v", profile.Name, err)
		}

		allTrades, err := d.TradesByPortfolioRange(ctx, pf.ID, time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC), time.Now().UTC())
		if err != nil {
			log.Fatalf("%s: %v", profile.Name, err)
		}
		openPositions, err := d.PositionsByPortfolio(ctx, pf.ID)
		if err != nil {
			log.Fatalf("%s: %v", profile.Name, err)
		}

		res := rewindState(*pf, openPositions, allTrades, from)

		fmt.Printf("\n=== %s (%s) ===\n", profile.Label, profile.Name)
		fmt.Printf("  trades: %d se mantienen (antes de %s), %d se borran (desde %s en adelante)\n",
			res.KeptTrades, from.Format("2006-01-02"), res.RemovedTrades, from.Format("2006-01-02"))
		fmt.Printf("  cash: $%.2f -> $%.2f\n", float64(pf.CashCents)/100, float64(res.CashCents)/100)
		if res.CashDriftCents != 0 {
			fmt.Printf("  *** el cash guardado no reconcilia con su propio historial: $%.2f de diferencia (%d meses fondeados + trades registrados). El rewind lo invierte tal cual, así que hereda ese error. ***\n",
				float64(res.CashDriftCents)/100, monthsFundedUpTo(*pf))
		}
		if res.FundingRewoundCents != 0 {
			fmt.Printf("  fondeo: se devuelven $%.2f y last_funded_month vuelve a %s (al re-simular se vuelve a fondear)\n",
				float64(res.FundingRewoundCents)/100, res.LastFundedMonth.Format("2006-01-02"))
		}
		for _, w := range res.Warnings {
			fmt.Printf("  *** %s ***\n", w)
		}
		if res.CashCents < 0 {
			fmt.Printf("  *** CASH NEGATIVO — esto no debería pasar nunca. NO apliques (-dry-run=false) hasta entender por qué. ***\n")
			blocked = true
		}
		if len(res.NegativePositions) > 0 {
			fmt.Printf("  *** %d posición(es) quedarían en cantidad negativa — el historial es inconsistente ***\n", len(res.NegativePositions))
			blocked = true
		}
		if !res.HasPositions {
			fmt.Println("  sin posiciones abiertas resultantes")
		}
		for _, p := range res.Positions {
			fmt.Printf("  posicion resultante: %d %s @ avg $%.2f\n", p.Quantity, p.Ticker, float64(p.AvgCostCents)/100)
		}

		if *dryRun {
			continue
		}
		if err := d.RewindPortfolio(ctx, pf.ID, from, res.CashCents, res.Positions, res.LastFundedMonth); err != nil {
			log.Fatalf("%s: rewind falló: %v", profile.Name, err)
		}
		fmt.Println("  OK: aplicado.")
	}

	if *dryRun {
		return
	}
	if blocked {
		log.Fatalf("no se aplicó nada: el estado reconstruido es inválido (revisá los *** arriba)")
	}

	// Fuera de la transacción por cartera: son tablas globales, no dependen
	// del perfil. Sin esto, el re-run se saltearía los días "ya procesados".
	runs, err := d.DeleteSimulationRunsFrom(ctx, from)
	if err != nil {
		log.Fatalf("no se pudo limpiar simulation_runs: %v", err)
	}
	fb, err := d.DeleteFeedbackFrom(ctx, from)
	if err != nil {
		log.Fatalf("no se pudo limpiar agent_feedback: %v", err)
	}
	fmt.Printf("\nOK: %d corrida(s) de simulation_runs y %d feedback(s) borrados desde %s en adelante.\n",
		runs, fb, from.Format("2006-01-02"))
	fmt.Printf("Ahora podés re-correr el tramo: ./scripts/simulate-neon.sh -from=%s -to=YYYY-MM-DD\n", from.Format("2006-01-02"))
}

// rewindResult is the state a portfolio should be restored to.
type rewindResult struct {
	CashCents           int64
	Positions           []db.Position
	LastFundedMonth     *time.Time
	KeptTrades          int
	RemovedTrades       int
	FundingRewoundCents int64
	Warnings            []string
	NegativePositions   []string
	HasPositions        bool
	// CashDriftCents is how far the portfolio's stored cash is from what its
	// own trade history plus funding says it should be. Non-zero means the
	// state was written by something other than ExecuteTrade (a bad rewind, a
	// manual edit, trades deleted without restoring cash) — the rewind
	// faithfully inverts trades, so it inherits that error instead of fixing
	// it, and can't be trusted to be exact.
	CashDriftCents int64
}

// rewindState undoes, on top of the portfolio's CURRENT state, every trade
// executed on or after `from`, plus the fictitious funding granted for the
// calendar months that rewind removes.
//
// Undoing is exact and order-independent: ExecuteTrade does cash_cents +=
// ±qty*price and quantity ± qty, so the inverse is the same operation with
// the opposite sign. Replaying the history instead would depend on the order
// trades happen to be stored in and would silently invent positions whenever
// the log is missing an earlier buy (which it is, for March 2026).
//
// avg_cost is display-only — position sizing uses prices and cash, never the
// average cost. It's carried over from the current position when there is one,
// and otherwise taken from the weighted average of the kept buys, since a
// position that was closed and reopened inside the rewound range has no cost
// basis left to carry over.
func rewindState(pf db.Portfolio, positions []db.Position, trades []db.Trade, from time.Time) rewindResult {
	res := rewindResult{LastFundedMonth: pf.LastFundedMonth}

	// Positions to undo into: start from what the portfolio holds now, then
	// walk the removed trades backwards.
	qty := map[string]int64{}
	avg := map[string]int64{}
	for _, p := range positions {
		qty[p.Ticker] += p.Quantity
		avg[p.Ticker] = p.AvgCostCents
	}
	// Fallback cost basis for tickers with no open position today.
	keptBuyQty := map[string]int64{}
	keptBuyCost := map[string]int64{}
	allFlow := int64(0)

	for _, t := range trades {
		amount := t.Quantity * t.PriceCents
		if t.Side == "buy" {
			allFlow -= amount
		} else {
			allFlow += amount
		}
		if t.ExecutedAt.Before(from) {
			res.KeptTrades++
			if t.Side == "buy" {
				keptBuyQty[t.Ticker] += t.Quantity
				keptBuyCost[t.Ticker] += amount
			}
			continue
		}
		res.RemovedTrades++
		if t.Side == "buy" {
			res.CashCents += amount
			qty[t.Ticker] -= t.Quantity
		} else {
			res.CashCents -= amount
			qty[t.Ticker] += t.Quantity
		}
	}

	// Months already funded (SimulationStart through last_funded_month) and
	// what the stored cash should therefore be.
	monthsFunded := int64(monthsFundedUpTo(pf))
	res.CashDriftCents = pf.CashCents - (monthsFunded*pf.MonthlyAllowanceCents + allFlow)

	// Undo the monthly allowance for the months this rewind removes, so the
	// re-run funds them again exactly once (EnsureMonthlyFunding keys off
	// last_funded_month). A mid-month `from` still rolls the whole calendar
	// month back — re-processing any day of it re-applies the funding.
	if pf.LastFundedMonth != nil {
		cutoffMonth := monthStart(from)
		if !pf.LastFundedMonth.Before(cutoffMonth) {
			months := 0
			for m := cutoffMonth; !m.After(*pf.LastFundedMonth); m = m.AddDate(0, 1, 0) {
				months++
			}
			res.FundingRewoundCents = int64(months) * pf.MonthlyAllowanceCents
			previousMonth := cutoffMonth.AddDate(0, -1, 0)
			res.LastFundedMonth = &previousMonth
		}
	}

	res.CashCents = pf.CashCents + res.CashCents - res.FundingRewoundCents

	tickers := make([]string, 0, len(qty))
	for t := range qty {
		tickers = append(tickers, t)
	}
	sort.Strings(tickers)
	for _, ticker := range tickers {
		q := qty[ticker]
		switch {
		case q < 0:
			res.NegativePositions = append(res.NegativePositions, fmt.Sprintf("%s quedaría en %d (el historial de compras no alcanza)", ticker, q))
		case q > 0:
			cost := avg[ticker]
			if cost == 0 && keptBuyQty[ticker] > 0 {
				cost = keptBuyCost[ticker] / keptBuyQty[ticker]
			}
			res.Positions = append(res.Positions, db.Position{Ticker: ticker, Quantity: q, AvgCostCents: cost})
			res.HasPositions = true
		}
	}

	return res
}

func monthStart(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
}

func monthsFundedUpTo(pf db.Portfolio) int {
	if pf.LastFundedMonth == nil {
		return 0
	}
	n := 0
	for m := monthStart(agents.SimulationStart); !m.After(monthStart(*pf.LastFundedMonth)); m = m.AddDate(0, 1, 0) {
		n++
	}
	return n
}
