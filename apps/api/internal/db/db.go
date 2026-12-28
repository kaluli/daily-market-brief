package db

import (
	"database/sql"
	"encoding/json"
	"errors"
	"html"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	_ "github.com/lib/pq"
)

var ErrNotFound = errors.New("not found")

type DB struct {
	*sql.DB
}

func New(databaseURL string) (*DB, error) {
	conn, err := sql.Open("postgres", databaseURL)
	if err != nil {
		return nil, err
	}
	if err := conn.Ping(); err != nil {
		return nil, err
	}
	conn.SetMaxOpenConns(25)
	conn.SetMaxIdleConns(5)
	return &DB{conn}, nil
}

type NewsItem struct {
	ID          uuid.UUID
	PublishedAt time.Time
	Day         time.Time
	Source      string
	Title       string
	URL         string
	Tickers     []string
	Raw         json.RawMessage
	ImpactScore float64
	CreatedAt   time.Time
}

// Description returns the news item's stored body text, if its provider had
// one, with HTML tags removed.
func (n NewsItem) Description() string {
	var raw struct {
		Description string `json:"description"`
		Summary     string `json:"summary"`
	}
	if json.Unmarshal(n.Raw, &raw) != nil {
		return ""
	}
	text := raw.Description
	if text == "" {
		text = raw.Summary
	}
	text = html.UnescapeString(htmlTag.ReplaceAllString(text, " "))
	return strings.Join(strings.Fields(text), " ")
}

var htmlTag = regexp.MustCompile(`<[^>]*>`)

type DailySummary struct {
	Day           time.Time
	GeneratedAt   time.Time
	Top10         json.RawMessage
	Other90       json.RawMessage
	TextPath      string
	TextSHA256    string
	ItemsAnalyzed int
}
