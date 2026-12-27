package news

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestFetchGDELTRange(t *testing.T) {
	var gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"articles":[
			{"url":"https://www.cnbc.com/a","title":" Stocks rally ","seendate":"20261210T143000Z","domain":"cnbc.com"},
			{"url":"https://www.ft.com/b","title":"Fed holds","seendate":"20261210T150000Z","domain":"www.ft.com"},
			{"url":"https://example.com/c","title":"Other","seendate":"20261210T150000Z","domain":"example.com"},
			{"url":"https://www.wsj.com/d","title":"","seendate":"20261210T150000Z","domain":"wsj.com"}
		]}`))
	}))
	defer srv.Close()
	old := gdeltDocAPI
	gdeltDocAPI = srv.URL
	defer func() { gdeltDocAPI = old }()

	start := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	items, err := FetchGDELTRange(context.Background(), start, start.Add(6*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 {
		t.Fatalf("want 2 items (unknown domain and empty title dropped), got %d", len(items))
	}
	if items[0].Source != "CNBC" || items[0].Title != "Stocks rally" || items[1].Source != "Financial Times" {
		t.Fatalf("unexpected items: %+v", items)
	}
	if !items[0].PublishedAt.Equal(time.Date(2026, 12, 10, 14, 30, 0, 0, time.UTC)) {
		t.Fatalf("bad time %v", items[0].PublishedAt)
	}
	for _, want := range []string{"startdatetime=20261210000000", "enddatetime=20261210060000", "mode=artlist", "domainis%3Acnbc.com"} {
		if !strings.Contains(gotQuery, want) {
			t.Errorf("query %q missing %q", gotQuery, want)
		}
	}
}

func TestFetchGDELTRangeNonJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("Please limit requests to one every 5 seconds"))
	}))
	defer srv.Close()
	old := gdeltDocAPI
	gdeltDocAPI = srv.URL
	defer func() { gdeltDocAPI = old }()
	if _, err := FetchGDELTRange(context.Background(), time.Now(), time.Now()); err == nil {
		t.Fatal("expected an error for a non-JSON answer")
	}
}
