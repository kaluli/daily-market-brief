// Package dryrun replays both investor agents over real news and prices with
// one fictitious deposit in euros. It keeps everything in memory: it never
// writes to the database the web reads.
//
// The rule that makes the result meaningful: what is filled on a session was
// decided using only news and closes from before that session.
package dryrun

import (
	"fmt"
	"math"
	"time"
)

const (
	benchmarkTicker = "SPY"
	fxTicker        = "EURUSD" // dollars per euro
)

// Config describes one run.
type Config struct {
	From, To  string  // YYYY-MM-DD, inclusive
	Euros     float64 // single deposit per agent
	CostRate  float64 // commission + spread per trade, e.g. 0.001
	FixedFX   float64 // dollars per euro when there is no EURUSD series; 0 = require it
	NoReviews bool    // run without the moderator, to measure whether it helps
}

// AgentResult is one agent's outcome.
type AgentResult struct {
	Name         string               `json:"name"`
	Label        string               `json:"label"`
	ValueEUR     float64              `json:"value_eur"`
	ReturnPct    float64              `json:"return_pct"`     // in euros
	ReturnUSDPct float64              `json:"return_usd_pct"` // without the currency effect
	MaxDrawdown  float64              `json:"max_drawdown_pct"`
	CostsUSD     float64              `json:"costs_usd"`
	CashUSD      float64              `json:"cash_usd"`
	Positions    map[string]*Position `json:"positions"`
	Trades       []Trade              `json:"trades"`
	Reviews      []Review             `json:"reviews"`
	Next         []Order              `json:"next_orders"` // what it would do at the next session
	Benchmark    Benchmark            `json:"benchmark"`
	Settings     any                  `json:"final_settings"`
	CurveEUR     []float64            `json:"curve_eur"`
}

// Benchmark is the passive alternative each agent has to beat.
type Benchmark struct {
	Label     string  `json:"label"`
	ValueEUR  float64 `json:"value_eur"`
	ReturnPct float64 `json:"return_pct"`
	ReturnUSD float64 `json:"return_usd_pct"`
	Drawdown  float64 `json:"max_drawdown_pct"`
}

// Result is the whole run.
type Result struct {
	Config       Config        `json:"config"`
	Sessions     []string      `json:"sessions"`
	Agents       []AgentResult `json:"agents"`
	AvgOverlap   float64       `json:"avg_overlap_pct"`
	SharedTrades int           `json:"shared_trades"` // same day, ticker and side
}

