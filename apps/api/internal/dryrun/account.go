package dryrun

import "sort"

// Trade is one simulated order, already filled. Amounts are in USD.
type Trade struct {
	Day      string  `json:"day"`
	Ticker   string  `json:"ticker"`
	Side     string  `json:"side"`
	Quantity float64 `json:"quantity"`
	Price    float64 `json:"price_usd"`
	Cost     float64 `json:"cost_usd"`
	Profit   float64 `json:"profit_usd"` // sells only: against average cost, after costs
	Reason   string  `json:"reason"`
}

// Position is one open holding. Quantities are fractional: with 5,000 € whole
// shares would leave too much of each target uninvested.
type Position struct {
	Quantity float64 `json:"quantity"`
	AvgCost  float64 `json:"avg_cost_usd"` // includes trading costs
	Opened   string  `json:"opened"`
	Sessions int     `json:"sessions_held"`
}

type account struct {
	cash      float64
	positions map[string]*Position
	trades    []Trade
	judged    int // trades already used by the moderator to tighten the rules
	peak      float64
	curve     []float64 // equity at each session's close
}

func newAccount(cash float64) *account {
	return &account{cash: cash, positions: map[string]*Position{}, peak: cash}
}

func (a *account) equity(p Prices, day string) float64 {
	total := a.cash
	for t, pos := range a.positions {
		total += pos.Quantity * p.At(t, day)
	}
	return total
}

func (a *account) weight(p Prices, ticker, day string) float64 {
	pos := a.positions[ticker]
	if pos == nil {
		return 0
	}
	return pos.Quantity * p.At(ticker, day) / a.equity(p, day)
}

func (a *account) held() []string {
	out := make([]string, 0, len(a.positions))
	for t := range a.positions {
		out = append(out, t)
	}
	sort.Strings(out)
	return out
}

// Order asks for a ticker to end up at a given share of total equity.
type Order struct {
	Ticker string  `json:"ticker"`
	Weight float64 `json:"target_weight"`
	Reason string  `json:"reason"`
}

// fill executes orders at day's close, sells first so they can fund buys.
// costRate is commission plus spread, as a fraction of each trade's amount.
func (a *account) fill(orders []Order, p Prices, day string, costRate float64) {
	equity := a.equity(p, day)
	type leg struct {
		Order
		price, amount float64 // amount > 0 buys
	}
	var legs []leg
	for _, o := range orders {
		price := p.At(o.Ticker, day)
		if price <= 0 {
			continue
		}
		amount := o.Weight * equity
		if pos := a.positions[o.Ticker]; pos != nil {
			amount -= pos.Quantity * price
		}
		legs = append(legs, leg{o, price, amount})
	}
	sort.SliceStable(legs, func(i, j int) bool { return legs[i].amount < legs[j].amount })
	for _, l := range legs {
		pos := a.positions[l.Ticker]
		if l.amount < 0 {
			qty := -l.amount / l.price
			if l.Weight <= 0 || qty > pos.Quantity {
				qty = pos.Quantity
			}
			gross := qty * l.price
			cost := gross * costRate
			a.cash += gross - cost
			a.trades = append(a.trades, Trade{day, l.Ticker, "sell", qty, l.price, cost, gross - cost - qty*pos.AvgCost, l.Reason})
			pos.Quantity -= qty
			if l.Weight <= 0 || pos.Quantity < 1e-9 {
				delete(a.positions, l.Ticker)
			}
			continue
		}
		gross := l.amount
		if max := a.cash / (1 + costRate); gross > max {
			gross = max
		}
		if gross < 1 { // under a dollar: nothing worth trading
			continue
		}
		cost := gross * costRate
		qty := gross / l.price
		a.cash -= gross + cost
		if pos == nil {
			pos = &Position{Opened: day}
			a.positions[l.Ticker] = pos
		}
		pos.AvgCost = (pos.Quantity*pos.AvgCost + gross + cost) / (pos.Quantity + qty)
		pos.Quantity += qty
		a.trades = append(a.trades, Trade{Day: day, Ticker: l.Ticker, Side: "buy", Quantity: qty, Price: l.price, Cost: cost, Reason: l.Reason})
	}
}

func (a *account) close(p Prices, day string) {
	e := a.equity(p, day)
	a.curve = append(a.curve, e)
	if e > a.peak {
		a.peak = e
	}
	for _, pos := range a.positions {
		pos.Sessions++
	}
}

// drawdown is how far equity sits below its peak, as a positive fraction.
func (a *account) drawdown(p Prices, day string) float64 {
	return 1 - a.equity(p, day)/a.peak
}

func maxDrawdown(start float64, curve []float64) float64 {
	peak, worst := start, 0.0
	for _, e := range curve {
		if e > peak {
			peak = e
		}
		if d := 1 - e/peak; d > worst {
			worst = d
		}
	}
	return worst
}
