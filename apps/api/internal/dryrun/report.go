package dryrun

import (
	"fmt"
	"sort"
	"strings"
)

// Coverage says how much of the news was really read, so a run with the model
// down cannot pass for a quiet market.
type Coverage struct {
	Provider    string   `json:"provider"`
	Days        int      `json:"days"`
	EmptyDays   []string `json:"days_without_news"`
	News        int      `json:"news"`
	Analyzed    int      `json:"analyzed"`
	MarketMoves int      `json:"market_moving"`
}

// Markdown renders the result for a person to read.
func Markdown(r *Result, c Coverage) string {
	b := &strings.Builder{}
	first, last := r.Sessions[0], r.Sessions[len(r.Sessions)-1]
	fmt.Fprintf(b, "# Dry run: %.0f € ficticios por agente\n\n", r.Config.Euros)
	fmt.Fprintf(b, "Del %s al %s, %d ruedas. Cada orden se ejecuta al cierre siguiente a la noticia, con %.2f %% de costo por operación.\n\n", first, last, len(r.Sessions), r.Config.CostRate*100)
	b.WriteString("| Cartera | Valor final | Resultado en euros | Sin el efecto del dólar | Peor caída | Operaciones | Costos |\n|---|---|---|---|---|---|---|\n")
	for _, a := range r.Agents {
		fmt.Fprintf(b, "| %s | %.2f € | %+.2f %% | %+.2f %% | -%.1f %% | %d | $%.2f |\n", a.Label, a.ValueEUR, a.ReturnPct, a.ReturnUSDPct, a.MaxDrawdown, len(a.Trades), a.CostsUSD)
		fmt.Fprintf(b, "| Referencia: %s | %.2f € | %+.2f %% | %+.2f %% | -%.1f %% | | |\n", a.Benchmark.Label, a.Benchmark.ValueEUR, a.Benchmark.ReturnPct, a.Benchmark.ReturnUSD, a.Benchmark.Drawdown)
	}
	fmt.Fprintf(b, "\nSuperposición media entre los dos: %.0f %% de la cartera. Operaciones en común: %d.\n", r.AvgOverlap, r.SharedTrades)
	fmt.Fprintf(b, "\nNoticias: %d de %d analizadas (%s), %d relevantes para el mercado.", c.Analyzed, c.News, c.Provider, c.MarketMoves)
	if len(c.EmptyDays) > 0 {
		fmt.Fprintf(b, " Días sin noticias guardadas: %s.", strings.Join(c.EmptyDays, ", "))
	}
	b.WriteString("\n")
	for _, a := range r.Agents {
		fmt.Fprintf(b, "\n## %s\n\n### Cartera al cierre\n\n", a.Label)
		tickers := make([]string, 0, len(a.Positions))
		for t := range a.Positions {
			tickers = append(tickers, t)
		}
		sort.Strings(tickers)
		for _, t := range tickers {
			p := a.Positions[t]
			fmt.Fprintf(b, "- %s: %.4f a $%.2f de costo medio, desde %s\n", t, p.Quantity, p.AvgCost, p.Opened)
		}
		fmt.Fprintf(b, "- Efectivo: $%.2f\n\n### Próxima rueda\n\n", a.CashUSD)
		if len(a.Next) == 0 {
			b.WriteString("- Sin cambios\n")
		}
		for _, o := range a.Next {
			fmt.Fprintf(b, "- Llevar %s al %.0f %%: %s\n", o.Ticker, o.Weight*100, o.Reason)
		}
		b.WriteString("\n### Operaciones\n\n")
		if len(a.Trades) == 0 {
			b.WriteString("- Ninguna\n")
		}
		for _, t := range a.Trades {
			side, profit := "Compra", ""
			if t.Side == "sell" {
				side, profit = "Venta", fmt.Sprintf(" (resultado $%+.2f)", t.Profit)
			}
			fmt.Fprintf(b, "- %s %s %.4f %s a $%.2f%s: %s\n", t.Day, side, t.Quantity, t.Ticker, t.Price, profit, t.Reason)
		}
		if len(a.Reviews) > 0 {
			b.WriteString("\n### Feedback del moderador\n\n")
		}
		for _, v := range a.Reviews {
			fmt.Fprintf(b, "- **%s** (semana %+.2f %%, acumulado %+.2f %% en dólares). %s", v.Week, v.WeekPct, v.TotalPct, strings.Join(v.Notes, " "))
			if v.Change != "" {
				fmt.Fprintf(b, " **Cambio aplicado:** %s", v.Change)
			}
			b.WriteString("\n")
		}
	}
	return b.String()
}
