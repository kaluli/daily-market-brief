package agents

import (
	"strings"

	"github.com/daily-market-brief/api/internal/textmatch"
)

// Asset is one tradeable instrument in the fixed universe the investor
// agents are allowed to operate on. News items mention assets in free text
// ("US Treasury Yields", "Dollar Index", ...); MapAssetName maps that text to
// one of these real, liquid, easy-to-price ETFs so trades can be backed by
// real historical prices (see docs/AGENTS.md).
type Asset struct {
	Ticker string
	Name   string
	Class  string
}

var Universe = []Asset{
	{Ticker: "SPY", Name: "S&P 500 (US large-cap stocks)", Class: "equities"},
	{Ticker: "QQQ", Name: "Nasdaq 100 (big tech)", Class: "equities"},
	{Ticker: "IWM", Name: "Russell 2000 (US small caps)", Class: "equities"},
	{Ticker: "XLE", Name: "Energy sector stocks", Class: "sector"},
	{Ticker: "XLF", Name: "Financials sector stocks", Class: "sector"},
	{Ticker: "TLT", Name: "20+ Year US Treasury Bonds", Class: "bonds"},
	{Ticker: "GLD", Name: "Gold", Class: "commodities"},
	{Ticker: "USO", Name: "Crude Oil", Class: "commodities"},
	{Ticker: "UUP", Name: "US Dollar Index", Class: "currencies"},
	{Ticker: "BITO", Name: "Bitcoin (futures-based)", Class: "crypto"},
}

// ignoredAssets are names that contain a universe keyword but describe
// something none of the ETFs tracks (junk bonds are not Treasuries).
var ignoredAssets = []string{"high yield", "high-yield", "junk bond", "corporate bond", "dividend yield"}

// assetRule maps free text to a ticker. inverse marks names that move against
// the ETF: when Treasury yields rise, bond prices (TLT) fall.
type assetRule struct {
	ticker   string
	inverse  bool
	keywords []string
}

// Checked in order, most specific first; the first match wins.
var assetRules = []assetRule{
	{"BITO", false, []string{"bito", "bitcoin", "crypto", "cryptocurrency", "cryptocurrencies", "btc"}},
	{"GLD", false, []string{"gld", "gold"}},
	{"XLE", false, []string{"xle", "energy sector", "energy stock", "energy companies", "oil stock", "oil companies", "oil & gas companies", "oil and gas companies"}},
	{"USO", false, []string{"uso", "crude", "oil", "brent", "wti", "opec", "barrel"}},
	{"XLF", false, []string{"xlf", "bank", "bank stock", "financial sector", "financials", "lender"}},
	{"TLT", false, []string{"rate cut", "tlt"}},
	{"TLT", true, []string{"yield", "interest rate", "rate hike", "fed funds"}},
	{"TLT", false, []string{"treasury", "treasuries", "bond market", "bond"}},
	{"UUP", true, []string{"eur/usd", "gbp/usd"}},
	{"UUP", false, []string{"uup", "dollar index", "dxy", "u.s. dollar", "us dollar", "usd"}},
	{"IWM", false, []string{"iwm", "small cap", "small-cap", "russell 2000"}},
	{"QQQ", false, []string{"qqq", "nasdaq", "big tech", "tech stock", "technology stock", "technology sector", "tech sector", "semiconductor", "chipmaker"}},
	{"SPY", false, []string{"spy", "s&p 500", "s&p500", "stock market", "us stock", "u.s. stock", "us equities", "u.s. equities", "equities", "equity market", "wall street", "broad market"}},
}

// MapAssetName maps a free-text asset name (as produced by the investment
// analyst, e.g. "US Treasury Yields") to a ticker in Universe. inverse is true
// when the named asset moves against the ETF, so the caller must flip the
// directional bias. ok is false if nothing in the fixed universe plausibly
// matches: callers should skip it rather than force a trade.
func MapAssetName(name string) (ticker string, inverse, ok bool) {
	if textmatch.ContainsAny(name, ignoredAssets) {
		return "", false, false
	}
	for _, r := range assetRules {
		if textmatch.ContainsAny(name, r.keywords) {
			return r.ticker, r.inverse, true
		}
	}
	return "", false, false
}

// Direction turns the analyst's bias for one named asset into +1 (the ETF
// should rise), -1 (it should fall) or 0 (neutral, missing or unmapped).
func Direction(assetName string, bias map[string]string) (ticker string, dir int) {
	ticker, inverse, ok := MapAssetName(assetName)
	if !ok {
		return "", 0
	}
	raw, found := bias[assetName]
	if !found {
		for k, v := range bias {
			if strings.EqualFold(strings.TrimSpace(k), strings.TrimSpace(assetName)) {
				raw = v
				break
			}
		}
	}
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "bullish":
		dir = 1
	case "bearish":
		dir = -1
	}
	if inverse {
		dir = -dir
	}
	return ticker, dir
}
