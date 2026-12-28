package funds

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

var yahooBase = "https://query1.finance.yahoo.com/v8/finance/chart/"

var client = &http.Client{Timeout: 30 * time.Second}

// FetchDaily downloads daily closes for ticker from `from` until today. Fund
// closes are adjusted: without dividends, bond funds would look like losers.
func FetchDaily(ctx context.Context, ticker string, from time.Time) ([]Close, error) {
	symbol := ticker
	if ticker == FXTicker {
		symbol = "EURUSD=X"
	}
	u := fmt.Sprintf("%s%s?period1=%d&period2=%d&interval=1d", yahooBase, url.PathEscape(symbol), from.Unix(), time.Now().Unix())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	// Yahoo rejects Go's default user agent.
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("yahoo respondió %d", resp.StatusCode)
	}
	var body struct {
		Chart struct {
			Result []struct {
				Meta struct {
					GMTOffset int64 `json:"gmtoffset"`
				} `json:"meta"`
				Timestamp  []int64 `json:"timestamp"`
				Indicators struct {
					Quote []struct {
						Close []*float64 `json:"close"`
					} `json:"quote"`
					AdjClose []struct {
						AdjClose []*float64 `json:"adjclose"`
					} `json:"adjclose"`
				} `json:"indicators"`
			} `json:"result"`
		} `json:"chart"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, err
	}
	if len(body.Chart.Result) == 0 {
		return nil, fmt.Errorf("sin datos")
	}
	r := body.Chart.Result[0]
	var prices []*float64
	switch {
	case len(r.Indicators.AdjClose) > 0:
		prices = r.Indicators.AdjClose[0].AdjClose
	case ticker == FXTicker && len(r.Indicators.Quote) > 0:
		prices = r.Indicators.Quote[0].Close // currencies pay no dividends
	default:
		return nil, fmt.Errorf("sin precios ajustados por dividendos")
	}
	var out []Close
	for i, ts := range r.Timestamp {
		if i >= len(prices) || prices[i] == nil || *prices[i] <= 0 {
			continue
		}
		local := time.Unix(ts+r.Meta.GMTOffset, 0).UTC()
		out = append(out, Close{time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC), *prices[i]})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("sin precios")
	}
	return out, nil
}
