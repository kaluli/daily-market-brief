package agents

import "testing"

func TestDirection(t *testing.T) {
	for _, c := range []struct {
		asset, bias, ticker string
		dir                 int
	}{
		{"US Treasury Yields", "Bullish", "TLT", -1}, // yields up = bond prices down
		{"10Y Treasury", "Bullish", "TLT", 1},
		{"Interest rates", "Bearish", "TLT", 1},
		{"Gold", "Bullish", "GLD", 1},
		{"Goldman Sachs", "Bullish", "", 0},
		{"High-yield bonds", "Bullish", "", 0},
		{"Oil stocks", "Bearish", "XLE", -1},
		{"Crude oil", "bullish", "USO", 1},
		{"EUR/USD", "Bullish", "UUP", -1},
		{"SPY", "Bearish", "SPY", -1},
		{"Nikkei index", "Bullish", "", 0},
		{"S&P 500", "Neutral", "SPY", 0},
	} {
		ticker, dir := Direction(c.asset, map[string]string{c.asset: c.bias})
		if ticker != c.ticker || dir != c.dir {
			t.Errorf("Direction(%q, %s) = %q %d, want %q %d", c.asset, c.bias, ticker, dir, c.ticker, c.dir)
		}
	}
}
