package funds

import (
	"fmt"
	"sort"
	"time"
)

// Close is one day's closing price, adjusted for dividends and splits.
type Close struct {
	Day   time.Time
	Price float64
}

// Month summarizes one calendar month: the last close, the day it belongs to
// and the lowest close along the way, in dollars and in euros. The two lows
// can fall on different days.
type Month struct {
	Month    time.Time // first day of the month
	Day      time.Time
	Close    float64
	Low      float64
	CloseEUR float64
	LowEUR   float64
}

// ByMonth groups daily closes into months. fx is the daily EURUSD series; each
// close is converted at the last rate on or before its day.
func ByMonth(closes, fx []Close) ([]Month, error) {
	closes, fx = sorted(closes), sorted(fx)
	rate, next := 0.0, 0
	var out []Month
	for _, c := range closes {
		for next < len(fx) && !fx[next].Day.After(c.Day) {
			rate = fx[next].Price
			next++
		}
		if rate == 0 {
			return nil, fmt.Errorf("falta la cotización del euro para el %s", c.Day.Format("2006-01-02"))
		}
		euros := c.Price / rate
		first := time.Date(c.Day.Year(), c.Day.Month(), 1, 0, 0, 0, 0, time.UTC)
		if len(out) == 0 || !out[len(out)-1].Month.Equal(first) {
			out = append(out, Month{Month: first, Low: c.Price, LowEUR: euros})
		}
		m := &out[len(out)-1]
		m.Day, m.Close, m.CloseEUR = c.Day, c.Price, euros
		if c.Price < m.Low {
			m.Low = c.Price
		}
		if euros < m.LowEUR {
			m.LowEUR = euros
		}
	}
	return out, nil
}

func sorted(closes []Close) []Close {
	out := append([]Close(nil), closes...)
	sort.Slice(out, func(i, j int) bool { return out[i].Day.Before(out[j].Day) })
	return out
}
