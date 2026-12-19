package search

import (
	"strings"
	"unicode"
)

const (
	maxTokens = 5
	maxRunes  = 100
	minRunes  = 2
)

// Tokens turns what the visitor typed into lower-case letter-and-digit words.
// "Sanwo-Olu 2019" gives ["sanwo", "olu", "2019"]. It reports false when the
// query has fewer than two letters or digits in all, which is too little to search on.
func Tokens(q string) ([]string, bool) {
	runes := []rune(q)
	if len(runes) > maxRunes {
		runes = runes[:maxRunes]
	}
	words := strings.FieldsFunc(strings.ToLower(string(runes)), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	if len(words) > maxTokens {
		words = words[:maxTokens]
	}
	n := 0
	for _, w := range words {
		n += len([]rune(w))
	}
	return words, n >= minRunes
}