// Run simulates every session in [From, To].
func Run(cfg Config, prices Prices, evidence []Evidence) (*Result, error) {
	if cfg.Euros <= 0 {
		return nil, fmt.Errorf("el monto tiene que ser mayor que cero")
	}
	sessions := prices.Sessions(cfg.From, cfg.To)
	if len(sessions) == 0 {
		return nil, fmt.Errorf("no hay precios de %s entre %s y %s", benchmarkTicker, cfg.From, cfg.To)
	}
	fx := func(day string) float64 {
		if v := prices.At(fxTicker, day); v > 0 {
			return v
		}
		return cfg.FixedFX
	}
	if fx(sessions[0]) <= 0 {
		return nil, fmt.Errorf("falta la cotización EURUSD (corré scripts/fetch-prices.sh o pasá -fx)")
	}
	usd := cfg.Euros * fx(sessions[0])

	type runner struct {
		agent
		acc     *account
		passive *account
		bench   string
		result  AgentResult
	}
	runners := []*runner{
		{agent: &conservative{MinNews: 3, Tilt: 0.10}, bench: "el mismo reparto sin leer noticias"},
		{agent: &risky{MinNews: 2, Size: 0.30}, bench: "comprar SPY y no tocarlo"},
	}
	for _, r := range runners {
		r.acc, r.passive = newAccount(usd), newAccount(usd)
		buy := []Order{{benchmarkTicker, 1, r.bench}}
		if r.name() == "conservative" {
			buy = nil
			for _, b := range baseAllocation {
				buy = append(buy, Order{b.ticker, b.weight, r.bench})
			}
		}
		r.passive.fill(buy, prices, sessions[0], cfg.CostRate)
	}

	overlapSum, weekStart := 0.0, []float64{usd, usd}
	for i, day := range sessions {
		known := addDays(day, -1)
		newWeek := i == 0 || !sameWeek(sessions[i-1], day)
		for _, r := range runners {
			orders := r.decide(view{known, prices, evidence, r.acc, newWeek})
			r.acc.fill(orders, prices, day, cfg.CostRate)
		}
		for _, r := range runners {
			r.acc.close(prices, day)
			r.passive.close(prices, day)
			r.result.CurveEUR = append(r.result.CurveEUR, round2(r.acc.equity(prices, day)/fx(day)))
		}
		shared := overlap(runners[0].acc, runners[1].acc, prices, day)
		overlapSum += shared

		if cfg.NoReviews || (i+1 < len(sessions) && sameWeek(day, sessions[i+1])) {
			continue
		}
		for j, r := range runners {
			now, passive := r.acc.equity(prices, day), r.passive.equity(prices, day)
			review := moderate(r.agent, r.acc, i+1, day, pct(now, weekStart[j]), pct(now, usd), pct(passive, usd), r.bench, shared, prices)
			r.result.Reviews = append(r.result.Reviews, review)
			weekStart[j] = now
		}
	}

	last := sessions[len(sessions)-1]
	today := later(cfg.To, last)
	next := addDays(today, 1)
	for weekend(next) {
		next = addDays(next, 1)
	}
	out := &Result{Config: cfg, Sessions: sessions, AvgOverlap: overlapSum / float64(len(sessions)) * 100}
	for _, r := range runners {
		res := r.result
		res.Name, res.Label = r.name(), r.label()
		value := r.acc.equity(prices, last)
		res.ValueEUR = round2(value / fx(last))
		res.ReturnPct, res.ReturnUSDPct = pct(res.ValueEUR, cfg.Euros), pct(value, usd)
		res.MaxDrawdown = maxDrawdown(usd, r.acc.curve) * 100
		for _, t := range r.acc.trades {
			res.CostsUSD += t.Cost
		}
		res.CashUSD, res.Positions, res.Trades = r.acc.cash, r.acc.positions, r.acc.trades
		res.Settings = r.agent
		res.Next = r.decide(view{today, prices, evidence, r.acc, !sameWeek(last, next)})
		passive := r.passive.equity(prices, last) / fx(last)
		res.Benchmark = Benchmark{r.bench, round2(passive), pct(passive, cfg.Euros), pct(passive*fx(last), usd), maxDrawdown(usd, r.passive.curve) * 100}
		out.Agents = append(out.Agents, res)
	}
	out.SharedTrades = sharedTrades(runners[0].acc.trades, runners[1].acc.trades)
	return out, nil
}

// overlap is the share of equity both agents hold in the same tickers.
func overlap(a, b *account, p Prices, day string) float64 {
	total := 0.0
	for _, t := range a.held() {
		total += math.Min(a.weight(p, t, day), b.weight(p, t, day))
	}
	return total
}

func sharedTrades(a, b []Trade) int {
	type key struct{ day, ticker, side string }
	seen := map[key]bool{}
	for _, t := range a {
		seen[key{t.Day, t.Ticker, t.Side}] = true
	}
	n := 0
	for _, t := range b {
		if seen[key{t.Day, t.Ticker, t.Side}] {
			n++
		}
	}
	return n
}

func addDays(day string, n int) string {
	d, _ := time.Parse(dayFormat, day)
	return d.AddDate(0, 0, n).Format(dayFormat)
}

func weekend(day string) bool {
	d, _ := time.Parse(dayFormat, day)
	return d.Weekday() == time.Saturday || d.Weekday() == time.Sunday
}

func sameWeek(a, b string) bool {
	da, _ := time.Parse(dayFormat, a)
	db, _ := time.Parse(dayFormat, b)
	ya, wa := da.ISOWeek()
	yb, wb := db.ISOWeek()
	return ya == yb && wa == wb
}

func later(a, b string) string {
	if a > b {
		return a
	}
	return b
}

func pct(now, before float64) float64 { return (now/before - 1) * 100 }
func round2(v float64) float64        { return math.Round(v*100) / 100 }
