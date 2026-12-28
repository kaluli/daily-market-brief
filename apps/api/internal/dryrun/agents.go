package dryrun

import (
	"fmt"
	"time"
)

// Evidence is one news item's verdict on one ETF.
type Evidence struct {
	Day    string `json:"day"`
	Ticker string `json:"ticker"`
	Dir    int    `json:"dir"` // +1 up, -1 down
	Title  string `json:"title"`
	URL    string `json:"url"`
}

// view is everything an agent may look at when deciding: news and closes up
// to and including day. The order is filled at the NEXT session's close.
type view struct {
	day      string
	prices   Prices
	evidence []Evidence
	account  *account
	newWeek  bool // the next session opens a new week
}

// tally adds up the last `days` calendar days of news about ticker.
func (v view) tally(ticker string, days int) (net, total int, titles []string) {
	end, _ := time.Parse(dayFormat, v.day)
	first := end.AddDate(0, 0, 1-days).Format(dayFormat)
	for _, e := range v.evidence {
		if e.Ticker != ticker || e.Day < first || e.Day > v.day {
			continue
		}
		net += e.Dir
		total++
		titles = append(titles, e.Title)
	}
	return net, total, titles
}

// verdict is +1/-1 when at least min net items point the same way and they
// outnumber the opposite side at least four to one, 0 otherwise.
func (v view) verdict(ticker string, days, min int) (dir int, why string) {
	net, total, titles := v.tally(ticker, days)
	size := net
	dir = 1
	if net < 0 {
		size, dir = -net, -1
	}
	if size < min || float64(size) < 0.6*float64(total) {
		return 0, ""
	}
	word := "a favor"
	if dir < 0 {
		word = "en contra"
	}
	last := titles[len(titles)-1]
	return dir, fmt.Sprintf("%d noticias en %d días, saldo %d %s; la última: «%s»", total, days, size, word, last)
}

// agent is a strategy whose settings the moderator can move within bounds.
type agent interface {
	name() string
	label() string
	decide(v view) []Order
}

// conservative owns a diversified portfolio at all times and lets the news
// move each piece only a little, once a week.
type conservative struct {
	MinNews int     `json:"min_news"` // net items needed to tilt
	Tilt    float64 `json:"tilt"`     // how much a verdict moves a weight
}

type allocation struct {
	ticker string
	weight float64
}

// The remaining 40 % stays in cash.
var baseAllocation = []allocation{{"SPY", 0.30}, {"TLT", 0.20}, {"GLD", 0.10}}

const (
	conservativeWindow = 7    // days of news considered
	conservativeBrake  = 0.08 // fall from peak that halves the stock target
	rebalanceBand      = 0.03 // ignore smaller deviations: they only pay costs
)

func (c *conservative) name() string  { return "conservative" }
func (c *conservative) label() string { return "Conservador" }

func (c *conservative) decide(v view) []Order {
	if !v.newWeek {
		return nil
	}
	var orders []Order
	for _, b := range baseAllocation {
		target, reason := b.weight, fmt.Sprintf("reparto base %.0f %%", b.weight*100)
		if dir, why := v.verdict(b.ticker, conservativeWindow, c.MinNews); dir != 0 {
			target += float64(dir) * c.Tilt
			if target < 0 {
				target = 0
			}
			reason = fmt.Sprintf("%s, ajustado a %.0f %% por %s", reason, target*100, why)
		}
		if b.ticker == "SPY" && v.account.drawdown(v.prices, v.day) > conservativeBrake {
			target /= 2
			reason += "; freno por caída: mitad de acciones"
		}
		diff := target - v.account.weight(v.prices, b.ticker, v.day)
		if diff > -rebalanceBand && diff < rebalanceBand {
			continue
		}
		orders = append(orders, Order{b.ticker, target, reason})
	}
	return orders
}

// risky holds nothing by default. It buys what both the news and the price
// trend favour, concentrates, and gets out fast.
type risky struct {
	MinNews int     `json:"min_news"`
	Size    float64 `json:"size"` // share of equity per position
}

var riskyUniverse = []string{"QQQ", "IWM", "XLE", "XLF", "USO", "BITO"}

const (
	riskyWindow       = 3
	riskyMaxPositions = 3
	riskyVolatileSize = 0.15 // cap for oil and bitcoin futures
	riskyStop         = 0.08 // loss from average cost that forces a sale
	riskyMaxSessions  = 20   // sell when nothing has confirmed the idea for a month
	riskyBrake        = 0.20 // fall from peak that stops new buys
	trendSessions     = 20
)

func (r *risky) name() string  { return "risky" }
func (r *risky) label() string { return "Arriesgado" }

func (r *risky) decide(v view) []Order {
	var orders []Order
	open := len(v.account.positions)
	for _, t := range v.account.held() {
		pos, price := v.account.positions[t], v.prices.At(t, v.day)
		dir, why := v.verdict(t, riskyWindow, r.MinNews)
		reason := ""
		switch {
		case price <= pos.AvgCost*(1-riskyStop):
			reason = fmt.Sprintf("freno de pérdida: cayó %.1f %% desde la compra", (1-price/pos.AvgCost)*100)
		case dir < 0:
			reason = "las noticias se dieron vuelta: " + why
		case pos.Sessions >= riskyMaxSessions && dir <= 0:
			reason = fmt.Sprintf("%d ruedas sin noticias que la confirmen", pos.Sessions)
		default:
			continue
		}
		orders = append(orders, Order{t, 0, reason})
		open--
	}
	if v.account.drawdown(v.prices, v.day) > riskyBrake {
		return orders
	}
	for _, t := range riskyUniverse {
		if open >= riskyMaxPositions {
			break
		}
		if v.account.positions[t] != nil {
			continue
		}
		dir, why := v.verdict(t, riskyWindow, r.MinNews)
		avg := v.prices.average(t, v.day, trendSessions)
		if dir <= 0 || avg == 0 || v.prices.At(t, v.day) <= avg {
			continue
		}
		size := r.Size
		if (t == "USO" || t == "BITO") && size > riskyVolatileSize {
			size = riskyVolatileSize
		}
		orders = append(orders, Order{t, size, fmt.Sprintf("precio sobre su media de %d ruedas y %s", trendSessions, why)})
		open++
	}
	return orders
}
