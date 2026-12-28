package textmatch

import "testing"

func TestContains(t *testing.T) {
	for _, c := range []struct {
		text, kw string
		want     bool
	}{
		{"Ukraine raises pressure against airlines", "AI", false},
		{"Nvidia bets on AI chips", "AI", true},
		{"AI-driven rally", "AI", true},
		{"Fed's Powell speaks", "Fed", true},
		{"Federal agency reports", "Fed", false},
		{"Corporates issue debt", "rates", false},
		{"Stocks climb", "stock", true},
		{"Analyst upgraded shares", "upgrade", true},
		{"S&P 500 hits record", "S&P", true},
		{"Company value rises", "ue ", false},
		{"La UE aprueba aranceles", "ue ", true},
		{"Goldman Sachs beats", "gold", false},
		{"España crece", "españa", true},
		{"anything", "  ", false},
	} {
		if got := Contains(c.text, c.kw); got != c.want {
			t.Errorf("Contains(%q, %q) = %v, want %v", c.text, c.kw, got, c.want)
		}
	}
}
