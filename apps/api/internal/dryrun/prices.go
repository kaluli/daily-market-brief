package dryrun

import (
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

const dayFormat = "2006-01-02"

// Prices holds daily closes per ticker. Days are "YYYY-MM-DD" strings, which
// sort chronologically.
type Prices map[string]*series

type series struct {
	days   []string
	closes []float64
}

// LoadPrices reads every <TICKER>.csv (Date,Close) in dir.
func LoadPrices(dir string) (Prices, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.csv"))
	if err != nil {
		return nil, err
	}
	out := Prices{}
	for _, path := range files {
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		rows, err := csv.NewReader(f).ReadAll()
		f.Close()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		ticker := strings.TrimSuffix(filepath.Base(path), ".csv")
		for i, row := range rows {
			if i == 0 {
				continue // header
			}
			if _, err := time.Parse(dayFormat, row[0]); err != nil {
				return nil, fmt.Errorf("%s fila %d: %w", path, i+1, err)
			}
			c, err := strconv.ParseFloat(row[1], 64)
			if err != nil || c <= 0 {
				return nil, fmt.Errorf("%s fila %d: precio inválido %q", path, i+1, row[1])
			}
			out.add(ticker, row[0], c)
		}
	}
	return out, nil
}

func (p Prices) add(ticker, day string, c float64) {
	s := p[ticker]
	if s == nil {
		s = &series{}
		p[ticker] = s
	}
	i := sort.SearchStrings(s.days, day)
	if i < len(s.days) && s.days[i] == day {
		s.closes[i] = c
		return
	}
	s.days = append(s.days, "")
	s.closes = append(s.closes, 0)
	copy(s.days[i+1:], s.days[i:])
	copy(s.closes[i+1:], s.closes[i:])
	s.days[i], s.closes[i] = day, c
}

// until returns the closes on or before day, oldest first.
func (p Prices) until(ticker, day string) []float64 {
	s := p[ticker]
	if s == nil {
		return nil
	}
	return s.closes[:sort.Search(len(s.days), func(i int) bool { return s.days[i] > day })]
}

// At returns the last close on or before day, or 0 if there is none.
func (p Prices) At(ticker, day string) float64 {
	c := p.until(ticker, day)
	if len(c) == 0 {
		return 0
	}
	return c[len(c)-1]
}

// average returns the mean of the last n closes on or before day, or 0 when
// there is not enough history.
func (p Prices) average(ticker, day string, n int) float64 {
	c := p.until(ticker, day)
	if len(c) < n {
		return 0
	}
	sum := 0.0
	for _, v := range c[len(c)-n:] {
		sum += v
	}
	return sum / float64(n)
}

// Sessions lists the days in [from, to] on which SPY traded.
func (p Prices) Sessions(from, to string) []string {
	s := p[benchmarkTicker]
	if s == nil {
		return nil
	}
	lo := sort.SearchStrings(s.days, from)
	hi := sort.Search(len(s.days), func(i int) bool { return s.days[i] > to })
	if lo >= hi {
		return nil
	}
	return s.days[lo:hi]
}

// LastDay is the most recent day with a price for ticker ("" if none).
func (p Prices) LastDay(ticker string) string {
	if s := p[ticker]; s != nil && len(s.days) > 0 {
		return s.days[len(s.days)-1]
	}
	return ""
}
