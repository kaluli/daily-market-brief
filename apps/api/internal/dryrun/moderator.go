package dryrun

import "fmt"

// Review is the moderator's weekly feedback to one agent. The text is written
// from the numbers in code, not by a language model: the project's previous
// coach described trades that never happened.
type Review struct {
	Week      string   `json:"week_ending"`
	Agent     string   `json:"agent"`
	WeekPct   float64  `json:"week_pct"`
	TotalPct  float64  `json:"total_pct"`
	BenchPct  float64  `json:"benchmark_total_pct"`
	Benchmark string   `json:"benchmark"`
	Notes     []string `json:"notes"`
	Change    string   `json:"change,omitempty"`
}

const (
	minClosedToJudge = 5 // fewer closed trades than this is luck, not a pattern
	maxMinNews       = 6
	minMinNews       = 2
	overlapWarning   = 0.40
	quietSessions    = 15
)

// moderate reviews one agent and applies at most one bounded change, so that
// the agents adapt without chasing every bad week.
func moderate(a agent, acc *account, session int, week string, weekPct, total, bench float64, benchName string, overlap float64, p Prices) Review {
	r := Review{Week: week, Agent: a.name(), WeekPct: weekPct, TotalPct: total, BenchPct: bench, Benchmark: benchName}
	if total >= bench {
		r.Notes = append(r.Notes, fmt.Sprintf("Va %.1f puntos por encima de %s.", total-bench, benchName))
	} else {
		r.Notes = append(r.Notes, fmt.Sprintf("Va %.1f puntos por debajo de %s: leer noticias todavía no compensa.", bench-total, benchName))
	}
	if overlap > overlapWarning {
		r.Notes = append(r.Notes, fmt.Sprintf("Comparte el %.0f %% de la cartera con el otro agente: se están pareciendo demasiado.", overlap*100))
	}
	closed, won := closedTrades(acc)
	if closed > 0 {
		r.Notes = append(r.Notes, fmt.Sprintf("Ventas con ganancia: %d de %d.", won, closed))
	}
	fall := acc.drawdown(p, week)
	switch s := a.(type) {
	case *conservative:
		if fall > 0.05 && s.Tilt > 0.05 {
			r.Change = fmt.Sprintf("Cayó %.1f %% desde su máximo: el ajuste por noticias baja de %.0f a 5 puntos.", fall*100, s.Tilt*100)
			s.Tilt = 0.05
		} else if closed >= minClosedToJudge && won*2 < closed && s.MinNews < maxMinNews {
			s.MinNews++
			r.Change = fmt.Sprintf("Menos de la mitad de las ventas ganó: ahora exige %d noticias coincidentes.", s.MinNews)
			acc.judged = len(acc.trades)
		}
	case *risky:
		if fall > 0.10 && s.Size > 0.20 {
			r.Change = fmt.Sprintf("Cayó %.1f %% desde su máximo: el tamaño por posición baja de %.0f %% a 20 %%.", fall*100, s.Size*100)
			s.Size = 0.20
		} else if closed >= minClosedToJudge && won*5 < closed*2 && s.MinNews < maxMinNews {
			s.MinNews++
			r.Change = fmt.Sprintf("Ganó menos del 40 %% de las ventas: ahora exige %d noticias coincidentes.", s.MinNews)
			acc.judged = len(acc.trades)
		} else if session >= quietSessions && idle(acc, p, week) && s.MinNews > minMinNews {
			s.MinNews--
			r.Change = fmt.Sprintf("Lleva %d ruedas sin operar: ahora le alcanzan %d noticias coincidentes.", quietSessions, s.MinNews)
		}
	}
	return r
}

// closedTrades counts sells since the moderator last tightened the rules, so
// one bad streak is punished once.
func closedTrades(a *account) (closed, won int) {
	for _, t := range a.trades[a.judged:] {
		if t.Side == "sell" {
			closed++
			if t.Profit > 0 {
				won++
			}
		}
	}
	return closed, won
}

// idle reports an empty portfolio with no trades in the last quietSessions.
func idle(a *account, p Prices, day string) bool {
	days := p.Sessions("", day)
	if len(a.positions) > 0 || len(days) < quietSessions {
		return false
	}
	return len(a.trades) == 0 || a.trades[len(a.trades)-1].Day < days[len(days)-quietSessions]
}
