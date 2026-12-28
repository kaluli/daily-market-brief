package news

import (
	"testing"

	"github.com/daily-market-brief/api/internal/config"
)

func TestKeywordMultiplierUsesWholeWords(t *testing.T) {
	cfg := &config.RankingWeightsConfig{
		Keywords:      map[string][]string{"high": {"AI", "rates"}, "medium": {"stock"}},
		KeywordScores: map[string]float64{"high": 1.5, "medium": 1.2},
	}
	for title, want := range map[string]float64{
		"Ukraine raises concerns":  1.0,
		"AI spending keeps rising": 1.5,
		"Stocks climb":             1.2,
	} {
		if got := KeywordMultiplier(title, cfg); got != want {
			t.Errorf("KeywordMultiplier(%q) = %v, want %v", title, got, want)
		}
	}
}
