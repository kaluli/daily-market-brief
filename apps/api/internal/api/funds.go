package api

import (
	"net/http"
	"time"

	"github.com/daily-market-brief/api/internal/funds"
	"github.com/gofiber/fiber/v2"
)

type fundMonthView struct {
	Month    string  `json:"month"` // YYYY-MM
	Day      string  `json:"day"`   // day of the last close
	Close    float64 `json:"close"`
	Low      float64 `json:"low"`
	CloseEUR float64 `json:"close_eur"`
	LowEUR   float64 `json:"low_eur"`
}

type fundView struct {
	funds.Fund
	Months []fundMonthView `json:"months"`
}

// fundsHistory returns every catalog fund with stored data, month by month
// in dollars and in euros.
func (s *Server) fundsHistory(c *fiber.Ctx) error {
	stored, updated, err := s.db.FundMonths(c.Context())
	if err != nil {
		return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	list := []fundView{}
	for _, f := range funds.Catalog {
		if len(stored[f.Ticker]) > 0 {
			list = append(list, fundView{f, monthViews(stored[f.Ticker])})
		}
	}
	return c.JSON(fiber.Map{
		"benchmark":  funds.Benchmark,
		"updated_at": updated.Format(time.RFC3339),
		"funds":      list,
	})
}

func monthViews(months []funds.Month) []fundMonthView {
	out := make([]fundMonthView, 0, len(months))
	for _, m := range months {
		out = append(out, fundMonthView{m.Month.Format("2006-01"), m.Day.Format("2006-01-02"), m.Close, m.Low, m.CloseEUR, m.LowEUR})
	}
	return out
}
