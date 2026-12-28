// Package textmatch finds keywords in headlines as whole words, so that "AI"
// does not match "Ukraine" and "gold" does not match "Goldman".
package textmatch

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// suffixes are the endings a keyword of four or more letters may carry and
// still count as the same word: stock/stocks, upgrade/upgraded.
var suffixes = []string{"", "s", "es", "d", "ed"}

// Contains reports whether keyword appears in text as a whole word or phrase,
// ignoring case. Spaces around the keyword are irrelevant.
func Contains(text, keyword string) bool {
	text = strings.ToLower(text)
	keyword = strings.ToLower(strings.TrimSpace(keyword))
	if keyword == "" {
		return false
	}
	allowed := suffixes[:1]
	if utf8.RuneCountInString(keyword) >= 4 {
		allowed = suffixes
	}
	for start := 0; ; {
		i := strings.Index(text[start:], keyword)
		if i < 0 {
			return false
		}
		i += start
		before, _ := utf8.DecodeLastRuneInString(text[:i])
		if i == 0 || !isWordRune(before) {
			rest := text[i+len(keyword):]
			for _, s := range allowed {
				if strings.HasPrefix(rest, s) && startsAtBoundary(rest[len(s):]) {
					return true
				}
			}
		}
		_, size := utf8.DecodeRuneInString(text[i:])
		start = i + size
	}
}

// ContainsAny reports whether any of the keywords appears in text.
func ContainsAny(text string, keywords []string) bool {
	for _, k := range keywords {
		if Contains(text, k) {
			return true
		}
	}
	return false
}

func startsAtBoundary(s string) bool {
	if s == "" {
		return true
	}
	r, _ := utf8.DecodeRuneInString(s)
	return !isWordRune(r)
}

func isWordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }
