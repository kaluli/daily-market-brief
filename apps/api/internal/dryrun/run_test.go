package dryrun

import (
	"math"
	"testing"
	"time"
)

// market builds weekday closes from 2026-01-01 for every ticker; price(t, i)
// is the close on the i-th session.
func market(n int, price func(ticker string, i int) float64) (Prices, []string) {
	p := Prices{}
	var days []string
	for d := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC); len(days) < n; d = d.AddDate(0, 0, 1) {
		day := d.Format(dayFormat)
		if weekend(day) {
			continue
		}
		for _, t := range []string{"SPY", "TLT", "GLD", "QQQ", "IWM", "XLE", "XLF", "USO", "BITO"} {
			p.add(t, day, price(t, len(days)))
		}
		days = append(days, day)
	}
	return p, days
}

func rising(_ string, i int) float64 { return 100 + float64(i) }

func newsOn(day, ticker string, dir, n int) []Evidence {
	var out []Evidence
	for i := 0; i < n; i++ {
		out = append(out, Evidence{Day: day, Ticker: ticker, Dir: dir, Title: "t"})
	}
	return out
}

func run(t *testing.T, p Prices, from, to string, ev []Evidence) *Result {
	t.Helper()
	res, err := Run(Config{From: from, To: to, Euros: 5000, CostRate: 0.001, FixedFX: 1.1}, p, ev)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestSameNewsProducesDifferentPortfolios(t *testing.T) {
	p, d := market(40, rising)
	res := run(t, p, d[25], d[35], newsOn(d[26], "QQQ", 1, 3))
	cons, risk := res.Agents[0], res.Agents[1]
	for _, tk := range []string{"SPY", "TLT", "GLD"} {
		if cons.Positions[tk] == nil {
			t.Errorf("conservative should hold %s from day one", tk)
		}
	}
	if len(risk.Trades) != 1 || risk.Trades[0].Ticker != "QQQ" {
		t.Fatalf("risky trades = %+v, want one QQQ buy", risk.Trades)
	}
	if res.SharedTrades != 0 || res.AvgOverlap != 0 {
		t.Errorf("overlap = %v, shared = %d, want none", res.AvgOverlap, res.SharedTrades)
	}
}

func TestOrdersFillAfterTheNews(t *testing.T) {
	p, d := market(40, rising)
	res := run(t, p, d[25], d[35], newsOn(d[30], "XLE", 1, 2))
	tr := res.Agents[1].Trades
	if len(tr) != 1 || tr[0].Day != d[31] || tr[0].Price != p.At("XLE", d[31]) {
		t.Fatalf("trades = %+v, want a fill at the close of %s", tr, d[31])
	}
}

func TestFuturePricesDoNotChangePastDecisions(t *testing.T) {
	crash := func(tk string, i int) float64 {
		if i > 32 {
			return 10
		}
		return rising(tk, i)
	}
	a, d := market(40, rising)
	b, _ := market(40, crash)
	ev := newsOn(d[28], "QQQ", 1, 3)
	ra, rb := run(t, a, d[25], d[32], ev), run(t, b, d[25], d[32], ev)
	for i := range ra.Agents {
		if ra.Agents[i].ValueEUR != rb.Agents[i].ValueEUR {
			t.Errorf("%s changed with future prices", ra.Agents[i].Name)
		}
	}
}

func TestRiskyNeedsTrendAndStopsLosses(t *testing.T) {
	falling := func(_ string, i int) float64 { return 200 - float64(i) }
	p, d := market(40, falling)
	if tr := run(t, p, d[25], d[35], newsOn(d[26], "QQQ", 1, 5)).Agents[1].Trades; len(tr) != 0 {
		t.Errorf("bought against the trend: %+v", tr)
	}
	drop := func(tk string, i int) float64 {
		if i >= 30 {
			return 100
		}
		return rising(tk, i)
	}
	p, d = market(40, drop)
	tr := run(t, p, d[25], d[35], newsOn(d[26], "QQQ", 1, 3)).Agents[1].Trades
	if len(tr) != 2 || tr[1].Side != "sell" || tr[1].Day != d[31] || tr[1].Profit >= 0 {
		t.Errorf("trades = %+v, want a losing stop sale on %s", tr, d[31])
	}
}

func TestFillConservesMoney(t *testing.T) {
	p, d := market(3, func(string, int) float64 { return 50 })
	a := newAccount(1000)
	a.fill([]Order{{"SPY", 0.7, ""}, {"QQQ", 0.7, ""}}, p, d[0], 0.01)
	if a.cash < -1e-9 {
		t.Fatalf("cash went negative: %v", a.cash)
	}
	costs := 0.0
	a.fill([]Order{{"SPY", 0, ""}, {"QQQ", 0.2, ""}}, p, d[1], 0.01)
	for _, tr := range a.trades {
		costs += tr.Cost
	}
	if got := a.equity(p, d[1]) + costs; math.Abs(got-1000) > 1e-6 {
		t.Errorf("equity + costs = %v, want 1000", got)
	}
	if a.positions["SPY"] != nil {
		t.Error("SPY should be fully closed")
	}
}

func TestModeratorTightensOncePerStreak(t *testing.T) {
	p, d := market(40, rising)
	r, acc := &risky{MinNews: 2, Size: 0.3}, newAccount(100)
	for i := 0; i < 5; i++ {
		acc.trades = append(acc.trades, Trade{Day: d[i], Side: "sell", Profit: -1})
	}
	for i := 0; i < 2; i++ {
		moderate(r, acc, 5, d[5], 0, 0, 0, "x", 0, p)
	}
	if r.MinNews != 3 {
		t.Errorf("MinNews = %d, want 3", r.MinNews)
	}
}

func TestReturnIsMeasuredInEuros(t *testing.T) {
	p, d := market(30, func(string, int) float64 { return 100 })
	p.add(fxTicker, d[0], 1.0)
	p.add(fxTicker, d[29], 1.25) // the dollar loses a fifth of its value
	r := run(t, p, d[25], d[29], nil).Agents[1]
	if math.Abs(r.ReturnPct+20) > 0.01 || r.ReturnUSDPct != 0 {
		t.Errorf("return = %v EUR / %v USD, want -20 / 0", r.ReturnPct, r.ReturnUSDPct)
	}
}
