package funds

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func day(s string) time.Time { d, _ := time.Parse("2006-01-02", s); return d }

func TestByMonth(t *testing.T) {
	fx := []Close{{day("2026-03-09"), 1.25}, {day("2026-02-20"), 1}, {day("2026-03-31"), 1}}
	got, err := ByMonth([]Close{
		{day("2026-03-31"), 110}, {day("2026-02-27"), 100}, {day("2026-03-10"), 90}, {day("2026-04-01"), 111},
	}, fx)
	if err != nil {
		t.Fatal(err)
	}
	want := []Month{
		{day("2026-02-01"), day("2026-02-27"), 100, 100, 100, 100},
		{day("2026-03-01"), day("2026-03-31"), 110, 90, 110, 72},
		{day("2026-04-01"), day("2026-04-01"), 111, 111, 111, 111},
	}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("month %d = %v, want %v", i, got[i], want[i])
		}
	}
	if _, err := ByMonth([]Close{{day("2026-01-01"), 1}}, fx); err == nil {
		t.Error("a close with no exchange rate should fail")
	}
}

func TestFetchDaily(t *testing.T) {
	body := `{"chart":{"result":[{"meta":{"gmtoffset":-18000},"timestamp":[1772461800,1772548200,1772634600],
		"indicators":{"quote":[{"close":[10,11,12]}]%s}}]}}`
	adj := `,"adjclose":[{"adjclose":[9.5,null,11.5]}]`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/SPY" {
			w.Write([]byte(body[:len(body)-len("%s}}]}}")] + adj + "}}]}}"))
			return
		}
		w.Write([]byte(body[:len(body)-len("%s}}]}}")] + "}}]}}"))
	}))
	defer srv.Close()
	old := yahooBase
	yahooBase = srv.URL + "/"
	defer func() { yahooBase = old }()

	got, err := FetchDaily(context.Background(), "SPY", day("2026-03-01"))
	if err != nil || len(got) != 2 || got[0] != (Close{day("2026-03-02"), 9.5}) || got[1].Price != 11.5 {
		t.Errorf("SPY = %v, %v; want the adjusted closes without the gap", got, err)
	}
	if _, err := FetchDaily(context.Background(), "TLT", day("2026-03-01")); err == nil {
		t.Error("a fund without adjusted closes should fail, not fall back to raw prices")
	}
	if got, err := FetchDaily(context.Background(), FXTicker, day("2026-03-01")); err != nil || len(got) != 3 {
		t.Errorf("EURUSD = %v, %v", got, err)
	}
}
